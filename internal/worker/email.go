// Package worker does the work that shouldn't make a user wait: it sends
// emails and saves the engine's events.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"crypto-exchange/gen/db"
	"crypto-exchange/internal/identity"
)

// Mailer delivers one email.
type Mailer interface {
	Send(ctx context.Context, to string, msg Message) error
}

// EmailSender sends the emails waiting in the email_jobs table.
type EmailSender struct {
	db        *pgxpool.Pool
	mail      Mailer
	publicURL string
	log       *slog.Logger
	failed    prometheus.Counter
}

// NewEmailSender returns a sender whose links start with publicURL.
func NewEmailSender(pool *pgxpool.Pool, mail Mailer, publicURL string, log *slog.Logger, reg prometheus.Registerer) *EmailSender {
	failed := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "emails_failed_total", Help: "Failed attempts to send an email.",
	})
	reg.MustRegister(failed)
	return &EmailSender{db: pool, mail: mail, publicURL: publicURL, log: log, failed: failed}
}

// Run sends waiting emails every second until ctx is cancelled.
func (s *EmailSender) Run(ctx context.Context) error {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			// The database may be restarting. The jobs are still there, so
			// trying again in a second is enough.
			if err := s.SendWaiting(ctx); err != nil && ctx.Err() == nil {
				s.log.ErrorContext(ctx, "send emails", "error", err)
			}
		}
	}
}

// SendWaiting sends every email that is due.
func (s *EmailSender) SendWaiting(ctx context.Context) error {
	for {
		found, err := s.sendNext(ctx)
		if err != nil || !found {
			return err
		}
	}
}

// sendNext handles one job. The row stays locked while the email is sent. If
// the worker dies in the middle, the lock disappears and the job is retried,
// so an email could arrive twice but never gets lost.
func (s *EmailSender) sendNext(ctx context.Context) (found bool, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		q := db.New(tx)
		job, err := q.LockNextEmailJob(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		found = true

		// This inner transaction undoes only the new token when sending
		// fails. The failed attempt itself must still be saved.
		sendErr := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error {
			msg, err := s.compose(ctx, db.New(tx), job)
			if err != nil {
				return err
			}
			return s.mail.Send(ctx, job.Email, msg)
		})
		if sendErr != nil {
			s.failed.Inc()
			// The job id is enough to investigate. Addresses stay out of logs.
			s.log.WarnContext(ctx, "email not sent", "job", job.ID, "attempts", job.Attempts+1, "error", sendErr)
			delay := pgtype.Interval{Microseconds: retryDelay(job.Attempts).Microseconds(), Valid: true}
			return q.RetryEmailLater(ctx, db.RetryEmailLaterParams{ID: job.ID, Delay: delay})
		}
		return q.MarkEmailSent(ctx, job.ID)
	})
	return found, err
}

func (s *EmailSender) compose(ctx context.Context, q *db.Queries, job db.LockNextEmailJobRow) (Message, error) {
	var token string
	if job.Kind == identity.EmailVerify || job.Kind == identity.EmailReset {
		var err error
		if token, err = identity.CreateToken(ctx, q, job.UserID, job.Kind); err != nil {
			return Message{}, err
		}
	}
	return newMessage(job.Kind, s.publicURL, token)
}

// retryDelay doubles after each failure, from 5 seconds up to an hour. That
// gives a broken mail server time to recover.
func retryDelay(attempts int32) time.Duration {
	if attempts > 9 {
		return time.Hour
	}
	return min(5*time.Second<<attempts, time.Hour)
}
