package tui

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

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

	daily      []int64 // spending per day of the month (index 0 = day 1)
	dailyTotal int64
	worthTrend []int64 // net worth at the end of each trend month
	txCount    int     // transactions in the selected month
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

	m.worthTrend = nil
	if hist, err := m.store.NetWorthHistory(m.month, 6); err == nil {
		for _, p := range hist {
			m.worthTrend = append(m.worthTrend, p.Worth)
		}
	}

	txs, _ := m.store.Transactions(store.TransactionFilter{Month: m.month})
	m.txCount = len(txs)
	top := make([]model.Transaction, 0, len(txs))
	for _, t := range txs {
		if t.Direction == "out" && t.TransferGroup == "" {
			top = append(top, t)
		}
	}
	sort.Slice(top, func(i, j int) bool { return top[i].Amount > top[j].Amount })
	if len(top) > 6 {
		top = top[:6]
	}
	m.top = top

	// Daily spending for the heatmap: outgoing, non-transfer transactions
	// converted to the display currency.
	m.daily, m.dailyTotal = nil, 0
	if t, err := time.Parse("2006-01", m.month); err == nil {
		days := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
		daily := make([]int64, days)
		display := m.store.DisplayCurrency()
		for _, tx := range txs {
			if tx.Direction != "out" || tx.TransferGroup != "" || len(tx.Date) < 10 {
				continue
			}
			day, derr := strconv.Atoi(tx.Date[8:10])
			if derr != nil || day < 1 || day > days {
				continue
			}
			converted, _, cerr := m.store.ConvertCents(tx.Amount, tx.Currency, display, tx.Date)
			if cerr != nil {
				converted = tx.Amount
			}
			daily[day-1] += converted
			m.dailyTotal += converted
		}
		m.daily = daily
	}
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

// savingsRateCard returns the savings-rate card value and style.
func savingsRateCard(sum model.MonthSummary) (string, lipgloss.Style) {
	if sum.Income <= 0 {
		return "—", styleMuted
	}
	rate := int(math.Round(float64(sum.Net()) * 100 / float64(sum.Income)))
	label := fmt.Sprintf("%d%%", rate)
	switch {
	case rate < 0:
		return label, styleBad
	case rate >= 20:
		return label, styleGood
	default:
		return label, styleWarn
	}
}

// cashFlowLines renders the 6-month income vs expenses column chart with a
// stats panel (averages, net sparkline, net-worth sparkline).
func (m *reportsModel) cashFlowLines(w int) []string {
	n := len(m.trend)
	if n == 0 {
		return nil
	}
	labels := make([]string, n)
	incomes := make([]int64, n)
	expenses := make([]int64, n)
	nets := make([]int64, n)
	var totalIn, totalOut int64
	for i, t := range m.trend {
		labels[i] = shortMonth(t.Month)
		incomes[i] = t.Income
		expenses[i] = t.Expense
		nets[i] = t.Net()
		totalIn += t.Income
		totalOut += t.Expense
	}

	legend := styleGood.Render("█") + " " + styleMuted.Render("income") + "  " +
		styleBad.Render("█") + " " + styleMuted.Render("expenses")
	lines := []string{joinLeftRight(styleLabel.Render("Cash flow")+styleMuted.Render(" · last 6 months"), legend, w)}
	if totalIn == 0 && totalOut == 0 {
		return append(lines, styleMuted.Render("  no cash flow in this period"))
	}

	series := []barSeries{
		{values: incomes, style: styleGood},
		{values: expenses, style: styleBad},
	}
	const chartH = 5
	chartLines := groupedBars(labels, series, chartH)
	chartW := groupedBarsWidth(labels, len(series))
	for i := range chartLines {
		chartLines[i] = fitWidth(chartLines[i], chartW)
	}

	const labelW = 13
	avgNet := (totalIn - totalOut) / int64(n)
	stats := []string{
		statLine("avg income", money.Format(totalIn/int64(n), m.sym), labelW, styleGood),
		statLine("avg expenses", money.Format(totalOut/int64(n), m.sym), labelW, styleBad),
		statLine("avg net", signedMoney(avgNet, m.sym), labelW, netStyle(avgNet)),
		statLine("net trend", chart.Sparkline(nets), labelW, styleAccentLabel),
	}
	if len(m.worthTrend) > 1 {
		delta := m.worthTrend[len(m.worthTrend)-1] - m.worthTrend[0]
		stats = append(stats, statLine("net worth",
			chart.Sparkline(m.worthTrend)+"  "+signedMoney(delta, m.sym), labelW, netStyle(delta)))
	}
	statsW := 0
	for _, s := range stats {
		if lw := lipgloss.Width(s); lw > statsW {
			statsW = lw
		}
	}

	switch {
	case w < chartW:
		// Too narrow for columns: show the stats alone.
		lines = append(lines, stats...)
	case w >= chartW+3+statsW:
		lines = append(lines, sideBySide(chartLines, stats, chartW, 3)...)
	default:
		lines = append(lines, chartLines...)
		lines = append(lines, stats...)
	}
	for i := range lines {
		lines[i] = fitWidth(lines[i], w)
	}
	return lines
}

