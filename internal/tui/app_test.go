package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func testApp(t *testing.T) App {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	s := store.New(d)
	if err := s.Seed(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	a := New(s)
	m, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	return m.(App)
}

func billFixture(accountID int64) model.NewBill {
	return model.NewBill{
		Name: "Rent", AccountID: accountID, Amount: 1200_00,
		Frequency: "monthly", NextDue: "2027-01-01",
	}
}

func key(s string) tea.KeyMsg {
	switch s {
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}
	case "ctrl+k":
		return tea.KeyMsg{Type: tea.KeyCtrlK}
	case "ctrl+s":
		return tea.KeyMsg{Type: tea.KeyCtrlS}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func send(t *testing.T, a App, keys ...string) App {
	t.Helper()
	for _, k := range keys {
		m, _ := a.Update(key(k))
		a = m.(App)
	}
	return a
}

func TestScreensRender(t *testing.T) {
	a := testApp(t)
	for _, k := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "tab", "tab"} {
		a = send(t, a, k)
		out := a.View()
		if out == "" || !strings.Contains(out, "finmgmt") {
			t.Fatalf("screen after %q rendered unexpectedly: %q", k, out)
		}
	}
}

func TestAddTransactionThroughForm(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "2", "n")
	if a.form == nil {
		t.Fatal("pressing n should open the new transaction form")
	}
	// Fields: amount, description, account (select), category (select),
	// date, type (select), notes.
	a = send(t, a, "12.50", "tab", "Coffee", "tab", "tab", "right", "tab", "tab", "tab", "tab", "enter")
	if a.form != nil {
		t.Fatalf("form should close after submit, error shown: %q", a.form.err)
	}
	if len(a.transactions.txs) != 1 {
		t.Fatalf("expected 1 transaction, got %d", len(a.transactions.txs))
	}
	tx := a.transactions.txs[0]
	if tx.Amount != 1250 || tx.Description != "Coffee" || tx.CategoryName != "Dining" {
		t.Errorf("unexpected transaction: %+v", tx)
	}
	if tx.Direction != "out" {
		t.Errorf("direction = %q, want out", tx.Direction)
	}
}

func TestEditTransactionThroughForm(t *testing.T) {
	a := testApp(t)
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: 1, Amount: 500, Direction: "out", Description: "Coffee",
		Date: time.Now().Format("2006-01-02"),
	}); err != nil {
		t.Fatal(err)
	}
	a.transactions.refresh()
	a = send(t, a, "2", "e", "ctrl+u", "20", "tab", "ctrl+u", "Tea", "enter")
	if a.form != nil {
		t.Fatalf("form should close, error: %q", a.form.err)
	}
	txs := a.transactions.txs
	if len(txs) != 1 || txs[0].Amount != 2000 || txs[0].Description != "Tea" {
		t.Errorf("transaction not updated: %+v", txs)
	}
}

func TestFormValidationErrorKeepsFormOpen(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "2", "n", "not-a-number", "enter")
	if a.form == nil {
		t.Fatal("form should stay open on invalid amount")
	}
	if a.form.err == "" {
		t.Fatal("expected a validation error")
	}
	a = send(t, a, "esc")
	if a.form != nil {
		t.Fatal("esc should close the form")
	}
}

func TestTransferThroughForm(t *testing.T) {
	a := testApp(t)
	if _, err := a.store.AddAccount("Savings", "savings", 0); err != nil {
		t.Fatal(err)
	}
	a.transactions.refresh()
	a = send(t, a, "2", "t")
	if a.form == nil {
		t.Fatal("expected transfer form")
	}
	// Focus starts on the first text field (Amount); from/to are selects.
	a = send(t, a, "100", "enter")
	if a.form != nil {
		t.Fatalf("form should close, error: %q", a.form.err)
	}
	txs, err := a.store.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("expected two transfer entries, got %d", len(txs))
	}
	sum, err := a.store.MonthSummary(time.Now().Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	if sum.Income != 0 || sum.Expense != 0 {
		t.Errorf("transfer leaked into report: %+v", sum)
	}
}

