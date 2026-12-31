package store

var defaultCategories = []struct{ name, kind string }{
	{"Groceries", "expense"},
	{"Dining", "expense"},
	{"Transport", "expense"},
	{"Housing", "expense"},
	{"Utilities", "expense"},
	{"Health", "expense"},
	{"Entertainment", "expense"},
	{"Shopping", "expense"},
	{"Subscriptions", "expense"},
	{"Other", "expense"},
	{"Salary", "income"},
	{"Interest", "income"},
	{"Other Income", "income"},
}

// Seed installs sensible defaults the first time a database is used:
// a currency, common categories and a "Cash" account. It is idempotent.
func (s *Store) Seed() error {
	if s.GetSetting("seeded", "") != "" {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, c := range defaultCategories {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO categories(name, kind) VALUES(?, ?)`, c.name, c.kind); err != nil {
			return err
		}
	}
	for k, v := range map[string]string{"seeded": "1", "currency": "USD"} {
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO NOTHING`, k, v); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO accounts(name, kind, currency)
		VALUES('Cash', 'cash', COALESCE(
			(SELECT value FROM settings WHERE key = 'display_currency' AND value <> ''),
			(SELECT value FROM settings WHERE key = 'currency' AND value <> ''),
			'USD'))`); err != nil {
		return err
	}
	return tx.Commit()
}
