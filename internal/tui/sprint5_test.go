package tui

import (
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func TestBudgetFormPeriodRollover(t *testing.T) {
	a := testApp(t)
	// Form fields: Category (0), Budget amount (1, focused), Period (2), Rollover (3).
	a = send(t, a, "6", "n", "300", "tab", "right", "tab", "right", "enter")
	if a.form != nil {
		t.Fatalf("budget form should close: %q", a.form.err)
	}
	budgets, err := a.store.Budgets(time.Now().Format("2006-01"))
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 1 || budgets[0].Amount != 300_00 || budgets[0].Period != "quarterly" || !budgets[0].Rollover {
		t.Fatalf("budget = %+v, want 300.00 quarterly rollover", budgets)
	}
	out := a.View()
	if !containsAll(out, "Budgets", "[q+]", "$300.00") {
		t.Errorf("budget view missing markers:\n%s", out)
	}

	// Edit form prefills period/rollover and undo restores the old settings.
	a = send(t, a, "e", "tab", "right", "tab", "right", "enter")
	budgets, _ = a.store.Budgets(time.Now().Format("2006-01"))
	if len(budgets) != 1 || budgets[0].Period != "yearly" || budgets[0].Rollover {
		t.Fatalf("edited budget = %+v, want yearly no rollover", budgets)
	}
	a = send(t, a, "u")
	budgets, _ = a.store.Budgets(time.Now().Format("2006-01"))
	if len(budgets) != 1 || budgets[0].Period != "quarterly" || !budgets[0].Rollover {
		t.Errorf("undo budget = %+v, want quarterly rollover", budgets)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		found := false
		for i := 0; i+len(p) <= len(s); i++ {
			if s[i:i+len(p)] == p {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func addTaggedTx(t *testing.T, a App, desc string, amount int64, tags []string) App {
	t.Helper()
	acc, _ := a.store.AccountByName("Cash")
	cat, _ := a.store.CategoryByName("Dining")
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: amount, Direction: "out",
		Description: desc, Date: time.Now().Format("2006-01-02"), Tags: tags,
	}); err != nil {
		t.Fatal(err)
	}
	a.transactions.refresh()
	return a
}

func TestTransactionTagsFormQuickAddAndFilter(t *testing.T) {
	a := testApp(t)
	// New transaction form: type amount, description, then tab to Tags (field 8).
	a = send(t, a, "2", "n", "12.5", "tab", "Coffee",
		"tab", "tab", "tab", "tab", "tab", "tab", "tab", "work, trip", "enter")
	if a.form != nil {
		t.Fatalf("form should close: %q", a.form.err)
	}
	if len(a.transactions.txs) != 1 {
		t.Fatalf("txs = %d, want 1", len(a.transactions.txs))
	}
	tags := a.transactions.txs[0].Tags
	if len(tags) != 2 || tags[0] != "trip" || tags[1] != "work" {
		t.Fatalf("saved tags = %v, want [trip work]", tags)
	}

	// Quick add accepts !tag tokens.
	a = send(t, a, "+", "8 lunch !meal", "enter")
	if a.form != nil {
		t.Fatalf("quick add form still open: %q", a.form.err)
	}
	if len(a.transactions.txs) != 2 {
		t.Fatalf("txs after quick add = %d, want 2", len(a.transactions.txs))
	}
	for _, tx := range a.transactions.txs {
		if tx.Description == "lunch" {
			if len(tx.Tags) != 1 || tx.Tags[0] != "meal" {
				t.Errorf("quick add tags = %v, want [meal]", tx.Tags)
			}
		}
	}

	// Filter by tag through the filter form: fields are Account, Category,
	// Direction, Tag, Saved filter.
	a = send(t, a, "f", "tab", "tab", "tab", "right", "enter")
	if a.form != nil {
		t.Fatalf("filter form still open: %q", a.form.err)
	}
	if a.isErr || a.status != "Filter updated" {
		t.Fatalf("status = %q isErr=%v", a.status, a.isErr)
	}
	if len(a.transactions.txs) != 1 || a.transactions.txs[0].Description != "lunch" {
		t.Errorf("tag-filtered txs = %+v, want lunch only", a.transactions.txs)
	}
	if out := a.View(); !containsAll(out, "!meal", "lunch") {
		t.Errorf("tag chip/filtered row missing:\n%s", out)
	}

	// Clearing resets tags too.
	a = send(t, a, "x")
	if len(a.transactions.txs) != 2 {
		t.Errorf("txs after clear = %d, want 2", len(a.transactions.txs))
	}

	// Edit preserves and replaces tags.
	a = send(t, a, "e", "tab", "tab", "tab", "tab", "tab", "tab", "tab", "tab",
		"ctrl+u", "work", "enter")
	if a.form != nil {
		t.Fatalf("edit form still open: %q", a.form.err)
	}
	found := false
	for _, tx := range a.transactions.txs {
		if tx.Description == "lunch" {
			found = true
			if len(tx.Tags) != 1 || tx.Tags[0] != "work" {
				t.Errorf("edited tags = %v, want [work]", tx.Tags)
			}
		}
	}
	if !found {
		t.Error("lunch transaction missing after edit")
	}
}

func TestSaveAndApplyFilterTUI(t *testing.T) {
	a := testApp(t)
	a = addTaggedTx(t, a, "Coffee", 1250, []string{"work"})
	a = addTaggedTx(t, a, "Bus", 2000, []string{"trip"})
	a = send(t, a, "2")

	a = send(t, a, "/", "Coffee", "enter")
	if len(a.transactions.txs) != 1 {
		t.Fatalf("search results = %d, want 1", len(a.transactions.txs))
	}
	a = send(t, a, "F", "Coffee only", "enter")
	if a.form != nil {
		t.Fatalf("save filter form still open: %q", a.form.err)
	}
	if a.isErr || a.status != `Filter saved as "Coffee only"` {
		t.Fatalf("status = %q isErr=%v", a.status, a.isErr)
	}
	saved, err := a.store.SavedFilters()
	if err != nil || len(saved) != 1 || saved[0].Spec.Search != "Coffee" {
		t.Fatalf("saved filters = %+v (err=%v)", saved, err)
	}

	a = send(t, a, "x")
	if len(a.transactions.txs) != 2 {
		t.Fatalf("txs after clear = %d, want 2", len(a.transactions.txs))
	}

	// Apply the saved filter from the filter form (field 4).
	a = send(t, a, "f", "tab", "tab", "tab", "tab", "right", "enter")
	if a.form != nil {
		t.Fatalf("filter form still open: %q", a.form.err)
	}
	if a.isErr || a.status != "Filter applied: Coffee only" {
		t.Fatalf("status = %q isErr=%v", a.status, a.isErr)
	}
	if len(a.transactions.txs) != 1 || a.transactions.txs[0].Description != "Coffee" {
		t.Errorf("applied filter txs = %+v, want Coffee only", a.transactions.txs)
	}
	if out := a.View(); !containsAll(out, "search:Coffee") {
		t.Errorf("saved filter did not load search chip:\n%s", out)
	}
}

func TestSettingsTagsAndSavedFiltersManagers(t *testing.T) {
	a := testApp(t)
	if _, err := a.store.SaveFilter("Coffee", store.FilterSpec{Search: "coffee"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddTag("existing"); err != nil {
		t.Fatal(err)
	}

	// Settings rows: currency(0), default(1), theme(2), rules(3), tags(4).
	a = send(t, a, "8", "down", "down", "down", "down", "enter")
	if !a.settings.tagsMode {
		t.Fatal("tags manager did not open")
	}
	if out := a.View(); !containsAll(out, "Tags", "existing") {
		t.Errorf("tags view missing entry:\n%s", out)
	}
	a = send(t, a, "n", "errand", "enter")
	if a.form != nil {
		t.Fatalf("tag form still open: %q", a.form.err)
	}
	tags, _ := a.store.Tags()
	if len(tags) != 2 {
		t.Fatalf("tags = %+v, want 2", tags)
	}
	// Cursor is at 0 ("errand"); delete and undo restores it.
	a = send(t, a, "d", "enter")
	tags, _ = a.store.Tags()
	if len(tags) != 1 {
		t.Fatalf("tags after delete = %+v, want 1", tags)
	}
	a = send(t, a, "u")
	tags, _ = a.store.Tags()
	if len(tags) != 2 || tags[0].Name != "errand" {
		t.Fatalf("tags after undo = %+v, want errand restored", tags)
	}

	// esc returns to settings; move to Saved filters (row 5) and open it.
	a = send(t, a, "esc", "down", "enter")
	if a.settings.tagsMode {
		t.Error("esc did not leave tags manager")
	}
	if !a.settings.filtersMode {
		t.Fatal("saved filters manager did not open")
	}
	if out := a.View(); !containsAll(out, "Saved filters", "Coffee", "search=coffee") {
		t.Errorf("saved filters view missing entry:\n%s", out)
	}
	a = send(t, a, "d", "enter")
	filters, _ := a.store.SavedFilters()
	if len(filters) != 0 {
		t.Fatalf("filters after delete = %+v, want none", filters)
	}
	a = send(t, a, "u")
	filters, _ = a.store.SavedFilters()
	if len(filters) != 1 || filters[0].Name != "Coffee" {
		t.Fatalf("filters after undo = %+v, want Coffee restored", filters)
	}
	a = send(t, a, "esc")
	if a.settings.filtersMode {
		t.Error("esc did not leave saved filters manager")
	}
}
