package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func leftClick(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
}

func rightClick(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonRight, Action: tea.MouseActionPress}
}

func wheelMsg(x, y int, down bool) tea.MouseMsg {
	b := tea.MouseButtonWheelUp
	if down {
		b = tea.MouseButtonWheelDown
	}
	return tea.MouseMsg{X: x, Y: y, Button: b, Action: tea.MouseActionPress}
}

func sendMouse(t *testing.T, a App, msgs ...tea.MouseMsg) App {
	t.Helper()
	for _, msg := range msgs {
		m, _ := a.Update(msg)
		a = m.(App)
	}
	return a
}

// viewLine returns terminal row y of the rendered view with styling stripped.
func viewLine(a App, y int) string {
	lines := strings.Split(a.View(), "\n")
	if y < 0 || y >= len(lines) {
		return ""
	}
	return ansi.Strip(lines[y])
}

func withMouseClock(t *testing.T, now *time.Time) {
	t.Helper()
	prev := mouseNow
	mouseNow = func() time.Time { return *now }
	t.Cleanup(func() { mouseNow = prev })
}

// compactTabPoint returns the centre cell of target's tab in the compact strip.
func compactTabPoint(t *testing.T, a App, target screen) (int, int) {
	t.Helper()
	for r, row := range compactTabLayout(a.width) {
		x := 1
		for j, idx := range row {
			if j > 0 {
				x++
			}
			w := lipgloss.Width(compactLabels[idx])
			if screen(idx) == a.screen {
				x++
				w += 2
			}
			if screen(idx) == target {
				return x + w/2, 1 + r
			}
			x += w
		}
	}
	t.Fatalf("tab for screen %d not found in layout %v", target, compactTabLayout(a.width))
	return 0, 0
}

func TestMouseSidebarClicks(t *testing.T) {
	a := testApp(t)
	// Sidebar items start at terminal row 4.
	a = sendMouse(t, a, leftClick(3, 4+int(screenAccounts)))
	if a.screen != screenAccounts {
		t.Fatalf("sidebar click selected screen %d, want Accounts", a.screen)
	}
	a = sendMouse(t, a, leftClick(17, 4+int(screenReports)))
	if a.screen != screenReports {
		t.Fatalf("sidebar edge click selected screen %d, want Reports", a.screen)
	}
	// Rows past the menu do nothing.
	a = sendMouse(t, a, leftClick(3, 4+len(screenNames)))
	if a.screen != screenReports {
		t.Fatalf("click below the menu changed screen to %d", a.screen)
	}
}

func TestMouseCompactTabClicks(t *testing.T) {
	a := testApp(t)
	m, _ := a.Update(tea.WindowSizeMsg{Width: 50, Height: 30})
	a = m.(App)
	if len(compactTabLayout(a.width)) < 2 {
		t.Fatalf("expected wrapped compact tabs at width %d", a.width)
	}
	for _, target := range []screen{screenTransactions, screenBudgets, screenSettings} {
		x, y := compactTabPoint(t, a, target)
		a = sendMouse(t, a, leftClick(x, y))
		if a.screen != target {
			t.Fatalf("tab click selected screen %d, want %d", a.screen, target)
		}
	}
	// Clicking the blank row below the tabs does nothing.
	a = sendMouse(t, a, leftClick(2, 1+len(compactTabLayout(a.width))))
	if a.screen != screenSettings {
		t.Fatalf("click below tabs changed screen to %d", a.screen)
	}
}

