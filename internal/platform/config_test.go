package platform

import (
	"strings"
	"testing"
)

// settings returns Settings backed by a map, so tests never touch the real
// environment and can run in parallel.
func settings(values map[string]string) *Settings {
	return NewSettings(func(key string) string { return values[key] })
}

func TestSettings_AcceptsValidAddresses(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{
		"127.0.0.1:8080",
		"localhost:8080",
		":8080", // every network interface, as needed inside a container
		"[::1]:8080",
		":1",
		":65535",
	} {
		s := settings(map[string]string{"ADDR": addr})
		if got := s.Addr("ADDR"); got != addr || s.Err() != nil {
			t.Errorf("Addr() with %q = %q, error %v", addr, got, s.Err())
		}
	}
}

func TestSettings_RejectsBadAddresses(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, addr, wantMsg string }{
		{"missing", "", "is required"},
		{"no port separator", "localhost", "missing port"},
		{"empty port", "localhost:", "port"},
		{"port is a word", "localhost:http", "port"},
		{"port zero", ":0", "port"},
		{"negative port", ":-1", "port"},
		{"port too large", ":65536", "port"},
		{"IPv6 without brackets", "::1:8080", "too many colons"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := settings(map[string]string{"SOME_ADDR": tt.addr})
			s.Addr("SOME_ADDR")
			if s.Err() == nil {
				t.Fatalf("Addr() with %q: Err() = nil, want an error", tt.addr)
			}
			// The message must name the setting, so the reader knows what to fix.
			for _, want := range []string{"SOME_ADDR", tt.wantMsg} {
				if !strings.Contains(s.Err().Error(), want) {
					t.Errorf("error = %q, want it to contain %q", s.Err(), want)
				}
			}
		})
	}
}

func TestSettings_ReportsEveryProblemAtOnce(t *testing.T) {
	t.Parallel()
	s := settings(map[string]string{"SET": "value"})

	if got := s.Required("SET"); got != "value" {
		t.Errorf("Required(SET) = %q, want value", got)
	}
	if got := s.Optional("MAYBE"); got != "" {
		t.Errorf("Optional(MAYBE) = %q, want nothing", got)
	}
	s.Required("FIRST")
	s.Required("SECOND")

	for _, want := range []string{"FIRST: is required", "SECOND: is required"} {
		if s.Err() == nil || !strings.Contains(s.Err().Error(), want) {
			t.Errorf("error = %v, want it to contain %q", s.Err(), want)
		}
	}
	if strings.Contains(s.Err().Error(), "MAYBE") {
		t.Error("an optional setting was reported as missing")
	}
}

func TestSettings_Origin(t *testing.T) {
	t.Parallel()
	for value, ok := range map[string]bool{
		"https://example.com": true, "http://localhost:3000": true,
		"": false, "example.com": false, "https://example.com/": false,
		"https://example.com/app": false, "ftp://example.com": false,
	} {
		s := settings(map[string]string{"URL": value})
		s.Origin("URL")
		if (s.Err() == nil) != ok {
			t.Errorf("Origin(%q): error = %v", value, s.Err())
		}
	}
}

func TestSettings_NetworksAndNumbers(t *testing.T) {
	t.Parallel()
	good := settings(map[string]string{"NETS": "10.0.0.0/8, 127.0.0.1/32", "N": "5"})
	if got := good.Networks("NETS"); len(got) != 2 || good.OptionalInt("N", 1) != 5 ||
		good.OptionalInt("MISSING", 7) != 7 || len(good.Networks("MISSING")) != 0 || good.Err() != nil {
		t.Errorf("networks %v, error %v", got, good.Err())
	}
	bad := settings(map[string]string{"NETS": "10.0.0.1", "N": "-1"})
	bad.Networks("NETS")
	bad.OptionalInt("N", 1)
	for _, key := range []string{"NETS", "N:"} {
		if bad.Err() == nil || !strings.Contains(bad.Err().Error(), key) {
			t.Errorf("error = %v, want it to name %s", bad.Err(), key)
		}
	}
}
