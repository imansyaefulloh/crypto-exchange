package worker

import (
	_ "embed" // for message.html
	"fmt"
	"html/template"
	"strings"

	"crypto-exchange/internal/identity"
)

// Message is an email in two forms. A mail program shows the HTML when it can,
// and the text otherwise.
type Message struct {
	Subject, Text, HTML string
}

//go:embed message.html
var messageHTML string

var messageTemplate = template.Must(template.New("message").Parse(messageHTML))

// content is what an email says. Both forms are made from it, so they can't
// say different things.
type content struct {
	Subject string
	Intro   string // before the button
	Button  string
	Link    string
	Note    string // after the button
	Ignore  string // for people who didn't ask for this email
}

const disclaimer = "This is a simulation. Prices and balances are made up, and no real money is involved."

// newMessage writes the email of one kind. Browsers don't send the part of a
// link after # to servers, so tokens never reach an access log.
func newMessage(kind, publicURL, token string) (Message, error) {
	var c content
	switch kind {
	case identity.EmailVerify:
		c = content{
			Subject: "Verify your email",
			Intro:   "Welcome to the crypto exchange simulation! Verify your email, and you can deposit play money and start trading.",
			Button:  "Verify my email",
			Link:    publicURL + "/verify-email#token=" + token,
			Note:    "The link works once, for the next 24 hours.",
			Ignore:  "If you didn't create an account, you can ignore this email.",
		}
	case identity.EmailReset:
		c = content{
			Subject: "Reset your password",
			Intro:   "Somebody asked for a new password for your account. If it was you, choose one here.",
			Button:  "Choose a new password",
			Link:    publicURL + "/reset-password#token=" + token,
			Note:    "The link works once, for the next 30 minutes. A new password logs you out everywhere.",
			Ignore:  "If you didn't ask for this, you can ignore this email. Your password hasn't changed.",
		}
	case identity.EmailAlreadyRegistered:
		c = content{
			Subject: "You already have an account",
			Intro:   "Somebody tried to register with this email, but you already have an account.",
			Button:  "Log in",
			Link:    publicURL + "/login",
			Note:    "Forgot your password? You can choose a new one from the login page.",
			Ignore:  "If this wasn't you, there is nothing you need to do.",
		}
	default:
		return Message{}, fmt.Errorf("unknown email kind %q", kind)
	}

	var html strings.Builder
	if err := messageTemplate.Execute(&html, struct {
		content
		Disclaimer string
	}{c, disclaimer}); err != nil {
		return Message{}, fmt.Errorf("write email: %w", err)
	}
	text := strings.Join([]string{c.Intro, c.Button + ":\n" + c.Link, c.Note, c.Ignore, "--\nCrypto Exchange Simulation\n" + disclaimer}, "\n\n") + "\n"
	return Message{Subject: c.Subject, Text: text, HTML: html.String()}, nil
}
