package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/aurghya-0/finmgmt/internal/money"
)

// clock returns the current time. Tests and screenshot generation override it
// through SetClock so rendered output is deterministic.
var clock = time.Now

// SetClock replaces the clock used by the TUI. Passing nil restores time.Now.
func SetClock(fn func() time.Time) {
	if fn == nil {
		clock = time.Now
		return
	}
	clock = fn
}

// listChrome is the vertical space a list screen uses for its title, spacing,
// table header, separator and scroll indicator.
const listChrome = 5

func pad(s string, w int) string {
	n := lipgloss.Width(s)
	if n >= w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
}

func padLeft(s string, w int) string {
	n := lipgloss.Width(s)
	if n >= w {
		return s
	}
	return strings.Repeat(" ", w-n) + s
}

func truncate(s string, w int) string {
	if w < 2 {
		return s
	}
	return ansi.Truncate(s, w, "…")
}

// fitWidth truncates or pads one line to exactly w visible cells.
func fitWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	n := ansi.StringWidth(s)
	if n > w {
		return ansi.Truncate(s, w, "")
	}
	if n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// fitLines drops whole lines past the height budget. Safe with styled text.
func fitLines(s string, h int) string {
	if h <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

// drawBox frames content in a rounded border exactly width x height cells.
func drawBox(content string, width, height int) string {
	if width < 4 || height < 3 {
		return content
	}
	innerW := width - 2
	innerH := height - 2
	lines := strings.Split(content, "\n")
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	for i := range lines {
		lines[i] = fitWidth(lines[i], innerW)
	}
	for len(lines) < innerH {
		lines = append(lines, strings.Repeat(" ", innerW))
	}
	return stylePanelBorder.Render(strings.Join(lines, "\n"))
}

// cardData is one summary tile on the dashboard or reports screen.
type cardData struct {
	label string
	value string
	style lipgloss.Style
}

func renderCard(c cardData, width int) string {
	inner := width - 2
	if inner < 1 {
		inner = 1
	}
	label := truncate(c.label, inner-1)
	value := truncate(c.value, inner-1)
	lines := []string{
		" " + styleMuted.Render(label) + strings.Repeat(" ", max(0, inner-1-lipgloss.Width(label))),
		" " + c.style.Render(value) + strings.Repeat(" ", max(0, inner-1-lipgloss.Width(value))),
	}
	return styleCardBorder.Render(strings.Join(lines, "\n"))
}

// renderCards lays summary cards out in a row, wrapping to two per row on
// narrow terminals. Cards in a row share the available width evenly, with
// any leftover cells given to the first cards.
func renderCards(cards []cardData, width int) string {
	if len(cards) == 0 {
		return ""
	}
	perRow := len(cards)
	if width < 64 && perRow > 2 {
		perRow = 2
	}
	const gap = 1
	var rows []string
	for i := 0; i < len(cards); i += perRow {
		end := min(i+perRow, len(cards))
		cnt := end - i
		avail := width - gap*(cnt-1)
		cardW := avail / cnt
		rem := avail % cnt
		if cardW < 12 {
			cardW, rem = 12, 0
		}
		parts := make([]string, 0, cnt*2)
		for j := i; j < end; j++ {
			if j > i {
				parts = append(parts, strings.Repeat(" ", gap))
			}
			w := cardW
			if j-i < rem {
				w++
			}
			parts = append(parts, renderCard(cards[j], w))
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, parts...))
	}
	return strings.Join(rows, "\n")
}

// tableCol describes one table column.
type tableCol struct {
	Title string
	Width int
	Right bool
}

// tableCells renders plain cells padded to their column widths.
func tableCells(cells []string, cols []tableCol) string {
	var b strings.Builder
	for i, c := range cols {
		cell := ""
		if i < len(cells) {
			cell = cells[i]
		}
		cell = truncate(cell, c.Width)
		if c.Right {
			b.WriteString(padLeft(cell, c.Width))
		} else {
			b.WriteString(pad(cell, c.Width))
		}
		if i != len(cols)-1 {
			b.WriteString("  ")
		}
	}
	return b.String()
}

func tableHeader(cols []tableCol, width int) string {
	cells := make([]string, len(cols))
	for i, c := range cols {
		cells[i] = c.Title
	}
	return styleTableHeader.Render(fitWidth(tableCells(cells, cols), width))
}

func tableSep(width int) string {
	return styleMuted.Render(strings.Repeat("─", max(1, width)))
}

// tableRow renders a row. When selected the whole line is highlighted; else
// the cell at colorIdx gets color applied.
func tableRow(cells []string, cols []tableCol, width int, selected bool, colorIdx int, color lipgloss.Style) string {
	if selected {
		return styleSelected.Render(fitWidth(tableCells(cells, cols), width))
	}
	var b strings.Builder
	for i, c := range cols {
		cell := ""
		if i < len(cells) {
			cell = cells[i]
		}
		cell = truncate(cell, c.Width)
		if c.Right {
			cell = padLeft(cell, c.Width)
		} else {
			cell = pad(cell, c.Width)
		}
		if i == colorIdx {
			cell = color.Render(cell)
		}
		b.WriteString(cell)
		if i != len(cols)-1 {
			b.WriteString("  ")
		}
	}
	line := b.String()
	if w := lipgloss.Width(line); w < width {
		line += strings.Repeat(" ", width-w)
	}
	return line
}

