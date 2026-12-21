package store

import (
	"errors"
	"path/filepath"
	"testing"

	"finmgmt/internal/db"
	"finmgmt/internal/model"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	s := New(d)
	if err := s.Seed(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return s
}

func TestNextDue(t *testing.T) {
	cases := []struct{ due, freq, want string }{
		{"2027-01-31", "monthly", "2027-02-28"},
		{"2028-01-31", "monthly", "2028-02-29"},
		{"2027-01-01", "weekly", "2027-01-08"},
		{"2027-01-01", "biweekly", "2027-01-15"},
		{"2027-01-15", "quarterly", "2027-04-15"},
		{"2027-02-28", "yearly", "2028-02-28"},
	}
	for _, c := range cases {
		got, err := NextDue(c.due, c.freq)
		if err != nil {
			t.Fatalf("NextDue(%q, %q): %v", c.due, c.freq, err)
		}
		if got != c.want {
			t.Errorf("NextDue(%q, %q) = %q, want %q", c.due, c.freq, got, c.want)
		}
	}
}

func TestBalancesAndSummary(t *testing.T) {
	s := testStore(t)
	acc, err := s.AddAccount("Checking", "checking", 100_00)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := s.CategoryByName("Groceries")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc, CategoryID: &cat.ID, Amount: 25_50, Direction: "out",
		Description: "Food", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc, Amount: 500_00, Direction: "in",
		Description: "Gift", Date: "2027-01-10",
	}); err != nil {
		t.Fatal(err)
	}

	balances, err := s.AccountBalances()
	if err != nil {
		t.Fatal(err)
	}
	var checking int64
	for _, b := range balances {
		if b.Name == "Checking" {
			checking = b.Balance
		}
	}
	if want := int64(100_00 - 25_50 + 500_00); checking != want {
		t.Errorf("Checking balance = %d, want %d", checking, want)
	}

	sum, err := s.MonthSummary("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Income != 500_00 || sum.Expense != 25_50 {
		t.Errorf("summary = %+v", sum)
	}

	totals, err := s.MonthlyTotals(3, "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(totals) != 3 || totals[2].Month != "2027-01" {
		t.Errorf("trend = %+v", totals)
	}
}