func TestMouseFormClicksNarrowLayout(t *testing.T) {
	a := testApp(t)
	m, _ := a.Update(tea.WindowSizeMsg{Width: 60, Height: 35})
	a = m.(App)
	a = send(t, a, "2", "n")
	if a.form == nil {
		t.Fatal("expected the new transaction form")
	}
	// At width 60 the body sits below the header and two wrapped tab rows.
	// The form box fills the 58-cell interior, so its content starts at x=2.
	x0, y0 := 2, a.bodyTop()+2
	if !strings.Contains(viewLine(a, y0), "New transaction") {
		t.Fatalf("row %d = %q, want the form title", y0, viewLine(a, y0))
	}
	if line := viewLine(a, y0+5); !strings.Contains(line, "Description") {
		t.Fatalf("row %d = %q, want the Description label", y0+5, line)
	}
	a = sendMouse(t, a, leftClick(x0+4, y0+5))
	if a.form == nil || a.form.focus != 1 {
		t.Fatalf("narrow form click focus = %v, want 1", a.form)
	}
}

func TestMouseRowClickSelectsAndDoubleClickEdits(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	withMouseClock(t, &now)

	a := testApp(t)
	addTUITx(t, &a, "Alpha", 100, false)
	addTUITx(t, &a, "Beta", 200, false)
	addTUITx(t, &a, "Gamma", 300, false)
	a = send(t, a, "2")
	if len(a.transactions.txs) != 3 {
		t.Fatalf("txs = %d, want 3", len(a.transactions.txs))
	}
	rowY := a.bodyTop() + 1 + 4 // standard list: title, blank, header, separator

	// First click selects the second row without opening anything.
	a = sendMouse(t, a, leftClick(30, rowY+1))
	if a.transactions.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", a.transactions.cursor)
	}
	if a.form != nil {
		t.Fatal("single click must not open the editor")
	}

	// A slow second click is still just a click.
	now = now.Add(800 * time.Millisecond)
	a = sendMouse(t, a, leftClick(30, rowY+1))
	if a.form != nil {
		t.Fatal("second click after the double-click window must not open the editor")
	}

	// Two clicks on the same cell within the window open the editor.
	now = now.Add(100 * time.Millisecond)
	a = sendMouse(t, a, leftClick(30, rowY+1))
	if a.form == nil {
		t.Fatal("double-click should open the editor")
	}
	if !strings.Contains(a.form.title, "Edit transaction") {
		t.Fatalf("form title = %q, want an edit form", a.form.title)
	}
	a = sendMouse(t, a, rightClick(30, rowY))
	if a.form != nil {
		t.Fatal("right-click should cancel the form")
	}

	// Double-clicking a different row selects and opens that row.
	now = now.Add(time.Second)
	a = sendMouse(t, a, leftClick(30, rowY+2), leftClick(30, rowY+2))
	if a.form == nil {
		t.Fatal("double-click on another row should open its editor")
	}
	if want := fmt.Sprintf("#%d", a.transactions.txs[2].ID); !strings.Contains(a.form.title, want) {
		t.Fatalf("form title = %q, want it to mention %s", a.form.title, want)
	}
	a = sendMouse(t, a, rightClick(30, rowY))

	// Clicks on the header or empty space below the rows are ignored.
	before := a.transactions.cursor
	a = sendMouse(t, a, leftClick(30, rowY-1), leftClick(30, rowY+6))
	if a.transactions.cursor != before || a.form != nil {
		t.Fatalf("stray click changed cursor to %d or opened a form", a.transactions.cursor)
	}
}

func TestMouseRowsAccountForFilterChips(t *testing.T) {
	a := testApp(t)
	addTUITx(t, &a, "Coffee", 300, false)
	addTUITx(t, &a, "Taxi", 500, false)
	a = send(t, a, "2", "/", "Taxi", "enter")
	if a.transactions.chips() == "" {
		t.Fatal("search should render a filter chip line")
	}
	if len(a.transactions.txs) != 1 {
		t.Fatalf("filtered txs = %d, want 1", len(a.transactions.txs))
	}
	// The chip line pushes the table down one row.
	rowY := a.bodyTop() + 1 + 5
	a = sendMouse(t, a, leftClick(30, rowY))
	if a.transactions.cursor != 0 || a.form != nil {
		t.Fatalf("first click: cursor=%d form=%v", a.transactions.cursor, a.form != nil)
	}
	a = sendMouse(t, a, leftClick(30, rowY))
	if a.form == nil {
		t.Fatal("double-click on the filtered row should edit it")
	}
}

