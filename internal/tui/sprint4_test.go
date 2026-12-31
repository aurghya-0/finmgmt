package tui

import (
	"strings"
	"testing"
)

func TestSplitTransactionFormEditAndUndo(t *testing.T) {
	a := testApp(t)
	// New transaction: fill amount, description, then tab to the Split field.
	a = send(t, a, "2", "n", "45", "tab", "Weekly shop", "tab", "tab", "tab", "tab", "tab", "tab", "Groceries:30, Dining:15")
	if a.form == nil || a.form.focus != 7 {
		t.Fatalf("expected focus on Split field, form=%v", a.form)
	}
	a = send(t, a, "enter")
	if a.form != nil {
		t.Fatalf("split form should close: %q", a.form.err)
	}
	if a.isErr || a.status != "Transaction added" {
		t.Fatalf("status = %q isErr=%v", a.status, a.isErr)
	}
	if len(a.transactions.txs) != 1 {
		t.Fatalf("txs = %d, want 1", len(a.transactions.txs))
	}
	tx := a.transactions.txs[0]
	if len(tx.Splits) != 2 || tx.Splits[0].Amount != 30_00 || tx.Splits[1].Amount != 15_00 {
		t.Fatalf("saved splits = %+v", tx.Splits)
	}
	if !strings.Contains(tx.CategoryName, "Split:") || !strings.Contains(tx.CategoryName, "Groceries") {
		t.Errorf("display category = %q", tx.CategoryName)
	}
	out := a.View()
	if !strings.Contains(out, "Split:") || !strings.Contains(out, "-$45.00") {
		t.Errorf("transactions view missing split row:\n%s", out)
	}

	// Edit form is pre-populated with the existing split spec, and submitting
	// replaces the legs.
	a = send(t, a, "e")
	if a.form == nil {
		t.Fatal("edit form did not open")
	}
	if got := a.form.fields[3].value(); got != "" {
		t.Errorf("category selector for split tx = %q, want empty", got)
	}
	if got := a.form.fields[7].value(); got != "Groceries:30.00, Dining:15.00" {
		t.Errorf("split field = %q, want Groceries:30.00, Dining:15.00", got)
	}
	a = send(t, a, "tab", "tab", "tab", "tab", "tab", "tab", "tab", "ctrl+u", "Groceries:20, Dining:25", "enter")
	if a.form != nil {
		t.Fatalf("edit form should close: %q", a.form.err)
	}
	tx = a.transactions.txs[0]
	if len(tx.Splits) != 2 || tx.Splits[0].Amount != 20_00 || tx.Splits[1].Amount != 25_00 {
		t.Fatalf("edited splits = %+v", tx.Splits)
	}

	// Undo restores the previous legs.
	a = send(t, a, "u")
	tx = a.transactions.txs[0]
	if len(tx.Splits) != 2 || tx.Splits[0].Amount != 30_00 || tx.Splits[1].Amount != 15_00 {
		t.Errorf("undo did not restore splits: %+v", tx.Splits)
	}

	// Deleting and undoing the delete also preserves the legs.
	a = send(t, a, "d", "enter")
	if len(a.transactions.txs) != 0 {
		t.Fatalf("txs after delete = %d, want 0", len(a.transactions.txs))
	}
	a = send(t, a, "u")
	if len(a.transactions.txs) != 1 || len(a.transactions.txs[0].Splits) != 2 {
		t.Errorf("undo delete lost splits: %+v", a.transactions.txs)
	}
}

func TestSplitFormValidationErrors(t *testing.T) {
	a := testApp(t)
	// Mismatched legs: 99 + 1 != 45.
	a = send(t, a, "2", "n", "45", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "Groceries:99, Dining:1", "enter")
	if a.form == nil {
		t.Fatal("form closed despite mismatched split totals")
	}
	if a.form.errAt != -1 || !strings.Contains(a.form.err, "add up to") {
		t.Errorf("errAt=%d err=%q, want form-level sum mismatch", a.form.errAt, a.form.err)
	}
	// Fix it and submit.
	a = send(t, a, "ctrl+u", "Groceries:30, Dining:15", "enter")
	if a.form != nil {
		t.Fatalf("form should close after fixing splits: %q", a.form.err)
	}
	if len(a.transactions.txs) != 1 || len(a.transactions.txs[0].Splits) != 2 {
		t.Fatalf("txs = %+v", a.transactions.txs)
	}

	// Choosing both a category and split legs is rejected.
	a = send(t, a, "n", "10", "tab", "Coffee", "tab", "tab")
	// On Category selector, move right to pick a real category (index 1).
	a = send(t, a, "right", "tab", "tab", "tab", "tab", "Groceries:10, Dining:5", "enter")
	if a.form == nil {
		t.Fatal("form closed despite category + split conflict")
	}
	if !strings.Contains(a.form.err, "either a category or split") {
		t.Errorf("err = %q, want category/split conflict", a.form.err)
	}
}
