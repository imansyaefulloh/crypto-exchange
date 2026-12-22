package platform

import (
	"strings"
	"testing"
)

const testDatabaseURL = "postgres://app@localhost:5432/exchange"

// env returns a lookup function backed by a map, so tests never touch the
// real environment and can run in parallel.
func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadConfig_AcceptsValidAddresses(t *testing.T) {
	t.Parallel()

	for _, addr := range []string{
		"127.0.0.1:8080",
		"localhost:8080",
		":8080", // every network interface, as needed inside a container
		"[::1]:8080",
		":1",
		":65535",
	} {
		t.Run(addr, func(t *testing.T) {
			t.Parallel()

			cfg, err := LoadConfig(env(map[string]string{
				"HTTP_ADDR": addr, "DATABASE_URL": testDatabaseURL, "METRICS_ADDR": ":9100",
			}))
			if err != nil {
				t.Fatalf("LoadConfig() error = %v, want nil", err)
			}
			if cfg.HTTPAddr != addr {
				t.Errorf("HTTPAddr = %q, want %q", cfg.HTTPAddr, addr)
			}
		})
	}
}

func TestLoadConfig_RejectsBadAddresses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		addr    string
		wantMsg string
	}{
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

			_, err := LoadConfig(env(map[string]string{
				"HTTP_ADDR": tt.addr, "DATABASE_URL": testDatabaseURL, "METRICS_ADDR": ":9100",
			}))
			if err == nil {
				t.Fatalf("LoadConfig() with HTTP_ADDR=%q: error = nil, want an error", tt.addr)
			}
			// The message must name the setting, so the reader knows what to fix.
			for _, want := range []string{"HTTP_ADDR", tt.wantMsg} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", err, want)
				}
			}
		})
	}
}

func TestLoadConfig_ReadsDatabaseURL(t *testing.T) {
	t.Parallel()

	cfg, err := LoadConfig(env(map[string]string{
		"HTTP_ADDR": ":8080", "DATABASE_URL": testDatabaseURL, "METRICS_ADDR": ":9100",
	}))
	if err != nil {
		t.Fatalf("LoadConfig() error = %v, want nil", err)
	}
	if cfg.DatabaseURL != testDatabaseURL {
		t.Error("DatabaseURL does not match the setting")
	}
}

func TestLoadConfig_NamesTheMissingSetting(t *testing.T) {
	t.Parallel()

	for _, missing := range []string{"HTTP_ADDR", "METRICS_ADDR", "DATABASE_URL"} {
		t.Run(missing, func(t *testing.T) {
			t.Parallel()
			values := map[string]string{
				"HTTP_ADDR": ":8080", "METRICS_ADDR": ":9100", "DATABASE_URL": testDatabaseURL,
			}
			delete(values, missing)

			_, err := LoadConfig(env(values))

			if err == nil || !strings.Contains(err.Error(), missing+": is required") {
				t.Errorf("error = %v, want it to say %s is required", err, missing)
			}
		})
	}
}
