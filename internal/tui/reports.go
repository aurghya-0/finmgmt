package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/aurghya-0/finmgmt/internal/chart"
	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/pdfreport"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type reportsModel struct {
	store       *store.Store
	sym         string
	month       string
	summary     model.MonthSummary
	assets      int64
	liabilities int64
	expense     []model.CategoryTotal
	income      []model.CategoryTotal
	trend       []model.MonthSummary
	top         []model.Transaction
}

func newReports(s *store.Store) reportsModel {
	m := reportsModel{store: s, month: clock().Format("2006-01")}
	m.refresh()
	return m
}

func (m *reportsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	m.summary, _ = m.store.MonthSummary(m.month)
	m.assets, m.liabilities, _ = m.store.NetWorthTotalsAt(monthEndDate(m.month))
	m.expense, _ = m.store.CategoryBreakdown(m.month, "out")
	m.income, _ = m.store.CategoryBreakdown(m.month, "in")
	m.trend, _ = m.store.MonthlyTotals(6, m.month)

	txs, _ := m.store.Transactions(store.TransactionFilter{Month: m.month})
	top := make([]model.Transaction, 0, len(txs))
	for _, t := range txs {
		if t.Direction == "out" {
			top = append(top, t)
		}
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Amount > top[j].Amount })
	if len(top) > 6 {
		top = top[:6]
	}
	m.top = top
}

func (m *reportsModel) update(msg tea.KeyMsg, h int) updateResult {
	switch msg.String() {
	case "[", "left":
		m.month = shiftMonth(m.month, -1)
		m.refresh()
		return updateResult{status: monthName(m.month)}
	case "]", "right":
		m.month = shiftMonth(m.month, 1)
		m.refresh()
		return updateResult{status: monthName(m.month)}
	case "p":
		dir, err := config.DataDir()
		if err != nil {
			return updateResult{status: err.Error(), isErr: true}
		}
		path := filepath.Join(dir, "reports", "finmgmt-"+m.month+".pdf")
		if err := pdfreport.Write(m.store, m.month, path); err != nil {
			return updateResult{status: err.Error(), isErr: true}
		}
		return updateResult{status: "Saved " + path}
	}
	return updateResult{}
}

func (m *reportsModel) categoryLines(b *strings.Builder, title string, items []model.CategoryTotal, w int, st lipgloss.Style) {
	if len(items) == 0 {
		return
	}
	b.WriteString("\n" + styleLabel.Render(title) + "\n")
	var maxTotal int64
	for _, c := range items {
		if c.Total > maxTotal {
			maxTotal = c.Total
		}
	}
	barW := w - 16 - 13
	if barW < 8 {
		barW = 8
	}
	if barW > 40 {
		barW = 40
	}
	for _, c := range items {
		fmt.Fprintf(b, "%s %s %s\n",
			pad(truncate(c.Category, 16), 16),
			padLeft(money.Format(c.Total, m.sym), 12),
			st.Render(bar(c.Total, maxTotal, barW)))
	}
}

func (m *reportsModel) view(w, h int) string {
	var b strings.Builder
	b.WriteString(styleTitle.Render("Report"))
	b.WriteString("  " + styleMuted.Render(monthName(m.month)))
	b.WriteString("\n\n")

	b.WriteString(renderCards([]cardData{
		{"INCOME", money.Format(m.summary.Income, m.sym), styleGood},
		{"EXPENSES", money.Format(m.summary.Expense, m.sym), styleBad},
		{"NET", signedMoney(m.summary.Net(), m.sym), netStyle(m.summary.Net())},
	}, w))
	b.WriteString("\n")
	netWorth := m.assets - m.liabilities
	b.WriteString(renderCards([]cardData{
		{"NET WORTH", money.Format(netWorth, m.sym), netStyle(netWorth)},
		{"ASSETS", money.Format(m.assets, m.sym), styleGood},
		{"LIABILITIES", money.Format(m.liabilities, m.sym), styleBad},
	}, w))
	b.WriteString("\n")

	m.categoryLines(&b, "Expenses by category", m.expense, w, styleBad)
	m.categoryLines(&b, "Income by category", m.income, w, styleGood)

	if len(m.top) > 0 {
		b.WriteString("\n" + styleLabel.Render("Top expenses") + "\n")
		descW := w - 10 - 12 - 4
		if descW < 8 {
			descW = 8
		}
		cols := []tableCol{
			{Title: "DATE", Width: 10},
			{Title: "DESCRIPTION", Width: descW},
			{Title: "AMOUNT", Width: 12, Right: true},
		}
		b.WriteString(tableHeader(cols, w) + "\n")
		for _, t := range m.top {
			desc := t.Description
			if desc == "" {
				desc = t.CategoryName
			}
			rowSym := m.sym
			if t.Currency != "" {
				rowSym = money.Symbol(t.Currency)
			}
			b.WriteString(tableRow([]string{
				t.Date, desc, money.Format(t.Amount, rowSym),
			}, cols, w, false, 2, styleBad) + "\n")
		}
	}

	if len(m.trend) > 0 {
		b.WriteString("\n" + styleLabel.Render("6-month trend") + "\n")
		hasBars := w >= 64
		monthW, numW := 8, 12
		barW := 0
		if hasBars {
			barW = w - monthW - 3*numW - 8 - 2
			if barW < 5 {
				barW, hasBars = 0, false
			}
			if barW > 24 {
				barW = 24
			}
		}
		cols := []tableCol{
			{Title: "MONTH", Width: monthW},
			{Title: "INCOME", Width: numW, Right: true},
			{Title: "EXPENSES", Width: numW, Right: true},
			{Title: "NET", Width: numW, Right: true},
		}
		if hasBars {
			cols = append(cols, tableCol{Title: "", Width: barW})
		}
		b.WriteString(tableHeader(cols, w) + "\n")
		var maxAbs int64 = 1
		nets := make([]int64, 0, len(m.trend))
		for _, t := range m.trend {
			nets = append(nets, t.Net())
			if v := abs64(t.Net()); v > maxAbs {
				maxAbs = v
			}
		}
		for _, t := range m.trend {
			net := t.Net()
			cells := []string{
				t.Month,
				money.Format(t.Income, m.sym),
				money.Format(t.Expense, m.sym),
				signedMoney(net, m.sym),
			}
			if hasBars {
				cells = append(cells, bar(net, maxAbs, barW))
			}
			b.WriteString(tableRow(cells, cols, w, false, 3, netStyle(net)) + "\n")
		}
		b.WriteString("  " + styleMuted.Render("net trend") + "  " + chart.Sparkline(nets) + "\n")
	}
	return fitLines(b.String(), h)
}
