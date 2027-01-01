package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CurrentVersion returns the highest schema version this binary supports.
func CurrentVersion() int { return len(migrations) }

// SnapshotBytes returns a consistent copy of the database using VACUUM INTO.
// The source handle stays usable and open.
func SnapshotBytes(sqldb *sql.DB) ([]byte, error) {
	dir, err := os.MkdirTemp("", "finmgmt-snapshot-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	dest := filepath.Join(dir, "snapshot.db")
	quoted := strings.ReplaceAll(filepath.ToSlash(dest), "'", "''")
	if _, err := sqldb.Exec(`VACUUM INTO '` + quoted + `'`); err != nil {
		return nil, fmt.Errorf("snapshot database: %w", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		return nil, fmt.Errorf("read snapshot: %w", err)
	}
	return data, nil
}

// VerifyFile checks that path is a healthy finmgmt SQLite database our binary
// understands. It does not modify the file or apply migrations.
func VerifyFile(path string) error {
	if err := CheckFile(path); err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	ro, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer ro.Close()
	var tables int
	if err := ro.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&tables); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if tables == 0 {
		return fmt.Errorf("not a finmgmt database (schema_migrations is missing)")
	}
	var version int
	if err := ro.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version < 1 {
		return fmt.Errorf("not an initialized finmgmt database (schema v%d)", version)
	}
	if version > CurrentVersion() {
		return fmt.Errorf("database schema v%d is newer than this binary supports (v%d)", version, CurrentVersion())
	}
	var core int
	if err := ro.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('accounts', 'categories', 'transactions', 'settings')`).Scan(&core); err != nil {
		return fmt.Errorf("inspect tables: %w", err)
	}
	if core != 4 {
		return fmt.Errorf("not a finmgmt database (required tables are missing)")
	}
	return nil
}
