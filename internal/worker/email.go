// Package worker does the work that shouldn't make a user wait: it sends
// emails and saves the engine's events.
package worker

import (
	"context"
	"errors"
	"fmt"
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
	Send(ctx context.Context, to, subject, body string) error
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
			subject, body, err := s.compose(ctx, db.New(tx), job)
			if err != nil {
				return err
			}
			return s.mail.Send(ctx, job.Email, subject, body)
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

func (s *EmailSender) compose(ctx context.Context, q *db.Queries, job db.LockNextEmailJobRow) (subject, body string, err error) {
	// Browsers don't send the part after # to servers, so tokens never reach
	// an access log.
	link := func(page string) (string, error) {
		token, err := identity.CreateToken(ctx, q, job.UserID, job.Kind)
		return s.publicURL + page + "#token=" + token, err
	}
	switch job.Kind {
	case identity.EmailVerify:
		url, err := link("/verify-email")
		return "Verify your email", "Welcome to the crypto exchange simulation.\n\n" +
			"Open this link within 24 hours to verify your email:\n\n" + url +
			"\n\nIf you didn't create an account, you can ignore this email.\n", err
	case identity.EmailReset:
		url, err := link("/reset-password")
		return "Reset your password", "Open this link within 30 minutes to choose a new password:\n\n" + url +
			"\n\nIf you didn't ask for this, you can ignore this email. Your password hasn't changed.\n", err
	case identity.EmailAlreadyRegistered:
		return "You already have an account", "Someone tried to register with this email, but you already have an account.\n\n" +
			"You can log in here:\n\n" + s.publicURL + "/login\n\nIf this wasn't you, there is nothing you need to do.\n", nil
	default:
		return "", "", fmt.Errorf("unknown email kind %q", job.Kind)
	}
}

// retryDelay doubles after each failure, from 5 seconds up to an hour. That
// gives a broken mail server time to recover.
func retryDelay(attempts int32) time.Duration {
	if attempts > 9 {
		return time.Hour
	}
	return min(5*time.Second<<attempts, time.Hour)
}
