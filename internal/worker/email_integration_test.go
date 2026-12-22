//go:build integration

package worker

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"crypto-exchange/internal/identity"
	"crypto-exchange/internal/testkit"
)

type sentEmail struct{ to, subject, body string }

// fakeMail records emails, and fails for addresses listed in broken.
type fakeMail struct {
	sent   []sentEmail
	broken map[string]bool
}

func (m *fakeMail) Send(_ context.Context, to, subject, body string) error {
	if m.broken[to] {
		return errors.New("mailbox on fire")
	}
	m.sent = append(m.sent, sentEmail{to, subject, body})
	return nil
}

func setup(t *testing.T, emails ...string) (*pgxpool.Pool, *fakeMail, *EmailSender) {
	t.Helper()
	db := testkit.Postgres(t)
	for _, e := range emails {
		if err := identity.New(db, nil).Register(t.Context(), e, "a long password"); err != nil {
			t.Fatal(err)
		}
	}
	mail := &fakeMail{broken: map[string]bool{}}
	return db, mail, NewEmailSender(db, mail, "https://exchange.test", slog.New(slog.DiscardHandler), prometheus.NewRegistry())
}

func TestSendWaiting_SendsTheVerificationLinkOnce(t *testing.T) {
	t.Parallel()
	db, mail, sender := setup(t, "ana@example.com")

	for range 2 {
		if err := sender.SendWaiting(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	if len(mail.sent) != 1 || mail.sent[0].to != "ana@example.com" {
		t.Fatalf("sent %v, want one email to ana", mail.sent)
	}
	_, token, found := strings.Cut(mail.sent[0].body, "https://exchange.test/verify-email#token=")
	if !found {
		t.Fatalf("the email has no link: %s", mail.sent[0].body)
	}
	token, _, _ = strings.Cut(token, "\n")
	var plain int
	err := db.QueryRow(t.Context(), `SELECT count(*) FROM email_tokens
		WHERE encode(token_hash, 'escape') LIKE '%' || $1 || '%'`, token).Scan(&plain)
	if err != nil || plain != 0 {
		t.Errorf("the token itself is stored (%d rows, error %v)", plain, err)
	}
}

func TestSendWaiting_RetriesFailuresWithoutBlockingOthers(t *testing.T) {
	t.Parallel()
	db, mail, sender := setup(t, "broken@example.com", "ana@example.com")
	mail.broken["broken@example.com"] = true

	if err := sender.SendWaiting(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(mail.sent) != 1 || mail.sent[0].to != "ana@example.com" {
		t.Errorf("sent %v, want the working address only", mail.sent)
	}
	var attempts, tokens int
	var waiting bool
	err := db.QueryRow(t.Context(), `SELECT j.attempts, j.next_attempt_at > now() + interval '1 second',
		(SELECT count(*) FROM email_tokens x WHERE x.user_id = u.id)
		FROM email_jobs j JOIN users u ON u.id = j.user_id WHERE u.email LIKE 'broken%'`).Scan(&attempts, &waiting, &tokens)
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 1 || !waiting || tokens != 0 {
		t.Errorf("attempts %d, waiting %v, tokens %d; want 1, true, 0", attempts, waiting, tokens)
	}

	// Once the problem is fixed and the delay is over, the email goes out.
	mail.broken = nil
	if _, err := db.Exec(t.Context(), `UPDATE email_jobs SET next_attempt_at = now() WHERE sent_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	if err := sender.SendWaiting(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(mail.sent) != 2 {
		t.Errorf("sent %d emails, want 2 after the retry", len(mail.sent))
	}
}

func TestSendWaiting_ExistingOwnerGetsNoLink(t *testing.T) {
	t.Parallel()
	_, mail, sender := setup(t, "ana@example.com", "ana@example.com")

	if err := sender.SendWaiting(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(mail.sent) != 2 || !strings.Contains(mail.sent[1].body, "already have an account") ||
		strings.Contains(mail.sent[1].body, "token=") {
		t.Errorf("unexpected notice: %+v", mail.sent)
	}
}
