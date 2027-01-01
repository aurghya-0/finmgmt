package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func balanceOf(t *testing.T, a App, name string) int64 {
	t.Helper()
	summary, err := a.store.FriendBalances()
	if err != nil {
		t.Fatal(err)
	}
	for _, fb := range summary.People {
		if fb.Name == name {
			return fb.Balance
		}
	}
	t.Fatalf("no friend %q in %+v", name, summary.People)
	return 0
}

func addTUITx(t *testing.T, a *App, desc string, amount int64, in bool) int64 {
	t.Helper()
	acc, err := a.store.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	dir := "out"
	if in {
		dir = "in"
	}
	id, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: amount, Direction: dir,
		Description: desc, Date: clock().Format("2006-01-02"),
	})
	if err != nil {
		t.Fatal(err)
	}
	a.refreshAll()
	return id
}

func findTx(t *testing.T, a App, desc string) *model.Transaction {
	t.Helper()
	txs, err := a.store.Transactions(store.TransactionFilter{Search: desc})
	if err != nil {
		t.Fatal(err)
	}
	for i := range txs {
		if txs[i].Description == desc {
			return &txs[i]
		}
	}
	t.Fatalf("transaction %q not found in %+v", desc, txs)
	return nil
}

func TestFriendsSplitLoanAndSettleFlow(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "8")
	out := a.View()
	if !containsAll(out, "Friends & splits", "No friends yet") {
		t.Fatalf("empty friends view unexpected:\n%s", out)
	}
	// Lend/borrow/settle need at least one friend.
	a = send(t, a, "l")
	if !a.isErr || !strings.Contains(a.status, "Add a friend first") {
		t.Errorf("lend without friends status = %q isErr=%v", a.status, a.isErr)
	}
	a = send(t, a, "p")
	if !a.isErr || !strings.Contains(a.status, "Add a friend first") {
		t.Errorf("settle without friends status = %q isErr=%v", a.status, a.isErr)
	}

	// Splits must be attached to a real transaction. Add Coffee first and
	// Pizza second so the picker defaults to Pizza (newest first).
	coffeeTx := addTUITx(t, &a, "Coffee", 10_00, false)
	pizzaTx := addTUITx(t, &a, "Pizza", 36_00, false)
	_ = coffeeTx

	// Split Pizza via Friends -> s. The picker defaults to the newest
	// eligible transaction (Pizza) and focus starts in "Add names".
	a = send(t, a, "s", "Alice, Bob", "enter")
	if a.form != nil {
		t.Fatalf("split form still open: %q", a.form.err)
	}
	if a.status != "Split added" {
		t.Errorf("status = %q, want Split added", a.status)
	}
	exp, err := a.store.SharedExpenseByTransactionID(pizzaTx)
	if err != nil {
		t.Fatalf("Pizza split not attached to tx: %v", err)
	}
	if exp.TransactionID != pizzaTx || exp.Description != "Pizza" || exp.Amount != 36_00 {
		t.Errorf("pizza split = %+v", exp)
	}
	if got := balanceOf(t, a, "Alice"); got != 12_00 {
		t.Errorf("Alice balance = %d, want 1200", got)
	}
	if got := balanceOf(t, a, "Bob"); got != 12_00 {
		t.Errorf("Bob balance = %d, want 1200", got)
	}
	out = a.View()
	if !containsAll(out, "Alice", "Bob", "+$12.00", "owes you",
		"owed to you $24.00 · you owe $0.00") {
		t.Errorf("friends view after split:\n%s", out)
	}

	// Split Coffee from the Transactions screen using S. The saved names
	// appear as a multi-select: space toggles Alice, right+space toggles Bob.
	a = send(t, a, "2")
	if a.transactions.cursor != 0 || a.transactions.txs[0].Description != "Pizza" {
		t.Fatalf("expected Pizza selected first, got cursor %d txs %+v", a.transactions.cursor, a.transactions.txs)
	}
	// An already-split transaction is rejected.
	a = send(t, a, "S")
	if !a.isErr || !strings.Contains(a.status, "already split") {
		t.Errorf("duplicate split status = %q isErr=%v", a.status, a.isErr)
	}
	a = send(t, a, "j", "S")
	if a.form == nil {
		t.Fatal("S should open the split form for an eligible transaction")
	}
	// shift+tab moves from "Add names" back to the saved-friends multi-select.
	a = send(t, a, "shift+tab", " ", "right", " ", "enter")
	if a.form != nil {
		t.Fatalf("transaction split form still open: %q", a.form.err)
	}
	if a.status != "Split added" {
		t.Errorf("status = %q, want Split added", a.status)
	}
	if got := balanceOf(t, a, "Alice"); got != 15_33 {
		t.Errorf("Alice balance = %d, want 1533", got)
	}
	if got := balanceOf(t, a, "Bob"); got != 15_33 {
		t.Errorf("Bob balance = %d, want 1533", got)
	}
	if se, err := a.store.SharedExpenseByTransactionID(coffeeTx); err != nil || se.ID == 0 {
		t.Errorf("Coffee split not attached: %+v, %v", se, err)
	}
	out = a.View()
	if a.screen == screenTransactions && !containsAll(out, "Coffee") {
		t.Errorf("transactions view unexpected:\n%s", out)
	}

	// Back to Friends; lend $50 to the selected friend (Alice, first).
	a = send(t, a, "8", "l", "tab", "50", "tab", "tab", "Concert", "enter")
	if a.form != nil {
		t.Fatalf("lend form still open: %q", a.form.err)
	}
	if a.status != "Loan recorded" {
		t.Errorf("status = %q, want Loan recorded", a.status)
	}
	if got := balanceOf(t, a, "Alice"); got != 65_33 {
		t.Errorf("Alice balance after lending = %d, want 6533", got)
	}
	out = a.View()
	if !containsAll(out, "+$65.33") {
		t.Errorf("friends view after lending:\n%s", out)
	}

	// Person detail shows activity with signed changes.
	a = send(t, a, "enter")
	out = a.View()
	if !containsAll(out, "esc back", "Alice owes you $65.33", "lent", "Concert",
		"+$50.00", "split", "Pizza", "+$12.00", "Coffee", "+$3.33") {
		t.Errorf("detail view unexpected:\n%s", out)
	}

	// Settle auto-fills the outstanding balance and chooses the direction;
	// the settlement is added as an account transaction.
	a = send(t, a, "p")
	if a.form == nil {
		t.Fatal("settle form did not open")
	}
	if got := a.form.fields[1].value(); got != "65.33" {
		t.Errorf("settle default amount = %q, want 65.33", got)
	}
	a = send(t, a, "enter")
	if a.form != nil {
		t.Fatalf("settle form still open: %q", a.form.err)
	}
	if a.status != "Payment recorded" {
		t.Errorf("status = %q, want Payment recorded", a.status)
	}
	if got := balanceOf(t, a, "Alice"); got != 0 {
		t.Errorf("Alice balance after settle = %d, want 0", got)
	}
	settleTx := findTx(t, a, "Settlement from Alice")
	if settleTx.Direction != "in" || settleTx.Amount != 65_33 || settleTx.AccountName != "Cash" {
		t.Errorf("settlement transaction = %+v", settleTx)
	}
	out = a.View()
	if !containsAll(out, "Alice is settled up", "they paid", "-$65.33") {
		t.Errorf("detail after settle:\n%s", out)
	}

	// Delete the settlement activity: it also removes the account transaction;
	// undo restores both. Activity order on the same day: lend, repay_in, splits.
	a = send(t, a, "j", "x", "enter")
	if a.form != nil {
		t.Fatalf("delete settlement confirm still open: %q", a.form.err)
	}
	if a.status != "Entry deleted" {
		t.Errorf("delete settlement status = %q, want Entry deleted", a.status)
	}
	if got := balanceOf(t, a, "Alice"); got != 65_33 {
		t.Errorf("Alice balance after delete settlement = %d, want 6533", got)
	}
	if txs, _ := a.store.Transactions(store.TransactionFilter{Search: "Settlement from Alice"}); len(txs) != 0 {
		t.Errorf("settlement transaction not removed: %+v", txs)
	}
	a = send(t, a, "u")
	if a.status != "Entry restored" {
		t.Errorf("undo settlement status = %q, want Entry restored", a.status)
	}
	if got := balanceOf(t, a, "Alice"); got != 0 {
		t.Errorf("Alice balance after undo settle = %d, want 0", got)
	}
	if txs, _ := a.store.Transactions(store.TransactionFilter{Search: "Settlement from Alice"}); len(txs) != 1 {
		t.Errorf("settlement transaction not restored: %+v", txs)
	}

	// Back to the list; borrow $20 from Bob -> I owe him.
	a = send(t, a, "esc", "j", "b", "tab", "20", "enter")
	if a.form != nil {
		t.Fatalf("borrow form still open: %q", a.form.err)
	}
	if a.status != "Borrowing recorded" {
		t.Errorf("status = %q, want Borrowing recorded", a.status)
	}
	if got := balanceOf(t, a, "Bob"); got != -4_67 {
		t.Errorf("Bob balance after borrowing = %d, want -467", got)
	}
	out = a.View()
	if !containsAll(out, "-$4.67", "you owe",
		"owed to you $0.00 · you owe $4.67") {
		t.Errorf("friends view after borrowing:\n%s", out)
	}

	// Delete Bob's borrowing entry from his history, then undo it.
	a = send(t, a, "enter", "x")
	if a.form == nil {
		t.Fatal("delete entry confirm did not open")
	}
	a = send(t, a, "enter")
	if a.form != nil {
		t.Fatalf("delete confirm still open: %q", a.form.err)
	}
	if a.status != "Entry deleted" {
		t.Errorf("status = %q, want Entry deleted", a.status)
	}
	if got := balanceOf(t, a, "Bob"); got != 15_33 {
		t.Errorf("Bob balance after deleting borrow = %d, want 1533", got)
	}
	out = a.View()
	if strings.Contains(out, "borrowed") || !strings.Contains(out, "Bob owes you $15.33") {
		t.Errorf("Bob detail after deletion:\n%s", out)
	}
	a = send(t, a, "u")
	if a.status != "Entry restored" {
		t.Errorf("undo status = %q, want Entry restored", a.status)
	}
	if got := balanceOf(t, a, "Bob"); got != -4_67 {
		t.Errorf("Bob balance after undo = %d, want -467", got)
	}

	// Cannot delete a friend with history.
	a = send(t, a, "esc", "d", "enter")
	if a.form == nil {
		t.Fatal("delete friend confirm closed unexpectedly")
	}
	if !strings.Contains(a.form.err, "recorded splits or loans") {
		t.Errorf("delete friend err = %q", a.form.err)
	}
	a = send(t, a, "esc")

	// Add a friend and remove it, then undo the removal.
	a = send(t, a, "n", "Cara", "enter")
	if a.form != nil || a.status != "Friend added" {
		t.Fatalf("add friend status = %q err=%q", a.status, a.form.err)
	}
	if _, err := a.store.PersonByName("Cara"); err != nil {
		t.Fatal(err)
	}
	if out := a.View(); !containsAll(out, "Cara") {
		t.Errorf("friends view missing Cara:\n%s", out)
	}
	a = send(t, a, "j", "j", "d", "enter")
	if a.form != nil {
		t.Fatalf("delete friend confirm still open: %q", a.form.err)
	}
	if a.status != "Friend deleted" {
		t.Errorf("status = %q, want Friend deleted", a.status)
	}
	if _, err := a.store.PersonByName("Cara"); err == nil {
		t.Error("Cara still exists after delete")
	}
	a = send(t, a, "u")
	if a.status != "Friend restored" {
		t.Errorf("undo status = %q, want Friend restored", a.status)
	}
	if _, err := a.store.PersonByName("Cara"); err != nil {
		t.Errorf("Cara not restored: %v", err)
	}
}

