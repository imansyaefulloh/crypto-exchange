package identity

import (
	"strings"
	"testing"
)

func TestHashPassword_ChecksOnlyTheRightPassword(t *testing.T) {
	t.Parallel()
	hash, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Errorf("hash = %q, want the standard argon2id form", hash)
	}
	if ok, err := checkPassword("correct horse", hash); err != nil || !ok {
		t.Errorf("right password: got %v, %v", ok, err)
	}
	if ok, err := checkPassword("Correct horse", hash); err != nil || ok {
		t.Errorf("wrong password: got %v, %v", ok, err)
	}
}

func TestHashPassword_UsesANewSaltEachTime(t *testing.T) {
	t.Parallel()
	a, _ := hashPassword("correct horse")
	b, _ := hashPassword("correct horse")
	if a == b {
		t.Error("the same password gave the same hash twice")
	}
}

func TestCheckPassword_RejectsBrokenHashes(t *testing.T) {
	t.Parallel()
	for _, hash := range []string{
		"", "plain", "$argon2id$v=19$m=1,t=1,p=1$!!$!!",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$",
	} {
		if ok, err := checkPassword("x", hash); err == nil || ok {
			t.Errorf("checkPassword(%q) = %v, %v; want an error", hash, ok, err)
		}
	}
}

func TestValidatePassword_CountsCharactersNotBytes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, password string
		ok             bool
	}{
		{"9 characters", strings.Repeat("a", 9), false},
		{"10 characters", strings.Repeat("a", 10), true},
		{"10 characters in 40 bytes", strings.Repeat("🔑", 10), true},
		{"9 characters in 36 bytes", strings.Repeat("🔑", 9), false},
		{"128 characters", strings.Repeat("é", 128), true},
		{"129 characters", strings.Repeat("a", 129), false},
	}
	for _, tt := range tests {
		if err := validatePassword(tt.password); (err == nil) != tt.ok {
			t.Errorf("%s: error = %v", tt.name, err)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()
	if got, err := normalizeEmail("  Ana@Example.COM "); err != nil || got != "ana@example.com" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, bad := range []string{
		"", "ana", "ana@", "@example.com", "Ana <ana@example.com>", "a@b.c, d@e.f",
		"ana@example.com\r\nBcc: x@y.z", "market-maker@bots.invalid", strings.Repeat("a", 250) + "@b.co",
	} {
		if got, err := normalizeEmail(bad); err == nil {
			t.Errorf("normalizeEmail(%q) = %q, want an error", bad, got)
		}
	}
}
