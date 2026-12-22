package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// ErrPasswordLength means a password is too short or too long.
var ErrPasswordLength = errors.New("password must have 10 to 128 characters")

// These settings follow OWASP's advice for argon2id: 19 MiB of memory makes
// guessing on graphics cards expensive.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonKeyLen    = 32
)

// Hashing uses a lot of memory on purpose. This limit stops a burst of logins
// from using all of the server's memory.
var hashSlots = make(chan struct{}, 4)

func validatePassword(password string) error {
	if n := utf8.RuneCountInString(password); n < 10 || n > 128 {
		return ErrPasswordLength
	}
	return nil
}

// hashPassword returns a string that also contains the salt and settings, so
// that the settings can change later without breaking old passwords.
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("create salt: %w", err)
	}
	key := argonKey(password, salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		argonMemoryKiB, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

func checkPassword(password, hash string) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errors.New("password hash has an unknown format")
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, fmt.Errorf("password hash settings: %w", err)
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[5])
	if err := errors.Join(err1, err2); err != nil {
		return false, fmt.Errorf("password hash encoding: %w", err)
	}
	if len(want) != argonKeyLen {
		return false, errors.New("password hash has the wrong length")
	}
	got := argonKey(password, salt, time, memory, threads, argonKeyLen)
	// A normal comparison stops at the first difference, and that timing would
	// tell an attacker how much of a guess was right.
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

func argonKey(password string, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(password), salt, time, memory, threads, keyLen)
}