func TestMouseWheelScrollsSelection(t *testing.T) {
	a := testApp(t)
	for i := 0; i < 8; i++ {
		addTUITx(t, &a, fmt.Sprintf("Tx %d", i), int64(100+i), false)
	}
	a = send(t, a, "2")
	a = sendMouse(t, a, wheelMsg(30, 10, true))
	if a.transactions.cursor != mouseWheelStep {
		t.Fatalf("after wheel down cursor = %d, want %d", a.transactions.cursor, mouseWheelStep)
	}
	a = sendMouse(t, a, wheelMsg(30, 10, true))
	if want := 2 * mouseWheelStep; a.transactions.cursor != want {
		t.Fatalf("after second wheel down cursor = %d, want %d", a.transactions.cursor, want)
	}
	a = sendMouse(t, a, wheelMsg(30, 10, false))
	if a.transactions.cursor != mouseWheelStep {
		t.Fatalf("after wheel up cursor = %d, want %d", a.transactions.cursor, mouseWheelStep)
	}
	a = sendMouse(t, a, wheelMsg(30, 10, true), wheelMsg(30, 10, true), wheelMsg(30, 10, true))
	if want := len(a.transactions.txs) - 1; a.transactions.cursor != want {
		t.Fatalf("wheel past the end left cursor at %d, want %d", a.transactions.cursor, want)
	}

	// Wheel is ignored while a form is open.
	a = send(t, a, "n")
	before := a.transactions.cursor
	a = sendMouse(t, a, wheelMsg(30, 10, false))
	if a.transactions.cursor != before {
		t.Fatalf("wheel with form open moved cursor to %d", a.transactions.cursor)
	}
}

func TestMouseFormFieldFocusAndSelectArrows(t *testing.T) {
	a := testApp(t)
	if _, err := a.store.AddAccount("Savings", "savings", 0); err != nil {
		t.Fatal(err)
	}
	a.transactions.refresh()
	a = send(t, a, "2", "n")
	if a.form == nil {
		t.Fatal("expected the new transaction form")
	}
	// Width 100: body inner starts at x=20; the 72-wide form box is padded by
	// 3 inside the 79-wide body, so its interior starts at x=24. Its first
	// line (the title) sits at row 3.
	const x0, y0 = 24, 3
	if !strings.Contains(viewLine(a, y0), "New transaction") {
		t.Fatalf("row %d = %q, want the form title", y0, viewLine(a, y0))
	}
	// Field layout: Amount(2,3), Description(5,6), Account(8,9)…
	accountLine := viewLine(a, y0+9)
	if !strings.Contains(accountLine, "‹") || !strings.Contains(accountLine, "Cash") {
		t.Fatalf("account widget line = %q, want the Cash selector", accountLine)
	}
	if a.form.focus != 0 {
		t.Fatalf("initial focus = %d, want 0", a.form.focus)
	}

	// Clicking a field's label focuses it and typing goes into that input.
	a = sendMouse(t, a, leftClick(x0+4, y0+5)) // Description label
	if a.form.focus != 1 {
		t.Fatalf("focus after clicking Description = %d, want 1", a.form.focus)
	}
	a = send(t, a, "oops")
	if got := a.form.fields[1].value(); got != "oops" {
		t.Fatalf("description value = %q, want oops", got)
	}

	// Clicking the right arrow of the Account selector focuses it and cycles
	// to the next option; the left arrow cycles back.
	rightArrowX := x0 + 4 + lipgloss.Width("Cash") + 1
	a = sendMouse(t, a, leftClick(rightArrowX, y0+9))
	if a.form.focus != 2 {
		t.Fatalf("focus after clicking Account arrow = %d, want 2", a.form.focus)
	}
	if got := a.form.fields[2].value(); got != "Savings" {
		t.Fatalf("account after right arrow click = %q, want Savings", got)
	}
	if line := viewLine(a, y0+9); !strings.Contains(line, "Savings") {
		t.Fatalf("account widget line = %q, want Savings", line)
	}
	a = sendMouse(t, a, leftClick(x0+2, y0+9)) // left arrow
	if got := a.form.fields[2].value(); got != "Cash" {
		t.Fatalf("account after left arrow click = %q, want Cash", got)
	}

	// Clicking outside the form box leaves focus alone.
	a = sendMouse(t, a, leftClick(10, y0+5), leftClick(97, y0+5))
	if a.form.focus != 2 {
		t.Fatalf("stray form click moved focus to %d, want 2", a.form.focus)
	}

	// Right-click cancels the form.
	a = sendMouse(t, a, rightClick(x0, y0))
	if a.form != nil {
		t.Fatal("right-click should cancel the form")
	}
}

