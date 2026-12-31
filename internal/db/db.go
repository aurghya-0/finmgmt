// Package db opens the SQLite database and applies schema migrations.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// dsn builds the SQLite connection string. Pragmas are passed in the DSN so
// they are applied to every connection the pool opens, not just the first.
func dsn(path string) string {
	return "file:" + filepath.ToSlash(path) +
		"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
}

// Open opens (creating if needed) the SQLite database at path and applies
// schema migrations. The caller owns the returned handle.
func Open(path string) (*sql.DB, error) {
	existing := fileHasData(path)
	sqldb, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	// SQLite has a single writer; a one-connection pool avoids lock errors.
	sqldb.SetMaxOpenConns(1)

	if existing {
		current, err := schemaVersion(sqldb)
		if err != nil {
			sqldb.Close()
			return nil, fmt.Errorf("schema version: %w", err)
		}
		if current < len(migrations) {
			if _, err := snapshotBeforeMigrate(sqldb, path, current); err != nil {
				sqldb.Close()
				return nil, fmt.Errorf("pre-migrate backup: %w", err)
			}
		}
	}
	if err := migrate(sqldb); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	secureFiles(path)
	return sqldb, nil
}

// QuickCheck runs SQLite's quick_check on an open handle and returns an error
// describing any problems.
func QuickCheck(sqldb *sql.DB) error {
	rows, err := sqldb.Query(`PRAGMA quick_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("quick_check: %s", strings.Join(problems, "; "))
	}
	return nil
}

// CheckFile opens a database file read-only and runs quick_check on it.
func CheckFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	sqldb, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer sqldb.Close()
	return QuickCheck(sqldb)
}

// fileHasData reports whether path already exists with content worth backing
// up before a migration runs.
func fileHasData(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Size() > 0
}

// snapshotBeforeMigrate writes a snapshot next to the database before pending
// migrations are applied. It uses VACUUM INTO so the copy is consistent even
// in WAL mode. Returns the snapshot path.
func snapshotBeforeMigrate(sqldb *sql.DB, path string, version int) (string, error) {
	dir := filepath.Join(filepath.Dir(path), "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	_ = os.Chmod(dir, 0o700)
	stamp := time.Now().Format("20060102-150405")
	dest := filepath.Join(dir, fmt.Sprintf("pre-migrate-v%d-%s.db", version, stamp))
	if _, err := os.Stat(dest); err == nil {
		for i := 2; ; i++ {
			candidate := filepath.Join(dir, fmt.Sprintf("pre-migrate-v%d-%s_%d.db", version, stamp, i))
			if _, err := os.Stat(candidate); os.IsNotExist(err) {
				dest = candidate
				break
			}
		}
	}
	quoted := strings.ReplaceAll(filepath.ToSlash(dest), "'", "''")
	if _, err := sqldb.Exec(`VACUUM INTO '` + quoted + `'`); err != nil {
		return "", err
	}
	_ = os.Chmod(dest, 0o600)
	return dest, nil
}

// secureFiles restricts the database and its WAL sidecars to the current user.
// Permission failures are ignored on filesystems that do not support them.
func secureFiles(path string) {
	_ = os.Chmod(path, 0o600)
	_ = os.Chmod(path+"-wal", 0o600)
	_ = os.Chmod(path+"-shm", 0o600)
}
