package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type goalsModel struct {
	store  *store.Store
	sym    string
	goals  []model.Goal
	cursor int
	offset int
}

func newGoals(s *store.Store) goalsModel {
	m := goalsModel{store: s}
	m.refresh()
	return m
}

func (m *goalsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	goals, err := m.store.Goals()
	if err != nil {
		goals = nil
	}
	m.goals = goals
	ensureVisible(&m.cursor, &m.offset, len(m.goals), 1)
}

func (m *goalsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.goals)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "n":
		return updateResult{form: m.goalForm(nil)}
	case "e":
		if len(m.goals) > 0 {
			return updateResult{form: m.goalForm(&m.goals[m.cursor])}
		}
	case "c":
		if len(m.goals) > 0 {
			return updateResult{form: m.contributeForm()}
		}
	case "d":
		if len(m.goals) > 0 {
			return updateResult{form: m.deleteForm()}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.goals), rows)
	return updateResult{}
}

func (m *goalsModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var totalSaved, totalTarget int64
	for _, g := range m.goals {
		totalSaved += g.Saved
		totalTarget += g.Target
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Savings goals"))
	if len(m.goals) > 0 {
		b.WriteString("  " + styleMuted.Render(fmt.Sprintf("saved %s of %s",
			money.Format(totalSaved, m.sym), money.Format(totalTarget, m.sym))))
	}
	b.WriteString("\n\n")

	var cols []tableCol
	switch {
	case w >= 80:
		nameW := w - 11 - 11 - 11 - 4 - 10 - 10
		if nameW < 8 {
			nameW = 8
		}
		cols = []tableCol{
			{Title: "NAME", Width: nameW},
			{Title: "SAVED", Width: 11, Right: true},
			{Title: "TARGET", Width: 11, Right: true},
			{Title: "LEFT", Width: 11, Right: true},
			{Title: "DONE", Width: 4, Right: true},
			{Title: "DUE", Width: 10},
		}
	case w >= 60:
		nameW := w - 10 - 10 - 4 - 6
		if nameW < 8 {
			nameW = 8
		}
		cols = []tableCol{
			{Title: "NAME", Width: nameW},
			{Title: "SAVED", Width: 10, Right: true},
			{Title: "TARGET", Width: 10, Right: true},
			{Title: "DONE", Width: 4, Right: true},
		}
	default:
		nameW := w - 9 - 9 - 4
		if nameW < 8 {
			nameW = 8
		}
		cols = []tableCol{
			{Title: "NAME", Width: nameW},
			{Title: "SAVED", Width: 9, Right: true},
			{Title: "TARGET", Width: 9, Right: true},
		}
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.goals) == 0 {
		b.WriteString("\n" + styleMuted.Render("No goals. Press n to add one, e.g. Trip 2000."))
		return fitLines(b.String(), h)
	}
	for i := m.offset; i < len(m.goals) && i < m.offset+rows; i++ {
		g := m.goals[i]
		pct := "-"
		st := styleMuted
		if g.Target > 0 {
			p := float64(g.Saved) / float64(g.Target) * 100
			pct = fmt.Sprintf("%.0f%%", p)
			if p >= 100 {
				st = styleGood
			}
		}
		var cells []string
		switch len(cols) {
		case 6:
			cells = []string{
				g.Name, money.Format(g.Saved, m.sym), money.Format(g.Target, m.sym),
				money.Format(g.Remaining(), m.sym), pct, displayOr(g.DueDate, "-"),
			}
		case 4:
			cells = []string{g.Name, money.Format(g.Saved, m.sym), money.Format(g.Target, m.sym), pct}
		default:
			cells = []string{g.Name, money.Format(g.Saved, m.sym), money.Format(g.Target, m.sym)}
		}
		b.WriteString(tableRow(cells, cols, w, i == m.cursor, len(cols)-2, st) + "\n")
	}
	if len(m.goals) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.goals)), len(m.goals))))
	}
	return fitLines(b.String(), h)
}

