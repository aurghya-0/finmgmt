package store

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
)

// ValidMatchKinds are the supported import-rule pattern matching modes.
var ValidMatchKinds = []string{"contains", "equals", "regex"}

// ValidRuleDirections are the supported direction filters for import rules.
var ValidRuleDirections = []string{"any", "in", "out"}

// DefaultRulePriority is used when an import rule is added without a priority.
const DefaultRulePriority = 100

// ValidMatchKind reports whether k is a supported match kind.
func ValidMatchKind(k string) bool {
	for _, v := range ValidMatchKinds {
		if v == k {
			return true
		}
	}
	return false
}

// ValidRuleDirection reports whether d is a supported rule direction filter.
func ValidRuleDirection(d string) bool {
	for _, v := range ValidRuleDirections {
		if v == d {
			return true
		}
	}
	return false
}

func normalizeRule(r model.NewImportRule) (model.NewImportRule, error) {
	r.Pattern = strings.TrimSpace(r.Pattern)
	if r.Pattern == "" {
		return r, errInvalid("pattern is required")
	}
	r.MatchKind = strings.ToLower(strings.TrimSpace(r.MatchKind))
	if r.MatchKind == "" {
		r.MatchKind = "contains"
	}
	if !ValidMatchKind(r.MatchKind) {
		return r, fmt.Errorf("match kind must be one of %v", ValidMatchKinds)
	}
	if r.MatchKind == "regex" {
		if _, err := regexp.Compile(r.Pattern); err != nil {
			return r, fmt.Errorf("invalid regex %q: %v", r.Pattern, err)
		}
	}
	r.Direction = strings.ToLower(strings.TrimSpace(r.Direction))
	if r.Direction == "" || r.Direction == "any" {
		r.Direction = "any"
	}
	if !ValidRuleDirection(r.Direction) {
		return r, fmt.Errorf("direction must be one of %v", ValidRuleDirections)
	}
	if r.CategoryID == 0 {
		return r, errInvalid("a category is required")
	}
	if r.Priority == 0 {
		r.Priority = DefaultRulePriority
	}
	return r, nil
}

// AddRule creates an import auto-categorization rule and returns its ID.
func (s *Store) AddRule(r model.NewImportRule) (int64, error) {
	r, err := normalizeRule(r)
	if err != nil {
		return 0, err
	}
	var categories int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM categories WHERE id = ?`, r.CategoryID).Scan(&categories); err != nil {
		return 0, err
	}
	if categories == 0 {
		return 0, errInvalid("category does not exist")
	}
	res, err := s.DB.Exec(`INSERT INTO import_rules(pattern, match_kind, category_id, direction, priority)
		VALUES (?, ?, ?, ?, ?)`,
		r.Pattern, r.MatchKind, r.CategoryID, r.Direction, r.Priority)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

const ruleColumns = `
	r.id, r.pattern, r.match_kind, r.category_id, COALESCE(c.name, ''), r.direction, r.priority
	FROM import_rules r
	LEFT JOIN categories c ON c.id = r.category_id`

func scanRule(scan func(...any) error) (model.ImportRule, error) {
	var r model.ImportRule
	err := scan(&r.ID, &r.Pattern, &r.MatchKind, &r.CategoryID, &r.CategoryName, &r.Direction, &r.Priority)
	return r, err
}

// Rules lists import rules in evaluation order (priority ascending, then ID).
func (s *Store) Rules() ([]model.ImportRule, error) {
	rows, err := s.DB.Query(`SELECT` + ruleColumns + ` ORDER BY r.priority, r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ImportRule
	for rows.Next() {
		r, err := scanRule(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RuleByID fetches one import rule.
func (s *Store) RuleByID(id int64) (*model.ImportRule, error) {
	row := s.DB.QueryRow(`SELECT`+ruleColumns+` WHERE r.id = ?`, id)
	r, err := scanRule(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// DeleteRule removes an import rule.
func (s *Store) DeleteRule(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM import_rules WHERE id = ?`, id)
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

type compiledRule struct {
	categoryID int64
	kind       string
	pattern    string // trimmed original (equals) or lower-cased (contains)
	direction  string
	re         *regexp.Regexp
}

// RuleMatcher evaluates import rules with regexes compiled once. It is built
// for a single import/batch and is not safe for concurrent use.
type RuleMatcher struct {
	rules []compiledRule
}

// NewRuleMatcher loads all import rules and precompiles their patterns.
func (s *Store) NewRuleMatcher() (*RuleMatcher, error) {
	rules, err := s.Rules()
	if err != nil {
		return nil, err
	}
	m := &RuleMatcher{rules: make([]compiledRule, 0, len(rules))}
	for _, r := range rules {
		cr := compiledRule{categoryID: r.CategoryID, kind: r.MatchKind, direction: r.Direction}
		switch r.MatchKind {
		case "regex":
			re, err := regexp.Compile(r.Pattern)
			if err != nil {
				return nil, fmt.Errorf("rule #%d: invalid regex %q: %v", r.ID, r.Pattern, err)
			}
			cr.re = re
		case "equals":
			cr.pattern = r.Pattern
		default: // contains
			cr.pattern = strings.ToLower(r.Pattern)
		}
		m.rules = append(m.rules, cr)
	}
	return m, nil
}

// Match returns the category ID of the first rule matching description and
// direction ("in" or "out"), in priority order.
func (m *RuleMatcher) Match(description, direction string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	trimmed := strings.TrimSpace(description)
	for _, r := range m.rules {
		if r.direction != "any" && r.direction != direction {
			continue
		}
		switch r.kind {
		case "equals":
			if strings.EqualFold(trimmed, r.pattern) {
				return r.categoryID, true
			}
		case "regex":
			if r.re != nil && r.re.MatchString(description) {
				return r.categoryID, true
			}
		default: // contains
			if strings.Contains(strings.ToLower(description), r.pattern) {
				return r.categoryID, true
			}
		}
	}
	return 0, false
}

// MatchRule loads the rules and returns the matching category for one
// description and direction. Import loops should build a RuleMatcher once via
// NewRuleMatcher instead.
func (s *Store) MatchRule(description, direction string) (int64, bool, error) {
	m, err := s.NewRuleMatcher()
	if err != nil {
		return 0, false, err
	}
	id, ok := m.Match(description, direction)
	return id, ok, nil
}