func bar(value, max int64, width int) string {
	if max <= 0 || width <= 0 || value <= 0 {
		return ""
	}
	n := int(float64(width) * float64(value) / float64(max))
	if n < 1 {
		n = 1
	}
	if n > width {
		n = width
	}
	return strings.Repeat("█", n)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// ensureVisible keeps a list cursor inside its window, adjusting the scroll
// offset and clamping the cursor to the list bounds.
func ensureVisible(cursor, offset *int, length, rows int) {
	if rows < 1 {
		rows = 1
	}
	if *cursor >= length {
		*cursor = length - 1
	}
	if *cursor < 0 {
		*cursor = 0
	}
	if *cursor < *offset {
		*offset = *cursor
	}
	if *cursor >= *offset+rows {
		*offset = *cursor - rows + 1
	}
	if *offset < 0 {
		*offset = 0
	}
}

func monthName(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format("January 2006")
}

// monthEndDate returns the last day of a YYYY-MM month.
func monthEndDate(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func shortMonth(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return strings.ToUpper(t.Format("Jan"))
}

func shiftMonth(month string, delta int) string {
	if month == "" {
		month = clock().Format("2006-01")
	}
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.AddDate(0, delta, 0).Format("2006-01")
}

func normalizeDate(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return clock().Format("2006-01-02"), nil
	}
	for _, layout := range []string{"2006-01-02", "01/02/2006", "2006/01/02", "Jan 2 2006", "Jan 2, 2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("invalid date %q (use YYYY-MM-DD)", s)
}

func signedMoney(cents int64, symbol string) string {
	if cents > 0 {
		return "+" + money.Format(cents, symbol)
	}
	return money.Format(cents, symbol)
}

// amountString renders cents without a currency symbol, for form fields.
func amountString(cents int64) string {
	return money.Format(cents, "")
}

func netStyle(cents int64) lipgloss.Style {
	if cents < 0 {
		return styleBad
	}
	return styleGood
}

// ---------- form field validators ----------

// positiveAmount validates a form field holding an amount greater than zero.
func positiveAmount(s string) error {
	v, err := money.Parse(strings.TrimSpace(s))
	if err != nil {
		return err
	}
	if v <= 0 {
		return fmt.Errorf("amount must be greater than zero")
	}
	return nil
}

// nonNegativeAmount validates a form field holding an amount of zero or more.
func nonNegativeAmount(s string) error {
	v, err := money.Parse(strings.TrimSpace(s))
	if err != nil {
		return err
	}
	if v < 0 {
		return fmt.Errorf("amount must not be negative")
	}
	return nil
}

// anyAmount validates a form field holding any parseable amount (negative ok).
func anyAmount(s string) error {
	_, err := money.Parse(strings.TrimSpace(s))
	return err
}

// dateField validates a required date field.
func dateField(s string) error {
	_, err := normalizeDate(s)
	return err
}

// optionalDate validates a date field that may be left empty.
func optionalDate(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	_, err := normalizeDate(s)
	return err
}

// ---------- fuzzy matching ----------

// fuzzyMatch reports whether query is a case-insensitive subsequence of
// candidate and returns a ranking score. Prefix and word-boundary matches
// score highest, then consecutive and earlier matches, then shorter names.
func fuzzyMatch(query, candidate string) (int, bool) {
	q := []rune(strings.ToLower(strings.TrimSpace(query)))
	c := []rune(strings.ToLower(candidate))
	if len(q) == 0 {
		return 1, true
	}
	score, qi, firstIdx, prevMatch := 0, 0, -1, -2
	for ci, r := range c {
		if qi >= len(q) {
			break
		}
		if r != q[qi] {
			continue
		}
		if firstIdx < 0 {
			firstIdx = ci
		}
		score += 10
		if ci == prevMatch+1 {
			score += 15
		}
		if ci == 0 || c[ci-1] == ' ' || c[ci-1] == '-' {
			score += 20
		}
		prevMatch = ci
		qi++
	}
	if qi < len(q) {
		return 0, false
	}
	score += 100 - firstIdx*4 - (len(c) - len(q))
	if firstIdx == 0 {
		score += 60
	}
	return score, true
}

// rankMatches returns the candidates that fuzzy-match query, best first. An
// empty query returns the candidates unchanged.
func rankMatches(query string, candidates []string) []string {
	if strings.TrimSpace(query) == "" {
		return append([]string(nil), candidates...)
	}
	type scored struct {
		name  string
		score int
	}
	var out []scored
	for _, c := range candidates {
		if s, ok := fuzzyMatch(query, c); ok {
			out = append(out, scored{c, s})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	names := make([]string, len(out))
	for i, s := range out {
		names[i] = s.name
	}
	return names
}
