package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/aurghya-0/finmgmt/internal/model"
)

// seedReportData fills January 2027 with a mix of income and spending plus
// five earlier months for the trend charts.
func seedReportData(t *testing.T, a *App) {
	t.Helper()
	acc, err := a.store.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	savingsID, err := a.store.AddAccount("Savings", "savings", 0)
	if err != nil {
		t.Fatal(err)
	}
	cat := func(name string) *int64 {
		c, err := a.store.CategoryByName(name)
		if err != nil {
			t.Fatalf("category %s: %v", name, err)
		}
		return &c.ID
	}
	add := func(catName string, amount int64, dir, desc, date string) {
		t.Helper()
		if _, err := a.store.AddTransaction(model.NewTransaction{
			AccountID: acc.ID, CategoryID: cat(catName), Amount: amount,
			Direction: dir, Description: desc, Date: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// January 2027: income $3,650.00, expenses $1,635.83.
	add("Salary", 3000_00, "in", "Salary", "2027-01-01")
	add("Other Income", 650_00, "in", "Freelance", "2027-01-18")
	add("Housing", 1200_00, "out", "Rent", "2027-01-02")
	add("Groceries", 128_45, "out", "Weekly groceries", "2027-01-05")
	add("Groceries", 86_20, "out", "Groceries", "2027-01-20")
	add("Dining", 64_30, "out", "Dinner out", "2027-01-14")
	add("Dining", 12_00, "out", "Coffee", "2027-01-14")
	add("Utilities", 59_99, "out", "Internet", "2027-01-08")
	add("Transport", 45_60, "out", "Fuel", "2027-01-10")
	add("Health", 23_80, "out", "Pharmacy", "2027-01-19")
	add("Subscriptions", 15_49, "out", "Netflix", "2027-01-15")
	// A transfer is not spending and must stay out of the charts.
	if _, err := a.store.AddTransfer(acc.ID, savingsID, 500_00, "2027-01-16", "Monthly savings"); err != nil {
		t.Fatal(err)
	}
	// Earlier months for the 6-month trend.
	for i, month := range []string{"2026-08", "2026-09", "2026-10", "2026-11", "2026-12"} {
		add("Salary", int64(2800_00+i*100_00), "in", "Salary", month+"-01")
		add("Housing", int64(1300_00+i*50_00), "out", "Rent", month+"-02")
	}
	a.reports.month = "2027-01"
	a.reports.refresh()
}

func TestReportChartsRender(t *testing.T) {
	a := testApp(t)
	seedReportData(t, &a)
	m, _ := a.Update(tea.WindowSizeMsg{Width: 110, Height: 44})
	a = m.(App)
	a = send(t, a, "5")
	out := ansi.Strip(a.View())

	for _, want := range []string{
		"Report  January 2027",
		"INCOME", "EXPENSES", "NET", "SAVINGS RATE", "55%",
		"NET WORTH", "ASSETS", "LIABILITIES",
		"Cash flow · last 6 months", "income", "expenses",
		"avg income", "avg expenses", "avg net", "net trend", "net worth",
		"AUG SEP OCT NOV DEC JAN",
		"Expenses by category", "total $1,635.83",
		"Income by category", "total $3,650.00",
		"Housing", "73%", "Salary",
		"Daily spending", "Mo Tu We Th Fr Sa Su", "less ░ ▒ ▓ █ more",
		"avg/active", "$204.47", "peak day", "Jan 2 · $1,200.00", "no-spend days 23",
		"Top expenses", "Weekly groceries",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report view missing %q\n%s", want, out)
		}
	}
	// Heatmap glyphs: peak day, light spending days and quiet days.
	for _, glyph := range []string{"██", "░░", "··"} {
		if !strings.Contains(out, glyph) {
			t.Errorf("daily heatmap missing glyph %q", glyph)
		}
	}

	// Transfers are excluded from top expenses and daily spending.
	if len(a.reports.top) == 0 || a.reports.top[0].Description != "Rent" {
		t.Fatalf("top expenses = %+v, want Rent first", a.reports.top)
	}
	for _, tx := range a.reports.top {
		if tx.TransferGroup != "" || tx.Description == "Monthly savings" {
			t.Errorf("top expenses should exclude transfers, got %+v", tx)
		}
	}
	if a.reports.dailyTotal != 1635_83 {
		t.Errorf("daily total = %d, want 163583 (transfers excluded)", a.reports.dailyTotal)
	}
	if len(a.reports.worthTrend) != 6 {
		t.Errorf("worth trend points = %d, want 6", len(a.reports.worthTrend))
	}
}

func TestReportChartsFitTerminalWidths(t *testing.T) {
	for _, width := range []int{120, 110, 100, 90, 80, 76, 70, 60, 50, 40, 30} {
		a := testApp(t)
		seedReportData(t, &a)
		m, _ := a.Update(tea.WindowSizeMsg{Width: width, Height: 50})
		a = m.(App)
		a = send(t, a, "5")
		lines := strings.Split(a.View(), "\n")
		for i, line := range lines {
			if lw := ansi.StringWidth(line); lw > width {
				t.Errorf("width %d: line %d is %d cells wide: %q", width, i, lw, ansi.Strip(line))
			}
		}
		if !strings.Contains(ansi.Strip(a.View()), "Report") {
			t.Errorf("width %d: report title missing", width)
		}
	}
}

func TestReportEmptyMonth(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "5")
	out := ansi.Strip(a.View())
	for _, want := range []string{
		"Report", "INCOME", "EXPENSES", "SAVINGS RATE", "—",
		"NET WORTH", "ASSETS", "LIABILITIES",
		"Cash flow · last 6 months", "no cash flow in this period",
		"No transactions in " + monthName(a.reports.month) + " yet.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("empty report missing %q\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"Daily spending", "Top expenses", "Expenses by category"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("empty report should not show %q\n%s", unwanted, out)
		}
	}
}

