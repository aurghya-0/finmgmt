// Package store contains every database query used by finmgmt.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
)

// ErrNotFound is returned when a named or numbered record does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the database handle.
type Store struct {
	DB *sql.DB
}

// New returns a Store around an open database.
func New(db *sql.DB) *Store { return &Store{DB: db} }

// Close closes the underlying database.
func (s *Store) Close() error { return s.DB.Close() }

// GetSetting returns a setting value, or def when it is not set.
func (s *Store) GetSetting(key, def string) string {
	var v string
	if err := s.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

// SetSetting stores a setting value.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Currency returns the configured currency code (default USD).
func (s *Store) Currency() string { return s.GetSetting("currency", "USD") }

// CurrencySymbol returns the symbol for the display currency.
func (s *Store) CurrencySymbol() string { return money.Symbol(s.DisplayCurrency()) }

// ValidAccountKinds are the supported account types.
var ValidAccountKinds = []string{"checking", "savings", "cash", "credit", "loan", "investment", "asset"}

// ValidAccountKind reports whether k is a supported account type.
func ValidAccountKind(k string) bool {
	for _, v := range ValidAccountKinds {
		if v == k {
			return true
		}
	}
	return false
}

func normalizeAccountKind(kind string) (string, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "checking"
	}
	if !ValidAccountKind(kind) {
		return "", fmt.Errorf("account type must be one of %v", ValidAccountKinds)
	}
	return kind, nil
}

func normalizeCurrency(currency, fallback string) (string, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(fallback))
	}
	if currency == "" {
		currency = "USD"
	}
	if !money.Known(currency) {
		return "", fmt.Errorf("unknown currency %q", currency)
	}
	return currency, nil
}

// AddAccount creates an account in the display currency, included in net
// worth, and returns its ID.
func (s *Store) AddAccount(name, kind string, opening int64) (int64, error) {
	return s.AddAccountWith(name, kind, opening, true)
}

// AddAccountWith creates an account in the display currency with an explicit
// net-worth inclusion flag.
func (s *Store) AddAccountWith(name, kind string, opening int64, includeInNetWorth bool) (int64, error) {
	return s.AddAccountFull(name, kind, opening, includeInNetWorth, s.DisplayCurrency())
}

// AddAccountFull creates an account with explicit inclusion and currency.
func (s *Store) AddAccountFull(name, kind string, opening int64, includeInNetWorth bool, currency string) (int64, error) {
	if name == "" {
		return 0, errors.New("account name is required")
	}
	kind, err := normalizeAccountKind(kind)
	if err != nil {
		return 0, err
	}
	cur, err := normalizeCurrency(currency, s.DisplayCurrency())
	if err != nil {
		return 0, err
	}
	inc := 0
	if includeInNetWorth {
		inc = 1
	}
	res, err := s.DB.Exec(`INSERT INTO accounts(name, kind, opening_balance, include_in_networth, currency) VALUES(?, ?, ?, ?, ?)`,
		name, kind, opening, inc, cur)
	if err != nil {
		return 0, fmt.Errorf("add account %q: %w", name, err)
	}
	return res.LastInsertId()
}

// UpdateAccount renames an account or changes its type/opening balance,
// preserving its net-worth inclusion and currency settings.
func (s *Store) UpdateAccount(id int64, name, kind string, opening int64) error {
	include, currency := true, s.DisplayCurrency()
	var inc int
	var cur string
	if err := s.DB.QueryRow(`SELECT include_in_networth, currency FROM accounts WHERE id = ?`, id).Scan(&inc, &cur); err == nil {
		include = inc != 0
		if strings.TrimSpace(cur) != "" {
			currency = cur
		}
	}
	return s.UpdateAccountFull(id, name, kind, opening, include, currency)
}

// UpdateAccountWith replaces an account's editable fields, preserving its
// currency setting.
func (s *Store) UpdateAccountWith(id int64, name, kind string, opening int64, includeInNetWorth bool) error {
	currency := s.DisplayCurrency()
	var cur string
	if err := s.DB.QueryRow(`SELECT currency FROM accounts WHERE id = ?`, id).Scan(&cur); err == nil && strings.TrimSpace(cur) != "" {
		currency = cur
	}
	return s.UpdateAccountFull(id, name, kind, opening, includeInNetWorth, currency)
}

