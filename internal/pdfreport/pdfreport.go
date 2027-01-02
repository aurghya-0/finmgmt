// Package pdfreport renders finmgmt monthly reports as PDF documents.
package pdfreport

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// Report is the data behind one month's or one year's PDF report. Year is set
// for annual reports and Month is empty.
type Report struct {
	Month        string // YYYY-MM (monthly report)
	Year         string // YYYY (annual report)
	Currency     string // ISO code, e.g. USD
	Symbol       string // display symbol, e.g. $
	Generated    time.Time
	Summary      model.MonthSummary
	Assets       int64
	Liabilities  int64
	NetWorth     int64
	Expenses     []model.CategoryTotal
	Income       []model.CategoryTotal
	Budgets      []model.Budget
	Trend        []model.MonthSummary
	Transactions []model.Transaction
	Months       []model.MonthSummary // 12 months for annual reports
}

// Build collects everything the report for month needs from the store.
func Build(s *store.Store, month string, generated time.Time) (Report, error) {
	if _, err := time.Parse("2006-01", month); err != nil {
		return Report{}, fmt.Errorf("invalid month %q (use YYYY-MM)", month)
	}
	rep := Report{
		Month:     month,
		Currency:  s.Currency(),
		Symbol:    s.CurrencySymbol(),
		Generated: generated,
	}
	var err error
	if rep.Summary, err = s.MonthSummary(month); err != nil {
		return rep, err
	}
	if rep.Expenses, err = s.CategoryBreakdown(month, "out"); err != nil {
		return rep, err
	}
	if rep.Income, err = s.CategoryBreakdown(month, "in"); err != nil {
		return rep, err
	}
	if rep.Budgets, err = s.Budgets(month); err != nil {
		return rep, err
	}
	if rep.Trend, err = s.MonthlyTotals(6, month); err != nil {
		return rep, err
	}
	if rep.Assets, rep.Liabilities, err = s.NetWorthTotalsAt(monthEnd(month)); err != nil {
		return rep, err
	}
	rep.NetWorth = rep.Assets - rep.Liabilities
	if rep.Transactions, err = s.Transactions(store.TransactionFilter{Month: month}); err != nil {
		return rep, err
	}
	sort.SliceStable(rep.Transactions, func(i, j int) bool {
		a, b := rep.Transactions[i], rep.Transactions[j]
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		return a.ID < b.ID
	})
	return rep, nil
}

// normalizeYear validates YYYY and returns the canonical four-digit year.
func normalizeYear(year string) (string, error) {
	year = strings.TrimSpace(year)
	if len(year) != 4 {
		return "", fmt.Errorf("invalid year %q (use YYYY)", year)
	}
	n, err := strconv.Atoi(year)
	if err != nil || n < 1900 || n > 9999 {
		return "", fmt.Errorf("invalid year %q (use YYYY)", year)
	}
	return year, nil
}

// BuildYear collects everything the annual report for year needs from the
// store.
func BuildYear(s *store.Store, year string, generated time.Time) (Report, error) {
	year, err := normalizeYear(year)
	if err != nil {
		return Report{}, err
	}
	rep := Report{
		Year:      year,
		Currency:  s.Currency(),
		Symbol:    s.CurrencySymbol(),
		Generated: generated,
	}
	months, err := s.MonthlyTotals(12, year+"-12")
	if err != nil {
		return rep, err
	}
	rep.Months = months
	for _, m := range months {
		rep.Summary.Income += m.Income
		rep.Summary.Expense += m.Expense
	}
	if rep.Expenses, err = s.CategoryBreakdownYear(year, "out"); err != nil {
		return rep, err
	}
	if rep.Income, err = s.CategoryBreakdownYear(year, "in"); err != nil {
		return rep, err
	}
	if rep.Assets, rep.Liabilities, err = s.NetWorthTotalsAt(year + "-12-31"); err != nil {
		return rep, err
	}
	rep.NetWorth = rep.Assets - rep.Liabilities
	return rep, nil
}

