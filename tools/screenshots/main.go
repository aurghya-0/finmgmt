// Command screenshots renders finmgmt's TUI screens to SVG images for the
// README. Run it from the repository root:
//
//	go run ./tools/screenshots
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "screenshots:", err)
		os.Exit(1)
	}
}

// shotNow pins the clock for screenshot generation so regenerated SVGs are
// byte-for-byte deterministic (CI checks for drift).
var shotNow = time.Date(2027, 3, 15, 10, 0, 0, 0, time.UTC)

func run() error {
	// Force colors even though stdout is not a terminal.
	lipgloss.SetColorProfile(termenv.ANSI256)
	tui.SetClock(func() time.Time { return shotNow })
	defer tui.SetClock(nil)

	dir, err := os.MkdirTemp("", "finmgmt-shots")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	d, err := db.Open(filepath.Join(dir, "shot.db"))
	if err != nil {
		return err
	}
	defer d.Close()
	s := store.New(d)
	if err := s.Seed(); err != nil {
		return err
	}
	if err := seedSample(s, shotNow); err != nil {
		return err
	}

	outDir := filepath.Join("docs", "screenshots")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	shots := []struct {
		name   string
		keys   []string
		height int
	}{
		{"dashboard", []string{"1"}, 30},
		{"transactions", []string{"2"}, 30},
		{"bills", []string{"4"}, 30},
		{"reports", []string{"5"}, 44},
		{"budgets", []string{"6"}, 30},
		{"friends", []string{"8"}, 30},
		{"new-transaction", []string{"2", "n"}, 30},
	}

	for _, shot := range shots {
		app := tui.New(s)
		height := shot.height
		if height == 0 {
			height = 30
		}
		m, _ := app.Update(tea.WindowSizeMsg{Width: 110, Height: height})
		a := m.(tui.App)
		for _, k := range shot.keys {
			m, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
			a = m.(tui.App)
		}
		svg := ansiToSVG(a.View(), "finmgmt · "+strings.ReplaceAll(shot.name, "-", " "))
		path := filepath.Join(outDir, shot.name+".svg")
		if err := os.WriteFile(path, []byte(svg), 0o644); err != nil {
			return err
		}
		fmt.Println("wrote", path)
	}
	return nil
}

