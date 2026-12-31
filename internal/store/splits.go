package store

import (
	"fmt"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
)

// categoryLegsSQL yields one row per category allocation: one row per split
// leg for split transactions, otherwise a single row using the transaction's
// own category and amount. Reporting and budgeting read through this fragment
// so split legs and plain transactions behave identically.
const categoryLegsSQL = `
	SELECT t.id AS tx_id, t.account_id, t.date, t.direction, t.transfer_group,
	       CASE WHEN s.id IS NULL THEN t.category_id ELSE s.category_id END AS category_id,
	       CASE WHEN s.id IS NULL THEN t.amount ELSE s.amount END AS amount
	FROM transactions t
	LEFT JOIN transaction_splits s ON s.transaction_id = t.id`

func centsString(c int64) string {
	sign := ""
	if c < 0 {
		sign = "-"
		c = -c
	}
	return fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
}

func validateSplits(t model.NewTransaction) error {
	if len(t.Splits) == 0 {
		return nil
	}
	if len(t.Splits) < 2 {
		return errInvalid("a split needs at least two category legs")
	}
	var sum int64
	for _, sp := range t.Splits {
		if sp.CategoryID == 0 {
			return errInvalid("each split leg needs a category")
		}
		if sp.Amount <= 0 {
			return errInvalid("split amounts must be greater than zero")
		}
		sum += sp.Amount
	}
	if sum != t.Amount {
		return errInvalid(fmt.Sprintf("split amounts add up to %s but the transaction is %s",
			centsString(sum), centsString(t.Amount)))
	}
	return nil
}

func insertSplits(db execer, txID int64, splits []model.Split) error {
	for _, sp := range splits {
		if _, err := db.Exec(`INSERT INTO transaction_splits(transaction_id, category_id, amount, note)
			VALUES (?, ?, ?, ?)`, txID, sp.CategoryID, sp.Amount, sp.Note); err != nil {
			return err
		}
	}
	return nil
}

// attachSplits loads the split legs of txs in one query and fills each
// transaction's Splits slice (and a readable CategoryName when it has legs).
func (s *Store) attachSplits(txs []model.Transaction) error {
	if len(txs) == 0 {
		return nil
	}
	byID := make(map[int64]int, len(txs))
	placeholders := make([]string, len(txs))
	args := make([]any, len(txs))
	for i := range txs {
		byID[txs[i].ID] = i
		placeholders[i] = "?"
		args[i] = txs[i].ID
	}
	q := `SELECT s.id, s.transaction_id, s.category_id, COALESCE(c.name, ''), s.amount, s.note
		FROM transaction_splits s
		LEFT JOIN categories c ON c.id = s.category_id
		WHERE s.transaction_id IN (` + strings.Join(placeholders, ",") + `)
		ORDER BY s.id`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sp model.Split
		if err := rows.Scan(&sp.ID, &sp.TransactionID, &sp.CategoryID, &sp.CategoryName, &sp.Amount, &sp.Note); err != nil {
			return err
		}
		if idx, ok := byID[sp.TransactionID]; ok {
			txs[idx].Splits = append(txs[idx].Splits, sp)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range txs {
		if len(txs[i].Splits) == 0 {
			continue
		}
		names := make([]string, len(txs[i].Splits))
		for j, sp := range txs[i].Splits {
			names[j] = sp.CategoryName
			if names[j] == "" {
				names[j] = "Uncategorized"
			}
		}
		txs[i].CategoryName = "Split: " + strings.Join(names, ", ")
	}
	return nil
}

// ParseSplitSpec parses a split specification such as
// "Groceries:30, Dining:15" into split legs, resolving category names
// case-insensitively. Each leg is Category:Amount with a positive amount.
func (s *Store) ParseSplitSpec(spec string) ([]model.Split, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	parts := strings.Split(spec, ",")
	splits := make([]model.Split, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, errInvalid(`empty split leg; expected "Category:Amount"`)
		}
		i := strings.LastIndex(part, ":")
		if i <= 0 || i == len(part)-1 {
			return nil, fmt.Errorf(`invalid split leg %q (use "Category:Amount")`, part)
		}
		name := strings.TrimSpace(part[:i])
		amountStr := strings.TrimSpace(part[i+1:])
		if name == "" {
			return nil, fmt.Errorf(`invalid split leg %q (missing category)`, part)
		}
		cat, err := s.CategoryByName(name)
		if err != nil {
			return nil, fmt.Errorf("unknown category %q", name)
		}
		cents, err := money.Parse(amountStr)
		if err != nil {
			return nil, fmt.Errorf("split %q: %v", part, err)
		}
		if cents <= 0 {
			return nil, fmt.Errorf("split %q: amount must be greater than zero", part)
		}
		splits = append(splits, model.Split{
			CategoryID: cat.ID, CategoryName: cat.Name, Amount: cents,
		})
	}
	if len(splits) < 2 {
		return nil, errInvalid("a split needs at least two category legs")
	}
	return splits, nil
}

// SplitsFor returns the split legs of one transaction.
func (s *Store) SplitsFor(transactionID int64) ([]model.Split, error) {
	rows, err := s.DB.Query(`SELECT s.id, s.transaction_id, s.category_id, COALESCE(c.name, ''), s.amount, s.note
		FROM transaction_splits s
		LEFT JOIN categories c ON c.id = s.category_id
		WHERE s.transaction_id = ?
		ORDER BY s.id`, transactionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Split
	for rows.Next() {
		var sp model.Split
		if err := rows.Scan(&sp.ID, &sp.TransactionID, &sp.CategoryID, &sp.CategoryName, &sp.Amount, &sp.Note); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}
