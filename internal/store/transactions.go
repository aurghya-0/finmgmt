package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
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
	Sort       string   // "date" (default), "amount", "account", "category"
	Tags       []string // every tag must be present (AND semantics)
}

const transactionColumns = `
	t.id, t.account_id, a.name, t.category_id, COALESCE(c.name, ''),
	COALESCE(t.bill_id, 0), COALESCE(t.transfer_group, ''), t.amount, t.direction,
	t.description, t.date, t.notes, COALESCE(a.currency, ''), COALESCE(t.uuid, '')
	FROM transactions t
	JOIN accounts a ON a.id = t.account_id
	LEFT JOIN categories c ON c.id = t.category_id`

func scanTransaction(scan func(...any) error) (model.Transaction, error) {
	var t model.Transaction
	var catID sql.NullInt64
	var billID int64
	err := scan(&t.ID, &t.AccountID, &t.AccountName, &catID, &t.CategoryName,
		&billID, &t.TransferGroup, &t.Amount, &t.Direction, &t.Description, &t.Date, &t.Notes, &t.Currency, &t.UUID)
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

// execer is satisfied by both *sql.DB and *sql.Tx.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func validateNewTransaction(t model.NewTransaction) error {
	if t.Amount <= 0 {
		return errInvalid("amount must be greater than zero")
	}
	if t.Direction != "in" && t.Direction != "out" {
		return errInvalid(`direction must be "in" or "out"`)
	}
	if _, err := time.Parse("2006-01-02", t.Date); err != nil {
		return errInvalid("a valid date is required")
	}
	return validateSplits(t)
}