// UpdateAccountFull replaces all editable account fields, including the
// net-worth inclusion flag and currency.
func (s *Store) UpdateAccountFull(id int64, name, kind string, opening int64, includeInNetWorth bool, currency string) error {
	if name == "" {
		return errors.New("account name is required")
	}
	kind, err := normalizeAccountKind(kind)
	if err != nil {
		return err
	}
	cur, err := normalizeCurrency(currency, s.DisplayCurrency())
	if err != nil {
		return err
	}
	inc := 0
	if includeInNetWorth {
		inc = 1
	}
	_, err = s.DB.Exec(`UPDATE accounts SET name = ?, kind = ?, opening_balance = ?, include_in_networth = ?, currency = ? WHERE id = ?`,
		name, kind, opening, inc, cur, id)
	return err
}

// Accounts lists all accounts ordered by name.
func (s *Store) Accounts() ([]model.Account, error) {
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`SELECT id, name, kind, opening_balance, archived, include_in_networth, currency FROM accounts ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Account
	for rows.Next() {
		var a model.Account
		var archived, inc int
		if err := rows.Scan(&a.ID, &a.Name, &a.Kind, &a.OpeningBalance, &archived, &inc, &a.Currency); err != nil {
			return nil, err
		}
		a.Archived = archived != 0
		a.IncludeInNetWorth = inc != 0
		if strings.TrimSpace(a.Currency) == "" {
			a.Currency = display
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AccountByName looks up an account by name (case-insensitive).
func (s *Store) AccountByName(name string) (*model.Account, error) {
	var a model.Account
	var archived, inc int
	err := s.DB.QueryRow(`SELECT id, name, kind, opening_balance, archived, include_in_networth, currency FROM accounts WHERE name = ? COLLATE NOCASE`, name).
		Scan(&a.ID, &a.Name, &a.Kind, &a.OpeningBalance, &archived, &inc, &a.Currency)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.Archived = archived != 0
	a.IncludeInNetWorth = inc != 0
	if strings.TrimSpace(a.Currency) == "" {
		a.Currency = s.DisplayCurrency()
	}
	return &a, nil
}

// AccountBalances lists accounts with their current balance. Asset accounts
// add credits and subtract debits; liability accounts (credit, loan) report
// the amount owed, growing with outflows and shrinking with inflows.
func (s *Store) AccountBalances() ([]model.AccountBalance, error) {
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`
		SELECT a.id, a.name, a.kind, a.opening_balance, a.archived, a.include_in_networth, a.currency,
		       a.opening_balance + COALESCE(SUM(
		           CASE WHEN a.kind IN ('credit', 'loan')
		                THEN CASE WHEN t.direction = 'out' THEN t.amount ELSE -t.amount END
		                ELSE CASE WHEN t.direction = 'in' THEN t.amount ELSE -t.amount END
		           END), 0) AS balance
		FROM accounts a
		LEFT JOIN transactions t ON t.account_id = a.id
		GROUP BY a.id
		ORDER BY a.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.AccountBalance
	for rows.Next() {
		var ab model.AccountBalance
		var archived, inc int
		if err := rows.Scan(&ab.ID, &ab.Name, &ab.Kind, &ab.OpeningBalance, &archived, &inc, &ab.Currency, &ab.Balance); err != nil {
			return nil, err
		}
		ab.Archived = archived != 0
		ab.IncludeInNetWorth = inc != 0
		if strings.TrimSpace(ab.Currency) == "" {
			ab.Currency = display
		}
		out = append(out, ab)
	}
	return out, rows.Err()
}

// TotalBalance is net worth today in the display currency: assets minus
// liabilities, ignoring accounts excluded from net worth.
func (s *Store) TotalBalance() (int64, error) {
	assets, liabilities, err := s.NetWorthTotals()
	if err != nil {
		return 0, err
	}
	return assets - liabilities, nil
}

