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
	// MetricsAddr is where Prometheus reads metrics. Keep it off the internet.
	MetricsAddr string
	// TraceURL is where traces are sent. It is optional: when empty, they
	// aren't sent anywhere.
	TraceURL string
	// DatabaseURL contains a password, so never log it.
	DatabaseURL string
}

// LoadConfig reads and checks all settings. It takes the lookup function as a
// parameter (os.Getenv in production) so tests can supply their own values.
//
// Required settings have no hidden defaults: a service with a missing setting
// should fail at startup, not later while handling a request.
func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:    getenv("HTTP_ADDR"),
		MetricsAddr: getenv("METRICS_ADDR"),
		TraceURL:    getenv("TRACE_URL"),
		DatabaseURL: getenv("DATABASE_URL"),
	}
	if err := checkAddr(cfg.HTTPAddr); err != nil {
		return Config{}, fmt.Errorf("HTTP_ADDR: %w", err)
	}
	if err := checkAddr(cfg.MetricsAddr); err != nil {
		return Config{}, fmt.Errorf("METRICS_ADDR: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL: is required")
	}
	return cfg, nil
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