func insertTransaction(db execQueryer, t model.NewTransaction) (int64, error) {
	var catID *int64 = t.CategoryID
	if len(t.Splits) > 0 {
		catID = nil
	}
	uuid := strings.TrimSpace(t.UUID)
	if uuid == "" {
		generated, err := newUUID()
		if err != nil {
			return 0, err
		}
		uuid = generated
	}
	res, err := db.Exec(`INSERT INTO transactions
			(account_id, category_id, bill_id, amount, direction, description, date, notes, uuid)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.AccountID, catID, t.BillID, t.Amount, t.Direction, t.Description, t.Date, t.Notes, uuid)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := insertSplits(db, id, t.Splits); err != nil {
		return 0, err
	}
	if err := replaceTransactionTags(db, id, t.Tags); err != nil {
		return 0, err
	}
	return id, nil
}

// WithTx runs fn inside a database transaction. The transaction is rolled back
// when fn returns an error. While the tx is open, use only tx-scoped helpers
// (such as AddTransactionTx); the connection pool has a single connection.
func (s *Store) WithTx(fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		return err
	}
	return nil
}

// AddTransaction records a transaction and returns its ID.
func (s *Store) AddTransaction(t model.NewTransaction) (int64, error) {
	if err := validateNewTransaction(t); err != nil {
		return 0, err
	}
	return insertTransaction(s.DB, t)
}

// AddTransactionTx is AddTransaction inside a caller-supplied transaction.
func (s *Store) AddTransactionTx(tx *sql.Tx, t model.NewTransaction) (int64, error) {
	if err := validateNewTransaction(t); err != nil {
		return 0, err
	}
	return insertTransaction(tx, t)
}

// UpdateTransaction replaces the editable fields of a transaction. Its split
// legs (category splits) are replaced; a transaction linked to a friend split
// keeps its amount and direction, and its split description/date follow the
// edit. Settlement transactions are managed from the friend ledger instead.
func (s *Store) UpdateTransaction(id int64, t model.NewTransaction) error {
	if err := validateNewTransaction(t); err != nil {
		return err
	}
	display := s.DisplayCurrency()
	return s.WithTx(func(tx *sql.Tx) error {
		var group, curDirection string
		var curAmount int64
		err := tx.QueryRow(`SELECT COALESCE(transfer_group, ''), amount, direction FROM transactions WHERE id = ?`, id).
			Scan(&group, &curAmount, &curDirection)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if group != "" {
			return errInvalid("this is one side of a transfer; delete the transfer instead")
		}
		var settlementRefs int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM person_ledger WHERE transaction_id = ?`, id).Scan(&settlementRefs); err != nil {
			return err
		}
		if settlementRefs > 0 {
			return errInvalid("this transaction records a friend settlement; delete it instead of editing")
		}
		var sharedSplitID int64
		splitErr := tx.QueryRow(`SELECT id FROM shared_expenses WHERE transaction_id = ?`, id).Scan(&sharedSplitID)
		if splitErr != nil && !errors.Is(splitErr, sql.ErrNoRows) {
			return splitErr
		}
		if splitErr == nil {
			if curDirection != "out" || t.Direction != "out" {
				return errInvalid("this transaction is split with friends; remove the split before changing its direction")
			}
			if t.Amount != curAmount {
				return errInvalid("this transaction is split with friends; remove the split before changing its amount")
			}
			var accountCurrency string
			if err := tx.QueryRow(`SELECT COALESCE(currency, '') FROM accounts WHERE id = ?`, t.AccountID).Scan(&accountCurrency); err != nil {
				return err
			}
			if accountCurrency != "" && accountCurrency != display {
				return fmt.Errorf("splitting requires an account in %s (this account is in %s)", display, accountCurrency)
			}
		}
		var catID *int64 = t.CategoryID
		if len(t.Splits) > 0 {
			catID = nil
		}
		if _, err := tx.Exec(`UPDATE transactions
			SET account_id = ?, category_id = ?, amount = ?, direction = ?, description = ?, date = ?, notes = ?
			WHERE id = ?`,
			t.AccountID, catID, t.Amount, t.Direction, t.Description, t.Date, t.Notes, id); err != nil {
			return err
		}
		if splitErr == nil {
			if _, err := tx.Exec(`UPDATE shared_expenses SET description = ?, date = ? WHERE transaction_id = ?`,
				t.Description, t.Date, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM transaction_splits WHERE transaction_id = ?`, id); err != nil {
			return err
		}
		if err := insertSplits(tx, id, t.Splits); err != nil {
			return err
		}
		return replaceTransactionTags(tx, id, t.Tags)
	})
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
		q += ` AND (t.category_id = ? OR EXISTS (
			SELECT 1 FROM transaction_splits s WHERE s.transaction_id = t.id AND s.category_id = ?))`
		args = append(args, f.CategoryID, f.CategoryID)
	}
	if f.Direction != "" {
		q += ` AND t.direction = ?`
		args = append(args, f.Direction)
	}
	searchText, searchTags := splitTagSearch(f.Search)
	if searchText != "" {
		q += ` AND (t.description LIKE ? OR t.notes LIKE ? OR a.name LIKE ? OR COALESCE(c.name, '') LIKE ?)`
		like := "%" + searchText + "%"
		args = append(args, like, like, like, like)
	}
	for _, tag := range normalizeTagNames(append(append([]string{}, f.Tags...), searchTags...)) {
		q += ` AND EXISTS (SELECT 1 FROM transaction_tags tt JOIN tags tg ON tg.id = tt.tag_id
			WHERE tt.transaction_id = t.id AND tg.name = ? COLLATE NOCASE)`
		args = append(args, tag)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachSplits(out); err != nil {
		return nil, err
	}
	if err := s.attachTags(out); err != nil {
		return nil, err
	}
	return out, nil
}

// TransactionByUUID fetches one transaction by its stable sync UUID,
// including split legs and tags.
func (s *Store) TransactionByUUID(uuid string) (*model.Transaction, error) {
	uuid = strings.TrimSpace(uuid)
	if uuid == "" {
		return nil, ErrNotFound
	}
	row := s.DB.QueryRow(`SELECT`+transactionColumns+` WHERE t.uuid = ?`, uuid)
	t, err := scanTransaction(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	one := []model.Transaction{t}
	if err := s.attachSplits(one); err != nil {
		return nil, err
	}
	if err := s.attachTags(one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// TransactionByID fetches one transaction, including its split legs.
func (s *Store) TransactionByID(id int64) (*model.Transaction, error) {
	row := s.DB.QueryRow(`SELECT`+transactionColumns+` WHERE t.id = ?`, id)
	t, err := scanTransaction(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	one := []model.Transaction{t}
	if err := s.attachSplits(one); err != nil {
		return nil, err
	}
	if err := s.attachTags(one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// splitTagSearch extracts `tag:name` tokens from a search string. The remaining
// words become the text search.
func splitTagSearch(search string) (text string, tags []string) {
	words := make([]string, 0, 4)
	for _, tok := range strings.Fields(search) {
		if len(tok) > 4 && strings.EqualFold(tok[:4], "tag:") {
			if name := strings.TrimSpace(tok[4:]); name != "" {
				tags = append(tags, name)
				continue
			}
		}
		words = append(words, tok)
	}
	return strings.Join(words, " "), tags
}

// queryRower is satisfied by both *sql.DB and *sql.Tx.
type queryRower interface {
	QueryRow(query string, args ...any) *sql.Row
}

// TransactionExists reports whether an identical transaction (used for CSV
// import duplicate detection).
func (s *Store) TransactionExists(accountID int64, date string, amount int64, direction, description string) (bool, error) {
	return transactionExists(s.DB, accountID, date, amount, direction, description)
}

// TransactionExistsTx is TransactionExists inside a caller-supplied
// transaction, so it also sees rows inserted earlier in the same tx.
func (s *Store) TransactionExistsTx(tx *sql.Tx, accountID int64, date string, amount int64, direction, description string) (bool, error) {
	return transactionExists(tx, accountID, date, amount, direction, description)
}

func transactionExists(db queryRower, accountID int64, date string, amount int64, direction, description string) (bool, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM transactions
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
