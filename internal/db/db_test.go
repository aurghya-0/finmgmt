package db

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOpenCreatesAndMigrates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}

	for _, table := range []string{"settings", "accounts", "categories", "transactions", "bills", "budgets", "goals"} {
		var name string
		err := d.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
		if err != nil {
			t.Errorf("table %q missing: %v", table, err)
		}
	}

	var journal string
	if err := d.QueryRow(`PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatal(err)
	}
	if journal != "wal" {
		t.Errorf("journal_mode = %q, want wal", journal)
	}

	if _, err := d.Exec(`INSERT INTO transactions (account_id, amount, direction, date) VALUES (9999, 100, 'out', '2027-01-01')`); err == nil {
		t.Error("foreign key constraint was not enforced")
	}

	if runtime.GOOS != "windows" {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Errorf("database permissions = %o, want 600", perm)
		}
	}
}

func TestOpenExistingIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO settings (key, value) VALUES ('currency', 'EUR')`); err != nil {
		t.Fatal(err)
	}
	d.Close()

	d, err = Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer d.Close()
	var currency string
	if err := d.QueryRow(`SELECT value FROM settings WHERE key = 'currency'`).Scan(&currency); err != nil {
		t.Fatal(err)
	}
	if currency != "EUR" {
		t.Errorf("currency = %q, want EUR", currency)
	}
	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version after reopen = %d, want %d", version, len(migrations))
	}
}

func TestOpenBadPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "test.db")
	if d, err := Open(path); err == nil {
		d.Close()
		t.Fatal("Open on a missing directory succeeded, want error")
	}
}

func TestOpenDirectoryPath(t *testing.T) {
	if d, err := Open(t.TempDir()); err == nil {
		d.Close()
		t.Fatal("Open on a directory succeeded, want error")
	}
}
