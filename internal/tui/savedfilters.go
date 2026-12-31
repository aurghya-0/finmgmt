package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/store"
)

// savedFiltersModel lists saved filters inside Settings.
type savedFiltersModel struct {
	store   *store.Store
	filters []store.SavedFilter
	cursor  int
	offset  int
}

func newSavedFilters(s *store.Store) savedFiltersModel {
	m := savedFiltersModel{store: s}
	m.refresh()
	return m
}

func (m *savedFiltersModel) refresh() {
	filters, err := m.store.SavedFilters()
	if err != nil {
		filters = nil
	}
	m.filters = filters
	ensureVisible(&m.cursor, &m.offset, len(m.filters), 1)
}

func (m *savedFiltersModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.filters)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "d":
		if len(m.filters) > 0 {
			return updateResult{form: m.deleteForm()}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.filters), rows)
	return updateResult{}
}

func (m *savedFiltersModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Saved filters"))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("· %d", len(m.filters))))
	b.WriteString("\n")
	b.WriteString(styleMuted.Render("Save with F on Transactions; apply from the Transactions filter (f)."))
	b.WriteString("\n\n")

	const idW = 4
	nameW := 24
	queryW := w - idW - nameW - 8
	if queryW < 10 {
		queryW = 10
	}
	cols := []tableCol{
		{Title: "ID", Width: idW, Right: true},
		{Title: "NAME", Width: nameW},
		{Title: "FILTER", Width: queryW},
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.filters) == 0 {
		b.WriteString("\n" + styleMuted.Render("No saved filters. Press F on Transactions to save the current filter."))
		return fitLines(b.String(), h)
	}
	for i := m.offset; i < len(m.filters) && i < m.offset+rows; i++ {
		f := m.filters[i]
		cells := []string{strconv.FormatInt(f.ID, 10), f.Name, f.Spec.Summary()}
		b.WriteString(tableRow(cells, cols, w, i == m.cursor, -1, styleMuted) + "\n")
	}
	if len(m.filters) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.filters)), len(m.filters))))
	}
	return fitLines(b.String(), h)
}

func (m *savedFiltersModel) deleteForm() *formModel {
	f := m.filters[m.cursor]
	title := fmt.Sprintf("Delete saved filter %q?", f.Name)
	form := newConfirm(title, func() (string, error) {
		if err := m.store.DeleteSavedFilter(f.ID); err != nil {
			return "", err
		}
		return "Filter deleted", nil
	})
	form.undo = func() (string, error) {
		if _, err := m.store.SaveFilter(f.Name, f.Spec); err != nil {
			return "", err
		}
		return "Filter restored", nil
	}
	return form
}
