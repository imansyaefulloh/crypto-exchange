package main

import (
	"net"
	"strings"
	"testing"
)

func TestRun_StopsWhenASettingIsMissing(t *testing.T) {
	t.Parallel()

	err := run(t.Context(), func(string) string { return "" })

	if err == nil || !strings.Contains(err.Error(), "HTTP_ADDR") {
		t.Errorf("run() error = %v, want it to name HTTP_ADDR", err)
	}
}

func TestRun_ReportsAPortInUse(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	addr := ln.Addr().String()

	err = run(t.Context(), func(key string) string {
		return map[string]string{
			"HTTP_ADDR":    addr,
			"METRICS_ADDR": "127.0.0.1:9100",
			"DATABASE_URL": "postgres://app@localhost/exchange",
		}[key]
	})

	if err == nil || !strings.Contains(err.Error(), addr) {
		t.Errorf("run() error = %v, want it to name %s", err, addr)
	}
}