func (m *goalsModel) specs(g *model.Goal) []fieldSpec {
	specs := []fieldSpec{
		{Label: "Name", Placeholder: "Trip"},
		{Label: "Target", Placeholder: "2000", Validate: positiveAmount},
		{Label: "Saved", Value: "0", Validate: anyAmount},
		{Label: "Due date (optional)", Placeholder: "2027-06-01", Validate: optionalDate},
		{Label: "Notes"},
	}
	if g != nil {
		specs[0].Value = g.Name
		specs[1].Value = amountString(g.Target)
		specs[2].Value = amountString(g.Saved)
		specs[3].Value = g.DueDate
		specs[4].Value = g.Notes
	}
	return specs
}

func (m *goalsModel) parseGoal(v []string) (model.Goal, error) {
	var g model.Goal
	name := strings.TrimSpace(v[0])
	if name == "" {
		return g, fmt.Errorf("name is required")
	}
	target, err := money.Parse(v[1])
	if err != nil {
		return g, err
	}
	if target <= 0 {
		return g, fmt.Errorf("target must be greater than zero")
	}
	saved, err := money.Parse(v[2])
	if err != nil {
		return g, err
	}
	due := ""
	if strings.TrimSpace(v[3]) != "" {
		due, err = normalizeDate(v[3])
		if err != nil {
			return g, err
		}
	}
	return model.Goal{
		Name: name, Target: target, Saved: saved, DueDate: due, Notes: strings.TrimSpace(v[4]),
	}, nil
}

func (m *goalsModel) goalForm(g *model.Goal) *formModel {
	title := "New savings goal"
	var old model.Goal
	if g != nil {
		title = "Edit goal · " + g.Name
		old = *g
	}
	f := newForm(title, m.specs(g), func(v []string) (string, error) {
		ng, err := m.parseGoal(v)
		if err != nil {
			return "", err
		}
		if g != nil {
			ng.ID = g.ID
			if err := m.store.UpdateGoal(ng); err != nil {
				return "", err
			}
			return "Goal updated", nil
		}
		if _, err := m.store.AddGoal(ng.Name, ng.Target, ng.Saved, ng.DueDate, ng.Notes); err != nil {
			return "", err
		}
		return "Goal added", nil
	})
	if g != nil {
		f.undo = func() (string, error) {
			if err := m.store.UpdateGoal(old); err != nil {
				return "", err
			}
			return "Goal restored", nil
		}
	}
	return f
}

func (m *goalsModel) contributeForm() *formModel {
	g := m.goals[m.cursor]
	specs := []fieldSpec{
		{Label: "Amount to save (negative withdraws)", Placeholder: "150", Validate: anyAmount},
	}
	var contributed int64
	f := newForm(fmt.Sprintf("Contribute to %s", g.Name), specs, func(v []string) (string, error) {
		amount, err := money.Parse(v[0])
		if err != nil {
			return "", err
		}
		if err := m.store.ContributeGoal(g.ID, amount); err != nil {
			return "", err
		}
		contributed = amount
		return "Goal updated", nil
	})
	f.undo = func() (string, error) {
		if contributed == 0 {
			return "Goal updated", nil
		}
		if err := m.store.ContributeGoal(g.ID, -contributed); err != nil {
			return "", err
		}
		return "Contribution undone", nil
	}
	return f
}

func (m *goalsModel) deleteForm() *formModel {
	g := m.goals[m.cursor]
	f := newConfirm(fmt.Sprintf("Delete goal %q (%s saved)?", g.Name, money.Format(g.Saved, m.sym)),
		func() (string, error) {
			if err := m.store.DeleteGoal(g.ID); err != nil {
				return "", err
			}
			return "Goal deleted", nil
		})
	f.undo = func() (string, error) {
		if _, err := m.store.AddGoal(g.Name, g.Target, g.Saved, g.DueDate, g.Notes); err != nil {
			return "", err
		}
		return "Goal restored", nil
	}
	return f
}
