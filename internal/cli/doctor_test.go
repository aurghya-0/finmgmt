package cli

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func TestDoctorReportsIntegrityOK(t *testing.T) {
	initCLI(t)
	out, err := run(t, "doctor")
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	for _, want := range []string{"database", "(ok)", "integrity  ok", "backups", "records", "currency"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output missing %q:\n%s", want, out)
		}
	}
}

func TestDoctorReportsIntegrityFailure(t *testing.T) {
	initCLI(t)
	path, err := config.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s := store.New(d)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	// Write enough rows to spread the database over many pages.
	err = s.WithTx(func(tx *sql.Tx) error {
		for i := 0; i < 400; i++ {
			if _, err := s.AddTransactionTx(tx, model.NewTransaction{
				AccountID: acc.ID, Amount: int64(100 + i), Direction: "out",
				Description: strings.Repeat("row ", 20), Date: fmt.Sprintf("2027-01-%02d", i%28+1),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8192 {
		t.Fatalf("database file too small to corrupt meaningfully: %d bytes", len(data))
	}
	// Corrupt the last quarter of the file (data pages), leaving the header and
	// schema pages readable so Open and Seed still succeed.
	start := len(data) - len(data)/4
	for i := start; i < start+1024 && i < len(data); i++ {
		data[i] ^= 0xFF
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "doctor")
	wantErr(t, err, "integrity")
	if !strings.Contains(out, "integrity") || strings.Contains(out, "integrity  ok") {
		t.Errorf("doctor output should report the integrity failure:\n%s", out)
	}
}

func TestDoctorFlagsMissingFXRates(t *testing.T) {
	initCLI(t)
	if _, err := run(t, "account", "add", "-name", "Euro", "-type", "checking", "-currency", "EUR"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "doctor")
	wantErr(t, err, "missing exchange rates")
	if !strings.Contains(out, "rates") || !strings.Contains(out, "missing EUR→USD") {
		t.Errorf("doctor output should flag the missing rate:\n%s", out)
	}

	if _, err := run(t, "fx", "set", "-base", "EUR", "-quote", "USD", "-rate", "1.1", "-date", "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "doctor")
	if err != nil {
		t.Fatalf("doctor after setting rate: %v", err)
	}
	if !strings.Contains(out, "rates      ok") {
		t.Errorf("doctor output missing rates ok:\n%s", out)
	}
}