func TestFriendsCustomSharesFormAndDeleteSplit(t *testing.T) {
	a := testApp(t)
	dinnerTx := addTUITx(t, &a, "Dinner", 30_00, false)
	// The transaction picker defaults to the only candidate and focus starts
	// in "Add names or custom shares".
	a = send(t, a, "8", "s", "Me=10,Cara=20", "enter")
	if a.form != nil {
		t.Fatalf("custom-share split form still open: %q", a.form.err)
	}
	if a.status != "Split added" {
		t.Errorf("status = %q, want Split added", a.status)
	}
	exp, err := a.store.SharedExpenseByTransactionID(dinnerTx)
	if err != nil {
		t.Fatalf("dinner split missing: %v", err)
	}
	if len(exp.Shares) != 2 || exp.Shares[0].Name != "Me" || exp.Shares[0].Amount != 10_00 ||
		exp.Shares[1].Name != "Cara" || exp.Shares[1].Amount != 20_00 {
		t.Errorf("custom shares = %+v", exp.Shares)
	}
	if got := balanceOf(t, a, "Cara"); got != 20_00 {
		t.Errorf("Cara balance = %d, want 2000", got)
	}

	// Cara's detail has one split; deleting it removes the expense and undo restores it.
	a = send(t, a, "enter", "x", "enter")
	if a.form != nil {
		t.Fatalf("delete split confirm still open: %q", a.form.err)
	}
	if a.status != "Split deleted" {
		t.Errorf("status = %q, want Split deleted", a.status)
	}
	if _, err := a.store.SharedExpenseByTransactionID(dinnerTx); err == nil {
		t.Error("split still attached after delete")
	}
	a = send(t, a, "u")
	if a.status != "Split restored" {
		t.Errorf("undo status = %q, want Split restored", a.status)
	}
	exp, err = a.store.SharedExpenseByTransactionID(dinnerTx)
	if err != nil || len(exp.Shares) != 2 {
		t.Errorf("restored split = %+v, %v", exp, err)
	}

	// Deleting the transaction removes its split too; undo restores both.
	a = send(t, a, "7", "2")
	// Switch to Transactions and select Dinner (only transaction).
	a = send(t, a, "2")
	if len(a.transactions.txs) != 1 || a.transactions.txs[0].Description != "Dinner" {
		t.Fatalf("transactions = %+v", a.transactions.txs)
	}
	a = send(t, a, "d", "enter")
	if a.status != "Transaction deleted" {
		t.Errorf("delete tx status = %q, want Transaction deleted", a.status)
	}
	if _, err := a.store.SharedExpenseByTransactionID(dinnerTx); err == nil {
		t.Error("split survived transaction deletion")
	}
	a = send(t, a, "u")
	if a.status != "Transaction restored" {
		t.Errorf("undo tx status = %q, want Transaction restored", a.status)
	}
	txs, _ := a.store.Transactions(store.TransactionFilter{Search: "Dinner"})
	if len(txs) != 1 {
		t.Fatalf("restored transaction = %+v", txs)
	}
	if exp, err := a.store.SharedExpenseByTransactionID(txs[0].ID); err != nil || len(exp.Shares) != 2 {
		t.Errorf("restored split with transaction = %+v, %v", exp, err)
	}
}