func TestPayBill(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.AddBill(model.NewBill{
		Name: "Rent", AccountID: acc.ID, Amount: 1200_00, Frequency: "monthly", NextDue: "2027-01-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayBill(id, "2027-01-03"); err != nil {
		t.Fatal(err)
	}
	b, err := s.BillByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if b.NextDue != "2027-02-01" {
		t.Errorf("next due = %q, want 2027-02-01", b.NextDue)
	}
	txs, err := s.Transactions(TransactionFilter{Month: "2027-01"})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 || txs[0].Amount != 1200_00 || txs[0].Direction != "out" || txs[0].BillID == nil {
		t.Errorf("payment transaction = %+v", txs)
	}
}

func TestPayBillEarlyAdvancesExactlyOneCycle(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.AddBill(model.NewBill{
		Name: "Rent", AccountID: acc.ID, Amount: 1200_00, Frequency: "monthly", NextDue: "2027-01-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Paying before the due date still covers that occurrence.
	if _, err := s.PayBill(id, "2026-12-21"); err != nil {
		t.Fatal(err)
	}
	b, err := s.BillByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if b.NextDue != "2027-02-01" {
		t.Errorf("next due = %q, want 2027-02-01", b.NextDue)
	}
}

func TestPostDueBills(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBill(model.NewBill{
		Name: "Internet", AccountID: acc.ID, Amount: 60_00, Frequency: "monthly", NextDue: "2027-01-10",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBill(model.NewBill{
		Name: "Later", AccountID: acc.ID, Amount: 10_00, Frequency: "monthly", NextDue: "2027-03-01",
	}); err != nil {
		t.Fatal(err)
	}
	due, err := s.DueBills("2027-01-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].Name != "Internet" {
		t.Fatalf("due bills = %+v", due)
	}
	n, err := s.PostDueBills("2027-01-20")
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("posted = %d, want 1", n)
	}
	bills, err := s.Bills(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bills {
		if b.Name == "Internet" && b.NextDue != "2027-02-10" {
			t.Errorf("Internet next due = %q, want 2027-02-10", b.NextDue)
		}
	}
}

func TestTransfer(t *testing.T) {
	s := testStore(t)
	cash, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddAccount("Savings", "savings", 0); err != nil {
		t.Fatal(err)
	}
	savings, err := s.AccountByName("Savings")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransfer(cash.ID, savings.ID, 50_00, "2027-01-15", "move"); err != nil {
		t.Fatal(err)
	}
	txs, err := s.Transactions(TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("expected 2 transfer entries, got %d", len(txs))
	}
	if txs[0].TransferGroup == "" || txs[0].TransferGroup != txs[1].TransferGroup {
		t.Errorf("transfer entries not linked: %+v", txs)
	}
	sum, err := s.MonthSummary("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Income != 0 || sum.Expense != 0 {
		t.Errorf("transfer leaked into report: %+v", sum)
	}
	balances, err := s.AccountBalances()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range balances {
		switch b.Name {
		case "Cash":
			if b.Balance != -50_00 {
				t.Errorf("Cash balance = %d, want -5000", b.Balance)
			}
		case "Savings":
			if b.Balance != 50_00 {
				t.Errorf("Savings balance = %d, want 5000", b.Balance)
			}
		}
	}
	// Deleting one side removes both.
	if err := s.DeleteTransaction(txs[0].ID); err != nil {
		t.Fatal(err)
	}
	txs, err = s.Transactions(TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 0 {
		t.Errorf("transfer not fully deleted: %+v", txs)
	}
}

func TestBudgets(t *testing.T) {
	s := testStore(t)
	cat, err := s.CategoryByName("Groceries")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudget(cat.ID, 400_00); err != nil {
		t.Fatal(err)
	}
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: 25_00, Direction: "out", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	budgets, err := s.Budgets("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 1 || budgets[0].Spent != 25_00 || budgets[0].Remaining() != 375_00 {
		t.Errorf("budgets = %+v", budgets)
	}
	budgets, err = s.Budgets("2027-02")
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 1 || budgets[0].Spent != 0 {
		t.Errorf("february budgets = %+v", budgets)
	}
}

func TestGoals(t *testing.T) {
	s := testStore(t)
	id, err := s.AddGoal("Trip", 2000_00, 0, "2027-06-01", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ContributeGoal(id, 150_00); err != nil {
		t.Fatal(err)
	}
	g, err := s.GoalByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if g.Saved != 150_00 || g.Remaining() != 1850_00 {
		t.Errorf("goal = %+v", g)
	}
	g.Target = 2500_00
	if err := s.UpdateGoal(*g); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteGoal(id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GoalByID(id); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted goal lookup err = %v, want ErrNotFound", err)
	}
}

func TestFiltersAndSearch(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := s.CategoryByName("Groceries")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: 10_00, Direction: "out",
		Description: "Coffee beans", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 100_00, Direction: "in",
		Description: "Salary", Date: "2027-01-01",
	}); err != nil {
		t.Fatal(err)
	}

	txs, err := s.Transactions(TransactionFilter{Search: "coffee"})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 {
		t.Errorf("search: got %d transactions", len(txs))
	}
	txs, err = s.Transactions(TransactionFilter{Month: "2027-01", Direction: "in"})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 || txs[0].Description != "Salary" {
		t.Errorf("direction filter = %+v", txs)
	}
	txs, err = s.Transactions(TransactionFilter{StartDate: "2027-01-02"})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 {
		t.Errorf("date filter: got %d transactions", len(txs))
	}
	txs, err = s.Transactions(TransactionFilter{Sort: "amount"})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 || txs[0].Amount != 100_00 {
		t.Errorf("amount sort = %+v", txs)
	}
}

func TestNetWorthHistory(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateAccount(acc.ID, "Cash", "cash", 1000_00); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 200_00, Direction: "out", Date: "2027-01-10",
	}); err != nil {
		t.Fatal(err)
	}
	points, err := s.NetWorthHistory("2027-02", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || points[0].Worth != 800_00 || points[1].Worth != 800_00 {
		t.Errorf("net worth history = %+v", points)
	}
}
