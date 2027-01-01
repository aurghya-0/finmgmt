package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func TestPragmasApplyOnReconnect(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()

	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	var fk, busy int
	if err := d.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Errorf("foreign_keys after reconnect = %d, want 1", fk)
	}
	if err := d.QueryRow(`PRAGMA busy_timeout`).Scan(&busy); err != nil {
		t.Fatal(err)
	}
	if busy != 5000 {
		t.Errorf("busy_timeout after reconnect = %d, want 5000", busy)
	}
}

func TestPreMigrateBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	// Build a database pinned at schema v1 with some data in it.
	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range migrations[0] {
		if _, err := raw.Exec(stmt); err != nil {
			raw.Close()
			t.Fatalf("v1 schema: %v", err)
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(name) VALUES ('Legacy')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with pending migration: %v", err)
	}
	defer d.Close()
	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}

	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}
	var snapshots []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".db") {
			snapshots = append(snapshots, e.Name())
		}
	}
	if len(snapshots) != 1 {
		t.Fatalf("pre-migrate snapshots = %v, want exactly 1", snapshots)
	}
	if !strings.HasPrefix(snapshots[0], "pre-migrate-v1-") {
		t.Errorf("snapshot name = %q, want pre-migrate-v1-*", snapshots[0])
	}

	// The snapshot must hold the old data and pass an integrity check.
	snap := filepath.Join(dir, "backups", snapshots[0])
	if err := CheckFile(snap); err != nil {
		t.Errorf("snapshot integrity check: %v", err)
	}
	snapDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(snap)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer snapDB.Close()
	var name string
	if err := snapDB.QueryRow(`SELECT name FROM accounts`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Legacy" {
		t.Errorf("snapshot account = %q, want Legacy", name)
	}
}

func TestNoBackupWhenUpToDate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	d, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := os.Stat(filepath.Join(dir, "backups")); !os.IsNotExist(err) {
		t.Errorf("backups dir should not be created when no migrations are pending (err=%v)", err)
	}
}

func TestCheckFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ok.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if err := CheckFile(path); err != nil {
		t.Errorf("CheckFile(healthy) = %v, want nil", err)
	}

	bad := filepath.Join(dir, "bad.db")
	if err := os.WriteFile(bad, []byte("this is not a sqlite database at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckFile(bad); err == nil {
		t.Error("CheckFile(corrupt) = nil, want error")
	}
	if err := CheckFile(filepath.Join(dir, "missing.db")); err == nil {
		t.Error("CheckFile(missing) = nil, want error")
	}
}

func TestMigrationV3AndV4(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	// Pin a database at v2 with a bill row, then let Open apply v3 and v4.
	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:2] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v2 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1), (2)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(id, name) VALUES (1, 'Legacy')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO bills(name, account_id, amount, next_due) VALUES ('Rent', 1, 1000, '2027-01-01')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v2 db: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}
	var direction string
	if err := d.QueryRow(`SELECT direction FROM bills WHERE name = 'Rent'`).Scan(&direction); err != nil {
		t.Fatal(err)
	}
	if direction != "out" {
		t.Errorf("legacy bill direction = %q, want out", direction)
	}
	if _, err := d.Exec(`INSERT INTO bills(name, account_id, amount, next_due, direction) VALUES ('Bad', 1, 1, '2027-01-01', 'sideways')`); err == nil {
		t.Error("bills.direction CHECK constraint not enforced")
	}
	var tables int
	if err := d.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'import_rules'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 1 {
		t.Error("import_rules table missing after migration")
	}
}

