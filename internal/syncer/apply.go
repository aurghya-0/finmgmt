package syncer

import (
	"errors"
	"fmt"
	"os"

	"github.com/aurghya-0/finmgmt/internal/backup"
	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// ApplySnapshot validates a downloaded database snapshot and replaces the
// local database with it. The previous database is saved as a backup. The
// caller must ensure the local database is not open.
func ApplySnapshot(data []byte) (safety string, err error) {
	if len(data) == 0 {
		return "", errors.New("empty snapshot")
	}
	dir, err := config.DataDir()
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, "pull-*.db")
	if err != nil {
		return "", err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := db.VerifyFile(tmpPath); err != nil {
		return "", fmt.Errorf("downloaded snapshot is invalid: %w", err)
	}
	safety, err = backup.Restore(tmpPath)
	if err != nil {
		return "", err
	}
	return safety, nil
}

// LocalGeneration opens the database at path read-write (applying pending
// migrations) and returns its sync generation. It returns 0 when the file
// does not exist.
func LocalGeneration(path string) (int64, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	d, err := db.Open(path)
	if err != nil {
		return 0, err
	}
	defer d.Close()
	return store.New(d).SyncGeneration()
}
