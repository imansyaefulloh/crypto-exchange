package worker

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestFormatEmail_CannotBeUsedToAddHeaders(t *testing.T) {
	t.Parallel()
	for _, to := range []string{"a@b.c\r\nBcc: x@y.z", "a@b.c\nBcc: x@y.z"} {
		if _, err := formatEmail("from@b.c", to, Message{Subject: "Hi", Text: "Body"}, time.Now()); err == nil {
			t.Errorf("formatEmail to %q: error = nil, want an error", to)
		}
	}
}

func TestFormatEmail_CarriesTheTextAndTheDesign(t *testing.T) {
	t.Parallel()
	html := "<p>líne " + strings.Repeat("long ", 300) + "</p>"
	raw, err := formatEmail("Exchange <from@b.c>", "to@b.c", Message{Subject: "Prüfung", Text: "line one\nlíne two", HTML: html}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(raw), "\r\n") {
		if len(line) > 78 || strings.ContainsFunc(line, func(r rune) bool { return r > 126 }) {
			t.Errorf("a mail server may refuse this line: %q", line)
		}
	}

	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := msg.Header.Get("To"); got != "<to@b.c>" {
		t.Errorf("To = %q", got)
	}
	kind, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/alternative" {
		t.Fatalf("content type %q, error %v", kind, err)
	}
	parts := multipart.NewReader(msg.Body, params["boundary"])
	// Mail programs show the last part that they understand, so the design comes last.
	for _, want := range [][2]string{{"text/plain; charset=utf-8", "line one\r\nlíne two"}, {"text/html; charset=utf-8", html}} {
		part, err := parts.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(part) // This decodes quoted-printable too.
		if got := part.Header.Get("Content-Type"); err != nil || got != want[0] || string(body) != want[1] {
			t.Errorf("part %q is %q (error %v), want %q", got, body, err, want)
		}
	}
	if _, err := parts.NextPart(); !errors.Is(err, io.EOF) {
		t.Errorf("after two parts: %v, want the end", err)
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

	if err := (SMTP{Addr: addr, From: "Exchange <from@b.c>"}).Send(t.Context(), "ana@b.c", Message{Subject: "Hello", Text: "The text"}); err != nil {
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
		if err := (SMTP{Addr: addr, From: "from@b.c"}).Send(t.Context(), "ana@b.c", Message{Subject: "Hello", Text: "The text"}); err == nil {
			t.Errorf("the server refused %q, but Send returned no error", refuse)
		}
	}
	if err := (SMTP{Addr: "127.0.0.1:1", From: "from@b.c"}).Send(t.Context(), "ana@b.c", Message{Subject: "Hello", Text: "The text"}); err == nil {
		t.Error("nobody listens there, but Send returned no error")
	}
}

func TestSMTP_NeverSendsThePasswordWithoutEncryption(t *testing.T) {
	t.Parallel()
	addr, said := mailServer(t, "STARTTLS")

	err := (SMTP{Addr: addr, From: "from@b.c", Username: "me", Password: "pw"}).Send(t.Context(), "ana@b.c", Message{Subject: "Hello", Text: "The text"})
	if err == nil {
		t.Error("error = nil, want a refusal")
	}
	if got := <-said; strings.Contains(got, "AUTH") || strings.Contains(got, "MAIL") {
		t.Errorf("the client went on without encryption:\n%s", got)
	}
}