func seedSample(s *store.Store, now time.Time) error {
	day := func(n int) string {
		return time.Date(now.Year(), now.Month(), n, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	daysFromNow := func(n int) string { return now.AddDate(0, 0, n).Format("2006-01-02") }

	checkingID, err := s.AddAccount("Checking", "checking", 2500_00)
	if err != nil {
		return err
	}
	savingsID, err := s.AddAccount("Savings", "savings", 8000_00)
	if err != nil {
		return err
	}
	creditID, err := s.AddAccount("Credit card", "credit", 0)
	if err != nil {
		return err
	}
	cash, err := s.AccountByName("Cash")
	if err != nil {
		return err
	}

	cat := func(name string) *int64 {
		c, err := s.CategoryByName(name)
		if err != nil {
			return nil
		}
		return &c.ID
	}

	type entry struct {
		account int64
		cat     *int64
		amount  int64
		dir     string
		desc    string
		date    string
	}
	entries := []entry{
		{checkingID, cat("Salary"), 3200_00, "in", "Monthly salary", day(1)},
		{checkingID, cat("Housing"), 1200_00, "out", "Rent", day(2)},
		{checkingID, cat("Groceries"), 128_45, "out", "Weekly groceries", day(5)},
		{checkingID, cat("Utilities"), 59_99, "out", "Internet", day(8)},
		{creditID, cat("Transport"), 45_60, "out", "Fuel", day(10)},
		{cash.ID, cat("Dining"), 12_00, "out", "Coffee", day(12)},
		{creditID, cat("Dining"), 64_30, "out", "Dinner out", day(14)},
		{creditID, cat("Subscriptions"), 15_49, "out", "Netflix", day(15)},
		{checkingID, cat("Other Income"), 450_00, "in", "Freelance work", day(18)},
		{creditID, cat("Health"), 23_80, "out", "Pharmacy", day(19)},
		{checkingID, cat("Groceries"), 86_20, "out", "Groceries", day(20)},
	}
	txIDs := map[string]int64{}
	for _, e := range entries {
		id, err := s.AddTransaction(model.NewTransaction{
			AccountID: e.account, CategoryID: e.cat, Amount: e.amount,
			Direction: e.dir, Description: e.desc, Date: e.date,
		})
		if err != nil {
			return err
		}
		txIDs[e.desc] = id
	}
	if _, err := s.AddTransfer(checkingID, savingsID, 500_00, day(16), "Monthly savings"); err != nil {
		return err
	}

	nextMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	for _, b := range []model.NewBill{
		{Name: "Rent", AccountID: checkingID, CategoryID: cat("Housing"), Amount: 1200_00, Frequency: "monthly", NextDue: nextMonth},
		{Name: "Internet", AccountID: checkingID, CategoryID: cat("Utilities"), Amount: 59_99, Frequency: "monthly", NextDue: daysFromNow(4)},
		{Name: "Netflix", AccountID: creditID, CategoryID: cat("Subscriptions"), Amount: 15_49, Frequency: "monthly", NextDue: daysFromNow(7)},
		{Name: "Gym", AccountID: checkingID, CategoryID: cat("Health"), Amount: 30_00, Frequency: "monthly", NextDue: daysFromNow(-2)},
	} {
		if _, err := s.AddBill(b); err != nil {
			return err
		}
	}

	for name, amount := range map[string]int64{
		"Groceries": 400_00, "Dining": 150_00, "Transport": 120_00,
		"Entertainment": 100_00, "Utilities": 200_00,
	} {
		c, err := s.CategoryByName(name)
		if err != nil {
			return err
		}
		if err := s.SetBudget(c.ID, amount); err != nil {
			return err
		}
	}
	if _, err := s.AddGoal("Trip", 2000_00, 450_00, "2027-06-01", ""); err != nil {
		return err
	}
	if _, err := s.AddGoal("Emergency fund", 5000_00, 3200_00, "", ""); err != nil {
		return err
	}
	if _, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: txIDs["Dinner out"],
		With:          []string{"Alice", "Ben", "Cara"}, IncludeMe: true,
	}); err != nil {
		return err
	}
	if _, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: txIDs["Coffee"], With: []string{"Ben"}, IncludeMe: true,
	}); err != nil {
		return err
	}
	if _, err := s.AddLedgerEntry(model.NewLedgerEntry{
		Person: "Alice", Kind: model.LedgerLend, Amount: 50_00, Date: day(9), Description: "Concert ticket",
	}); err != nil {
		return err
	}
	return nil
}

// ---------- ANSI to SVG ----------

var sgrRe = regexp.MustCompile("\x1b\\[([0-9;]*)m")

type textRun struct {
	text string
	fg   string
	bg   string
	bold bool
}

type styleState struct {
	fg, bg string
	bold   bool
}

var base16 = []string{
	"#1e1e2e", "#f38ba8", "#a6e3a1", "#f9e2af",
	"#89b4fa", "#cba6f7", "#94e2d5", "#bac2de",
	"#585b70", "#f38ba8", "#a6e3a1", "#f9e2af",
	"#89b4fa", "#cba6f7", "#94e2d5", "#cdd6f4",
}

func palette(n int) string {
	if n < 16 {
		return base16[n]
	}
	if n < 232 {
		n -= 16
		level := func(v int) int {
			if v == 0 {
				return 0
			}
			return 55 + v*40
		}
		return fmt.Sprintf("#%02x%02x%02x", level(n/36), level((n%36)/6), level(n%6))
	}
	if n < 256 {
		v := 8 + (n-232)*10
		return fmt.Sprintf("#%02x%02x%02x", v, v, v)
	}
	return "#ffffff"
}

