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

// CurrencySymbol returns the display symbol for the configured currency.
func (s *Store) CurrencySymbol() string { return money.Symbol(s.Currency()) }

// AddAccount creates an account and returns its ID.
func (s *Store) AddAccount(name, kind string, opening int64) (int64, error) {
	if name == "" {
		return 0, errors.New("account name is required")
	}
	if kind == "" {
		kind = "checking"
	}
	res, err := s.DB.Exec(`INSERT INTO accounts(name, kind, opening_balance) VALUES(?, ?, ?)`, name, kind, opening)
	if err != nil {
		return 0, fmt.Errorf("add account %q: %w", name, err)
	}
	return res.LastInsertId()
}

// UpdateAccount renames an account or changes its type/opening balance.
func (s *Store) UpdateAccount(id int64, name, kind string, opening int64) error {
	if name == "" {
		return errors.New("account name is required")
	}
	_, err := s.DB.Exec(`UPDATE accounts SET name = ?, kind = ?, opening_balance = ? WHERE id = ?`,
		name, kind, opening, id)
	return err
}

// Accounts lists all accounts ordered by name.
func (s *Store) Accounts() ([]model.Account, error) {
	rows, err := s.DB.Query(`SELECT id, name, kind, opening_balance, archived FROM accounts ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Account
	for rows.Next() {
		var a model.Account
		var archived int
		if err := rows.Scan(&a.ID, &a.Name, &a.Kind, &a.OpeningBalance, &archived); err != nil {
			return nil, err
		}
		a.Archived = archived != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// AccountByName looks up an account by name (case-insensitive).
func (s *Store) AccountByName(name string) (*model.Account, error) {
	var a model.Account
	var archived int
	err := s.DB.QueryRow(`SELECT id, name, kind, opening_balance, archived FROM accounts WHERE name = ? COLLATE NOCASE`, name).
		Scan(&a.ID, &a.Name, &a.Kind, &a.OpeningBalance, &archived)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.Archived = archived != 0
	return &a, nil
}

// AccountBalances lists accounts with their current balance
// (opening balance plus all transactions).
func (s *Store) AccountBalances() ([]model.AccountBalance, error) {
	rows, err := s.DB.Query(`
		SELECT a.id, a.name, a.kind, a.opening_balance, a.archived,
		       a.opening_balance + COALESCE(SUM(
		           CASE WHEN t.direction = 'in' THEN t.amount ELSE -t.amount END), 0) AS balance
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
		var archived int
		if err := rows.Scan(&ab.ID, &ab.Name, &ab.Kind, &ab.OpeningBalance, &archived, &ab.Balance); err != nil {
			return nil, err
		}
		ab.Archived = archived != 0
		out = append(out, ab)
	}
	return out, rows.Err()
}

// TotalBalance is the sum of all account balances.
func (s *Store) TotalBalance() (int64, error) {
	accounts, err := s.AccountBalances()
	if err != nil {
		return 0, err
	}
	var total int64
	for _, a := range accounts {
		total += a.Balance
	}
	return total, nil
}

// DeleteAccount removes an account that has no transactions or bills.
func (s *Store) DeleteAccount(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM accounts WHERE id = ?`, id)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY") {
			return errors.New("account still has transactions or bills; remove those first")
		}
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteCategory removes a category that is not used by transactions or bills.
func (s *Store) DeleteCategory(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		if strings.Contains(err.Error(), "FOREIGN KEY") {
			return errors.New("category is still used by transactions or bills")
		}
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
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
