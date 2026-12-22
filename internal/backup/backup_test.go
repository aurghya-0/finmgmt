package backup

import (
	"path/filepath"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/db"
)

func TestCreateListRestore(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FINMGMT_DIR", dir)
	dbPath := filepath.Join(dir, "finmgmt.db")
	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`CREATE TABLE IF NOT EXISTS t (v TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO t(v) VALUES('hello')`); err != nil {
		t.Fatal(err)
	}
	path, err := Create(d)
	if err != nil {
		t.Fatal(err)
	}
	files, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("backups = %v, want 1", files)
	}
	latest, err := Latest()
	if err != nil {
		t.Fatal(err)
	}
	if latest != path {
		t.Errorf("latest = %q, want %q", latest, path)
	}
	// A second automatic backup on the same day is a no-op.
	if again, err := AutoOnce(d); err != nil || again != "" {
		t.Errorf("AutoOnce = %q, %v; want empty, nil", again, err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Restore(path); err != nil {
		t.Fatal(err)
	}
	d2, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	var v string
	if err := d2.QueryRow(`SELECT v FROM t`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if v != "hello" {
		t.Errorf("restored value = %q, want hello", v)
	}
}
