package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type budgetsModel struct {
	store   *store.Store
	sym     string
	month   string
	budgets []model.Budget
	cursor  int
	offset  int
}

func newBudgets(s *store.Store) budgetsModel {
	m := budgetsModel{store: s, month: clock().Format("2006-01")}
	m.refresh()
	return m
}

func (m *budgetsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	budgets, err := m.store.Budgets(m.month)
	if err != nil {
		budgets = nil
	}
	m.budgets = budgets
	ensureVisible(&m.cursor, &m.offset, len(m.budgets), 1)
}

func (m *budgetsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.budgets)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "n":
		return updateResult{form: m.budgetForm(nil)}
	case "e":
		if len(m.budgets) > 0 {
			return updateResult{form: m.budgetForm(&m.budgets[m.cursor])}
		}
	case "d":
		if len(m.budgets) > 0 {
			return updateResult{form: m.deleteForm()}
		}
	case "[", "left":
		m.month = shiftMonth(m.month, -1)
		m.cursor, m.offset = 0, 0
		m.refresh()
		return updateResult{status: monthName(m.month)}
	case "]", "right":
		m.month = shiftMonth(m.month, 1)
		m.cursor, m.offset = 0, 0
		m.refresh()
		return updateResult{status: monthName(m.month)}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.budgets), rows)
	return updateResult{}
}

func (m *budgetsModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var totalBudget, totalSpent int64
	for _, b := range m.budgets {
		totalBudget += b.Amount
		totalSpent += b.Spent
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Budgets"))
	b.WriteString("  " + styleMuted.Render(monthName(m.month)))
	if len(m.budgets) > 0 {
		b.WriteString("  " + styleMuted.Render(fmt.Sprintf("spent %s of %s",
			money.Format(totalSpent, m.sym), money.Format(totalBudget, m.sym))))
	}
	b.WriteString("\n\n")

	wide := w >= 72
	var cols []tableCol
	if wide {
		catW := w - 11 - 11 - 11 - 4 - 12 - 10
		if catW < 8 {
			catW = 8
		}
		cols = []tableCol{
			{Title: "CATEGORY", Width: catW},
			{Title: "BUDGET", Width: 11, Right: true},
			{Title: "SPENT", Width: 11, Right: true},
			{Title: "LEFT", Width: 11, Right: true},
			{Title: "USED", Width: 4, Right: true},
			{Title: "PROGRESS", Width: 12},
		}
	} else {
		catW := w - 10 - 10 - 4 - 6
		if catW < 8 {
			catW = 8
		}
		cols = []tableCol{
			{Title: "CATEGORY", Width: catW},
			{Title: "BUDGET", Width: 10, Right: true},
			{Title: "SPENT", Width: 10, Right: true},
			{Title: "USED", Width: 4, Right: true},
		}
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.budgets) == 0 {
		b.WriteString("\n" + styleMuted.Render("No budgets. Press n to set one, e.g. Groceries 400."))
		return fitLines(b.String(), h)
	}
	usedIdx := len(cols) - 1
	if wide {
		usedIdx = 4
	}
	for i := m.offset; i < len(m.budgets) && i < m.offset+rows; i++ {
		bud := m.budgets[i]
		used := "-"
		pctStyle := styleGood
		if bud.Available() > 0 {
			pct := float64(bud.Spent) / float64(bud.Available()) * 100
			used = fmt.Sprintf("%.0f%%", pct)
			switch {
			case pct > 100:
				pctStyle = styleBad
			case pct >= 80:
				pctStyle = styleWarn
			}
		}
		label := bud.Category
		if marker := budgetMarker(bud); marker != "" {
			label += " " + marker
		}
		cells := []string{
			label, money.Format(bud.Available(), m.sym), money.Format(bud.Spent, m.sym),
			money.Format(bud.Remaining(), m.sym), used, bar(bud.Spent, bud.Available(), 12),
		}
		if !wide {
			cells = []string{
				label, money.Format(bud.Available(), m.sym), money.Format(bud.Spent, m.sym), used,
			}
		}
		b.WriteString(tableRow(cells, cols, w, i == m.cursor, usedIdx, pctStyle) + "\n")
	}
	if len(m.budgets) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.budgets)), len(m.budgets))))
	}
	return fitLines(b.String(), h)
}

