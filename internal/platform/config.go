// Package platform holds the setup code shared by every service.
package platform

import (
	"errors"
	"fmt"
	"net"
	"strconv"
)

// Config holds the settings a service needs before it can start.
type Config struct {
	// HTTPAddr is the host and port the HTTP server listens on.
	HTTPAddr string
	// DatabaseURL contains a password, so never log it.
	DatabaseURL string
}

// LoadConfig reads and checks all settings. It takes the lookup function as a
// parameter (os.Getenv in production) so tests can supply their own values.
//
// Settings have no hidden defaults: a service with a missing setting should
// fail at startup, not later while handling a request.
func LoadConfig(getenv func(string) string) (Config, error) {
	addr := getenv("HTTP_ADDR")
	if err := checkAddr(addr); err != nil {
		return Config{}, fmt.Errorf("HTTP_ADDR: %w", err)
	}
	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL: is required")
	}
	return Config{HTTPAddr: addr, DatabaseURL: databaseURL}, nil
}

func checkAddr(addr string) error {
	if addr == "" {
		return errors.New("is required, for example 127.0.0.1:8080")
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	// A 16-bit limit rejects ports above 65535. Port 0 would pick a random
	// port, which nobody could find.
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return fmt.Errorf("port %q must be a number from 1 to 65535", port)
	}
	return nil
}