func applySGR(st *styleState, params string) {
	if params == "" {
		*st = styleState{}
		return
	}
	parts := strings.Split(params, ";")
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p == "" {
			p = "0"
		}
		n, _ := strconv.Atoi(p)
		switch {
		case n == 0:
			*st = styleState{}
		case n == 1:
			st.bold = true
		case n == 22:
			st.bold = false
		case n == 39:
			st.fg = ""
		case n == 49:
			st.bg = ""
		case n >= 30 && n <= 37:
			st.fg = palette(n - 30)
		case n >= 90 && n <= 97:
			st.fg = palette(n - 90 + 8)
		case n >= 40 && n <= 47:
			st.bg = palette(n - 40)
		case n >= 100 && n <= 107:
			st.bg = palette(n - 100 + 8)
		case n == 38 || n == 48:
			if i+2 < len(parts) && parts[i+1] == "5" {
				idx, _ := strconv.Atoi(parts[i+2])
				if n == 38 {
					st.fg = palette(idx)
				} else {
					st.bg = palette(idx)
				}
				i += 2
			} else if i+4 < len(parts) && parts[i+1] == "2" {
				r, _ := strconv.Atoi(parts[i+2])
				g, _ := strconv.Atoi(parts[i+3])
				b, _ := strconv.Atoi(parts[i+4])
				c := fmt.Sprintf("#%02x%02x%02x", r, g, b)
				if n == 38 {
					st.fg = c
				} else {
					st.bg = c
				}
				i += 4
			}
		}
	}
}

func parseLine(line string) []textRun {
	var runs []textRun
	var st styleState
	pos := 0
	appendText := func(text string) {
		if text == "" {
			return
		}
		if n := len(runs); n > 0 && runs[n-1].fg == st.fg && runs[n-1].bg == st.bg && runs[n-1].bold == st.bold {
			runs[n-1].text += text
			return
		}
		runs = append(runs, textRun{text: text, fg: st.fg, bg: st.bg, bold: st.bold})
	}
	for _, m := range sgrRe.FindAllStringSubmatchIndex(line, -1) {
		appendText(line[pos:m[0]])
		applySGR(&st, line[m[2]:m[3]])
		pos = m[1]
	}
	appendText(line[pos:])
	return runs
}

func visibleWidth(s string) int {
	return len([]rune(sgrRe.ReplaceAllString(s, "")))
}

func esc(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

const (
	fontSize  = 14.0
	charW     = 8.4
	lineH     = 20.0
	padX      = 18.0
	chromeH   = 36.0
	defaultFg = "#cdd6f4"
)

func ansiToSVG(text, title string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	maxW := 0
	for _, l := range lines {
		if w := visibleWidth(l); w > maxW {
			maxW = w
		}
	}
	width := float64(maxW)*charW + padX*2
	height := float64(len(lines))*lineH + chromeH + padX

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f">`+"\n",
		width, height, width, height)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" rx="10" fill="#11111b"/>`+"\n")
	fmt.Fprintf(&b, `<rect width="100%%" height="%.0f" fill="#1e1e2e"/>`+"\n", chromeH)
	fmt.Fprintf(&b, `<rect y="%.0f" width="100%%" height="10" fill="#1e1e2e"/>`+"\n", chromeH-10)
	for i, c := range []string{"#f38ba8", "#f9e2af", "#a6e3a1"} {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%.0f" r="6" fill="%s"/>`+"\n", 20+i*20, chromeH/2, c)
	}
	fmt.Fprintf(&b, `<text x="90" y="%.0f" fill="#7f849c" font-size="12" font-family="'Cascadia Code',Consolas,monospace">%s</text>`+"\n",
		chromeH/2+4, esc(title))

	for li, line := range lines {
		col := 0
		y := chromeH + float64(li)*lineH
		for _, r := range parseLine(line) {
			w := len([]rune(r.text))
			x := padX + float64(col)*charW
			if r.bg != "" {
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.0f" fill="%s"/>`+"\n",
					x, y, float64(w)*charW, lineH, r.bg)
			}
			fg := r.fg
			if fg == "" {
				fg = defaultFg
			}
			bold := ""
			if r.bold {
				bold = ` font-weight="bold"`
			}
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="%s"%s xml:space="preserve" font-family="'Cascadia Code','JetBrains Mono',Consolas,'Courier New',monospace" font-size="%.0f">%s</text>`+"\n",
				x, y+15, fg, bold, fontSize, esc(r.text))
			col += w
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}
