package db

import "database/sql"

// migrations is an ordered list of schema versions. Each entry is a set of SQL
// statements applied within one transaction. Never edit an entry once it has
// shipped; append a new one instead.
var migrations = append([][]string{
	{
		`CREATE TABLE settings (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE accounts (
			id              INTEGER PRIMARY KEY AUTOINCREMENT,
			name            TEXT NOT NULL UNIQUE,
			kind            TEXT NOT NULL DEFAULT 'checking',
			opening_balance INTEGER NOT NULL DEFAULT 0,
			archived        INTEGER NOT NULL DEFAULT 0,
			created_at      TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE categories (
			id    INTEGER PRIMARY KEY AUTOINCREMENT,
			name  TEXT NOT NULL UNIQUE,
			kind  TEXT NOT NULL DEFAULT 'expense' CHECK (kind IN ('expense', 'income')),
			color TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE bills (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			name        TEXT NOT NULL,
			account_id  INTEGER NOT NULL REFERENCES accounts(id),
			category_id INTEGER REFERENCES categories(id),
			amount      INTEGER NOT NULL,
			frequency   TEXT NOT NULL DEFAULT 'monthly'
				CHECK (frequency IN ('weekly', 'biweekly', 'monthly', 'quarterly', 'yearly')),
			next_due    TEXT NOT NULL,
			active      INTEGER NOT NULL DEFAULT 1,
			notes       TEXT NOT NULL DEFAULT '',
			created_at  TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE transactions (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id  INTEGER NOT NULL REFERENCES accounts(id),
			category_id INTEGER REFERENCES categories(id),
			bill_id     INTEGER REFERENCES bills(id) ON DELETE SET NULL,
			amount      INTEGER NOT NULL CHECK (amount >= 0),
			direction   TEXT NOT NULL CHECK (direction IN ('in', 'out')),
			description TEXT NOT NULL DEFAULT '',
			date        TEXT NOT NULL,
			notes       TEXT NOT NULL DEFAULT '',
			created_at  TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX idx_transactions_date ON transactions(date)`,
		`CREATE INDEX idx_transactions_account ON transactions(account_id)`,
		`CREATE TABLE bill_payments (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			bill_id        INTEGER NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
			amount         INTEGER NOT NULL,
			paid_on        TEXT NOT NULL,
			transaction_id INTEGER REFERENCES transactions(id) ON DELETE SET NULL
		)`,
	},
	// v2: transfers, budgets and savings goals.
	{
		`ALTER TABLE transactions ADD COLUMN transfer_group TEXT`,
		`CREATE INDEX idx_transactions_transfer ON transactions(transfer_group)`,
		`CREATE TABLE budgets (
			category_id INTEGER PRIMARY KEY REFERENCES categories(id) ON DELETE CASCADE,
			amount      INTEGER NOT NULL CHECK (amount >= 0)
		)`,
		`CREATE TABLE goals (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			name       TEXT NOT NULL UNIQUE,
			target     INTEGER NOT NULL CHECK (target > 0),
			saved      INTEGER NOT NULL DEFAULT 0,
			due_date   TEXT NOT NULL DEFAULT '',
			notes      TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
	},
	// v3: CSV import auto-categorization rules.
	{
		`CREATE TABLE import_rules (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			pattern     TEXT NOT NULL,
			match_kind  TEXT NOT NULL DEFAULT 'contains'
				CHECK (match_kind IN ('contains', 'equals', 'regex')),
			category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
			direction   TEXT NOT NULL DEFAULT 'any'
				CHECK (direction IN ('any', 'in', 'out')),
			priority    INTEGER NOT NULL DEFAULT 100
		)`,
		`CREATE INDEX idx_import_rules_priority ON import_rules(priority, id)`,
	},
	// v4: recurring inflows (income) as well as outgoing bills.
	{
		`ALTER TABLE bills ADD COLUMN direction TEXT NOT NULL DEFAULT 'out' CHECK (direction IN ('in', 'out'))`,
	},
	// v5: split transactions (one transaction, several category legs).
	{
		`CREATE TABLE transaction_splits (
			id             INTEGER PRIMARY KEY AUTOINCREMENT,
			transaction_id INTEGER NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
			category_id    INTEGER NOT NULL REFERENCES categories(id),
			amount         INTEGER NOT NULL CHECK (amount > 0),
			note           TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX idx_transaction_splits_tx ON transaction_splits(transaction_id)`,
		`CREATE INDEX idx_transaction_splits_category ON transaction_splits(category_id)`,
	},
	// v6: budget periods and rollover.
	{
		`ALTER TABLE budgets ADD COLUMN period TEXT NOT NULL DEFAULT 'monthly' CHECK (period IN ('monthly', 'quarterly', 'yearly'))`,
		`ALTER TABLE budgets ADD COLUMN rollover INTEGER NOT NULL DEFAULT 0 CHECK (rollover IN (0, 1))`,
	},
	// v7: transaction tags and saved filters.
	{
		`CREATE TABLE tags (
			id   INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE COLLATE NOCASE
		)`,
		`CREATE TABLE transaction_tags (
			transaction_id INTEGER NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
			tag_id         INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
			PRIMARY KEY (transaction_id, tag_id)
		)`,
		`CREATE INDEX idx_transaction_tags_tag ON transaction_tags(tag_id)`,
		`CREATE TABLE saved_filters (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
			query      TEXT NOT NULL,
			created_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
	},
	// v8: assets vs liabilities (net-worth inclusion and broader account kinds).
	{
		`ALTER TABLE accounts ADD COLUMN include_in_networth INTEGER NOT NULL DEFAULT 1 CHECK (include_in_networth IN (0, 1))`,
	},
	// v9: composite index for account/date range queries.
	{
		`CREATE INDEX idx_transactions_account_date ON transactions(account_id, date)`,
	},
	// v10: multi-currency accounts and exchange rates.
	{
		`ALTER TABLE accounts ADD COLUMN currency TEXT NOT NULL DEFAULT ''`,
		`UPDATE accounts SET currency = COALESCE(
			(SELECT value FROM settings WHERE key = 'display_currency' AND value <> ''),
			(SELECT value FROM settings WHERE key = 'currency' AND value <> ''),
			'USD')
			WHERE currency = ''`,
		`CREATE TABLE fx_rates (
			base        TEXT NOT NULL,
			quote       TEXT NOT NULL,
			date        TEXT NOT NULL,
			rate_micros INTEGER NOT NULL CHECK (rate_micros > 0),
			PRIMARY KEY (base, quote, date)
		)`,
	},
	// v11: friends, shared expenses (split by name) and personal loans.
	{
		`CREATE TABLE people (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
			created_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE TABLE shared_expenses (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			description TEXT NOT NULL,
			date        TEXT NOT NULL,
			amount      INTEGER NOT NULL CHECK (amount > 0),
			payer_id    INTEGER REFERENCES people(id),
			notes       TEXT NOT NULL DEFAULT '',
			created_at  TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX idx_shared_expenses_date ON shared_expenses(date)`,
		`CREATE TABLE shared_shares (
			id         INTEGER PRIMARY KEY AUTOINCREMENT,
			expense_id INTEGER NOT NULL REFERENCES shared_expenses(id) ON DELETE CASCADE,
			person_id  INTEGER REFERENCES people(id),
			amount     INTEGER NOT NULL CHECK (amount > 0)
		)`,
		`CREATE INDEX idx_shared_shares_expense ON shared_shares(expense_id)`,
		`CREATE UNIQUE INDEX idx_shared_shares_me ON shared_shares(expense_id) WHERE person_id IS NULL`,
		`CREATE UNIQUE INDEX idx_shared_shares_person ON shared_shares(expense_id, person_id) WHERE person_id IS NOT NULL`,
		`CREATE TABLE person_ledger (
			id          INTEGER PRIMARY KEY AUTOINCREMENT,
			person_id   INTEGER NOT NULL REFERENCES people(id),
			date        TEXT NOT NULL,
			kind        TEXT NOT NULL CHECK (kind IN ('lend', 'borrow', 'repay_in', 'repay_out')),
			amount      INTEGER NOT NULL CHECK (amount > 0),
			description TEXT NOT NULL DEFAULT '',
			created_at  TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`CREATE INDEX idx_person_ledger_person ON person_ledger(person_id, date)`,
	},
	// v12: splits reference the transaction they split; settlements create a
	// matching account transaction.
	{
		`ALTER TABLE shared_expenses ADD COLUMN transaction_id INTEGER REFERENCES transactions(id) ON DELETE CASCADE`,
		`CREATE UNIQUE INDEX idx_shared_expenses_tx ON shared_expenses(transaction_id) WHERE transaction_id IS NOT NULL`,
		`ALTER TABLE person_ledger ADD COLUMN transaction_id INTEGER REFERENCES transactions(id) ON DELETE CASCADE`,
		`CREATE UNIQUE INDEX idx_person_ledger_tx ON person_ledger(transaction_id) WHERE transaction_id IS NOT NULL`,
	},
}, syncMigration(), uuidMigration())

// schemaVersion returns the highest applied migration, or 0 when the
// schema_migrations table does not exist yet.
func schemaVersion(db *sql.DB) (int, error) {
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&tables); err != nil {
		return 0, err
	}
	if tables == 0 {
		return 0, nil
	}
	var current int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return 0, err
	}
	return current, nil
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		return err
	}
	current, err := schemaVersion(db)
	if err != nil {
		return err
	}
	for i := current; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		for _, stmt := range migrations[i] {
			if _, err := tx.Exec(stmt); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(version) VALUES (?)`, i+1); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