func TestMigrationV5Splits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	// Build a database pinned at v4, then let Open apply v5.
	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:4] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v4 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v4 db: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}
	if _, err := d.Exec(`INSERT INTO accounts(id, name) VALUES (1, 'Cash')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO categories(id, name) VALUES (1, 'Groceries')`); err != nil {
		t.Fatal(err)
	}
	res, err := d.Exec(`INSERT INTO transactions(account_id, amount, direction, date) VALUES (1, 100, 'out', '2027-01-01')`)
	if err != nil {
		t.Fatal(err)
	}
	txID, _ := res.LastInsertId()
	if _, err := d.Exec(`INSERT INTO transaction_splits(transaction_id, category_id, amount) VALUES (?, 1, 100)`, txID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO transaction_splits(transaction_id, category_id, amount) VALUES (?, 1, 0)`, txID); err == nil {
		t.Error("transaction_splits amount CHECK not enforced")
	}
	if _, err := d.Exec(`DELETE FROM transactions WHERE id = ?`, txID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.QueryRow(`SELECT COUNT(*) FROM transaction_splits WHERE transaction_id = ?`, txID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("split legs after transaction delete = %d, want 0 (ON DELETE CASCADE)", n)
	}
}

func TestMigrationV6AndV7(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	// Build a database pinned at v5, then let Open apply v6 and v7.
	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:5] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v5 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4),(5)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(id, name) VALUES (1, 'Cash')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO categories(id, name) VALUES (1, 'Groceries')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO budgets(category_id, amount) VALUES (1, 40000)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v5 db: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}
	var period string
	var rollover int
	if err := d.QueryRow(`SELECT period, rollover FROM budgets WHERE category_id = 1`).Scan(&period, &rollover); err != nil {
		t.Fatal(err)
	}
	if period != "monthly" || rollover != 0 {
		t.Errorf("legacy budget period=%q rollover=%d, want monthly/0", period, rollover)
	}
	if _, err := d.Exec(`UPDATE budgets SET period = 'weekly' WHERE category_id = 1`); err == nil {
		t.Error("budgets.period CHECK constraint not enforced")
	}
	for _, table := range []string{"tags", "transaction_tags", "saved_filters"} {
		var n int
		if err := d.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("table %q missing after migration", table)
		}
	}

	if _, err := d.Exec(`INSERT INTO tags(id, name) VALUES (1, 'work')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO tags(id, name) VALUES (2, 'WORK')`); err == nil {
		t.Error("tags.name should be unique case-insensitively")
	}
	res, err := d.Exec(`INSERT INTO transactions(account_id, amount, direction, date) VALUES (1, 100, 'out', '2027-01-01')`)
	if err != nil {
		t.Fatal(err)
	}
	txID, _ := res.LastInsertId()
	if _, err := d.Exec(`INSERT INTO transaction_tags(transaction_id, tag_id) VALUES (?, 1)`, txID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`DELETE FROM transactions WHERE id = ?`, txID); err != nil {
		t.Fatal(err)
	}
	var links int
	if err := d.QueryRow(`SELECT COUNT(*) FROM transaction_tags`).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if links != 0 {
		t.Errorf("transaction_tags after delete = %d, want 0 (cascade)", links)
	}
}

func TestMigrationV8AndV9(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:7] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v7 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4),(5),(6),(7)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(name, kind) VALUES ('Legacy', 'savings')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v7 db: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}
	var inc int
	if err := d.QueryRow(`SELECT include_in_networth FROM accounts WHERE name = 'Legacy'`).Scan(&inc); err != nil {
		t.Fatal(err)
	}
	if inc != 1 {
		t.Errorf("legacy include_in_networth = %d, want 1", inc)
	}
	if _, err := d.Exec(`UPDATE accounts SET include_in_networth = 2 WHERE name = 'Legacy'`); err == nil {
		t.Error("include_in_networth CHECK constraint not enforced")
	}
	var idx int
	if err := d.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'index' AND name = 'idx_transactions_account_date'`).Scan(&idx); err != nil {
		t.Fatal(err)
	}
	if idx != 1 {
		t.Error("idx_transactions_account_date missing after migration")
	}
}

func TestMigrationV10MultiCurrency(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:9] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v9 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO settings(key, value) VALUES ('currency', 'EUR')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(name, kind) VALUES ('Legacy', 'checking')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v9 db: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}
	var currency string
	if err := d.QueryRow(`SELECT currency FROM accounts WHERE name = 'Legacy'`).Scan(&currency); err != nil {
		t.Fatal(err)
	}
	if currency != "EUR" {
		t.Errorf("backfilled account currency = %q, want EUR", currency)
	}
	if _, err := d.Exec(`INSERT INTO fx_rates(base, quote, date, rate_micros) VALUES ('EUR', 'USD', '2027-01-01', 1100000)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO fx_rates(base, quote, date, rate_micros) VALUES ('EUR', 'USD', '2027-01-02', 0)`); err == nil {
		t.Error("fx_rates rate_micros CHECK not enforced")
	}
	if _, err := d.Exec(`INSERT INTO fx_rates(base, quote, date, rate_micros) VALUES ('EUR', 'USD', '2027-01-01', 1200000)`); err == nil {
		t.Error("fx_rates primary key not enforced")
	}
}

