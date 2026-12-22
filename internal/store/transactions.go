package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
)

// TransactionFilter narrows a transaction listing. Zero values mean "any".
type TransactionFilter struct {
	Month      string // YYYY-MM
	AccountID  int64
	CategoryID int64
	Direction  string // "in" or "out"
	Search     string // matches description, notes, account or category
	StartDate  string // YYYY-MM-DD, inclusive
	EndDate    string // YYYY-MM-DD, inclusive
	Limit      int
	Sort       string // "date" (default), "amount", "account", "category"
}

const transactionColumns = `
	t.id, t.account_id, a.name, t.category_id, COALESCE(c.name, ''),
	COALESCE(t.bill_id, 0), COALESCE(t.transfer_group, ''), t.amount, t.direction,
	t.description, t.date, t.notes
	FROM transactions t
	JOIN accounts a ON a.id = t.account_id
	LEFT JOIN categories c ON c.id = t.category_id`

func scanTransaction(scan func(...any) error) (model.Transaction, error) {
	var t model.Transaction
	var catID sql.NullInt64
	var billID int64
	err := scan(&t.ID, &t.AccountID, &t.AccountName, &catID, &t.CategoryName,
		&billID, &t.TransferGroup, &t.Amount, &t.Direction, &t.Description, &t.Date, &t.Notes)
	if err != nil {
		return t, err
	}
	if catID.Valid {
		id := catID.Int64
		t.CategoryID = &id
	}
	if billID != 0 {
		t.BillID = &billID
	}
	return t, nil
}

