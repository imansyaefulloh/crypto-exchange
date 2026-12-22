package worker

import (
	"strings"
	"testing"
	"time"
)

func TestFormatEmail_CannotBeUsedToAddHeaders(t *testing.T) {
	t.Parallel()
	for _, to := range []string{"a@b.c\r\nBcc: x@y.z", "a@b.c\nBcc: x@y.z"} {
		if _, err := formatEmail("from@b.c", to, "Hi", "Body", time.Now()); err == nil {
			t.Errorf("formatEmail to %q: error = nil, want an error", to)
		}
	}
}

func TestFormatEmail_EncodesTextSafely(t *testing.T) {
	t.Parallel()
	msg, err := formatEmail("Exchange <from@b.c>", "to@b.c", "Prüfung", "line one\nlíne two", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	head, body, ok := strings.Cut(string(msg), "\r\n\r\n")
	if !ok || strings.Contains(head, "ü") || !strings.Contains(head, "To: <to@b.c>") {
		t.Errorf("unexpected headers: %q", head)
	}
	if !strings.Contains(body, "line one\r\nl=C3=ADne two") {
		t.Errorf("unexpected body: %q", body)
	}
}