func TestReportMonthNavigationRefreshesCharts(t *testing.T) {
	a := testApp(t)
	seedReportData(t, &a)
	a = send(t, a, "5")
	if !strings.Contains(ansi.Strip(a.View()), "total $1,635.83") {
		t.Fatal("January report should show January totals")
	}
	a = send(t, a, "left")
	if a.reports.month != "2026-12" {
		t.Fatalf("month after left = %q, want 2026-12", a.reports.month)
	}
	out := ansi.Strip(a.View())
	if !strings.Contains(out, "Report  December 2026") || !strings.Contains(out, "total $1,500.00") {
		t.Errorf("December report did not refresh totals:\n%s", out)
	}
	if strings.Contains(out, "January 2027") {
		t.Errorf("December report still shows January labels:\n%s", out)
	}
}

func TestMeter(t *testing.T) {
	plain := lipgloss.NewStyle()
	cases := []struct {
		value, max int64
		width      int
		fill       int
	}{
		{0, 100, 10, 0},
		{1, 1000, 10, 1},
		{50, 100, 10, 5},
		{100, 100, 10, 10},
		{200, 100, 10, 10},
	}
	for _, c := range cases {
		got := ansi.Strip(meter(c.value, c.max, c.width, plain))
		if ansi.StringWidth(got) != c.width {
			t.Errorf("meter(%d,%d) width = %d, want %d", c.value, c.max, ansi.StringWidth(got), c.width)
		}
		if n := strings.Count(got, "█"); n != c.fill {
			t.Errorf("meter(%d,%d) filled = %d, want %d (%q)", c.value, c.max, n, c.fill, got)
		}
		if n := strings.Count(got, "░"); n != c.width-c.fill {
			t.Errorf("meter(%d,%d) track = %d, want %d", c.value, c.max, n, c.width-c.fill)
		}
	}
	if got := meter(50, 100, 0, plain); got != "" {
		t.Errorf("zero-width meter = %q", got)
	}
}

func TestVBarEighthsAndCells(t *testing.T) {
	if got := vbarEighths(0, 100, 4); got != 0 {
		t.Errorf("zero value eighths = %d, want 0", got)
	}
	if got := vbarEighths(50, 100, 4); got != 16 {
		t.Errorf("half value eighths = %d, want 16", got)
	}
	if got := vbarEighths(1, 1000, 4); got != 1 {
		t.Errorf("tiny value eighths = %d, want 1", got)
	}
	if got := vbarEighths(200, 100, 2); got != 16 {
		t.Errorf("over-max eighths = %d, want 16", got)
	}
	if got := vbarEighths(50, 100, 0); got != 0 {
		t.Errorf("zero height eighths = %d, want 0", got)
	}

	st := lipgloss.NewStyle()
	if got := ansi.Strip(vbarCell(8, 0, 2, st)); got != " " {
		t.Errorf("8 eighths top cell = %q, want blank", got)
	}
	if got := ansi.Strip(vbarCell(8, 1, 2, st)); got != "█" {
		t.Errorf("8 eighths bottom cell = %q, want full block", got)
	}
	if got := ansi.Strip(vbarCell(9, 0, 2, st)); got != "▁" {
		t.Errorf("9 eighths top cell = %q, want ▁", got)
	}
}