func (s *Store) accountNameByID(id int64) (string, error) {
	var name string
	err := s.DB.QueryRow(`SELECT name FROM accounts WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

// AddTransaction records a transaction and returns its ID.
func (s *Store) AddTransaction(t model.NewTransaction) (int64, error) {
	if t.Amount <= 0 {
		return 0, errInvalid("amount must be greater than zero")
	}
	if t.Direction != "in" && t.Direction != "out" {
		return 0, errInvalid(`direction must be "in" or "out"`)
	}
	if _, err := time.Parse("2006-01-02", t.Date); err != nil {
		return 0, errInvalid("a valid date is required")
	}
	res, err := s.DB.Exec(`INSERT INTO transactions
			(account_id, category_id, bill_id, amount, direction, description, date, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.AccountID, t.CategoryID, t.BillID, t.Amount, t.Direction, t.Description, t.Date, t.Notes)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateTransaction replaces the editable fields of a transaction. Transfer
// entries cannot be edited this way.
func (s *Store) UpdateTransaction(id int64, t model.NewTransaction) error {
	if t.Amount <= 0 {
		return errInvalid("amount must be greater than zero")
	}
	if t.Direction != "in" && t.Direction != "out" {
		return errInvalid(`direction must be "in" or "out"`)
	}
	if _, err := time.Parse("2006-01-02", t.Date); err != nil {
		return errInvalid("a valid date is required")
	}
	var group string
	err := s.DB.QueryRow(`SELECT COALESCE(transfer_group, '') FROM transactions WHERE id = ?`, id).Scan(&group)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if group != "" {
		return errInvalid("this is one side of a transfer; delete the transfer instead")
	}
	_, err = s.DB.Exec(`UPDATE transactions
		SET account_id = ?, category_id = ?, amount = ?, direction = ?, description = ?, date = ?, notes = ?
		WHERE id = ?`,
		t.AccountID, t.CategoryID, t.Amount, t.Direction, t.Description, t.Date, t.Notes, id)
	return err
}

// AddTransfer moves money between two accounts by writing a linked outgoing
// and incoming transaction. Transfers are excluded from income/expense
// reports. It returns the shared transfer group ID.
func (s *Store) AddTransfer(fromID, toID int64, amount int64, date, notes string) (string, error) {
	if fromID == toID {
		return "", errInvalid("choose two different accounts")
	}
	if amount <= 0 {
		return "", errInvalid("amount must be greater than zero")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return "", errInvalid("a valid date is required")
	}
	fromName, err := s.accountNameByID(fromID)
	if err != nil {
		return "", fmt.Errorf("from account: %w", err)
	}
	toName, err := s.accountNameByID(toID)
	if err != nil {
		return "", fmt.Errorf("to account: %w", err)
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	group := fmt.Sprintf("tr-%d", time.Now().UnixNano())
	entries := []struct {
		accountID int64
		direction string
		desc      string
	}{
		{fromID, "out", "Transfer to " + toName},
		{toID, "in", "Transfer from " + fromName},
	}
	for _, e := range entries {
		if _, err := tx.Exec(`INSERT INTO transactions
				(account_id, amount, direction, description, date, notes, transfer_group)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			e.accountID, amount, e.direction, e.desc, date, notes, group); err != nil {
			return "", err
		}
	}
	return group, tx.Commit()
}

// Transactions lists transactions matching the filter, newest first by
// default.
func (s *Store) Transactions(f TransactionFilter) ([]model.Transaction, error) {
	q := `SELECT` + transactionColumns + ` WHERE 1 = 1`
	var args []any
	if f.Month != "" {
		q += ` AND substr(t.date, 1, 7) = ?`
		args = append(args, f.Month)
	}
	if f.AccountID != 0 {
		q += ` AND t.account_id = ?`
		args = append(args, f.AccountID)
	}
	if f.CategoryID != 0 {
		q += ` AND t.category_id = ?`
		args = append(args, f.CategoryID)
	}
	if f.Direction != "" {
		q += ` AND t.direction = ?`
		args = append(args, f.Direction)
	}
	if f.Search != "" {
		q += ` AND (t.description LIKE ? OR t.notes LIKE ? OR a.name LIKE ? OR COALESCE(c.name, '') LIKE ?)`
		like := "%" + f.Search + "%"
		args = append(args, like, like, like, like)
	}
	if f.StartDate != "" {
		q += ` AND t.date >= ?`
		args = append(args, f.StartDate)
	}
	if f.EndDate != "" {
		q += ` AND t.date <= ?`
		args = append(args, f.EndDate)
	}
	switch f.Sort {
	case "amount":
		q += ` ORDER BY t.amount DESC, t.date DESC`
	case "account":
		q += ` ORDER BY a.name COLLATE NOCASE, t.date DESC`
	case "category":
		q += ` ORDER BY COALESCE(c.name, '') COLLATE NOCASE, t.date DESC`
	default:
		q += ` ORDER BY t.date DESC, t.id DESC`
	}
	if f.Limit > 0 {
		q += ` LIMIT ?`
		args = append(args, f.Limit)
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Transaction
	for rows.Next() {
		t, err := scanTransaction(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TransactionByID fetches one transaction.
func (s *Store) TransactionByID(id int64) (*model.Transaction, error) {
	row := s.DB.QueryRow(`SELECT`+transactionColumns+` WHERE t.id = ?`, id)
	t, err := scanTransaction(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// TransactionExists reports whether an identical transaction (used for CSV
// import duplicate detection).
func (s *Store) TransactionExists(accountID int64, date string, amount int64, direction, description string) (bool, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM transactions
		WHERE account_id = ? AND date = ? AND amount = ? AND direction = ? AND description = ?`,
		accountID, date, amount, direction, description).Scan(&n)
	return n > 0, err
}

// DeleteTransaction removes a transaction by ID. Deleting one side of a
// transfer removes both sides.
func (s *Store) DeleteTransaction(id int64) error {
	var group sql.NullString
	err := s.DB.QueryRow(`SELECT transfer_group FROM transactions WHERE id = ?`, id).Scan(&group)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if group.Valid && group.String != "" {
		_, err = s.DB.Exec(`DELETE FROM transactions WHERE transfer_group = ?`, group.String)
		return err
	}
	_, err = s.DB.Exec(`DELETE FROM transactions WHERE id = ?`, id)
	return err
}