func TestMouseFormMultiSelectClicks(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	withMouseClock(t, &now)

	a := testApp(t)
	a.form = newForm("Multi test", []fieldSpec{
		{Label: "Pick", Options: []string{"a", "b", "c"}, Multi: true},
		{Label: "Note"},
	}, nil)
	const x0, y0 = 24, 3

	// Widget line is interior line 3: "  ‹ [ ] a ›".
	valueX := x0 + 5
	a = sendMouse(t, a, leftClick(valueX, y0+3))
	if got := a.form.fields[0].selectedNames(); len(got) != 1 || got[0] != "a" {
		t.Fatalf("after clicking value: %v, want [a]", got)
	}
	// The "selected: a" line shifts the second field down; the first stays.
	if a.form.focus != 0 {
		t.Fatalf("focus = %d, want 0", a.form.focus)
	}

	// Right arrow advances the multi cursor to b, then clicking the value
	// toggles it.
	rightArrowX := x0 + 4 + lipgloss.Width("[x] a") + 1
	a = sendMouse(t, a, leftClick(rightArrowX, y0+3))
	if a.form.fields[0].multiCursor != 1 {
		t.Fatalf("multiCursor = %d, want 1", a.form.fields[0].multiCursor)
	}
	a = sendMouse(t, a, leftClick(valueX, y0+3))
	if got := a.form.fields[0].selectedNames(); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("selected = %v, want [a b]", got)
	}

	// Left arrow goes back to a.
	a = sendMouse(t, a, leftClick(x0+2, y0+3))
	if a.form.fields[0].multiCursor != 0 {
		t.Fatalf("multiCursor after left arrow = %d, want 0", a.form.fields[0].multiCursor)
	}

	// The Note field shifted down by the "selected: …" line: label 5, widget 6.
	a = sendMouse(t, a, leftClick(x0+4, y0+6))
	if a.form.focus != 1 {
		t.Fatalf("focus after clicking Note = %d, want 1", a.form.focus)
	}
	a = send(t, a, "hi")
	if got := a.form.fields[1].value(); got != "hi" {
		t.Fatalf("note value = %q, want hi", got)
	}
}

func TestMouseRightClickGoesBack(t *testing.T) {
	a := testApp(t)

	a = send(t, a, "=")
	if !a.calc.open {
		t.Fatal("expected the calculator to open")
	}
	a = sendMouse(t, a, rightClick(30, 10))
	if a.calc.open {
		t.Fatal("right-click should close the calculator")
	}

	a = send(t, a, "2", "n")
	if a.form == nil {
		t.Fatal("expected a form")
	}
	a = sendMouse(t, a, rightClick(30, 10))
	if a.form != nil {
		t.Fatal("right-click should cancel the form")
	}

	if _, err := a.store.AddPerson("Alice"); err != nil {
		t.Fatal(err)
	}
	a = send(t, a, "8", "enter")
	if !a.friends.detail {
		t.Fatal("expected friend history")
	}
	a = sendMouse(t, a, rightClick(30, 10))
	if a.friends.detail {
		t.Fatal("right-click should leave friend history")
	}

	// Settings rows: Currency(0), Default account(1), Theme(2), Import rules(3).
	a = send(t, a, "9", "j", "j", "j", "enter")
	if !a.settings.rulesMode {
		t.Fatal("expected the import rules list")
	}
	a = sendMouse(t, a, rightClick(30, 10))
	if a.settings.rulesMode {
		t.Fatal("right-click should leave the import rules list")
	}

	// On a plain screen right-click is a no-op.
	a = send(t, a, "1")
	before := a.screen
	a = sendMouse(t, a, rightClick(30, 10))
	if a.screen != before || a.form != nil || a.calc.open {
		t.Fatal("right-click on the dashboard should do nothing")
	}
}

