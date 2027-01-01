package db

// uuidMigration is appended as schema version 14. Transactions and goals get
// a stable UUID so changes made on the server (for example through MCP) can
// be applied on clients without relying on auto-increment IDs that may differ
// between devices.
func uuidMigration() []string {
	return []string{
		`ALTER TABLE transactions ADD COLUMN uuid TEXT NOT NULL DEFAULT ''`,
		`UPDATE transactions SET uuid = lower(hex(randomblob(16))) WHERE uuid = ''`,
		`CREATE UNIQUE INDEX idx_transactions_uuid ON transactions(uuid) WHERE uuid <> ''`,
		`ALTER TABLE goals ADD COLUMN uuid TEXT NOT NULL DEFAULT ''`,
		`UPDATE goals SET uuid = lower(hex(randomblob(16))) WHERE uuid = ''`,
		`CREATE UNIQUE INDEX idx_goals_uuid ON goals(uuid) WHERE uuid <> ''`,
	}
}
