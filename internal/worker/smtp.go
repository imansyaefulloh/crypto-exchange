package worker

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

const smtpTimeout = 15 * time.Second

// SMTP sends email through a mail server.
type SMTP struct {
	Addr string // host:port
	From string // for example: Exchange <no-reply@example.com>
	// Username and Password are empty for Mailpit. When they are set, the
	// connection must be encrypted.
	Username, Password string
}

// Send delivers one email.
func (s SMTP) Send(ctx context.Context, to string, m Message) error {
	msg, err := formatEmail(s.From, to, m, time.Now())
	if err != nil {
		return err
	}
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("sender address: %w", err)
	}
	host, _, err := net.SplitHostPort(s.Addr)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("connect to mail server: %w", err)
	}
	// net/smtp doesn't know about contexts. A deadline on the connection stops
	// a silent mail server from blocking the queue.
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return errors.Join(err, conn.Close())
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return errors.Join(fmt.Errorf("greet mail server: %w", err), conn.Close())
	}
	defer func() { _ = c.Close() }()

	if s.Username != "" {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("encrypt mail connection: %w", err)
		}
		if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, host)); err != nil {
			return fmt.Errorf("log in to mail server: %w", err)
		}
	}
	if err := errors.Join(c.Mail(from.Address), c.Rcpt(to)); err != nil {
		return fmt.Errorf("mail addresses refused: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	// The server accepts or refuses the email here, not in Write.
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail refused: %w", err)
	}
	// It has been accepted, so a failed goodbye must not cause a second copy.
	_ = c.Quit()
	return nil
}

func formatEmail(from, to string, m Message, now time.Time) ([]byte, error) {
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("sender address: %w", err)
	}
	// ParseAddress refuses line breaks, which could add headers of their own.
	receiver, err := mail.ParseAddress(to)
	if err != nil {
		return nil, errors.New("receiver address is not valid")
	}
	_, domain, _ := strings.Cut(sender.Address, "@")

	var b bytes.Buffer
	parts := multipart.NewWriter(&b)
	for _, h := range [][2]string{
		{"From", sender.String()},
		{"To", receiver.String()},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "multipart/alternative;\r\n boundary=" + parts.Boundary()},
	} {
		fmt.Fprintf(&b, "%s: %s\r\n", h[0], h[1])
	}
	b.WriteString("\r\n")
	// The best form comes last: mail programs show the last one they understand.
	for _, part := range [][2]string{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part[0] + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		qp := quotedprintable.NewWriter(w)
		_, err = qp.Write([]byte(strings.ReplaceAll(part[1], "\n", "\r\n")))
		// Close writes the last line, so it must come before the next part.
		if err := errors.Join(err, qp.Close()); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