func TestMouseRowsSelectAndOpenOnAllScreens(t *testing.T) {
	a := testApp(t)
	now := clock().Format("2006-01-02")
	acc, err := a.store.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddAccount("Savings", "savings", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddBill(model.NewBill{
		Name: "Rent", AccountID: acc.ID, Amount: 1200_00,
		Frequency: "monthly", NextDue: now,
	}); err != nil {
		t.Fatal(err)
	}
	cat, err := a.store.CategoryByName("Groceries")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.SetBudget(cat.ID, 400_00); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddGoal("Trip", 2000_00, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddPerson("Alice"); err != nil {
		t.Fatal(err)
	}
	a.refreshAll()
	rowY := a.bodyTop() + 1 + 4

	// Accounts: rows are sorted by name (Cash, Savings); double-click opens edit.
	a = send(t, a, "3")
	a = sendMouse(t, a, leftClick(30, rowY+1))
	if a.accounts.cursor != 1 || a.form != nil {
		t.Fatalf("accounts click: cursor=%d form=%v", a.accounts.cursor, a.form != nil)
	}
	a = sendMouse(t, a, leftClick(30, rowY+1))
	if a.form == nil || !strings.Contains(a.form.title, "Savings") {
		t.Fatalf("accounts double-click form = %v, want edit Savings", a.form)
	}
	a = sendMouse(t, a, rightClick(30, rowY))

	// Recurring, Budgets and Goals open their edit forms on double-click.
	for _, tc := range []struct {
		key  string
		name string
	}{
		{"4", "bill"},
		{"6", "budget"},
		{"7", "goal"},
	} {
		a = send(t, a, tc.key)
		a = sendMouse(t, a, leftClick(30, rowY))
		if a.form != nil {
			t.Fatalf("%s: single click should not open a form", tc.name)
		}
		a = sendMouse(t, a, leftClick(30, rowY))
		if a.form == nil {
			t.Fatalf("%s: double-click should open the edit form", tc.name)
		}
		a = sendMouse(t, a, rightClick(30, rowY))
		if a.form != nil {
			t.Fatalf("%s: right-click should close the form", tc.name)
		}
	}

	// Friends: double-click opens the person's history.
	a = send(t, a, "8")
	a = sendMouse(t, a, leftClick(30, rowY))
	if a.friends.detail {
		t.Fatal("friends: single click should not open history")
	}
	a = sendMouse(t, a, leftClick(30, rowY))
	if !a.friends.detail || a.friends.personName != "Alice" {
		t.Fatalf("friends double-click: detail=%v person=%q", a.friends.detail, a.friends.personName)
	}
	a = sendMouse(t, a, rightClick(30, rowY))

	// Settings: double-click on Theme (row 2) opens its edit form.
	a = send(t, a, "9")
	a = sendMouse(t, a, leftClick(30, rowY+2))
	if a.settings.cursor != 2 || a.form != nil {
		t.Fatalf("settings click: cursor=%d form=%v", a.settings.cursor, a.form != nil)
	}
	a = sendMouse(t, a, leftClick(30, rowY+2))
	if a.form == nil || a.form.title != "Theme" {
		t.Fatalf("settings double-click form = %v, want Theme", a.form)
	}
}
