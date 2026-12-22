package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"

	"crypto-exchange/internal/admin"
)

// A closed browser tab stops our work halfway. Reporting that as an error would
// hide the real ones.
func TestErrors_AreLoggedOnlyWhileSomeoneIsWaiting(t *testing.T) {
	t.Parallel()
	for _, err := range []error{admin.ErrUnavailable, errors.New("broken")} {
		for _, left := range []bool{false, true} {
			var logs bytes.Buffer
			d := testDeps()
			d.Log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError}))
			d.Admin = fakeAdmin{err: err}
			sendTo(d, "GET", "/api/v1/admin/status", "", func(r *http.Request) {
				withSession("admin")(r)
				if left {
					ctx, cancel := context.WithCancel(r.Context())
					cancel()
					*r = *r.WithContext(ctx)
				}
			})
			if logged := logs.Len() > 0; logged == left {
				t.Errorf("%v, visitor left: %t, logged: %q", err, left, logs.String())
			}
		}
	}
}
