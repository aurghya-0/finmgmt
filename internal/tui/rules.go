package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// rulesModel manages CSV import auto-categorization rules inside Settings.
type rulesModel struct {
	store  *store.Store
	rules  []model.ImportRule
	cursor int
	offset int
}

func newRules(s *store.Store) rulesModel {
	m := rulesModel{store: s}
	m.refresh()
	return m
}

func (m *rulesModel) refresh() {
	rules, err := m.store.Rules()
	if err != nil {
		rules = nil
	}
	m.rules = rules
	ensureVisible(&m.cursor, &m.offset, len(m.rules), 1)
}

func (m *rulesModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.rules)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "n":
		if len(m.store.CategoryNames()) == 0 {
			return updateResult{status: "Create a category first", isErr: true}
		}
		return updateResult{form: m.addForm()}
	case "d":
		if len(m.rules) > 0 {
			return updateResult{form: m.deleteForm()}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.rules), rows)
	return updateResult{}
}

func (m *rulesModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Import rules"))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("· %d", len(m.rules))))
	b.WriteString("\n")
	b.WriteString(styleMuted.Render("First matching rule wins (lowest priority number first), before the CSV category column."))
	b.WriteString("\n\n")

	const idW, priW, matchW, dirW = 4, 5, 8, 4
	patternW := w - idW - priW - matchW - dirW - 16
	if patternW < 10 {
		patternW = 10
	}
	cols := []tableCol{
		{Title: "ID", Width: idW, Right: true},
		{Title: "PRI", Width: priW, Right: true},
		{Title: "MATCH", Width: matchW},
		{Title: "PATTERN", Width: patternW},
		{Title: "CATEGORY", Width: 14},
		{Title: "DIR", Width: dirW},
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.rules) == 0 {
		b.WriteString("\n" + styleMuted.Render("No import rules. Press n to add one."))
		return fitLines(b.String(), h)
	}
	for i := m.offset; i < len(m.rules) && i < m.offset+rows; i++ {
		r := m.rules[i]
		cells := []string{
			strconv.FormatInt(r.ID, 10), strconv.Itoa(r.Priority), r.MatchKind,
			r.Pattern, r.CategoryName, r.Direction,
		}
		b.WriteString(tableRow(cells, cols, w, i == m.cursor, -1, styleMuted) + "\n")
	}
	if len(m.rules) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.rules)), len(m.rules))))
	}
	return fitLines(b.String(), h)
}

func (m *rulesModel) addForm() *formModel {
	specs := []fieldSpec{
		{Label: "Pattern", Placeholder: "starbucks"},
		{Label: "Match", Options: store.ValidMatchKinds, Value: "contains"},
		{Label: "Category", Options: m.store.CategoryNames()},
		{Label: "Direction", Options: store.ValidRuleDirections, Value: "any"},
		{Label: "Priority", Value: strconv.Itoa(store.DefaultRulePriority), Validate: func(s string) error {
			if _, err := strconv.Atoi(strings.TrimSpace(s)); err != nil {
				return errors.New("priority must be a whole number")
			}
			return nil
		}},
	}
	return newForm("New import rule", specs, func(v []string) (string, error) {
		pattern := strings.TrimSpace(v[0])
		if pattern == "" {
			return "", errors.New("pattern is required")
		}
		cat, err := m.store.CategoryByName(strings.TrimSpace(v[2]))
		if err != nil {
			return "", fmt.Errorf("unknown category %q", v[2])
		}
		priority, err := strconv.Atoi(strings.TrimSpace(v[4]))
		if err != nil {
			return "", errors.New("priority must be a whole number")
		}
		if _, err := m.store.AddRule(model.NewImportRule{
			Pattern: pattern, MatchKind: v[1], CategoryID: cat.ID,
			Direction: v[3], Priority: priority,
		}); err != nil {
			return "", err
		}
		return "Rule added", nil
	})
}

func (m *rulesModel) deleteForm() *formModel {
	r := m.rules[m.cursor]
	title := fmt.Sprintf("Delete rule %s %q → %s?", r.MatchKind, r.Pattern, r.CategoryName)
	f := newConfirm(title, func() (string, error) {
		if err := m.store.DeleteRule(r.ID); err != nil {
			return "", err
		}
		return "Rule deleted", nil
	})
	f.undo = func() (string, error) {
		if _, err := m.store.AddRule(model.NewImportRule{
			Pattern: r.Pattern, MatchKind: r.MatchKind, CategoryID: r.CategoryID,
			Direction: r.Direction, Priority: r.Priority,
		}); err != nil {
			return "", err
		}
		return "Rule restored", nil
	}
	return f
}
