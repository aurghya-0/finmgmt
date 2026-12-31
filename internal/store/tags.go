package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
)

// execQueryer is satisfied by both *sql.DB and *sql.Tx.
type execQueryer interface {
	execer
	QueryRow(query string, args ...any) *sql.Row
}

// normalizeTagNames trims, drops empties and dedupes tag names
// case-insensitively while keeping the first spelling.
func normalizeTagNames(names []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
	}
	return out
}

// AddTag creates a tag and returns its ID.
func (s *Store) AddTag(name string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, errInvalid("tag name is required")
	}
	var existing string
	err := s.DB.QueryRow(`SELECT name FROM tags WHERE name = ? COLLATE NOCASE`, name).Scan(&existing)
	if err == nil {
		return 0, errInvalid(fmt.Sprintf("tag %q already exists", existing))
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := s.DB.Exec(`INSERT INTO tags(name) VALUES(?)`, name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Tags lists all tags with usage counts, ordered by name.
func (s *Store) Tags() ([]model.Tag, error) {
	rows, err := s.DB.Query(`SELECT t.id, t.name, COUNT(tt.transaction_id)
		FROM tags t
		LEFT JOIN transaction_tags tt ON tt.tag_id = t.id
		GROUP BY t.id
		ORDER BY t.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Tag
	for rows.Next() {
		var t model.Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TagByName looks up a tag case-insensitively.
func (s *Store) TagByName(name string) (*model.Tag, error) {
	var t model.Tag
	err := s.DB.QueryRow(`SELECT id, name FROM tags WHERE name = ? COLLATE NOCASE`, strings.TrimSpace(name)).
		Scan(&t.ID, &t.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// TagNames returns tag names in display order.
func (s *Store) TagNames() []string {
	tags, err := s.Tags()
	if err != nil {
		return nil
	}
	out := make([]string, len(tags))
	for i, t := range tags {
		out[i] = t.Name
	}
	return out
}

// DeleteTag removes a tag and detaches it from all transactions.
func (s *Store) DeleteTag(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM tags WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ensureTags creates any missing tags and returns their IDs in input order.
func ensureTags(db execQueryer, names []string) ([]int64, error) {
	names = normalizeTagNames(names)
	ids := make([]int64, 0, len(names))
	for _, name := range names {
		if _, err := db.Exec(`INSERT INTO tags(name) VALUES(?) ON CONFLICT(name) DO NOTHING`, name); err != nil {
			return nil, err
		}
		var id int64
		if err := db.QueryRow(`SELECT id FROM tags WHERE name = ? COLLATE NOCASE`, name).Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// replaceTransactionTags replaces a transaction's tag links.
func replaceTransactionTags(db execQueryer, txID int64, names []string) error {
	if _, err := db.Exec(`DELETE FROM transaction_tags WHERE transaction_id = ?`, txID); err != nil {
		return err
	}
	ids, err := ensureTags(db, names)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := db.Exec(`INSERT OR IGNORE INTO transaction_tags(transaction_id, tag_id) VALUES(?, ?)`, txID, id); err != nil {
			return err
		}
	}
	return nil
}

// attachTags fills each transaction's Tags slice with one batched query.
func (s *Store) attachTags(txs []model.Transaction) error {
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
	q := `SELECT tt.transaction_id, t.name
		FROM transaction_tags tt
		JOIN tags t ON t.id = tt.tag_id
		WHERE tt.transaction_id IN (` + strings.Join(placeholders, ",") + `)
		ORDER BY t.name COLLATE NOCASE`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var txID int64
		var name string
		if err := rows.Scan(&txID, &name); err != nil {
			return err
		}
		if idx, ok := byID[txID]; ok {
			txs[idx].Tags = append(txs[idx].Tags, name)
		}
	}
	return rows.Err()
}

// SetTransactionTags replaces the tags attached to one transaction, creating
// any tags that do not exist yet.
func (s *Store) SetTransactionTags(txID int64, names []string) error {
	return s.WithTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM transactions WHERE id = ?`, txID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return replaceTransactionTags(tx, txID, names)
	})
}