func TestGroupedBars(t *testing.T) {
	st := lipgloss.NewStyle()
	labels := []string{"AUG", "SEP"}
	if w := groupedBarsWidth(labels, 2); w != 7 {
		t.Fatalf("groupedBarsWidth = %d, want 7", w)
	}
	lines := groupedBars(labels, []barSeries{{values: []int64{100, 50}, style: st}}, 2)
	if len(lines) != 3 {
		t.Fatalf("groupedBars returned %d lines, want 3", len(lines))
	}
	want := []string{"█      ", "█  █   ", "AUG SEP"}
	for i, w := range want {
		if got := ansi.Strip(lines[i]); got != w {
			t.Errorf("line %d = %q, want %q", i, got, w)
		}
	}

	months := []string{"AUG", "SEP", "OCT", "NOV", "DEC", "JAN"}
	if w := groupedBarsWidth(months, 2); w != 23 {
		t.Fatalf("6-month two-series width = %d, want 23", w)
	}
	lines = groupedBars(months, []barSeries{
		{values: []int64{100, 0, 0, 0, 0, 100}, style: st},
		{values: []int64{50, 0, 0, 0, 0, 0}, style: st},
	}, 2)
	if len(lines) != 3 {
		t.Fatalf("groupedBars returned %d lines, want 3", len(lines))
	}
	if got := ansi.Strip(lines[2]); got != "AUG SEP OCT NOV DEC JAN" {
		t.Errorf("label row = %q", got)
	}
	if got := strings.TrimRight(ansi.Strip(lines[0]), " "); got != "█"+strings.Repeat(" ", 19)+"█" {
		t.Errorf("top bar row = %q", got)
	}
	if got := strings.TrimRight(ansi.Strip(lines[1]), " "); got != "██"+strings.Repeat(" ", 18)+"█" {
		t.Errorf("bottom bar row = %q", got)
	}
	for i, line := range lines {
		if w := ansi.StringWidth(line); w != 23 {
			t.Errorf("line %d width = %d, want 23", i, w)
		}
	}

	if got := groupedBars(nil, []barSeries{{values: []int64{1}}}, 2); got != nil {
		t.Errorf("empty labels should return nil, got %v", got)
	}
}

func TestSavingsRateCard(t *testing.T) {
	cases := []struct {
		income, expense int64
		want            string
	}{
		{0, 0, "—"},
		{0, 100_00, "—"},
		{1000_00, 800_00, "20%"},
		{1000_00, 900_00, "10%"},
		{1000_00, 1500_00, "-50%"},
		{3650_00, 1635_83, "55%"},
	}
	for _, c := range cases {
		got, _ := savingsRateCard(model.MonthSummary{Income: c.income, Expense: c.expense})
		if got != c.want {
			t.Errorf("savingsRateCard(%d, %d) = %q, want %q", c.income, c.expense, got, c.want)
		}
	}
}

func TestRenderCardsFillWidth(t *testing.T) {
	cards := []cardData{
		{"A", "$1.00", styleGood},
		{"B", "$2.00", styleBad},
		{"C", "$3.00", styleLabel},
		{"D", "$4.00", styleLabel},
	}
	for _, width := range []int{89, 80, 79, 70} {
		lines := strings.Split(renderCards(cards, width), "\n")
		if len(lines) != 4 {
			t.Fatalf("width %d: expected 4 card lines, got %d", width, len(lines))
		}
		for i, line := range lines {
			if lw := ansi.StringWidth(line); lw != width {
				t.Errorf("width %d: card line %d is %d cells: %q", width, i, lw, ansi.Strip(line))
			}
		}
	}
	// Narrow widths wrap to two per row.
	lines := strings.Split(renderCards(cards[:3], 50), "\n")
	if len(lines) != 8 {
		t.Fatalf("narrow 3 cards: expected 8 lines (2 rows), got %d", len(lines))
	}
	for i, line := range lines {
		if lw := ansi.StringWidth(line); lw != 50 {
			t.Errorf("narrow card line %d is %d cells: %q", i, lw, ansi.Strip(line))
		}
	}
}
