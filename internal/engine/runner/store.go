package runner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	snapshotFile = "snapshot.json"
	tempFile     = "snapshot.tmp"
)

// Store keeps the latest snapshot in a folder.
type Store struct{ Dir string }

// Save replaces the snapshot. It writes a new file first and then renames it.
// Renaming can't stop halfway, so after a power cut there is always one
// complete snapshot: the old one or the new one.
func (s Store) Save(data []byte) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("save snapshot: %w", err)
		}
	}()
	temp := filepath.Join(s.Dir, tempFile)
	if err := writeAndSync(temp, data); err != nil {
		return err
	}
	if err := os.Rename(temp, filepath.Join(s.Dir, snapshotFile)); err != nil {
		return err
	}
	// The new name belongs to the folder, which has to reach the disk too.
	dir, err := os.Open(s.Dir)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func writeAndSync(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) // #nosec G304 -- the path comes from our own settings
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Sync(), f.Close())
}

// Load returns the latest snapshot, or nil when there is none.
func (s Store) Load() ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, snapshotFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("load snapshot: %w", err)
	}
	return data, nil
}
