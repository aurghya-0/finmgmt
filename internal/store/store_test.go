package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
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

func TestSettingsAndNames(t *testing.T) {
	s := testStore(t)

	if got := s.Currency(); got != "USD" {
		t.Errorf("currency = %q, want USD", got)
	}
	if err := s.SetSetting("currency", "INR"); err != nil {
		t.Fatal(err)
	}
	if got := s.CurrencySymbol(); got != "₹" {
		t.Errorf("symbol = %q, want ₹", got)
	}
	if got := s.GetSetting("missing", "fallback"); got != "fallback" {
		t.Errorf("missing setting = %q", got)
	}

	if got := s.DefaultAccountName(); got != "Cash" {
		t.Errorf("default account = %q, want Cash", got)
	}
	if _, err := s.AddAccount("Checking", "", 0); err != nil {
		t.Fatal(err)
	}
	acc, err := s.AccountByName("Checking")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Kind != "checking" {
		t.Errorf("default kind = %q, want checking", acc.Kind)
	}
	if err := s.SetSetting("default_account", "Checking"); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultAccountName(); got != "Checking" {
		t.Errorf("configured default account = %q, want Checking", got)
	}
	if err := s.SetSetting("default_account", "Gone"); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultAccountName(); got != "Cash" {
		t.Errorf("fallback default account = %q, want Cash", got)
	}

	names := s.AccountNames()
	if len(names) != 2 || names[0] != "Cash" || names[1] != "Checking" {
		t.Errorf("account names = %v", names)
	}
	if cats := s.CategoryNames(); len(cats) == 0 || cats[0] != "Dining" {
		t.Errorf("category names = %v", cats)
	}

	total, err := s.TotalBalance()
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Errorf("total balance = %d, want 0", total)
	}
	if err := s.UpdateAccount(acc.ID, "Checking", "checking", 100_00); err != nil {
		t.Fatal(err)
	}
	total, err = s.TotalBalance()
	if err != nil {
		t.Fatal(err)
	}
	if total != 100_00 {
		t.Errorf("total balance = %d, want 10000", total)
	}
}

func TestAccountAndCategoryValidation(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := s.CategoryByName("Dining")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.AddAccount("", "checking", 0); err == nil {
		t.Error("AddAccount with empty name should fail")
	}
	if err := s.UpdateAccount(acc.ID, "", "cash", 0); err == nil {
		t.Error("UpdateAccount with empty name should fail")
	}
	if err := s.DeleteAccount(9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteAccount missing err = %v, want ErrNotFound", err)
	}
	if _, err := s.AddCategory("", "expense"); err == nil {
		t.Error("AddCategory with empty name should fail")
	}
	if err := s.DeleteCategory(9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteCategory missing err = %v, want ErrNotFound", err)
	}

	id, err := s.AddCategory("Hobby", "income")
	if err != nil {
		t.Fatal(err)
	}
	added, err := s.CategoryByName("Hobby")
	if err != nil {
		t.Fatal(err)
	}
	if added.Kind != "income" {
		t.Errorf("kind = %q, want income", added.Kind)
	}
	if err := s.DeleteCategory(id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CategoryByName("Hobby"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted category err = %v, want ErrNotFound", err)
	}

	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: 10_00, Direction: "out", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccount(acc.ID); err == nil {
		t.Error("deleting an account with transactions should fail")
	}
	if err := s.DeleteCategory(cat.ID); err == nil {
		t.Error("deleting a category in use should fail")
	}
}

func TestTransactionLookupAndUpdate(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := s.CategoryByName("Dining")
	if err != nil {
		t.Fatal(err)
	}

	bad := []model.NewTransaction{
		{AccountID: acc.ID, Amount: 0, Direction: "out", Date: "2027-01-05"},
		{AccountID: acc.ID, Amount: 10, Direction: "sideways", Date: "2027-01-05"},
		{AccountID: acc.ID, Amount: 10, Direction: "out", Date: "bad"},
	}
	for _, tc := range bad {
		if _, err := s.AddTransaction(tc); err == nil {
			t.Errorf("AddTransaction(%+v) should fail", tc)
		}
	}

	id, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: 10_00, Direction: "out", Description: "Lunch", Date: "2027-01-05",
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.TransactionByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if tx.AccountName != "Cash" || tx.CategoryName != "Dining" || tx.Description != "Lunch" {
		t.Errorf("transaction = %+v", tx)
	}
	if _, err := s.TransactionByID(9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing transaction err = %v, want ErrNotFound", err)
	}

	exists, err := s.TransactionExists(acc.ID, "2027-01-05", 10_00, "out", "Lunch")
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Error("TransactionExists = false, want true")
	}
	exists, err = s.TransactionExists(acc.ID, "2027-01-05", 10_00, "out", "Dinner")
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("TransactionExists for different description = true, want false")
	}

	if err := s.UpdateTransaction(id, model.NewTransaction{
		AccountID: acc.ID, Amount: 12_00, Direction: "in", Description: "Refund", Date: "2027-01-06", Notes: "n",
	}); err != nil {
		t.Fatal(err)
	}
	tx, err = s.TransactionByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Amount != 12_00 || tx.Direction != "in" || tx.Description != "Refund" || tx.CategoryID != nil || tx.Notes != "n" {
		t.Errorf("updated transaction = %+v", tx)
	}
	if err := s.UpdateTransaction(9999, model.NewTransaction{
		AccountID: acc.ID, Amount: 1, Direction: "out", Date: "2027-01-06",
	}); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing update err = %v, want ErrNotFound", err)
	}
	if err := s.UpdateTransaction(id, model.NewTransaction{
		AccountID: acc.ID, Amount: 0, Direction: "out", Date: "2027-01-06",
	}); err == nil {
		t.Error("UpdateTransaction with zero amount should fail")
	}

	if _, err := s.AddAccount("Savings", "savings", 0); err != nil {
		t.Fatal(err)
	}
	sav, err := s.AccountByName("Savings")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransfer(acc.ID, acc.ID, 1, "2027-01-01", ""); err == nil {
		t.Error("transfer to the same account should fail")
	}
	if _, err := s.AddTransfer(acc.ID, sav.ID, 0, "2027-01-01", ""); err == nil {
		t.Error("zero transfer should fail")
	}
	if _, err := s.AddTransfer(acc.ID, sav.ID, 1, "bad", ""); err == nil {
		t.Error("transfer with bad date should fail")
	}
	if _, err := s.AddTransfer(9999, sav.ID, 1, "2027-01-01", ""); err == nil {
		t.Error("transfer from missing account should fail")
	}
	if _, err := s.AddTransfer(acc.ID, 9999, 1, "2027-01-01", ""); err == nil {
		t.Error("transfer to missing account should fail")
	}
	if _, err := s.AddTransfer(acc.ID, sav.ID, 5_00, "2027-01-07", "move"); err != nil {
		t.Fatal(err)
	}
	txs, err := s.Transactions(TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range txs {
		if tr.TransferGroup == "" {
			continue
		}
		if err := s.UpdateTransaction(tr.ID, model.NewTransaction{
			AccountID: acc.ID, Amount: 1, Direction: "out", Date: "2027-01-07",
		}); err == nil {
			t.Error("updating a transfer entry should fail")
		}
		break
	}
}

