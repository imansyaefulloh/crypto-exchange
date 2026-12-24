package worker

import (
	"strings"
	"testing"

	"crypto-exchange/internal/identity"
)

func TestNewMessage_TextAndHTMLSayTheSame(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]struct{ subject, link, button, fact string }{
		identity.EmailVerify:            {"Verify your email", "https://exchange.test/verify-email#token=SECRET", "Verify my email", "24 hours"},
		identity.EmailReset:             {"Reset your password", "https://exchange.test/reset-password#token=SECRET", "Choose a new password", "30 minutes"},
		identity.EmailAlreadyRegistered: {"You already have an account", "https://exchange.test/login", "Log in", "already have an account"},
	} {
		m, err := newMessage(kind, "https://exchange.test", "SECRET")
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if m.Subject != want.subject {
			t.Errorf("%s: subject %q, want %q", kind, m.Subject, want.subject)
		}
		// Some people only see the text, so it needs the link and the facts too.
		for name, body := range map[string]string{"text": m.Text, "HTML": m.HTML} {
			for _, part := range []string{want.link, want.fact, "no real money"} {
				if !strings.Contains(body, part) {
					t.Errorf("%s: %q is missing in the %s:\n%s", kind, part, name, body)
				}
			}
		}
		if !strings.Contains(m.HTML, `href="`+want.link+`"`) || !strings.Contains(m.HTML, ">"+want.button+"</a>") {
			t.Errorf("%s: there is no button %q to %s", kind, want.button, want.link)
		}
	}
}

func TestNewMessage_LoadsNothingFromTheInternet(t *testing.T) {
	t.Parallel()
	m, err := newMessage(identity.EmailReset, "https://exchange.test", "SECRET")
	if err != nil {
		t.Fatal(err)
	}
	// Mail programs block pictures, and one could tell others who opened the email.
	for _, part := range []string{"<img", "src=", "url(", "<link", "<script"} {
		if strings.Contains(m.HTML, part) {
			t.Errorf("the email contains %q", part)
		}
	}
}

func TestNewMessage_RefusesAnUnknownKind(t *testing.T) {
	t.Parallel()
	if _, err := newMessage("surprise", "https://exchange.test", ""); err == nil {
		t.Error("error = nil, want an error")
	}
}