// budgetMarker is a compact indicator of non-default period/rollover settings.
func budgetMarker(b model.Budget) string {
	short := map[string]string{"monthly": "m", "quarterly": "q", "yearly": "y"}[b.Period]
	if short == "" {
		short = "m"
	}
	if b.Rollover {
		return "[" + short + "+]"
	}
	if b.Period != "" && b.Period != "monthly" {
		return "[" + short + "]"
	}
	return ""
}

func (m *budgetsModel) budgetForm(b *model.Budget) *formModel {
	specs := []fieldSpec{
		{Label: "Category", Options: m.store.CategoryNames()},
		{Label: "Budget amount", Placeholder: "400", Validate: nonNegativeAmount},
		{Label: "Period", Options: store.ValidBudgetPeriods, Value: "monthly"},
		{Label: "Rollover", Options: []string{"no", "yes"}, Value: "no"},
	}
	title := "New budget"
	var oldCategoryID, oldAmount, savedCategoryID int64
	oldPeriod, oldRollover := "monthly", false
	if b != nil {
		title = "Edit budget · " + b.Category
		oldCategoryID, oldAmount = b.CategoryID, b.Amount
		oldPeriod, oldRollover = b.Period, b.Rollover
		specs[0].Value = b.Category
		specs[1].Value = amountString(b.Amount)
		specs[2].Value = b.Period
		if b.Rollover {
			specs[3].Value = "yes"
		}
	}
	f := newForm(title, specs, func(v []string) (string, error) {
		cat, err := m.store.CategoryByName(strings.TrimSpace(v[0]))
		if err != nil {
			return "", fmt.Errorf("unknown category %q", v[0])
		}
		amount, err := money.Parse(v[1])
		if err != nil {
			return "", err
		}
		if amount < 0 {
			return "", fmt.Errorf("budget must not be negative")
		}
		period := strings.ToLower(strings.TrimSpace(v[2]))
		if !store.ValidBudgetPeriod(period) {
			return "", fmt.Errorf("period must be one of %v", store.ValidBudgetPeriods)
		}
		rollover := strings.EqualFold(strings.TrimSpace(v[3]), "yes")
		if oldCategoryID != 0 && oldCategoryID != cat.ID {
			if err := m.store.DeleteBudget(oldCategoryID); err != nil {
				return "", err
			}
		}
		if err := m.store.SetBudgetWith(cat.ID, amount, period, rollover); err != nil {
			return "", err
		}
		savedCategoryID = cat.ID
		return "Budget saved", nil
	})
	if b != nil {
		f.undo = func() (string, error) {
			if savedCategoryID != 0 && savedCategoryID != oldCategoryID {
				if err := m.store.DeleteBudget(savedCategoryID); err != nil {
					return "", err
				}
			}
			if err := m.store.SetBudgetWith(oldCategoryID, oldAmount, oldPeriod, oldRollover); err != nil {
				return "", err
			}
			return "Budget restored", nil
		}
	}
	return f
}

func (m *budgetsModel) deleteForm() *formModel {
	bud := m.budgets[m.cursor]
	f := newConfirm(fmt.Sprintf("Delete the budget for %s (%s)?",
		bud.Category, money.Format(bud.Amount, m.sym)), func() (string, error) {
		if err := m.store.DeleteBudget(bud.CategoryID); err != nil {
			return "", err
		}
		return "Budget deleted", nil
	})
	f.undo = func() (string, error) {
		if err := m.store.SetBudgetWith(bud.CategoryID, bud.Amount, bud.Period, bud.Rollover); err != nil {
			return "", err
		}
		return "Budget restored", nil
	}
	return f
}
