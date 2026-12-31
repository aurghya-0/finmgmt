// Package backup creates, lists and restores snapshots of the finmgmt
// database.
package backup

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/db"
)

// keep is how many automatic snapshots are retained.
const keep = 14

// Dir returns the backup folder, creating it if needed.
func Dir() (string, error) {
	data, err := config.DataDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(data, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	_ = os.Chmod(dir, 0o700)
	return dir, nil
}

// Create writes a consistent snapshot with SQLite's VACUUM INTO and prunes old
// snapshots. It returns the snapshot path.
func Create(db *sql.DB) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	stamp := time.Now().Format("20060102-150405")
	path := filepath.Join(dir, "finmgmt-"+stamp+".db")
	if _, err := os.Stat(path); err == nil {
		for i := 2; ; i++ {
			candidate := filepath.Join(dir, fmt.Sprintf("finmgmt-%s_%d.db", stamp, i))
			if _, err := os.Stat(candidate); os.IsNotExist(err) {
				path = candidate
				break
			}
		}
	}
	quoted := strings.ReplaceAll(filepath.ToSlash(path), "'", "''")
	if _, err := db.Exec(`VACUUM INTO '` + quoted + `'`); err != nil {
		return "", err
	}
	_ = os.Chmod(path, 0o600)
	prune(dir)
	return path, nil
}

// List returns backup file paths, oldest first.
func List() ([]string, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	sort.Strings(out)
	return out, nil
}

// Latest returns the newest backup path, or "" when there is none.
func Latest() (string, error) {
	files, err := List()
	if err != nil || len(files) == 0 {
		return "", err
	}
	return files[len(files)-1], nil
}

// AutoOnce creates a backup unless one was already made today. It returns the
// new path, or "" when nothing was done.
func AutoOnce(db *sql.DB) (string, error) {
	latest, err := Latest()
	if err != nil {
		return "", err
	}
	if latest != "" {
		if fi, err := os.Stat(latest); err == nil && fi.ModTime().Format("2006-01-02") == time.Now().Format("2006-01-02") {
			return "", nil
		}
	}
	return Create(db)
}

// Restore replaces the live database with the given snapshot. The current
// database is copied aside first; its path is returned. The database must not
// be open (restore runs from the CLI before connecting).
func Restore(src string) (string, error) {
	dest, err := config.DBPath()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("backup %q: %w", src, err)
	}
	if err := db.CheckFile(src); err != nil {
		return "", fmt.Errorf("backup %q failed integrity check: %w", src, err)
	}
	var safety string
	if _, err := os.Stat(dest); err == nil {
		dir, err := Dir()
		if err != nil {
			return "", err
		}
		safety = filepath.Join(dir, "pre-restore-"+time.Now().Format("20060102-150405")+".db")
		if err := copyFile(dest, safety); err != nil {
			return "", err
		}
	}
	if err := copyFile(src, dest); err != nil {
		return "", err
	}
	// Stale WAL/SHM files would be applied on top of the restored file.
	os.Remove(dest + "-wal")
	os.Remove(dest + "-shm")
	return safety, nil
}

func prune(dir string) {
	files, err := List()
	if err != nil || len(files) <= keep {
		return
	}
	for _, f := range files[:len(files)-keep] {
		os.Remove(f)
	}
	_ = dir
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_ = out.Chmod(0o600)
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