func TestReportsAndBillsDetails(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateAccount(acc.ID, "Cash", "cash", 1000_00); err != nil {
		t.Fatal(err)
	}
	catG, err := s.CategoryByName("Groceries")
	if err != nil {
		t.Fatal(err)
	}
	catSal, err := s.CategoryByName("Salary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &catG.ID, Amount: 25_00, Direction: "out", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &catSal.ID, Amount: 100_00, Direction: "in", Date: "2027-01-10",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 10_00, Direction: "out", Date: "2027-01-12",
	}); err != nil {
		t.Fatal(err)
	}

	exp, err := s.CategoryBreakdown("2027-01", "out")
	if err != nil {
		t.Fatal(err)
	}
	if len(exp) != 2 || exp[0].Category != "Groceries" || exp[0].Total != 25_00 || exp[1].Category != "Uncategorized" {
		t.Errorf("expense breakdown = %+v", exp)
	}
	inc, err := s.CategoryBreakdown("2027-01", "in")
	if err != nil {
		t.Fatal(err)
	}
	if len(inc) != 1 || inc[0].Category != "Salary" || inc[0].Total != 100_00 {
		t.Errorf("income breakdown = %+v", inc)
	}

	worth, err := s.NetWorthAt("2027-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if worth != 1065_00 {
		t.Errorf("net worth at month end = %d, want 106500", worth)
	}
	worth, err = s.NetWorthAt("2027-01-09")
	if err != nil {
		t.Fatal(err)
	}
	if worth != 975_00 {
		t.Errorf("net worth before salary = %d, want 97500", worth)
	}
	if _, err := s.MonthlyTotals(2, "bad"); err == nil {
		t.Error("MonthlyTotals with bad month should fail")
	}
	if _, err := s.NetWorthHistory("bad", 2); err == nil {
		t.Error("NetWorthHistory with bad month should fail")
	}
	if _, err := NextDue("bad", "monthly"); err == nil {
		t.Error("NextDue with bad date should fail")
	}
	if _, err := NextDue("2027-01-01", "hourly"); err == nil {
		t.Error("NextDue with bad frequency should fail")
	}
	if !ValidFrequency("yearly") || ValidFrequency("hourly") {
		t.Error("ValidFrequency results are wrong")
	}

	badBills := []model.NewBill{
		{Name: "", AccountID: acc.ID, Amount: 1, NextDue: "2027-01-01"},
		{Name: "X", AccountID: acc.ID, Amount: 0, NextDue: "2027-01-01"},
		{Name: "X", AccountID: acc.ID, Amount: 1, Frequency: "hourly", NextDue: "2027-01-01"},
		{Name: "X", AccountID: acc.ID, Amount: 1, NextDue: "bad"},
		{Name: "X", AccountID: 0, Amount: 1, NextDue: "2027-01-01"},
	}
	for _, b := range badBills {
		if _, err := s.AddBill(b); err == nil {
			t.Errorf("AddBill(%+v) should fail", b)
		}
	}

	id, err := s.AddBill(model.NewBill{
		Name: "Rent", AccountID: acc.ID, Amount: 1200_00, Frequency: "monthly", NextDue: "2027-02-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BillByID(9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing bill err = %v, want ErrNotFound", err)
	}
	if err := s.UpdateBill(id, model.NewBill{
		Name: "", AccountID: acc.ID, Amount: 1, Frequency: "monthly", NextDue: "2027-02-01",
	}); err == nil {
		t.Error("UpdateBill with empty name should fail")
	}
	if err := s.UpdateBill(id, model.NewBill{
		Name: "Rent 2", AccountID: acc.ID, Amount: 1300_00, Frequency: "monthly", NextDue: "2027-02-05", Notes: "n",
	}); err != nil {
		t.Fatal(err)
	}
	b, err := s.BillByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "Rent 2" || b.Amount != 1300_00 || b.NextDue != "2027-02-05" || b.Notes != "n" {
		t.Errorf("updated bill = %+v", b)
	}

	if err := s.SetBillActive(id, false); err != nil {
		t.Fatal(err)
	}
	active, err := s.Bills(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 0 {
		t.Errorf("active bills = %+v, want none", active)
	}
	all, err := s.Bills(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Active {
		t.Errorf("all bills = %+v", all)
	}
	if err := s.SetBillActive(id, true); err != nil {
		t.Fatal(err)
	}
	upcoming, err := s.UpcomingBills("2027-02-01", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(upcoming) != 1 || upcoming[0].Name != "Rent 2" {
		t.Errorf("upcoming bills = %+v", upcoming)
	}
	if _, err := s.UpcomingBills("bad", 10); err == nil {
		t.Error("UpcomingBills with bad date should fail")
	}

	if err := s.SetBudget(catG.ID, 400_00); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteBudget(catG.ID); err != nil {
		t.Fatal(err)
	}
	budgets, err := s.Budgets("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 0 {
		t.Errorf("budgets after delete = %+v", budgets)
	}
}

func TestDeleteInUseErrorsAreFriendly(t *testing.T) {
	s := testStore(t)
	acc, err := s.AddAccount("Checking", "checking", 100_00)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := s.CategoryByName("Groceries")
	if err != nil {
		t.Fatal(err)
	}

	// An account referenced only by a bill must also be protected.
	billAcc, err := s.AddAccount("Rent account", "checking", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBill(model.NewBill{
		Name: "Rent", AccountID: billAcc, CategoryID: &cat.ID, Amount: 100_00,
		Frequency: "monthly", NextDue: "2027-01-01",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccount(billAcc); err == nil || !strings.Contains(err.Error(), "still has transactions or bills") {
		t.Errorf("DeleteAccount(bill ref) = %v, want friendly in-use error", err)
	}

	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc, CategoryID: &cat.ID, Amount: 10_00, Direction: "out", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccount(acc); err == nil || !strings.Contains(err.Error(), "still has transactions or bills") {
		t.Errorf("DeleteAccount = %v, want friendly in-use error", err)
	}
	if err := s.DeleteCategory(cat.ID); err == nil || !strings.Contains(err.Error(), "still used by transactions or bills") {
		t.Errorf("DeleteCategory = %v, want friendly in-use error", err)
	}
}

func TestAddTransferRollback(t *testing.T) {
	s := testStore(t)
	from, err := s.AddAccount("From", "checking", 100_00)
	if err != nil {
		t.Fatal(err)
	}
	to, err := s.AddAccount("To", "savings", 0)
	if err != nil {
		t.Fatal(err)
	}
	// Make the second leg (the incoming row for `to`) fail mid-transaction.
	if _, err := s.DB.Exec(fmt.Sprintf(`CREATE TRIGGER fail_to_insert BEFORE INSERT ON transactions
		WHEN NEW.account_id = %d BEGIN SELECT RAISE(ABORT, 'forced failure'); END;`, to)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransfer(from, to, 25_00, "2027-01-05", ""); err == nil {
		t.Fatal("AddTransfer succeeded despite forced failure")
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM transactions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("transactions after rolled-back transfer = %d, want 0", n)
	}
}

func TestCheckIntegrity(t *testing.T) {
	s := testStore(t)
	if err := s.CheckIntegrity(); err != nil {
		t.Errorf("CheckIntegrity = %v, want nil", err)
	}
}
