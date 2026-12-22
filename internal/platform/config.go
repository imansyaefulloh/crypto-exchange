package platform

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// Settings reads configuration and remembers every problem, so that one failed
// start lists all the settings that need fixing.
//
// Required settings have no hidden defaults: a service with a missing setting
// should fail at startup, not later while handling a request.
type Settings struct {
	getenv func(string) string
	errs   []error
}

// NewSettings takes the lookup function as a parameter (os.Getenv in
// production) so tests can supply their own values.
func NewSettings(getenv func(string) string) *Settings {
	return &Settings{getenv: getenv}
}

// Err returns all problems found so far, or nil.
func (s *Settings) Err() error { return errors.Join(s.errs...) }

// Optional returns a setting that may be empty.
func (s *Settings) Optional(key string) string { return s.getenv(key) }

// Required returns a setting that must not be empty.
func (s *Settings) Required(key string) string {
	value := s.getenv(key)
	if value == "" {
		s.errs = append(s.errs, fmt.Errorf("%s: is required", key))
	}
	return value
}

// Addr returns a required network address, such as 127.0.0.1:8080.
func (s *Settings) Addr(key string) string {
	addr := s.Required(key)
	if addr != "" {
		if err := checkAddr(addr); err != nil {
			s.errs = append(s.errs, fmt.Errorf("%s: %w", key, err))
		}
	}
	return addr
}

// Origin returns the required address of a website without a path, such as
// https://example.com.
func (s *Settings) Origin(key string) string {
	origin := s.Required(key)
	if origin == "" {
		return ""
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Scheme+"://"+u.Host != origin {
		s.errs = append(s.errs, fmt.Errorf("%s: %q must look like https://example.com, without a path", key, origin))
	}
	return origin
}

// Networks returns an optional comma-separated list, such as
// 10.0.0.0/8,127.0.0.1/32.
func (s *Settings) Networks(key string) []netip.Prefix {
	var networks []netip.Prefix
	for part := range strings.SplitSeq(s.Optional(key), ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		network, err := netip.ParsePrefix(part)
		if err != nil {
			s.errs = append(s.errs, fmt.Errorf("%s: %w", key, err))
			continue
		}
		networks = append(networks, network)
	}
	return networks
}

// OptionalInt returns a positive whole number, or fallback when it isn't set.
func (s *Settings) OptionalInt(key string, fallback int) int {
	value := s.Optional(key)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		s.errs = append(s.errs, fmt.Errorf("%s: %q must be a whole number above 0", key, value))
	}
	return n
}

func checkAddr(addr string) error {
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