func TestMigrationV11Friends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:10] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v10 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(name, kind, currency) VALUES ('Legacy', 'checking', 'USD')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v10 db: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}
	var legacy int
	if err := d.QueryRow(`SELECT COUNT(*) FROM accounts WHERE name = 'Legacy'`).Scan(&legacy); err != nil || legacy != 1 {
		t.Errorf("legacy account preserved count = %d (err=%v)", legacy, err)
	}

	res, err := d.Exec(`INSERT INTO people(name) VALUES ('Alice')`)
	if err != nil {
		t.Fatal(err)
	}
	aliceID, _ := res.LastInsertId()
	res, err = d.Exec(`INSERT INTO shared_expenses(description, date, amount) VALUES ('Pizza', '2027-01-01', 3600)`)
	if err != nil {
		t.Fatal(err)
	}
	expID, _ := res.LastInsertId()
	if _, err := d.Exec(`INSERT INTO shared_shares(expense_id, person_id, amount) VALUES (?, NULL, 1800)`, expID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO shared_shares(expense_id, person_id, amount) VALUES (?, NULL, 100)`, expID); err == nil {
		t.Error("duplicate Me share should violate unique partial index")
	}
	if _, err := d.Exec(`INSERT INTO shared_shares(expense_id, person_id, amount) VALUES (?, ?, 1800)`, expID, aliceID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO shared_shares(expense_id, person_id, amount) VALUES (?, ?, 1800)`, expID, aliceID); err == nil {
		t.Error("duplicate person share should violate unique partial index")
	}
	if _, err := d.Exec(`INSERT INTO shared_shares(expense_id, person_id, amount) VALUES (?, ?, 0)`, expID, aliceID); err == nil {
		t.Error("zero share should violate CHECK")
	}
	if _, err := d.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount) VALUES (?, '2027-01-01', 'lend', 500)`, aliceID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount) VALUES (?, '2027-01-01', 'gift', 500)`, aliceID); err == nil {
		t.Error("invalid ledger kind should violate CHECK")
	}
	if _, err := d.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount) VALUES (?, '2027-01-01', 'lend', 0)`, aliceID); err == nil {
		t.Error("zero ledger amount should violate CHECK")
	}
	if _, err := d.Exec(`DELETE FROM people WHERE id = ?`, aliceID); err == nil {
		t.Error("deleting a referenced person should be blocked by FK")
	}
	if _, err := d.Exec(`DELETE FROM shared_expenses WHERE id = ?`, expID); err != nil {
		t.Fatal(err)
	}
	var shares int
	if err := d.QueryRow(`SELECT COUNT(*) FROM shared_shares WHERE expense_id = ?`, expID).Scan(&shares); err != nil || shares != 0 {
		t.Errorf("shares after expense delete = %d (err=%v), want 0", shares, err)
	}
}

func TestMigrationV12SplitLinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:11] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v11 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10),(11)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(name, kind, currency) VALUES ('Cash', 'cash', 'USD')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO transactions(account_id, amount, direction, description, date)
		VALUES (1, 3600, 'out', 'Pizza', '2027-01-01')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO people(name) VALUES ('Alice')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO shared_expenses(description, date, amount) VALUES ('Legacy lunch', '2027-01-02', 1000)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount) VALUES (1, '2027-01-02', 'lend', 500)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v11 db: %v", err)
	}
	defer d.Close()

	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Errorf("schema version = %d, want %d", version, len(migrations))
	}
	var legacyExpenses, legacyLedger int
	if err := d.QueryRow(`SELECT COUNT(*) FROM shared_expenses WHERE description = 'Legacy lunch' AND transaction_id IS NULL`).Scan(&legacyExpenses); err != nil || legacyExpenses != 1 {
		t.Errorf("legacy shared expense count = %d (err=%v), want 1", legacyExpenses, err)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM person_ledger WHERE kind = 'lend' AND transaction_id IS NULL`).Scan(&legacyLedger); err != nil || legacyLedger != 1 {
		t.Errorf("legacy ledger count = %d (err=%v), want 1", legacyLedger, err)
	}
	if _, err := d.Exec(`INSERT INTO shared_expenses(transaction_id, description, date, amount)
		VALUES (1, 'Pizza', '2027-01-01', 3600)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO shared_expenses(transaction_id, description, date, amount)
		VALUES (1, 'Again', '2027-01-01', 3600)`); err == nil {
		t.Error("duplicate split for the same transaction should violate the unique index")
	}
	if _, err := d.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount, transaction_id)
		VALUES (1, '2027-01-03', 'repay_in', 1200, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount, transaction_id)
		VALUES (1, '2027-01-04', 'repay_in', 1200, 1)`); err == nil {
		t.Error("duplicate ledger entry for the same transaction should violate the unique index")
	}
	// Deleting the transaction cascades to the linked split and ledger entry.
	if _, err := d.Exec(`DELETE FROM transactions WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var linkedExpenses, linkedLedger int
	if err := d.QueryRow(`SELECT COUNT(*) FROM shared_expenses WHERE transaction_id = 1`).Scan(&linkedExpenses); err != nil || linkedExpenses != 0 {
		t.Errorf("linked shared expenses after tx delete = %d (err=%v), want 0", linkedExpenses, err)
	}
	if err := d.QueryRow(`SELECT COUNT(*) FROM person_ledger WHERE transaction_id = 1`).Scan(&linkedLedger); err != nil || linkedLedger != 0 {
		t.Errorf("linked ledger entries after tx delete = %d (err=%v), want 0", linkedLedger, err)
	}
}