// categoryBlock renders one category bar chart column: title and total on the
// header line, then rows of name, amount, share and a meter.
func (m *reportsModel) categoryBlock(title string, items []model.CategoryTotal, width int, fill lipgloss.Style, maxRows int) []string {
	if len(items) == 0 {
		return nil
	}
	var total int64
	for _, c := range items {
		total += c.Total
	}
	maxTotal := items[0].Total
	lines := []string{joinLeftRight(styleLabel.Render(title), styleMuted.Render("total "+money.Format(total, m.sym)), width)}

	nameW, amtW, pctW := 12, 11, 4
	if width < 40 {
		nameW = 8
	}
	barW := width - nameW - amtW - pctW - 3
	showBar := barW >= 5
	if !showBar {
		pctW, barW = 0, 0
	}

	shown := items
	more := 0
	var rest int64
	if maxRows > 0 && len(shown) > maxRows {
		more = len(shown) - maxRows
		for _, c := range shown[maxRows:] {
			rest += c.Total
		}
		shown = shown[:maxRows]
	}
	for _, c := range shown {
		row := pad(truncate(c.Category, nameW), nameW) + " " +
			padLeft(truncate(money.Format(c.Total, m.sym), amtW), amtW)
		if showBar {
			pct := 0
			if total > 0 {
				pct = int(math.Round(float64(c.Total) * 100 / float64(total)))
			}
			row += " " + padLeft(fmt.Sprintf("%d%%", pct), pctW) + " " + meter(c.Total, maxTotal, barW, fill)
		}
		lines = append(lines, row)
	}
	if more > 0 {
		lines = append(lines, styleMuted.Render(fmt.Sprintf("+%d more · %s", more, money.Format(rest, m.sym))))
	}
	return lines
}

// categoriesSection lays the expense and income category charts side by side
// on wide terminals and stacks them otherwise.
func (m *reportsModel) categoriesSection(w int) []string {
	if len(m.expense) == 0 && len(m.income) == 0 {
		return nil
	}
	const colGap = 3
	if w >= 76 {
		leftW := (w - colGap) / 2
		rightW := w - leftW - colGap
		left := m.categoryBlock("Expenses by category", m.expense, leftW, styleBad, 5)
		right := m.categoryBlock("Income by category", m.income, rightW, styleGood, 5)
		switch {
		case len(left) == 0:
			return right
		case len(right) == 0:
			return left
		}
		return sideBySide(left, right, leftW, colGap)
	}
	var lines []string
	if len(m.expense) > 0 {
		lines = append(lines, m.categoryBlock("Expenses by category", m.expense, w, styleBad, 6)...)
	}
	if len(m.income) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, m.categoryBlock("Income by category", m.income, w, styleGood, 6)...)
	}
	return lines
}

// dailyBlock renders the daily-spending heatmap calendar with summary stats.
func (m *reportsModel) dailyBlock(width int) []string {
	if len(m.daily) == 0 || m.txCount == 0 {
		return nil
	}
	t, err := time.Parse("2006-01", m.month)
	if err != nil {
		return nil
	}
	days := len(m.daily)
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	lead := (int(first.Weekday()) + 6) % 7 // weeks start on Monday

	var maxDay int64
	active, quiet, peakIdx := 0, 0, 0
	for i, v := range m.daily {
		if v > 0 {
			active++
		} else {
			quiet++
		}
		if v > maxDay {
			maxDay, peakIdx = v, i
		}
	}

	lines := []string{
		joinLeftRight(styleLabel.Render("Daily spending"), styleMuted.Render(monthName(m.month)), width),
		styleMuted.Render("Mo Tu We Th Fr Sa Su"),
	}
	weeks := (lead + days + 6) / 7
	for wk := 0; wk < weeks; wk++ {
		parts := make([]string, 0, 7)
		for d := 0; d < 7; d++ {
			idx := wk*7 + d - lead
			if idx < 0 || idx >= days {
				parts = append(parts, "  ")
				continue
			}
			v := m.daily[idx]
			if v <= 0 {
				parts = append(parts, styleTrack.Render("··"))
				continue
			}
			level := 4
			if maxDay > 0 {
				level = int(math.Ceil(float64(v) / float64(maxDay) * 4))
			}
			level = min(max(level, 1), 4)
			parts = append(parts, heatStyle(level).Render(heatCells[level-1]))
		}
		lines = append(lines, fitWidth(strings.Join(parts, " "), width))
	}

	legend := styleMuted.Render("less ") + styleHeat1.Render("░") + " " +
		styleHeat2.Render("▒") + " " + styleHeat3.Render("▓") + " " +
		styleHeat4.Render("█") + styleMuted.Render(" more")
	lines = append(lines, legend)

	const labelW = 13
	avg := int64(0)
	if active > 0 {
		avg = m.dailyTotal / int64(active)
	}
	lines = append(lines, statLine("avg/active", money.Format(avg, m.sym), labelW, styleLabel))
	if maxDay > 0 {
		peak := fmt.Sprintf("%s %d · %s", t.Format("Jan"), peakIdx+1, money.Format(maxDay, m.sym))
		lines = append(lines, statLine("peak day", peak, labelW, styleBad))
	}
	lines = append(lines, statLine("no-spend days", strconv.Itoa(quiet), labelW, styleGood))
	for i := range lines {
		lines[i] = fitWidth(lines[i], width)
	}
	return lines
}

