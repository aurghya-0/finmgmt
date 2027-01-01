package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestStatusAutoClears(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "2", "x") // "Filters cleared"
	if a.status == "" {
		t.Fatal("expected a status message after clearing filters")
	}
	seq := a.statusSeq
	m, _ := a.Update(statusExpiredMsg{seq: seq})
	a = m.(App)
	if a.status != "" {
		t.Errorf("status = %q after expiry, want empty", a.status)
	}
}

func TestStaleStatusTickDoesNotClearNewerStatus(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "2", "x")
	oldSeq := a.statusSeq
	a = send(t, a, "s") // "Sorted by date"
	cur := a.status
	m, _ := a.Update(statusExpiredMsg{seq: oldSeq})
	a = m.(App)
	if a.status != cur {
		t.Errorf("stale tick cleared newer status: got %q, want %q", a.status, cur)
	}
	m, _ = a.Update(statusExpiredMsg{seq: a.statusSeq})
	a = m.(App)
	if a.status != "" {
		t.Errorf("current tick did not clear status: %q", a.status)
	}
}

func TestErrorStatusDoesNotScheduleAutoClear(t *testing.T) {
	a := testApp(t)
	if _, err := a.store.AccountByName("Cash"); err != nil {
		t.Fatal(err)
	}
	// Transfers need two accounts; pressing t with only Cash is an error.
	m, _ := a.Update(key("2"))
	a = m.(App)
	m, cmd := a.Update(key("t"))
	a = m.(App)
	if !a.isErr || a.status == "" {
		t.Fatalf("expected error status, got %q (isErr=%v)", a.status, a.isErr)
	}
	if cmd != nil {
		t.Error("error status should not schedule an auto-clear")
	}
}

func TestFuzzyMatchAndRank(t *testing.T) {
	cases := []struct {
		query, candidate string
		want             bool
	}{
		{"", "Dashboard", true},
		{"dsh", "Dashboard", true},
		{"db", "Dashboard", true},
		{"BILLS", "Bills", true},
		{"new t", "New transaction", true},
		{"zzz", "Dashboard", false},
		{"dashx", "Dashboard", false},
	}
	for _, c := range cases {
		_, ok := fuzzyMatch(c.query, c.candidate)
		if ok != c.want {
			t.Errorf("fuzzyMatch(%q, %q) ok = %v, want %v", c.query, c.candidate, ok, c.want)
		}
	}
	if ranked := rankMatches("bud", paletteCommands); len(ranked) == 0 || ranked[0] != "Budgets" {
		t.Errorf("rankMatches(bud) = %v, want Budgets first", ranked)
	}
	if ranked := rankMatches("pay due", paletteCommands); len(ranked) == 0 || ranked[0] != "Pay due bills" {
		t.Errorf("rankMatches(pay due) = %v, want Pay due bills first", ranked)
	}
	if ranked := rankMatches("new t", paletteCommands); len(ranked) == 0 || ranked[0] != "New transaction" {
		t.Errorf("rankMatches(new t) = %v, want New transaction first", ranked)
	}
}

func TestPaletteFuzzyNavigationAndAction(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "ctrl+k", "dsh", "enter")
	if a.form != nil {
		t.Fatalf("palette should close, error: %q", a.form.err)
	}
	if a.screen != screenDashboard {
		t.Errorf("screen = %v, want dashboard", a.screen)
	}

	// Pay due bills with no bills reports a status, no error.
	a = send(t, a, "ctrl+k", "pay due", "enter")
	if a.form != nil {
		t.Fatalf("palette should close, error: %q", a.form.err)
	}
	if a.isErr || a.status != "No due bills" {
		t.Errorf("status = %q isErr=%v, want No due bills", a.status, a.isErr)
	}
}

func TestPaletteBackupNow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FINMGMT_DIR", dir)
	a := testApp(t)
	a = send(t, a, "ctrl+k", "bkp", "enter")
	if a.isErr {
		t.Fatalf("backup via palette failed: %s", a.status)
	}
	if !strings.Contains(a.status, "Backup written to") {
		t.Errorf("status = %q, want backup confirmation", a.status)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil || len(entries) == 0 {
		t.Errorf("no backup file created (err=%v, entries=%d)", err, len(entries))
	}
}

func TestNarrowLayoutCompactTabs(t *testing.T) {
	a := testApp(t)
	m, _ := a.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
	a = m.(App)
	out := a.View()
	if strings.Contains(out, "MENU") {
		t.Error("sidebar should be hidden below 70 columns")
	}
	if !strings.Contains(out, "1 Dash") {
		t.Errorf("compact tab strip missing from view:\n%s", out)
	}
	a = send(t, a, "4")
	out = a.View()
	if !strings.Contains(out, "4 Recur") {
		t.Errorf("active tab missing from view:\n%s", out)
	}
	if lines := strings.Split(out, "\n"); len(lines) > a.height {
		t.Errorf("view has %d lines, exceeds height %d", len(lines), a.height)
	}
}

