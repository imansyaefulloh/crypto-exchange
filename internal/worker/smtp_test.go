package worker

import (
	"bufio"
	"fmt"
	"net"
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

// mailServer accepts one connection and speaks just enough SMTP. It returns its
// address, and a channel with everything the client said.
func mailServer(t *testing.T, refuse string) (addr string, said <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	result := make(chan string, 1)
	go func() {
		var all strings.Builder
		defer func() { result <- all.String() }()
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		reply := func(line string) { _, _ = fmt.Fprintf(conn, "%s\r\n", line) }
		reply("220 test")
		inBody := false
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			line := lines.Text()
			all.WriteString(line + "\n")
			switch {
			case inBody && line != ".":
			case refuse != "" && strings.HasPrefix(line, refuse):
				reply("550 no")
			case line == "DATA":
				inBody = true
				reply("354 go on")
			default:
				inBody = false
				reply("250 ok")
			}
		}
	}()
	return listener.Addr().String(), result
}

func TestSMTP_DeliversAnEmail(t *testing.T) {
	t.Parallel()
	addr, said := mailServer(t, "")

	if err := (SMTP{Addr: addr, From: "Exchange <from@b.c>"}).Send(t.Context(), "ana@b.c", "Hello", "The text"); err != nil {
		t.Fatal(err)
	}

	got := <-said
	for _, want := range []string{"MAIL FROM:<from@b.c>", "RCPT TO:<ana@b.c>", "Subject: Hello", "The text", "QUIT"} {
		if !strings.Contains(got, want) {
			t.Errorf("the server didn't get %q in:\n%s", want, got)
		}
	}
}

func TestSMTP_ReportsFailures(t *testing.T) {
	t.Parallel()
	for _, refuse := range []string{"RCPT", "DATA", "."} {
		addr, _ := mailServer(t, refuse)
		if err := (SMTP{Addr: addr, From: "from@b.c"}).Send(t.Context(), "ana@b.c", "Hello", "The text"); err == nil {
			t.Errorf("the server refused %q, but Send returned no error", refuse)
		}
	}
	if err := (SMTP{Addr: "127.0.0.1:1", From: "from@b.c"}).Send(t.Context(), "ana@b.c", "Hello", "The text"); err == nil {
		t.Error("nobody listens there, but Send returned no error")
	}
}

func TestSMTP_NeverSendsThePasswordWithoutEncryption(t *testing.T) {
	t.Parallel()
	addr, said := mailServer(t, "STARTTLS")

	err := (SMTP{Addr: addr, From: "from@b.c", Username: "me", Password: "pw"}).Send(t.Context(), "ana@b.c", "Hello", "The text")
	if err == nil {
		t.Error("error = nil, want a refusal")
	}
	if got := <-said; strings.Contains(got, "AUTH") || strings.Contains(got, "MAIL") {
		t.Errorf("the client went on without encryption:\n%s", got)
	}
}