// topExpensesBlock renders the largest expenses of the month as a compact
// table.
func (m *reportsModel) topExpensesBlock(width int) []string {
	if len(m.top) == 0 {
		return nil
	}
	title := joinLeftRight(styleLabel.Render("Top expenses"), styleMuted.Render(fmt.Sprintf("top %d", len(m.top))), width)
	descW := width - 10 - 12 - 4
	if descW < 8 {
		descW = 8
	}
	cols := []tableCol{
		{Title: "DATE", Width: 10},
		{Title: "DESCRIPTION", Width: descW},
		{Title: "AMOUNT", Width: 12, Right: true},
	}
	lines := []string{title, tableHeader(cols, width)}
	for _, t := range m.top {
		desc := t.Description
		if desc == "" {
			desc = t.CategoryName
		}
		if desc == "" {
			desc = "-"
		}
		rowSym := m.sym
		if t.Currency != "" {
			rowSym = money.Symbol(t.Currency)
		}
		lines = append(lines, tableRow([]string{
			t.Date, desc, money.Format(t.Amount, rowSym),
		}, cols, width, false, 2, styleBad))
	}
	return lines
}

// activitySection pairs the daily-spending heatmap with the top-expenses
// table on wide terminals, stacking them otherwise.
func (m *reportsModel) activitySection(w int) []string {
	const calW = 32
	if w >= calW+3+34 {
		left := m.dailyBlock(calW)
		right := m.topExpensesBlock(w - calW - 3)
		switch {
		case len(left) == 0:
			return right
		case len(right) == 0:
			return left
		}
		return sideBySide(left, right, calW, 3)
	}
	var lines []string
	if d := m.dailyBlock(w); len(d) > 0 {
		lines = append(lines, d...)
	}
	if t := m.topExpensesBlock(w); len(t) > 0 {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, t...)
	}
	return lines
}

func (m *reportsModel) view(w, h int) string {
	var b strings.Builder
	b.WriteString(styleTitle.Render("Report"))
	b.WriteString("  " + styleMuted.Render(monthName(m.month)))
	b.WriteString("\n\n")

	rateValue, rateStyle := savingsRateCard(m.summary)
	b.WriteString(renderCards([]cardData{
		{"INCOME", money.Format(m.summary.Income, m.sym), styleGood},
		{"EXPENSES", money.Format(m.summary.Expense, m.sym), styleBad},
		{"NET", signedMoney(m.summary.Net(), m.sym), netStyle(m.summary.Net())},
		{"SAVINGS RATE", rateValue, rateStyle},
	}, w))
	b.WriteString("\n")
	netWorth := m.assets - m.liabilities
	b.WriteString(renderCards([]cardData{
		{"NET WORTH", money.Format(netWorth, m.sym), netStyle(netWorth)},
		{"ASSETS", money.Format(m.assets, m.sym), styleGood},
		{"LIABILITIES", money.Format(m.liabilities, m.sym), styleBad},
	}, w))
	b.WriteString("\n")

	if lines := m.cashFlowLines(w); len(lines) > 0 {
		b.WriteString("\n" + strings.Join(lines, "\n") + "\n")
	}
	if lines := m.categoriesSection(w); len(lines) > 0 {
		b.WriteString("\n" + strings.Join(lines, "\n") + "\n")
	}
	if lines := m.activitySection(w); len(lines) > 0 {
		b.WriteString("\n" + strings.Join(lines, "\n") + "\n")
	}
	if m.txCount == 0 && len(m.expense) == 0 && len(m.income) == 0 {
		b.WriteString("\n" + styleMuted.Render("No transactions in "+monthName(m.month)+" yet.") + "\n")
	}
	return fitLines(b.String(), h)
}