func TestThemeSetting(t *testing.T) {
	a := testApp(t)
	t.Cleanup(func() { applyTheme(themeDefault) })

	// Settings rows: currency, default_account, theme, backup...
	a = send(t, a, "9", "down", "down", "enter", "right", "enter")
	if a.form != nil {
		t.Fatalf("theme form should close, error: %q", a.form.err)
	}
	if got := a.store.GetSetting("theme", themeDefault); got != themeHighContrast {
		t.Fatalf("theme setting = %q, want %q", got, themeHighContrast)
	}
	if !styleGood.GetBold() {
		t.Error("high-contrast theme should make positive styles bold")
	}
	if out := a.View(); out == "" {
		t.Error("view empty under high-contrast theme")
	}

	if err := a.store.SetSetting("theme", themeMono); err != nil {
		t.Fatal(err)
	}
	_ = New(a.store)
	if _, noColor := styleTitle.GetForeground().(lipgloss.NoColor); !noColor {
		t.Errorf("mono title foreground = %v, want no colour", styleTitle.GetForeground())
	}
	if !styleTitle.GetBold() {
		t.Error("mono title should stay bold for hierarchy")
	}
}

func TestInlineValidationOnTab(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "2", "n", "abc", "tab")
	if a.form == nil {
		t.Fatal("form should stay open on invalid amount")
	}
	if a.form.focus != 0 {
		t.Errorf("focus moved to %d despite invalid field", a.form.focus)
	}
	if a.form.err == "" || a.form.errAt != 0 {
		t.Errorf("err=%q errAt=%d, want error attached to field 0", a.form.err, a.form.errAt)
	}
	if out := a.View(); !strings.Contains(out, a.form.err) {
		t.Errorf("inline error not rendered in form view:\n%s", out)
	}
	// Editing the field clears the error and lets tab advance again.
	a = send(t, a, "ctrl+u", "12.50", "tab")
	if a.form == nil {
		t.Fatal("form closed unexpectedly")
	}
	if a.form.focus != 1 || a.form.err != "" {
		t.Errorf("after fixing amount: focus=%d err=%q, want focus=1 err empty", a.form.focus, a.form.err)
	}
}

func TestInlineValidationBlocksEnter(t *testing.T) {
	a := testApp(t)
	// Move to the Date field (index 4) and enter garbage.
	a = send(t, a, "2", "n", "12.50", "tab", "Coffee", "tab", "tab", "tab", "ctrl+u", "notadate", "enter")
	if a.form == nil {
		t.Fatal("form closed despite invalid date")
	}
	if a.form.errAt != 4 {
		t.Errorf("errAt = %d, want 4 (date field); err=%q", a.form.errAt, a.form.err)
	}
}

func TestUndoStackLIFOAndBound(t *testing.T) {
	a := testApp(t)
	acc, err := a.store.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	for _, desc := range []string{"First", "Second"} {
		if _, err := a.store.AddTransaction(model.NewTransaction{
			AccountID: acc.ID, Amount: 500, Direction: "out", Description: desc,
			Date: time.Now().Format("2006-01-02"),
		}); err != nil {
			t.Fatal(err)
		}
	}
	a.transactions.refresh()
	a = send(t, a, "2", "d", "enter")
	a = send(t, a, "d", "enter")
	if len(a.transactions.txs) != 0 {
		t.Fatalf("expected 0 transactions after two deletes, got %d", len(a.transactions.txs))
	}
	a = send(t, a, "u")
	if len(a.transactions.txs) != 1 {
		t.Fatalf("first undo restored %d transactions, want 1", len(a.transactions.txs))
	}
	a = send(t, a, "u")
	if len(a.transactions.txs) != 2 {
		t.Fatalf("second undo restored %d transactions, want 2", len(a.transactions.txs))
	}
	a = send(t, a, "u")
	if a.status != "Nothing to undo" {
		t.Errorf("third undo status = %q, want Nothing to undo", a.status)
	}

	for i := 0; i < undoLimit+5; i++ {
		a.pushUndo(func() (string, error) { return "", nil })
	}
	if len(a.undoStack) != undoLimit {
		t.Errorf("undo stack size = %d, want %d", len(a.undoStack), undoLimit)
	}
}

func TestUndoTransactionEdit(t *testing.T) {
	a := testApp(t)
	acc, err := a.store.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 500, Direction: "out", Description: "Coffee",
		Date: time.Now().Format("2006-01-02"),
	}); err != nil {
		t.Fatal(err)
	}
	a.transactions.refresh()
	a = send(t, a, "2", "e", "ctrl+u", "20", "tab", "ctrl+u", "Tea", "enter")
	txs := a.transactions.txs
	if len(txs) != 1 || txs[0].Amount != 2000 || txs[0].Description != "Tea" {
		t.Fatalf("edit failed: %+v", txs)
	}
	a = send(t, a, "u")
	txs = a.transactions.txs
	if len(txs) != 1 || txs[0].Amount != 500 || txs[0].Description != "Coffee" {
		t.Errorf("undo edit failed: %+v", txs)
	}
}
