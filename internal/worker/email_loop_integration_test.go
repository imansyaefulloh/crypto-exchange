//go:build integration

package worker

import (
	"context"
	"testing"
	"time"
)

func TestEmailSender_RunSendsUntilItIsStopped(t *testing.T) {
	t.Parallel()
	db, _, sender := setup(t, "ana@example.com")
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- sender.Run(ctx) }()

	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		var waiting int
		if err := db.QueryRow(t.Context(), `SELECT count(*) FROM email_jobs WHERE sent_at IS NULL`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the email was never sent")
		}
	}

	stop()
	if err := <-done; err != nil {
		t.Errorf("Run = %v after a normal stop, want nil", err)
	}
}