func TestMigrationV13SyncGenerationAndSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != CurrentVersion() || version < 13 {
		t.Errorf("version = %d, want %d (>= v13)", version, CurrentVersion())
	}
	gen := func() int64 {
		var g int64
		if err := d.QueryRow(`SELECT value FROM sync_meta WHERE key = 'generation'`).Scan(&g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	start := gen()
	if _, err := d.Exec(`INSERT INTO accounts(name, kind, currency) VALUES ('Test', 'cash', 'USD')`); err != nil {
		t.Fatal(err)
	}
	if got := gen(); got <= start {
		t.Errorf("generation after insert = %d, want > %d", got, start)
	}
	if _, err := d.Exec(`UPDATE accounts SET opening_balance = 100 WHERE name = 'Test'`); err != nil {
		t.Fatal(err)
	}
	if got := gen(); got <= start+1 {
		t.Errorf("generation after update = %d, want > %d", got, start+1)
	}
	if _, err := d.Exec(`DELETE FROM accounts WHERE name = 'Test'`); err != nil {
		t.Fatal(err)
	}
	afterDelete := gen()
	if afterDelete <= start+2 {
		t.Errorf("generation after delete = %d, want > %d", afterDelete, start+2)
	}

	data, err := SnapshotBytes(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("snapshot is empty")
	}
	snapPath := filepath.Join(t.TempDir(), "snap.db")
	if err := os.WriteFile(snapPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(snapPath); err != nil {
		t.Fatalf("VerifyFile(snapshot): %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	// A non-database or corrupted file is rejected.
	bad := filepath.Join(t.TempDir(), "bad.db")
	if err := os.WriteFile(bad, []byte("not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(bad); err == nil {
		t.Error("VerifyFile accepted a non-database file")
	}
	// A database from a newer schema version is rejected.
	future := filepath.Join(t.TempDir(), "future.db")
	fd, err := sql.Open("sqlite", dsn(future))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`,
		`INSERT INTO schema_migrations(version) VALUES (999)`,
		`CREATE TABLE accounts (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE categories (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE transactions (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT)`,
	} {
		if _, err := fd.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	fd.Close()
	if err := VerifyFile(future); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("VerifyFile(future) = %v, want newer-schema error", err)
	}
}

func TestMigrationV14UUIDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.db")
	raw, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, batch := range migrations[:13] {
		for _, stmt := range batch {
			if _, err := raw.Exec(stmt); err != nil {
				raw.Close()
				t.Fatalf("v13 schema: %v", err)
			}
		}
	}
	if _, err := raw.Exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO schema_migrations(version) VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10),(11),(12),(13)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO accounts(name, kind, currency) VALUES ('Cash', 'cash', 'USD')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO transactions(account_id, amount, direction, description, date) VALUES (1, 500, 'out', 'Old one', '2027-01-01'), (1, 700, 'out', 'Old two', '2027-01-02')`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO goals(name, target, saved) VALUES ('Old goal', 10000, 0)`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	raw.Close()

	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open with v13 db: %v", err)
	}
	defer d.Close()
	var version int
	if err := d.QueryRow(`SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != CurrentVersion() {
		t.Errorf("version = %d, want %d", version, CurrentVersion())
	}
	rows, err := d.Query(`SELECT uuid FROM transactions ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	count := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		if len(id) != 32 {
			t.Errorf("transaction uuid = %q, want 32 hex chars", id)
		}
		if seen[id] {
			t.Errorf("duplicate transaction uuid %q", id)
		}
		seen[id] = true
		count++
	}
	if count != 2 {
		t.Errorf("transactions migrated = %d, want 2", count)
	}
	var goalUUID string
	if err := d.QueryRow(`SELECT uuid FROM goals WHERE name = 'Old goal'`).Scan(&goalUUID); err != nil {
		t.Fatal(err)
	}
	if len(goalUUID) != 32 {
		t.Errorf("goal uuid = %q, want 32 hex chars", goalUUID)
	}
	// Duplicate non-empty UUIDs are rejected by the unique index.
	if _, err := d.Exec(`INSERT INTO transactions(account_id, amount, direction, description, date, uuid) VALUES (1, 1, 'out', 'dup', '2027-01-03', ?)`, goalUUID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO transactions(account_id, amount, direction, description, date, uuid) VALUES (1, 1, 'out', 'dup', '2027-01-03', ?)`, goalUUID); err == nil {
		t.Error("duplicate transaction uuid should violate unique index")
	}
}
