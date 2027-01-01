package db

import "fmt"

// syncMigration is appended as schema version 13. Every mutation of user data
// increments a single generation counter through triggers, giving local and
// remote sync a cheap, persistent change marker that survives WAL checkpoints
// and restarts.
func syncMigration() []string {
	stmts := []string{
		`CREATE TABLE sync_meta (
			key   TEXT PRIMARY KEY,
			value INTEGER NOT NULL
		)`,
		`INSERT INTO sync_meta(key, value) VALUES ('generation', 0)`,
	}
	tables := []string{
		"settings", "accounts", "categories", "bills", "transactions",
		"bill_payments", "budgets", "goals", "import_rules", "transaction_splits",
		"tags", "transaction_tags", "saved_filters", "fx_rates", "people",
		"shared_expenses", "shared_shares", "person_ledger",
	}
	for _, table := range tables {
		for _, op := range []struct{ suffix, event string }{
			{"ai", "INSERT"}, {"au", "UPDATE"}, {"ad", "DELETE"},
		} {
			stmts = append(stmts, fmt.Sprintf(
				`CREATE TRIGGER sync_%s_%s AFTER %s ON %s BEGIN UPDATE sync_meta SET value = value + 1 WHERE key = 'generation'; END`,
				table, op.suffix, op.event, table))
		}
	}
	return stmts
}