func TestTransactionSplitEligibility(t *testing.T) {
	a := testApp(t)
	// Incoming transactions cannot be split.
	addTUITx(t, &a, "Refund", 10_00, true)
	a = send(t, a, "2", "S")
	if !a.isErr || !strings.Contains(a.status, "Only outgoing") {
		t.Errorf("incoming split status = %q isErr=%v", a.status, a.isErr)
	}
	// Friends split with no eligible transactions reports a helpful status.
	a = send(t, a, "8", "s")
	if !a.isErr || !strings.Contains(a.status, "outgoing transactions") {
		t.Errorf("no eligible split status = %q isErr=%v", a.status, a.isErr)
	}
	// An outgoing transaction opens the form; esc cancels without writing.
	addTUITx(t, &a, "Dinner", 20_00, false)
	a = send(t, a, "s")
	if a.form == nil {
		t.Fatal("split form did not open")
	}
	if !strings.Contains(a.form.title, "Split a transaction") {
		t.Errorf("split form title = %q", a.form.title)
	}
	a = send(t, a, "esc")
	if a.form != nil {
		t.Fatal("form should close on esc")
	}
	if exps, _ := a.store.SharedExpenses(); len(exps) != 0 {
		t.Errorf("cancelled split wrote expenses: %+v", exps)
	}
}

