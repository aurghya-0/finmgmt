package cli

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aurghya-0/finmgmt/internal/money"
)

// printTable writes an aligned plain-text table.
func printTable(headers []string, rows [][]string) {
	if len(rows) == 0 {
		fmt.Println("(nothing to show)")
		return
	}
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, r := range rows {
		for i, c := range r {
			if i < len(widths) {
				if n := utf8.RuneCountInString(c); n > widths[i] {
					widths[i] = n
				}
			}
		}
	}
	writeRow := func(cells []string) {
		var b strings.Builder
		for i, c := range cells {
			if i == len(cells)-1 {
				b.WriteString(c)
			} else {
				b.WriteString(c)
				b.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c)+2))
			}
		}
		fmt.Println(strings.TrimRight(b.String(), " "))
	}
	writeRow(headers)
	seps := make([]string, len(headers))
	for i, w := range widths {
		seps[i] = strings.Repeat("-", w)
	}
	writeRow(seps)
	for _, r := range rows {
		writeRow(r)
	}
}

func truncate(s string, w int) string {
	if w < 2 {
		return s
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:w-1]) + "…"
}

// bar renders a proportional horizontal bar.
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

func monthName(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format("January 2006")
}

func signedMoney(cents int64, symbol string) string {
	if cents > 0 {
		return "+" + money.Format(cents, symbol)
	}
	return money.Format(cents, symbol)
}

func normDate(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Now().Format("2006-01-02"), nil
	}
	for _, layout := range []string{"2006-01-02", "01/02/2006", "2006/01/02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("invalid date %q (use YYYY-MM-DD)", s)
}

func normMonth(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Now().Format("2006-01"), nil
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.Format("2006-01"), nil
		}
	}
	if len(s) >= 7 {
		if t, err := time.Parse("2006-01", s[:7]); err == nil {
			return t.Format("2006-01"), nil
		}
	}
	return "", fmt.Errorf("invalid month %q (use YYYY-MM)", s)
}

// monthEnd returns the last day of a month as YYYY-MM-DD.
func monthEnd(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

// monthsBetween lists every month from from to to, inclusive.
func monthsBetween(from, to string) ([]string, error) {
	start, err := time.Parse("2006-01", from)
	if err != nil {
		return nil, err
	}
	end, err := time.Parse("2006-01", to)
	if err != nil {
		return nil, err
	}
	var out []string
	for t := start; !t.After(end); t = t.AddDate(0, 1, 0) {
		out = append(out, t.Format("2006-01"))
	}
	return out, nil
}

// humanSize formats a byte count like "1.2 MB".
func humanSize(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "kMGTPE"[exp])
}