func TestPayBillFlow(t *testing.T) {
	a := testApp(t)
	acc, err := a.store.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddBill(billFixture(acc.ID)); err != nil {
		t.Fatal(err)
	}
	a.bills.refresh()
	a = send(t, a, "4", "p")
	if a.form == nil {
		t.Fatal("pressing p should open the pay confirmation")
	}
	a = send(t, a, "enter")
	if a.form != nil {
		t.Fatalf("confirmation should close, error: %q", a.form.err)
	}
	bills, err := a.store.Bills(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(bills) != 1 || bills[0].NextDue == "2027-01-01" {
		t.Errorf("bill should have advanced past its due date: %+v", bills)
	}
}

func TestBudgetThroughForm(t *testing.T) {
	a := testApp(t)
	// Screen 6 is Budgets; category is a select, focus starts on the amount.
	a = send(t, a, "6", "n", "300", "enter")
	if a.form != nil {
		t.Fatalf("form should close, error: %q", a.form.err)
	}
	budgets, err := a.store.Budgets(time.Now().Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 1 || budgets[0].Amount != 300_00 {
		t.Errorf("budget = %+v, want one with amount 30000", budgets)
	}
}

func TestGoalAndContribution(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "7", "n", "Trip", "tab", "2000", "enter")
	if a.form != nil {
		t.Fatalf("form should close, error: %q", a.form.err)
	}
	goals, err := a.store.Goals()
	if err != nil {
		t.Fatal(err)
	}
	if len(goals) != 1 || goals[0].Target != 2000_00 {
		t.Fatalf("goals = %+v", goals)
	}
	a = send(t, a, "c", "150", "enter")
	g, err := a.store.GoalByID(goals[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Saved != 150_00 {
		t.Errorf("saved = %d, want 15000", g.Saved)
	}
}

func TestCurrencySetting(t *testing.T) {
	a := testApp(t)
	before := a.store.Currency()
	a = send(t, a, "9", "enter", "right", "enter")
	if a.form != nil {
		t.Fatalf("form should close after submit, error: %q", a.form.err)
	}
	got := a.store.Currency()
	if got == before {
		t.Errorf("currency unchanged at %q", got)
	}
	if !money.Known(got) {
		t.Errorf("currency %q has no symbol", got)
	}
	if a.settings.sym != money.Symbol(got) {
		t.Errorf("settings symbol = %q, want %q", a.settings.sym, money.Symbol(got))
	}
}

func TestDefaultAccountSetting(t *testing.T) {
	a := testApp(t)
	if _, err := a.store.AddAccount("Checking", "checking", 0); err != nil {
		t.Fatal(err)
	}
	a.settings.refresh()
	// Options: (auto), Cash, Checking. Move to Checking and save.
	a = send(t, a, "9", "down", "enter", "right", "right", "enter")
	if a.form != nil {
		t.Fatalf("form should close after submit, error: %q", a.form.err)
	}
	if got := a.store.DefaultAccountName(); got != "Checking" {
		t.Errorf("default account = %q, want Checking", got)
	}
}

func TestSearchAndClear(t *testing.T) {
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
	a = send(t, a, "2", "/", "Coffee", "enter")
	if a.transactions.search != "Coffee" {
		t.Fatalf("search = %q, want Coffee", a.transactions.search)
	}
	if len(a.transactions.txs) != 1 {
		t.Errorf("expected 1 matching transaction, got %d", len(a.transactions.txs))
	}
	a = send(t, a, "x")
	if a.transactions.search != "" {
		t.Errorf("search not cleared: %q", a.transactions.search)
	}
}

func TestUndoDelete(t *testing.T) {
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
	a = send(t, a, "2", "d", "enter")
	if len(a.transactions.txs) != 0 {
		t.Fatalf("transaction should be deleted, have %d", len(a.transactions.txs))
	}
	a = send(t, a, "u")
	if len(a.transactions.txs) != 1 {
		t.Errorf("undo should restore the transaction, have %d", len(a.transactions.txs))
	}
}

func TestCommandPaletteNavigation(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "ctrl+k")
	if a.form == nil {
		t.Fatal("ctrl+k should open the palette")
	}
	a = send(t, a, "Bills", "enter")
	if a.form != nil {
		t.Fatalf("palette should close, error: %q", a.form.err)
	}
	if a.screen != screenBills {
		t.Errorf("screen = %v, want bills", a.screen)
	}
}

func TestReportsExportPDF(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FINMGMT_DIR", dir)
	a := testApp(t)
	a = send(t, a, "5", "p")
	if a.isErr {
		t.Fatalf("pdf export failed: %s", a.status)
	}
	path := filepath.Join(dir, "reports", "finmgmt-"+time.Now().Format("2006-01")+".pdf")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read exported pdf: %v", err)
	}
	if !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("exported file is not a PDF")
	}
}