func TestCalculatorOverlay(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "=")
	if !a.calc.open {
		t.Fatal("= should open the calculator")
	}
	a = send(t, a, "1200/3")
	out := a.View()
	if !containsAll(out, "Calculator", "> 1200/3", "= 400", "≈ $400.00") {
		t.Errorf("calculator preview unexpected:\n%s", out)
	}
	a = send(t, a, "enter")
	if a.calc.input != "" {
		t.Errorf("input after enter = %q, want empty", a.calc.input)
	}
	if len(a.calc.history) != 1 || a.calc.history[0].result != "400" {
		t.Errorf("history = %+v", a.calc.history)
	}
	if out := a.View(); !containsAll(out, "1200/3", "= 400") {
		t.Errorf("calculator history not shown:\n%s", out)
	}

	// Variables persist; ans holds the last committed result.
	a = send(t, a, "total = 1200/4", "enter")
	if got := a.calc.env["total"]; got == nil || got.RatString() != "300" {
		t.Errorf("total variable = %v", got)
	}
	a = send(t, a, "total*3", "enter")
	a = send(t, a, "ans + 100", "enter")
	if len(a.calc.history) != 4 || a.calc.history[3].result != "1000" {
		t.Errorf("history after variables = %+v", a.calc.history)
	}

	// Percentages and history recall.
	a = send(t, a, "1200 + 18%")
	if out := a.View(); !containsAll(out, "= 1416", "≈ $1,416.00") {
		t.Errorf("percent preview missing:\n%s", out)
	}
	// A real terminal sends spaces as KeySpace rather than KeyRunes.
	a = send(t, a, "ctrl+u")
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	a = m.(App)
	a = send(t, a, "1+2")
	if a.calc.input != " 1+2" {
		t.Errorf("space key handling input = %q, want %q", a.calc.input, " 1+2")
	}
	a = send(t, a, "ctrl+u", "1200 + 18%", "enter")
	a = send(t, a, "up")
	if a.calc.input != "1200 + 18%" {
		t.Errorf("up recalled %q, want 1200 + 18%%", a.calc.input)
	}
	a = send(t, a, "ctrl+u", "1/0")
	if out := a.View(); !containsAll(out, "division by zero") {
		t.Errorf("error preview missing:\n%s", out)
	}
	if !strings.Contains(a.help(), "esc close") {
		t.Errorf("calculator help = %q", a.help())
	}
	a = send(t, a, "esc")
	if a.calc.open {
		t.Fatal("esc should close the calculator")
	}
	if a.form != nil {
		t.Fatal("closing calculator should not open a form")
	}
	if out := a.View(); !containsAll(out, "finmgmt", "Dashboard") {
		t.Errorf("view after closing calculator unexpected:\n%s", out)
	}

	// Palette command opens the calculator too.
	a = send(t, a, "ctrl+k", "calc", "enter")
	if a.form != nil {
		t.Fatalf("palette should close, error: %q", a.form.err)
	}
	if !a.calc.open {
		t.Fatal("palette Calculator should open the calculator")
	}
	a = send(t, a, "esc")
}

func TestCompactTabsIncludeFriends(t *testing.T) {
	a := testApp(t)
	m, _ := a.Update(tea.WindowSizeMsg{Width: 60, Height: 24})
	a = m.(App)
	out := a.View()
	if !containsAll(out, "8 Friends", "9 Settings") {
		t.Errorf("compact tabs missing Friends/Settings:\n%s", out)
	}
	if lines := strings.Split(out, "\n"); len(lines) > a.height {
		t.Errorf("view has %d lines, exceeds height %d", len(lines), a.height)
	}
	if a.bodyHeight() < 5 {
		t.Errorf("body height = %d, want >= 5", a.bodyHeight())
	}
	_ = model.MeName
}
