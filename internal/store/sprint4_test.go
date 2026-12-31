package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func splitLeg(cat *model.Category, amount int64) model.Split {
	return model.Split{CategoryID: cat.ID, CategoryName: cat.Name, Amount: amount}
}

func TestParseSplitSpec(t *testing.T) {
	s := testStore(t)
	groceries, _ := s.CategoryByName("Groceries")
	dining, _ := s.CategoryByName("Dining")

	got, err := s.ParseSplitSpec("Groceries:30, Dining:12.50")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].CategoryID != groceries.ID || got[0].Amount != 30_00 ||
		got[1].CategoryID != dining.ID || got[1].Amount != 12_50 {
		t.Errorf("parsed splits = %+v", got)
	}
	if got, err := s.ParseSplitSpec("  "); err != nil || got != nil {
		t.Errorf("empty spec = %+v, %v; want nil, nil", got, err)
	}

	bad := []struct{ spec, want string }{
		{"Groceries:10", "at least two"},
		{"Groceries", "Category:Amount"},
		{":10, Dining:5", "Category:Amount"},
		{"Groceries:10,", "empty split leg"},
		{"Groceries:x, Dining:5", "invalid amount"},
		{"Groceries:0, Dining:5", "greater than zero"},
		{"Groceries:-3, Dining:5", "greater than zero"},
		{"Groceries:10, Missing:5", "unknown category"},
	}
	for _, c := range bad {
		if _, err := s.ParseSplitSpec(c.spec); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("ParseSplitSpec(%q) err = %v, want %q", c.spec, err, c.want)
		}
	}
}

