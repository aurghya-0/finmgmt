package tui

import (
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func TestRecurringBillFormAndRecord(t *testing.T) {
	a := testApp(t)
	// "4" opens Recurring; n starts the form; fill Name, Amount, set
	// Direction to "in" with the selector and submit.
	a = send(t, a, "4", "n", "Salary", "tab", "3200", "tab", "right", "enter")
	if a.form != nil {
		t.Fatalf("form should close after submit, error: %q", a.form.err)
	}
	bills, err := a.store.Bills(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(bills) != 1 {
		t.Fatalf("bills = %+v, want 1", bills)
	}
	if bills[0].Direction != "in" || bills[0].Amount != 3200_00 || bills[0].Name != "Salary" {
		t.Fatalf("saved bill = %+v, want Salary in 320000", bills[0])
	}
	out := a.View()
	if !strings.Contains(out, "Recurring") || !strings.Contains(out, "Salary") || !strings.Contains(out, "+$3,200.00") {
		t.Errorf("view missing income recurring row:\n%s", out)
	}

	// p records repeating income in the "in" direction.
	a = send(t, a, "p")
	if a.form == nil {
		t.Fatal("expected pay/record confirmation")
	}
	if !strings.Contains(a.View(), "Record income Salary") {
		t.Errorf("confirmation should mention recording income:\n%s", a.View())
	}
	a = send(t, a, "enter")
	txs, err := a.store.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 || txs[0].Direction != "in" || txs[0].Amount != 3200_00 {
		t.Fatalf("posted transactions = %+v, want one incoming 320000", txs)
	}
	if a.isErr || a.status != "Recurring income recorded" {
		t.Errorf("status = %q isErr=%v", a.status, a.isErr)
	}
}

func TestUndoBillDirectionEdit(t *testing.T) {
	a := testApp(t)
	if _, err := a.store.AddBill(model.NewBill{
		Name: "Rent", AccountID: 1, Amount: 1200_00, Direction: "out",
		Frequency: "monthly", NextDue: "2027-02-01",
	}); err != nil {
		t.Fatal(err)
	}
	a.bills.refresh()
	// Edit: flip Direction to "in" and back via undo.
	a = send(t, a, "4", "e", "tab", "tab", "right", "enter")
	if a.form != nil {
		t.Fatalf("edit form still open: %q", a.form.err)
	}
	bills, _ := a.store.Bills(true)
	if len(bills) != 1 || bills[0].Direction != "in" {
		t.Fatalf("edited bill = %+v, want in", bills)
	}
	a = send(t, a, "u")
	bills, _ = a.store.Bills(true)
	if len(bills) != 1 || bills[0].Direction != "out" {
		t.Errorf("undo did not restore direction: %+v", bills)
	}
}

func TestRulesManagerInSettings(t *testing.T) {
	a := testApp(t)
	// Settings rows: currency, default_account, theme, rules, backup, ...
	a = send(t, a, "9", "down", "down", "down", "enter")
	out := a.View()
	if !strings.Contains(out, "Import rules") || !strings.Contains(out, "No import rules") {
		t.Fatalf("rules manager did not open:\n%s", out)
	}

	// New rule: pattern, match, category, direction, priority.
	a = send(t, a, "n", "starbucks", "tab", "tab", "tab", "tab", "enter")
	if a.form != nil {
		t.Fatalf("rule form still open: %q", a.form.err)
	}
	if a.isErr || a.status != "Rule added" {
		t.Fatalf("status = %q isErr=%v", a.status, a.isErr)
	}
	rules, err := a.store.Rules()
	if err != nil || len(rules) != 1 {
		t.Fatalf("rules = %+v (err=%v), want 1", rules, err)
	}
	if rules[0].Pattern != "starbucks" || rules[0].MatchKind != "contains" || rules[0].Direction != "any" {
		t.Errorf("rule = %+v", rules[0])
	}
	if out := a.View(); !strings.Contains(out, "starbucks") || !strings.Contains(out, "contains") {
		t.Errorf("rule missing from manager view:\n%s", out)
	}

	// Delete and undo restores it.
	a = send(t, a, "d", "enter")
	rules, _ = a.store.Rules()
	if len(rules) != 0 {
		t.Fatalf("rules after delete = %+v, want none", rules)
	}
	a = send(t, a, "u")
	rules, _ = a.store.Rules()
	if len(rules) != 1 || rules[0].Pattern != "starbucks" {
		t.Fatalf("undo did not restore rule: %+v", rules)
	}

	// esc returns to the settings list.
	a = send(t, a, "esc")
	if a.settings.rulesMode {
		t.Error("esc did not leave rules sub-view")
	}
	if out := a.View(); !strings.Contains(out, "Currency") || !strings.Contains(out, "Data folder") {
		t.Errorf("settings list missing after esc:\n%s", out)
	}
}

func TestInvalidRuleFormShowsInlineError(t *testing.T) {
	a := testApp(t)
	a = send(t, a, "9", "down", "down", "down", "enter", "n", "tab", "tab", "tab", "tab", "ctrl+u", "abc", "enter")
	if a.form == nil {
		t.Fatal("form closed despite bad priority")
	}
	if a.form.errAt != 4 || a.form.err == "" {
		t.Errorf("errAt=%d err=%q, want inline error on Priority", a.form.errAt, a.form.err)
	}
}
