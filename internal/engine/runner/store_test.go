package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStore_KeepsTheLastCompleteSnapshot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := Store{Dir: dir}
	if data, err := s.Load(); data != nil || err != nil {
		t.Fatalf("empty folder: got %q, %v; want nothing", data, err)
	}
	for _, text := range []string{"first, and longer", "second"} {
		if err := s.Save([]byte(text)); err != nil {
			t.Fatal(err)
		}
		if data, err := s.Load(); err != nil || string(data) != text {
			t.Fatalf("got %q, %v; want %q", data, err, text)
		}
	}

	// A crash in the middle of the next write leaves half a temporary file.
	if err := os.WriteFile(filepath.Join(dir, tempFile), []byte("thi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := s.Load(); err != nil || string(data) != "second" {
		t.Errorf("after a crash: got %q, %v; want the previous snapshot", data, err)
	}
	if err := s.Save([]byte("third")); err != nil {
		t.Errorf("a leftover file prevents saving: %v", err)
	}
}

func TestStore_ReportsAMissingFolder(t *testing.T) {
	t.Parallel()
	if err := (Store{Dir: filepath.Join(t.TempDir(), "missing")}).Save(nil); err == nil {
		t.Error("error = nil, want an error")
	}
}