func TestSplitValidationAndPersistence(t *testing.T) {
	s := testStore(t)
	acc, _ := s.AccountByName("Cash")
	groceries, _ := s.CategoryByName("Groceries")
	dining, _ := s.CategoryByName("Dining")
	base := model.NewTransaction{
		AccountID: acc.ID, Amount: 45_00, Direction: "out",
		Description: "Weekly shop", Date: "2027-03-01",
	}

	bad := []struct {
		name   string
		splits []model.Split
		want   string
	}{
		{"single leg", []model.Split{splitLeg(groceries, 45_00)}, "at least two"},
		{"sum mismatch", []model.Split{splitLeg(groceries, 30_00), splitLeg(dining, 10_00)}, "add up to"},
		{"non-positive leg", []model.Split{splitLeg(groceries, 45_00), splitLeg(dining, 0)}, "greater than zero"},
		{"negative leg", []model.Split{splitLeg(groceries, 50_00), splitLeg(dining, -5_00)}, "greater than zero"},
		{"missing category", []model.Split{splitLeg(groceries, 30_00), {Amount: 15_00}}, "needs a category"},
	}
	for _, c := range bad {
		nt := base
		nt.Splits = c.splits
		if _, err := s.AddTransaction(nt); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}

	nt := base
	nt.CategoryID = &groceries.ID // ignored when splits are present
	nt.Splits = []model.Split{splitLeg(groceries, 30_00), splitLeg(dining, 15_00)}
	id, err := s.AddTransaction(nt)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.TransactionByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if tx.CategoryID != nil {
		t.Errorf("split transaction category_id = %v, want nil", tx.CategoryID)
	}
	if len(tx.Splits) != 2 || tx.Splits[0].Amount != 30_00 || tx.Splits[1].Amount != 15_00 ||
		tx.Splits[0].CategoryName != "Groceries" || tx.Splits[1].CategoryName != "Dining" {
		t.Fatalf("loaded splits = %+v", tx.Splits)
	}
	if !strings.Contains(tx.CategoryName, "Groceries") || !strings.Contains(tx.CategoryName, "Dining") {
		t.Errorf("display category = %q, want split categories", tx.CategoryName)
	}

	// Category filter matches split legs.
	byDining, err := s.Transactions(TransactionFilter{CategoryID: dining.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(byDining) != 1 || byDining[0].ID != id || len(byDining[0].Splits) != 2 {
		t.Errorf("filter by split category = %+v, want the split transaction", byDining)
	}
	all, err := s.Transactions(TransactionFilter{})
	if err != nil || len(all) != 1 || len(all[0].Splits) != 2 {
		t.Errorf("list transactions = %+v (err=%v), want loaded splits", all, err)
	}

	// A category used only by a split leg cannot be deleted.
	if err := s.DeleteCategory(dining.ID); err == nil || !strings.Contains(err.Error(), "still used") {
		t.Errorf("DeleteCategory(split leg) = %v, want friendly in-use error", err)
	}

	// Deleting the transaction removes its legs.
	if err := s.DeleteTransaction(id); err != nil {
		t.Fatal(err)
	}
	legs, err := s.SplitsFor(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(legs) != 0 {
		t.Errorf("legs after delete = %+v, want none", legs)
	}
}

func TestUpdateTransactionReplacesSplits(t *testing.T) {
	s := testStore(t)
	acc, _ := s.AccountByName("Cash")
	groceries, _ := s.CategoryByName("Groceries")
	dining, _ := s.CategoryByName("Dining")

	nt := model.NewTransaction{
		AccountID: acc.ID, Amount: 45_00, Direction: "out",
		Description: "Weekly shop", Date: "2027-03-01",
		Splits: []model.Split{splitLeg(groceries, 30_00), splitLeg(dining, 15_00)},
	}
	id, err := s.AddTransaction(nt)
	if err != nil {
		t.Fatal(err)
	}

	// Replace with a different split set.
	nt.Splits = []model.Split{splitLeg(groceries, 20_00), splitLeg(dining, 25_00)}
	if err := s.UpdateTransaction(id, nt); err != nil {
		t.Fatal(err)
	}
	tx, _ := s.TransactionByID(id)
	if len(tx.Splits) != 2 || tx.Splits[0].Amount != 20_00 || tx.Splits[1].Amount != 25_00 {
		t.Fatalf("after split replace = %+v", tx.Splits)
	}

	// Amount change without matching splits fails the invariant.
	bad := nt
	bad.Amount = 50_00
	if err := s.UpdateTransaction(id, bad); err == nil || !strings.Contains(err.Error(), "add up to") {
		t.Errorf("mismatched edit err = %v, want sum mismatch", err)
	}
	// The failed edit must leave the stored transaction untouched.
	tx, _ = s.TransactionByID(id)
	if tx.Amount != 45_00 || len(tx.Splits) != 2 || tx.Splits[0].Amount != 20_00 {
		t.Errorf("failed edit mutated transaction: %+v", tx)
	}

	// Editing to a plain category clears the split legs.
	plain := nt
	plain.Splits = nil
	plain.CategoryID = &groceries.ID
	if err := s.UpdateTransaction(id, plain); err != nil {
		t.Fatal(err)
	}
	tx, _ = s.TransactionByID(id)
	if len(tx.Splits) != 0 || tx.CategoryID == nil || *tx.CategoryID != groceries.ID {
		t.Errorf("plain after edit = %+v, want no splits and Groceries", tx)
	}
	legs, _ := s.SplitsFor(id)
	if len(legs) != 0 {
		t.Errorf("legs after converting to plain = %+v", legs)
	}
	if err := s.UpdateTransaction(99999, nt); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing tx err = %v, want ErrNotFound", err)
	}
}

func TestReportsAndBudgetsIncludeSplits(t *testing.T) {
	s := testStore(t)
	acc, _ := s.AccountByName("Cash")
	groceries, _ := s.CategoryByName("Groceries")
	dining, _ := s.CategoryByName("Dining")

	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 45_00, Direction: "out", Description: "Weekly shop", Date: "2027-03-05",
		Splits: []model.Split{splitLeg(groceries, 30_00), splitLeg(dining, 15_00)},
	}); err != nil {
		t.Fatal(err)
	}
	// A normal transaction in Groceries adds on top of the split leg.
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &groceries.ID, Amount: 10_00, Direction: "out",
		Description: "Corner shop", Date: "2027-03-06",
	}); err != nil {
		t.Fatal(err)
	}

	summary, err := s.MonthSummary("2027-03")
	if err != nil {
		t.Fatal(err)
	}
	if summary.Expense != 55_00 || summary.Income != 0 {
		t.Errorf("summary = %+v, want expense 55.00", summary)
	}
	breakdown, err := s.CategoryBreakdown("2027-03", "out")
	if err != nil {
		t.Fatal(err)
	}
	totals := map[string]int64{}
	for _, c := range breakdown {
		totals[c.Category] = c.Total
	}
	if totals["Groceries"] != 40_00 || totals["Dining"] != 15_00 {
		t.Errorf("category breakdown = %+v, want Groceries 40, Dining 15", breakdown)
	}
	if len(breakdown) != 2 {
		t.Errorf("breakdown rows = %d, want 2 (no double counting)", len(breakdown))
	}

	if err := s.SetBudget(groceries.ID, 40_00); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudget(dining.ID, 10_00); err != nil {
		t.Fatal(err)
	}
	budgets, err := s.Budgets("2027-03")
	if err != nil {
		t.Fatal(err)
	}
	byCat := map[string]model.Budget{}
	for _, b := range budgets {
		byCat[b.Category] = b
	}
	if byCat["Groceries"].Spent != 40_00 {
		t.Errorf("Groceries spent = %d, want 4000 (split leg + plain)", byCat["Groceries"].Spent)
	}
	if byCat["Dining"].Spent != 15_00 || byCat["Dining"].Remaining() != -5_00 {
		t.Errorf("Dining budget = %+v, want spent 1500 remaining -500", byCat["Dining"])
	}

	worth, err := s.NetWorthAt("2027-03-31")
	if err != nil {
		t.Fatal(err)
	}
	if worth != -55_00 {
		t.Errorf("net worth = %d, want -5500", worth)
	}
}