// Render lays the report out and returns the PDF document.
func Render(rep Report) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(marginL, marginT, marginR)
	pdf.SetAutoPageBreak(true, marginB)
	pdf.SetTitle("finmgmt "+reportPeriodLabel(rep)+" report - "+reportPeriodName(rep), true)
	pdf.SetAuthor("finmgmt", false)
	pdf.SetCreator("finmgmt", false)
	pdf.SetCreationDate(rep.Generated)
	pdf.SetModificationDate(rep.Generated)
	pdf.SetCatalogSort(true)
	pdf.AliasNbPages("{nb}")

	r := &renderer{pdf: pdf, tr: pdf.UnicodeTranslatorFromDescriptor(""), rep: rep}
	pdf.SetHeaderFunc(r.header)
	pdf.SetFooterFunc(r.footer)
	pdf.AddPage()
	r.body()

	if err := pdf.Error(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Write renders month's report and saves it as a PDF at path, creating the
// parent directory if needed.
func Write(s *store.Store, month, path string) error {
	rep, err := Build(s, month, time.Now())
	if err != nil {
		return err
	}
	return writeReport(rep, path)
}

// WriteYear renders year's annual report and saves it as a PDF at path,
// creating the parent directory if needed.
func WriteYear(s *store.Store, year, path string) error {
	rep, err := BuildYear(s, year, time.Now())
	if err != nil {
		return err
	}
	return writeReport(rep, path)
}

func writeReport(rep Report, path string) error {
	data, err := Render(rep)
	if err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}

func monthEnd(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func reportPeriodLabel(rep Report) string {
	if rep.Year != "" {
		return "annual"
	}
	return "monthly"
}

func reportPeriodName(rep Report) string {
	if rep.Year != "" {
		return rep.Year
	}
	return monthName(rep.Month)
}

func monthName(month string) string { return formatMonth(month, "January 2006") }

func shortMonth(month string) string { return formatMonth(month, "Jan 2006") }

func formatMonth(month, layout string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format(layout)
}

func savingsRate(m model.MonthSummary) float64 {
	if m.Income <= 0 {
		return 0
	}
	return float64(m.Net()) / float64(m.Income) * 100
}

// signed formats an amount with a leading + when positive.
func signed(cents int64, symbol string) string {
	if cents > 0 {
		return "+" + money.Format(cents, symbol)
	}
	return money.Format(cents, symbol)
}

// ---------- layout ----------

const (
	pageW    = 210.0
	pageH    = 297.0
	marginL  = 16.0
	marginR  = 16.0
	marginT  = 24.0
	marginB  = 18.0
	contentW = pageW - marginL - marginR
)

type rgb struct{ r, g, b int }

var (
	ink       = rgb{31, 41, 55}
	muted     = rgb{107, 114, 128}
	accent    = rgb{190, 24, 93}
	good      = rgb{21, 128, 61}
	bad       = rgb{185, 28, 28}
	rule      = rgb{229, 231, 235}
	zebraFill = rgb{249, 250, 251}
	headFill  = rgb{243, 244, 246}
	goodTint  = rgb{240, 253, 244}
	badTint   = rgb{254, 242, 242}
)

type renderer struct {
	pdf *fpdf.Fpdf
	tr  func(string) string
	rep Report
}

func (r *renderer) text(s string) string {
	// The built-in PDF fonts use a Latin code page without the rupee sign.
	s = strings.ReplaceAll(s, "₹", "INR ")
	return r.tr(s)
}

func (r *renderer) font(style string, size float64) { r.pdf.SetFont("Helvetica", style, size) }
func (r *renderer) textColor(c rgb)                 { r.pdf.SetTextColor(c.r, c.g, c.b) }
func (r *renderer) fillColor(c rgb)                 { r.pdf.SetFillColor(c.r, c.g, c.b) }
func (r *renderer) drawColor(c rgb)                 { r.pdf.SetDrawColor(c.r, c.g, c.b) }

func (r *renderer) header() {
	p := r.pdf
	p.SetY(10)
	r.font("B", 13)
	r.textColor(accent)
	p.CellFormat(23, 6, r.text("finmgmt"), "", 0, "L", false, 0, "")
	r.font("", 8.5)
	r.textColor(muted)
	p.CellFormat(60, 6, r.text("personal finance"), "", 0, "L", false, 0, "")
	reportName := reportPeriodName(r.rep)
	reportKind := "Monthly Report"
	if r.rep.Year != "" {
		reportKind = "Annual Report"
	}
	p.CellFormat(contentW-83, 6, r.text(reportName+"  ·  "+reportKind), "", 1, "R", false, 0, "")
	r.drawColor(rule)
	p.SetLineWidth(0.3)
	p.Line(marginL, p.GetY()+0.5, pageW-marginR, p.GetY()+0.5)
	p.SetY(marginT)
}

func (r *renderer) footer() {
	p := r.pdf
	p.SetY(-13)
	r.drawColor(rule)
	p.SetLineWidth(0.3)
	p.Line(marginL, p.GetY(), pageW-marginR, p.GetY())
	p.Ln(1.5)
	r.font("", 7.5)
	r.textColor(muted)
	p.CellFormat(contentW/2, 4, r.text("finmgmt  ·  personal finance manager"), "", 0, "L", false, 0, "")
	p.CellFormat(contentW/2, 4, r.text(fmt.Sprintf("Page %d of {nb}", p.PageNo())), "", 0, "R", false, 0, "")
}

func (r *renderer) body() {
	if r.rep.Year != "" {
		r.annualTitleBlock()
		r.cards()
		r.facts()
		r.monthsSection()
		r.categorySection("Spending by category", r.rep.Expenses, bad)
		r.categorySection("Income by category", r.rep.Income, good)
		return
	}
	r.titleBlock()
	r.cards()
	r.facts()
	r.categorySection("Spending by category", r.rep.Expenses, bad)
	r.categorySection("Income by category", r.rep.Income, good)
	r.budgetSection()
	r.trendSection()
	r.transactionsSection()
}

func (r *renderer) titleBlock() {
	p := r.pdf
	r.font("B", 26)
	r.textColor(ink)
	p.CellFormat(contentW, 12, r.text("Monthly Report"), "", 1, "L", false, 0, "")
	r.font("B", 15)
	r.textColor(accent)
	p.CellFormat(contentW, 9, r.text(monthName(r.rep.Month)), "", 1, "L", false, 0, "")
	r.font("", 9)
	r.textColor(muted)
	currency := r.rep.Currency
	if currency == "" {
		currency = r.rep.Symbol
	}
	p.CellFormat(contentW, 6,
		r.text(fmt.Sprintf("Generated %s  ·  All amounts in %s", r.rep.Generated.Format("2 Jan 2006 15:04"), currency)),
		"", 1, "L", false, 0, "")
	p.Ln(2)
}

func (r *renderer) annualTitleBlock() {
	p := r.pdf
	r.font("B", 26)
	r.textColor(ink)
	p.CellFormat(contentW, 12, r.text("Annual Report"), "", 1, "L", false, 0, "")
	r.font("B", 15)
	r.textColor(accent)
	p.CellFormat(contentW, 9, r.text(r.rep.Year), "", 1, "L", false, 0, "")
	r.font("", 9)
	r.textColor(muted)
	currency := r.rep.Currency
	if currency == "" {
		currency = r.rep.Symbol
	}
	p.CellFormat(contentW, 6,
		r.text(fmt.Sprintf("Generated %s  ·  All amounts in %s", r.rep.Generated.Format("2 Jan 2006 15:04"), currency)),
		"", 1, "L", false, 0, "")
	p.Ln(2)
}

func (r *renderer) cards() {
	p := r.pdf
	const gap = 5.0
	const h = 21.0
	w := (contentW - 2*gap) / 3
	y := p.GetY()
	x := marginL
	card := func(label, value string, c, tint rgb) {
		r.fillColor(tint)
		p.Rect(x, y, w, h, "F")
		r.fillColor(c)
		p.Rect(x, y, 1.4, h, "F")
		r.font("B", 7.5)
		r.textColor(muted)
		p.SetXY(x+4, y+4)
		p.CellFormat(w-6, 4, r.text(label), "", 0, "L", false, 0, "")
		r.font("B", 14)
		r.textColor(c)
		p.SetXY(x+4, y+10.5)
		p.CellFormat(w-6, 7, r.text(value), "", 0, "L", false, 0, "")
		x += w + gap
	}
	sum := r.rep.Summary
	card("INCOME", money.Format(sum.Income, r.rep.Symbol), good, goodTint)
	card("EXPENSES", money.Format(sum.Expense, r.rep.Symbol), bad, badTint)
	netColor, netTint := good, goodTint
	if sum.Net() < 0 {
		netColor, netTint = bad, badTint
	}
	card("NET", signed(sum.Net(), r.rep.Symbol), netColor, netTint)
	p.SetXY(marginL, y+h+3)
}

func (r *renderer) facts() {
	p := r.pdf
	r.font("", 9)
	r.textColor(muted)
	parts := make([]string, 0, 2)
	if r.rep.Summary.Income > 0 {
		parts = append(parts, fmt.Sprintf("Savings rate %.0f%% of income", savingsRate(r.rep.Summary)))
	}
	netWorthWhen := "at month end"
	if r.rep.Year != "" {
		netWorthWhen = "at year end"
	}
	parts = append(parts, "Net worth "+money.Format(r.rep.NetWorth, r.rep.Symbol)+" "+netWorthWhen)
	p.CellFormat(contentW, 5, r.text(strings.Join(parts, "   ·   ")), "", 1, "L", false, 0, "")
	r.font("B", 8)
	r.textColor(muted)
	p.CellFormat(28, 5, r.text("ASSETS"), "", 0, "L", false, 0, "")
	p.CellFormat(28, 5, r.text("LIABILITIES"), "", 0, "L", false, 0, "")
	p.CellFormat(28, 5, r.text("NET WORTH"), "", 0, "L", false, 0, "")
	p.Ln(5)
	r.font("", 9)
	r.textColor(ink)
	p.CellFormat(28, 5, r.text(money.Format(r.rep.Assets, r.rep.Symbol)), "", 0, "L", false, 0, "")
	p.CellFormat(28, 5, r.text(money.Format(r.rep.Liabilities, r.rep.Symbol)), "", 0, "L", false, 0, "")
	nwColor := good
	if r.rep.NetWorth < 0 {
		nwColor = bad
	}
	r.textColor(nwColor)
	p.CellFormat(28, 5, r.text(money.Format(r.rep.NetWorth, r.rep.Symbol)), "", 1, "L", false, 0, "")
	r.textColor(muted)
	p.Ln(1)
}

// ensure starts a new page when h more millimetres would not fit.
func (r *renderer) ensure(h float64) {
	if r.pdf.GetY()+h > pageH-marginB {
		r.pdf.AddPage()
	}
}

func (r *renderer) sectionTitle(title string) {
	r.ensure(18)
	p := r.pdf
	p.Ln(2.5)
	r.font("B", 12)
	r.textColor(ink)
	p.CellFormat(contentW, 6, r.text(title), "", 1, "L", false, 0, "")
	r.drawColor(rule)
	p.SetLineWidth(0.3)
	p.Line(marginL, p.GetY()+0.5, pageW-marginR, p.GetY()+0.5)
	p.Ln(2.5)
}

type col struct {
	title string
	width float64
	align string
}

func (r *renderer) tableHead(cols []col) {
	p := r.pdf
	r.font("B", 7.5)
	r.textColor(muted)
	r.fillColor(headFill)
	for i, c := range cols {
		ln := 0
		if i == len(cols)-1 {
			ln = 1
		}
		p.CellFormat(c.width, 6.5, r.text(c.title), "", ln, c.align, true, 0, "")
	}
	p.Ln(0.5)
}

// tableRow draws one row, repeating the header after a page break. The last
// cell is drawn in lastColor when it is set.
func (r *renderer) tableRow(cols []col, cells []string, lastColor *rgb, zebra bool) {
	const h = 6.0
	if r.pdf.GetY()+h > pageH-marginB {
		r.pdf.AddPage()
		r.tableHead(cols)
	}
	if zebra {
		r.fillColor(zebraFill)
	}
	for i, c := range cols {
		s := ""
		if i < len(cells) {
			s = cells[i]
		}
		r.font("", 9)
		if lastColor != nil && i == len(cols)-1 {
			r.textColor(*lastColor)
		} else {
			r.textColor(ink)
		}
		ln := 0
		if i == len(cols)-1 {
			ln = 1
		}
		r.pdf.CellFormat(c.width, h, r.fit(s, c.width-2), "", ln, c.align, zebra, 0, "")
	}
}

// fit truncates s with an ellipsis so it is at most maxW millimetres wide.
func (r *renderer) fit(s string, maxW float64) string {
	t := r.text(s)
	if maxW <= 0 || r.pdf.GetStringWidth(t) <= maxW {
		return t
	}
	runes := []rune(t)
	for len(runes) > 0 && r.pdf.GetStringWidth(string(runes)+"...") > maxW {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "..."
}

func (r *renderer) monthsSection() {
	if len(r.rep.Months) == 0 {
		return
	}
	r.sectionTitle("Monthly breakdown")
	cols := []col{
		{"MONTH", 38, "L"},
		{"INCOME", 38, "R"},
		{"EXPENSES", 38, "R"},
		{"NET", 38, "R"},
		{"SAVINGS", 26, "R"},
	}
	r.tableHead(cols)
	for i, m := range r.rep.Months {
		c := good
		if m.Net() < 0 {
			c = bad
		}
		savings := "-"
		if m.Income > 0 {
			savings = fmt.Sprintf("%.0f%%", savingsRate(m))
		}
		r.tableRow(cols, []string{
			formatMonth(m.Month, "January"),
			money.Format(m.Income, r.rep.Symbol),
			money.Format(m.Expense, r.rep.Symbol),
			signed(m.Net(), r.rep.Symbol),
			savings,
		}, &c, i%2 == 1)
	}
}

func (r *renderer) categorySection(title string, items []model.CategoryTotal, c rgb) {
	if len(items) == 0 {
		return
	}
	r.sectionTitle(title)
	cols := []col{
		{"CATEGORY", 68, "L"},
		{"AMOUNT", 30, "R"},
		{"SHARE", 18, "R"},
		{"", 62, "L"},
	}
	r.tableHead(cols)
	var total, max int64
	for _, it := range items {
		total += it.Total
		if it.Total > max {
			max = it.Total
		}
	}
	for i, it := range items {
		const h = 6.0
		if r.pdf.GetY()+h > pageH-marginB {
			r.pdf.AddPage()
			r.tableHead(cols)
		}
		z := i%2 == 1
		if z {
			r.fillColor(zebraFill)
		}
		r.font("", 9)
		r.textColor(ink)
		r.pdf.CellFormat(68, h, r.fit(it.Category, 66), "", 0, "L", z, 0, "")
		r.textColor(c)
		r.pdf.CellFormat(30, h, r.text(money.Format(it.Total, r.rep.Symbol)), "", 0, "R", z, 0, "")
		r.textColor(muted)
		share := 0.0
		if total > 0 {
			share = float64(it.Total) / float64(total) * 100
		}
		r.pdf.CellFormat(18, h, r.text(fmt.Sprintf("%.0f%%", share)), "", 0, "R", z, 0, "")
		x, y := r.pdf.GetX(), r.pdf.GetY()
		if z {
			r.fillColor(zebraFill)
		}
		r.pdf.CellFormat(62, h, "", "", 1, "L", z, 0, "")
		if max > 0 {
			bw := (62 - 4) * float64(it.Total) / float64(max)
			if bw < 1 {
				bw = 1
			}
			r.fillColor(c)
			r.pdf.Rect(x+2, y+h/2-1.2, bw, 2.4, "F")
		}
	}
}

func (r *renderer) budgetSection() {
	if len(r.rep.Budgets) == 0 {
		return
	}
	r.sectionTitle("Budgets")
	cols := []col{
		{"CATEGORY", 58, "L"},
		{"BUDGET", 30, "R"},
		{"SPENT", 30, "R"},
		{"LEFT", 30, "R"},
		{"USED", 30, "R"},
	}
	r.tableHead(cols)
	for i, b := range r.rep.Budgets {
		used := 0.0
		if b.Amount > 0 {
			used = float64(b.Spent) / float64(b.Amount) * 100
		}
		c := good
		if b.Spent > b.Amount {
			c = bad
		}
		r.tableRow(cols, []string{
			b.Category,
			money.Format(b.Amount, r.rep.Symbol),
			money.Format(b.Spent, r.rep.Symbol),
			money.Format(b.Remaining(), r.rep.Symbol),
			fmt.Sprintf("%.0f%%", used),
		}, &c, i%2 == 1)
	}
}

func (r *renderer) trendSection() {
	if len(r.rep.Trend) < 2 {
		return
	}
	r.sectionTitle("6-month trend")
	cols := []col{
		{"MONTH", 40, "L"},
		{"INCOME", 46, "R"},
		{"EXPENSES", 46, "R"},
		{"NET", 46, "R"},
	}
	r.tableHead(cols)
	for i, t := range r.rep.Trend {
		c := good
		if t.Net() < 0 {
			c = bad
		}
		r.tableRow(cols, []string{
			shortMonth(t.Month),
			money.Format(t.Income, r.rep.Symbol),
			money.Format(t.Expense, r.rep.Symbol),
			signed(t.Net(), r.rep.Symbol),
		}, &c, i%2 == 1)
	}
}

func (r *renderer) transactionsSection() {
	r.sectionTitle("Transactions")
	if len(r.rep.Transactions) == 0 {
		r.font("I", 9)
		r.textColor(muted)
		r.pdf.CellFormat(contentW, 6, r.text("No transactions recorded this month."), "", 1, "L", false, 0, "")
		return
	}
	cols := []col{
		{"DATE", 22, "L"},
		{"ACCOUNT", 34, "L"},
		{"CATEGORY", 32, "L"},
		{"DESCRIPTION", 64, "L"},
		{"AMOUNT", 26, "R"},
	}
	r.tableHead(cols)
	for i, t := range r.rep.Transactions {
		category := t.CategoryName
		if t.TransferGroup != "" {
			category = "Transfer"
		} else if len(t.Splits) > 0 {
			category = "Split"
		}
		if category == "" {
			category = "-"
		}
		desc := t.Description
		if desc == "" {
			desc = t.Notes
		}
		if desc == "" {
			desc = "-"
		}
		c := good
		if t.Direction == "out" {
			c = bad
		}
		txSym := r.rep.Symbol
		if t.Currency != "" {
			txSym = money.Symbol(t.Currency)
		}
		r.tableRow(cols, []string{
			t.Date,
			t.AccountName,
			category,
			desc,
			money.Signed(t.Amount, t.Direction, txSym),
		}, &c, i%2 == 1)
		for _, leg := range splitLegRows(t, r.rep.Symbol) {
			r.tableRow(cols, leg, nil, false)
		}
	}
}

// splitLegRows builds the indented table rows shown under a split transaction
// in the PDF transactions table.
func splitLegRows(t model.Transaction, symbol string) [][]string {
	rows := make([][]string, 0, len(t.Splits))
	for _, sp := range t.Splits {
		note := sp.Note
		if note == "" {
			note = "split leg"
		}
		rows = append(rows, []string{
			"",
			"",
			"  " + sp.CategoryName,
			"  - " + note,
			money.Format(sp.Amount, symbol),
		})
	}
	return rows
}
