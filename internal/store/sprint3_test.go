package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestRuleCRUDAndValidation(t *testing.T) {
	s := testStore(t)
	dining, err := s.CategoryByName("Dining")
	if err != nil {
		t.Fatal(err)
	}
	salary, err := s.CategoryByName("Salary")
	if err != nil {
		t.Fatal(err)
	}

	// Invalid inputs.
	bad := []model.NewImportRule{
		{Pattern: "", CategoryID: dining.ID},                     // empty pattern
		{Pattern: "x", MatchKind: "glob", CategoryID: dining.ID}, // bad kind
		{Pattern: "x", CategoryID: dining.ID, Direction: "sideways"},
		{Pattern: "x", CategoryID: 0},    // missing category
		{Pattern: "x", CategoryID: 9999}, // unknown category
	}
	for _, r := range bad {
		if _, err := s.AddRule(r); err == nil {
			t.Errorf("AddRule(%+v) should fail", r)
		}
	}
	if _, err := s.AddRule(model.NewImportRule{Pattern: "(", MatchKind: "regex", CategoryID: dining.ID}); err == nil ||
		!strings.Contains(err.Error(), "invalid regex") {
		t.Errorf("invalid regex err = %v, want invalid regex", err)
	}

	lowID, err := s.AddRule(model.NewImportRule{Pattern: "starbucks", CategoryID: dining.ID})
	if err != nil {
		t.Fatal(err)
	}
	highID, err := s.AddRule(model.NewImportRule{
		Pattern: "PAYROLL", MatchKind: "equals", CategoryID: salary.ID, Direction: "in", Priority: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddRule(model.NewImportRule{
		Pattern: `^ACME\s+\d+`, MatchKind: "regex", CategoryID: salary.ID, Direction: "in", Priority: 20,
	}); err != nil {
		t.Fatal(err)
	}

	rules, err := s.Rules()
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 3 {
		t.Fatalf("rules = %+v, want 3", rules)
	}
	if rules[0].ID != highID || rules[0].Priority != 10 || rules[0].CategoryName != "Salary" {
		t.Errorf("priority order wrong: %+v", rules)
	}
	if rules[1].MatchKind != "regex" || rules[2].ID != lowID || rules[2].Priority != DefaultRulePriority {
		t.Errorf("rule order/defaults wrong: %+v", rules)
	}
	if rules[2].Direction != "any" || rules[2].MatchKind != "contains" {
		t.Errorf("defaults not applied: %+v", rules[2])
	}

	r, err := s.RuleByID(lowID)
	if err != nil || r.Pattern != "starbucks" {
		t.Errorf("RuleByID = %+v, %v", r, err)
	}
	if _, err := s.RuleByID(9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing rule err = %v, want ErrNotFound", err)
	}
	if err := s.DeleteRule(highID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRule(highID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete err = %v, want ErrNotFound", err)
	}

	// Deleting a category removes its rules through ON DELETE CASCADE.
	if err := s.DeleteCategory(dining.ID); err != nil {
		t.Fatal(err)
	}
	rules, err = s.Rules()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		if r.CategoryID == dining.ID {
			t.Errorf("rule for deleted category remained: %+v", r)
		}
	}
}

func TestRuleMatcher(t *testing.T) {
	s := testStore(t)
	dining, _ := s.CategoryByName("Dining")
	groceries, _ := s.CategoryByName("Groceries")
	salary, _ := s.CategoryByName("Salary")

	if _, err := s.AddRule(model.NewImportRule{Pattern: "starbucks", CategoryID: dining.ID, Priority: 50}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddRule(model.NewImportRule{Pattern: "STARBUCKS #123", MatchKind: "equals", CategoryID: groceries.ID, Priority: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddRule(model.NewImportRule{Pattern: `^ACME\s+\d+`, MatchKind: "regex", CategoryID: salary.ID, Direction: "in", Priority: 20}); err != nil {
		t.Fatal(err)
	}

	m, err := s.NewRuleMatcher()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		desc, dir string
		wantCat   int64
		wantOK    bool
	}{
		// Priority 10 equals rule beats priority 50 contains rule.
		{"starbucks #123", "out", groceries.ID, true},
		// contains is case-insensitive.
		{"STARBUCKS downtown", "out", dining.ID, true},
		// regex is case-sensitive as written and restricted to direction "in".
		{"ACME 42", "in", salary.ID, true},
		{"ACME 42", "out", 0, false},
		{"acme 42", "in", 0, false},
		{"unrelated", "out", 0, false},
	}
	for _, c := range cases {
		got, ok := m.Match(c.desc, c.dir)
		if ok != c.wantOK || got != c.wantCat {
			t.Errorf("Match(%q, %q) = (%d, %v), want (%d, %v)", c.desc, c.dir, got, ok, c.wantCat, c.wantOK)
		}
	}
	got, ok, err := s.MatchRule("starbucks #123", "out")
	if err != nil || !ok || got != groceries.ID {
		t.Errorf("MatchRule = (%d, %v, %v), want groceries", got, ok, err)
	}
	var nilMatcher *RuleMatcher
	if _, ok := nilMatcher.Match("x", "out"); ok {
		t.Error("nil matcher should not match")
	}
}

func TestRecurringIncome(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	salary, err := s.CategoryByName("Salary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBill(model.NewBill{
		Name: "Pay", AccountID: acc.ID, Amount: 100, Direction: "sideways", NextDue: "2027-01-01",
	}); err == nil {
		t.Error("AddBill with bad direction should fail")
	}

	id, err := s.AddBill(model.NewBill{
		Name: "Salary", AccountID: acc.ID, CategoryID: &salary.ID, Amount: 3200_00,
		Direction: "in", Frequency: "monthly", NextDue: "2027-01-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.BillByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if b.Direction != "in" {
		t.Fatalf("direction = %q, want in", b.Direction)
	}

	txID, err := s.PayBill(id, "2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.TransactionByID(txID)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Direction != "in" || tx.Amount != 3200_00 || tx.BillID == nil || *tx.BillID != id {
		t.Errorf("posted income transaction = %+v", tx)
	}
	if tx.CategoryID == nil || *tx.CategoryID != salary.ID {
		t.Errorf("posted transaction category = %v, want Salary", tx.CategoryID)
	}
	b, err = s.BillByID(id)
	if err != nil || b.NextDue != "2027-02-01" {
		t.Errorf("next due = %+v (err=%v), want 2027-02-01", b, err)
	}

	// Updating without naming a direction keeps the default "out"; naming "in"
	// switches it.
	rentID, err := s.AddBill(model.NewBill{
		Name: "Rent", AccountID: acc.ID, Amount: 1200_00, Frequency: "monthly", NextDue: "2027-02-15",
	})
	if err != nil {
		t.Fatal(err)
	}
	rb, err := s.BillByID(rentID)
	if err != nil || rb.Direction != "out" {
		t.Fatalf("default direction = %+v, want out", rb)
	}
	if err := s.UpdateBill(rentID, model.NewBill{
		Name: "Rent", AccountID: acc.ID, Amount: 1200_00, Direction: "in",
		Frequency: "monthly", NextDue: "2027-02-15",
	}); err != nil {
		t.Fatal(err)
	}
	rb, err = s.BillByID(rentID)
	if err != nil || rb.Direction != "in" {
		t.Errorf("updated direction = %+v, want in", rb)
	}

	// PostDueBills posts mixed directions in their own direction.
	if _, err := s.AddBill(model.NewBill{
		Name: "Old Bill", AccountID: acc.ID, Amount: 50_00, Direction: "out",
		Frequency: "monthly", NextDue: "2027-02-01",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBill(model.NewBill{
		Name: "Second Pay", AccountID: acc.ID, Amount: 200_00, Direction: "in",
		Frequency: "monthly", NextDue: "2027-02-01",
	}); err != nil {
		t.Fatal(err)
	}
	n, err := s.PostDueBills("2027-02-15")
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("posted %d, want 4", n)
	}
	sum, err := s.MonthSummary("2027-02")
	if err != nil {
		t.Fatal(err)
	}
	// Salary 3200 + Rent 1200 + Second Pay 200 in; Old Bill 50 out.
	if sum.Income != 4600_00 || sum.Expense != 50_00 {
		t.Errorf("month summary = %+v, want income 460000 expense 5000", sum)
	}
}
