package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// FilterSpec is the portable, name-based description of a transaction filter.
// It is stored as JSON for saved filters and resolved to a TransactionFilter
// through ResolveFilter.
type FilterSpec struct {
	Month     string   `json:"month,omitempty"`
	Account   string   `json:"account,omitempty"`
	Category  string   `json:"category,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Search    string   `json:"search,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	StartDate string   `json:"start_date,omitempty"`
	EndDate   string   `json:"end_date,omitempty"`
	Sort      string   `json:"sort,omitempty"`
}

// IsEmpty reports whether no filter constraint is set.
func (f FilterSpec) IsEmpty() bool {
	return f.Month == "" && f.Account == "" && f.Category == "" && f.Direction == "" &&
		f.Search == "" && len(f.Tags) == 0 && f.StartDate == "" && f.EndDate == "" && f.Sort == ""
}

// Summary renders a short human-readable description of the filter.
func (f FilterSpec) Summary() string {
	var parts []string
	add := func(key, val string) {
		if val != "" {
			parts = append(parts, key+"="+val)
		}
	}
	add("month", f.Month)
	add("from", f.StartDate)
	add("to", f.EndDate)
	add("account", f.Account)
	add("category", f.Category)
	add("direction", f.Direction)
	if len(f.Tags) > 0 {
		parts = append(parts, "tags="+strings.Join(f.Tags, "+"))
	}
	add("search", f.Search)
	add("sort", f.Sort)
	if len(parts) == 0 {
		return "(all transactions)"
	}
	return strings.Join(parts, " ")
}

// normalize trims fields and dedupes tags.
func (f FilterSpec) normalize() FilterSpec {
	f.Month = strings.TrimSpace(f.Month)
	f.Account = strings.TrimSpace(f.Account)
	f.Category = strings.TrimSpace(f.Category)
	f.Direction = strings.ToLower(strings.TrimSpace(f.Direction))
	f.Search = strings.TrimSpace(f.Search)
	f.StartDate = strings.TrimSpace(f.StartDate)
	f.EndDate = strings.TrimSpace(f.EndDate)
	f.Sort = strings.ToLower(strings.TrimSpace(f.Sort))
	f.Tags = normalizeTagNames(f.Tags)
	return f
}

// ResolveFilter validates a FilterSpec and resolves account/category names to
// their IDs.
func (s *Store) ResolveFilter(spec FilterSpec) (TransactionFilter, error) {
	spec = spec.normalize()
	var tf TransactionFilter
	if spec.Month != "" {
		if _, err := time.Parse("2006-01", spec.Month); err != nil {
			return tf, fmt.Errorf("invalid month %q (use YYYY-MM)", spec.Month)
		}
		tf.Month = spec.Month
	}
	if spec.Account != "" {
		acc, err := s.AccountByName(spec.Account)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return tf, fmt.Errorf("unknown account %q", spec.Account)
			}
			return tf, err
		}
		tf.AccountID = acc.ID
	}
	if spec.Category != "" {
		cat, err := s.CategoryByName(spec.Category)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return tf, fmt.Errorf("unknown category %q", spec.Category)
			}
			return tf, err
		}
		tf.CategoryID = cat.ID
	}
	if spec.Direction != "" {
		if spec.Direction != "in" && spec.Direction != "out" {
			return tf, errInvalid("direction must be in or out")
		}
		tf.Direction = spec.Direction
	}
	if spec.StartDate != "" {
		if _, err := time.Parse("2006-01-02", spec.StartDate); err != nil {
			return tf, fmt.Errorf("invalid from date %q (use YYYY-MM-DD)", spec.StartDate)
		}
		tf.StartDate = spec.StartDate
	}
	if spec.EndDate != "" {
		if _, err := time.Parse("2006-01-02", spec.EndDate); err != nil {
			return tf, fmt.Errorf("invalid to date %q (use YYYY-MM-DD)", spec.EndDate)
		}
		tf.EndDate = spec.EndDate
	}
	switch spec.Sort {
	case "", "date", "amount", "account", "category":
		tf.Sort = spec.Sort
	default:
		return tf, errInvalid("sort must be date, amount, account or category")
	}
	tf.Search = spec.Search
	tf.Tags = spec.Tags
	return tf, nil
}

// SavedFilter is a named filter stored in the database.
type SavedFilter struct {
	ID   int64
	Name string
	Spec FilterSpec
}

// SaveFilter creates or updates a named filter. The spec is validated and
// canonicalized before being stored as JSON.
func (s *Store) SaveFilter(name string, spec FilterSpec) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, errInvalid("filter name is required")
	}
	spec = spec.normalize()
	if _, err := s.ResolveFilter(spec); err != nil {
		return 0, err
	}
	data, err := json.Marshal(spec)
	if err != nil {
		return 0, err
	}
	if _, err := s.DB.Exec(`INSERT INTO saved_filters(name, query) VALUES(?, ?)
		ON CONFLICT(name) DO UPDATE SET query = excluded.query`, name, string(data)); err != nil {
		return 0, err
	}
	var id int64
	if err := s.DB.QueryRow(`SELECT id FROM saved_filters WHERE name = ? COLLATE NOCASE`, name).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// SavedFilters lists saved filters ordered by name.
func (s *Store) SavedFilters() ([]SavedFilter, error) {
	rows, err := s.DB.Query(`SELECT id, name, query FROM saved_filters ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedFilter
	for rows.Next() {
		sf, err := scanSavedFilter(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, sf)
	}
	return out, rows.Err()
}

func scanSavedFilter(scan func(...any) error) (SavedFilter, error) {
	var sf SavedFilter
	var query string
	if err := scan(&sf.ID, &sf.Name, &query); err != nil {
		return sf, err
	}
	if err := json.Unmarshal([]byte(query), &sf.Spec); err != nil {
		return sf, fmt.Errorf("saved filter %q: %v", sf.Name, err)
	}
	return sf, nil
}

// SavedFilterByName looks up a saved filter case-insensitively.
func (s *Store) SavedFilterByName(name string) (*SavedFilter, error) {
	row := s.DB.QueryRow(`SELECT id, name, query FROM saved_filters WHERE name = ? COLLATE NOCASE`, strings.TrimSpace(name))
	sf, err := scanSavedFilter(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &sf, nil
}

// SavedFilterByID fetches one saved filter.
func (s *Store) SavedFilterByID(id int64) (*SavedFilter, error) {
	row := s.DB.QueryRow(`SELECT id, name, query FROM saved_filters WHERE id = ?`, id)
	sf, err := scanSavedFilter(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &sf, nil
}

// DeleteSavedFilter removes a saved filter.
func (s *Store) DeleteSavedFilter(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM saved_filters WHERE id = ?`, id)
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
