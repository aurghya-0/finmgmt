package db

import "database/sql"

// migrations is an ordered list of schema versions. Each entry is a set of SQL
// statements applied within one transaction. Never edit an entry once it has
// shipped; append a new one instead.
var migrations = [][]string{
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
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY)`); err != nil {
		return err
	}
	var current int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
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