// DeleteAccount removes an account that has no transactions or bills.
func (s *Store) DeleteAccount(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	exists, err := rowExists(tx, `SELECT COUNT(*) FROM accounts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	refs, err := countRows(tx,
		`SELECT (SELECT COUNT(*) FROM transactions WHERE account_id = ?) +
		        (SELECT COUNT(*) FROM bills WHERE account_id = ?)`, id, id)
	if err != nil {
		return err
	}
	if refs > 0 {
		return errors.New("account still has transactions or bills; remove those first")
	}
	if _, err := tx.Exec(`DELETE FROM accounts WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteCategory removes a category that is not used by transactions or bills.
// Budgets referencing the category are removed with it.
func (s *Store) DeleteCategory(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	exists, err := rowExists(tx, `SELECT COUNT(*) FROM categories WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	refs, err := countRows(tx,
		`SELECT (SELECT COUNT(*) FROM transactions WHERE category_id = ?) +
		        (SELECT COUNT(*) FROM bills WHERE category_id = ?) +
		        (SELECT COUNT(*) FROM transaction_splits WHERE category_id = ?)`, id, id, id)
	if err != nil {
		return err
	}
	if refs > 0 {
		return errors.New("category is still used by transactions or bills (including split legs)")
	}
	if _, err := tx.Exec(`DELETE FROM categories WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// rowExists reports whether a count query returned a non-zero count.
func rowExists(tx *sql.Tx, query string, args ...any) (bool, error) {
	n, err := countRows(tx, query, args...)
	return n > 0, err
}

func countRows(tx *sql.Tx, query string, args ...any) (int, error) {
	var n int
	if err := tx.QueryRow(query, args...).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// CheckIntegrity runs SQLite's quick_check and returns an error when the
// database reports problems.
func (s *Store) CheckIntegrity() error {
	rows, err := s.DB.Query(`PRAGMA quick_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("quick_check: %s", strings.Join(problems, "; "))
	}
	return nil
}

// AddCategory creates a category and returns its ID.
func (s *Store) AddCategory(name, kind string) (int64, error) {
	if name == "" {
		return 0, errors.New("category name is required")
	}
	if kind != "income" {
		kind = "expense"
	}
	res, err := s.DB.Exec(`INSERT INTO categories(name, kind) VALUES(?, ?)`, name, kind)
	if err != nil {
		return 0, fmt.Errorf("add category %q: %w", name, err)
	}
	return res.LastInsertId()
}

// Categories lists all categories ordered by kind and name.
func (s *Store) Categories() ([]model.Category, error) {
	rows, err := s.DB.Query(`SELECT id, name, kind, color FROM categories ORDER BY kind, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Category
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.Color); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CategoryByName looks up a category by name (case-insensitive).
func (s *Store) CategoryByName(name string) (*model.Category, error) {
	var c model.Category
	err := s.DB.QueryRow(`SELECT id, name, kind, color FROM categories WHERE name = ? COLLATE NOCASE`, name).
		Scan(&c.ID, &c.Name, &c.Kind, &c.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// CategoryNames returns just the category names, in display order.
func (s *Store) CategoryNames() []string {
	cats, err := s.Categories()
	if err != nil {
		return nil
	}
	names := make([]string, len(cats))
	for i, c := range cats {
		names[i] = c.Name
	}
	return names
}

// AccountNames returns just the account names.
func (s *Store) AccountNames() []string {
	accounts, err := s.Accounts()
	if err != nil {
		return nil
	}
	names := make([]string, len(accounts))
	for i, a := range accounts {
		names[i] = a.Name
	}
	return names
}

// DefaultAccountName returns the account new entries should start with: the
// configured default if it still exists, otherwise the first account by name.
func (s *Store) DefaultAccountName() string {
	if name := s.GetSetting("default_account", ""); name != "" {
		if _, err := s.AccountByName(name); err == nil {
			return name
		}
	}
	names := s.AccountNames()
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// SyncGeneration returns the database change generation maintained by the
// sync triggers. It increases on every insert, update or delete of user data.
func (s *Store) SyncGeneration() (int64, error) {
	var gen int64
	err := s.DB.QueryRow(`SELECT value FROM sync_meta WHERE key = 'generation'`).Scan(&gen)
	return gen, err
}
