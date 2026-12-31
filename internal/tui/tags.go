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

// tagsModel manages transaction tags inside Settings.
type tagsModel struct {
	store  *store.Store
	tags   []model.Tag
	cursor int
	offset int
}

func newTags(s *store.Store) tagsModel {
	m := tagsModel{store: s}
	m.refresh()
	return m
}

func (m *tagsModel) refresh() {
	tags, err := m.store.Tags()
	if err != nil {
		tags = nil
	}
	m.tags = tags
	ensureVisible(&m.cursor, &m.offset, len(m.tags), 1)
}

func (m *tagsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.tags)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "n":
		return updateResult{form: m.addForm()}
	case "d":
		if len(m.tags) > 0 {
			return updateResult{form: m.deleteForm()}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.tags), rows)
	return updateResult{}
}

func (m *tagsModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Tags"))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("· %d", len(m.tags))))
	b.WriteString("\n")
	b.WriteString(styleMuted.Render("Tag transactions in the transaction form (comma separated) or filter by them with tag:name."))
	b.WriteString("\n\n")

	const idW, countW = 4, 12
	nameW := w - idW - countW - 12
	if nameW < 10 {
		nameW = 10
	}
	cols := []tableCol{
		{Title: "ID", Width: idW, Right: true},
		{Title: "NAME", Width: nameW},
		{Title: "TRANSACTIONS", Width: countW, Right: true},
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.tags) == 0 {
		b.WriteString("\n" + styleMuted.Render("No tags. Press n to add one."))
		return fitLines(b.String(), h)
	}
	for i := m.offset; i < len(m.tags) && i < m.offset+rows; i++ {
		t := m.tags[i]
		cells := []string{strconv.FormatInt(t.ID, 10), t.Name, strconv.Itoa(t.Count)}
		b.WriteString(tableRow(cells, cols, w, i == m.cursor, 2, styleMuted) + "\n")
	}
	if len(m.tags) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.tags)), len(m.tags))))
	}
	return fitLines(b.String(), h)
}

func (m *tagsModel) addForm() *formModel {
	return newForm("New tag", []fieldSpec{
		{Label: "Name", Placeholder: "work"},
	}, func(v []string) (string, error) {
		name := strings.TrimSpace(v[0])
		if name == "" {
			return "", errors.New("tag name is required")
		}
		if _, err := m.store.AddTag(name); err != nil {
			return "", err
		}
		return "Tag added", nil
	})
}

func (m *tagsModel) deleteForm() *formModel {
	t := m.tags[m.cursor]
	title := fmt.Sprintf("Delete tag %q (%d transaction(s))?", t.Name, t.Count)
	f := newConfirm(title, func() (string, error) {
		if err := m.store.DeleteTag(t.ID); err != nil {
			return "", err
		}
		return "Tag deleted", nil
	})
	f.undo = func() (string, error) {
		if _, err := m.store.AddTag(t.Name); err != nil {
			return "", err
		}
		return "Tag restored", nil
	}
	return f
}
