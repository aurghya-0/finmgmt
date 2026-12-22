package pdfreport

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	s := store.New(d)
	t.Cleanup(func() { s.Close() })
	if err := s.Seed(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return s
}

func mustCategory(t *testing.T, s *store.Store, name string) *int64 {
	t.Helper()
	c, err := s.CategoryByName(name)
	if err != nil {
		t.Fatalf("category %s: %v", name, err)
	}
	return &c.ID
}

func add(t *testing.T, s *store.Store, account int64, category *int64, amount int64, dir, desc, date string) {
	t.Helper()
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: account, CategoryID: category, Amount: amount,
		Direction: dir, Description: desc, Date: date,
	}); err != nil {
		t.Fatalf("add transaction: %v", err)
	}
}

// fixture fills December 2026 with income, expenses, a transfer and a budget.
func fixture(t *testing.T, s *store.Store) int64 {
	t.Helper()
	cash, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	checking, err := s.AddAccount("Checking", "checking", 1000_00)
	if err != nil {
		t.Fatal(err)
	}
	add(t, s, checking, mustCategory(t, s, "Salary"), 3000_00, "in", "Monthly salary", "2026-12-01")
	add(t, s, cash.ID, mustCategory(t, s, "Groceries"), 25_00, "out", "Groceries run", "2026-12-05")
	add(t, s, cash.ID, mustCategory(t, s, "Dining"), 10_00, "out", "Lunch", "2026-12-06")
	add(t, s, cash.ID, mustCategory(t, s, "Groceries"), 99_00, "out", "Last month", "2026-11-30")
	if _, err := s.AddTransfer(cash.ID, checking, 500_00, "2026-12-10", "To savings"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudget(*mustCategory(t, s, "Groceries"), 400_00); err != nil {
		t.Fatal(err)
	}
	return cash.ID
}

func TestBuild(t *testing.T) {
	s := testStore(t)
	fixture(t, s)
	when := time.Date(2026, 12, 21, 9, 30, 0, 0, time.UTC)
	rep, err := Build(s, "2026-12", when)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if rep.Summary.Income != 3000_00 || rep.Summary.Expense != 35_00 {
		t.Errorf("summary = %+v, want income 3000.00 expense 35.00", rep.Summary)
	}
	if rep.Summary.Net() != 2965_00 {
		t.Errorf("net = %d, want 296500", rep.Summary.Net())
	}
	// Opening balances plus every transaction up to the end of December,
	// including the November expense and both sides of the transfer.
	if want := int64(1000_00 + 3000_00 - 25_00 - 10_00 - 99_00); rep.NetWorth != want {
		t.Errorf("net worth = %d, want %d", rep.NetWorth, want)
	}
	if len(rep.Expenses) != 2 || rep.Expenses[0].Category != "Groceries" || rep.Expenses[0].Total != 25_00 {
		t.Errorf("expenses = %+v, want Groceries 25.00 first", rep.Expenses)
	}
	if len(rep.Budgets) != 1 || rep.Budgets[0].Spent != 25_00 {
		t.Errorf("budgets = %+v, want one with 25.00 spent", rep.Budgets)
	}
	// Three normal entries plus the two transfer sides.
	if len(rep.Transactions) != 5 {
		t.Fatalf("transactions = %d, want 5", len(rep.Transactions))
	}
	for i := 1; i < len(rep.Transactions); i++ {
		if rep.Transactions[i-1].Date > rep.Transactions[i].Date {
			t.Errorf("transactions not sorted ascending: %s before %s",
				rep.Transactions[i-1].Date, rep.Transactions[i].Date)
		}
	}
	if rep.Month != "2026-12" || rep.Symbol != "$" || rep.Currency != "USD" {
		t.Errorf("metadata = %+v", rep)
	}
}

func TestBuildRejectsBadMonth(t *testing.T) {
	s := testStore(t)
	if _, err := Build(s, "December", time.Now()); err == nil {
		t.Fatal("expected an error for a bad month")
	}
}

var pagesCount = regexp.MustCompile(`/Count (\d+)`)

func pageCount(data []byte) int {
	max := 0
	for _, m := range pagesCount.FindAllSubmatch(data, -1) {
		if n, err := strconv.Atoi(string(m[1])); err == nil && n > max {
			max = n
		}
	}
	return max
}

func TestRender(t *testing.T) {
	s := testStore(t)
	fixture(t, s)
	rep, err := Build(s, "2026-12", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	data, err := Render(rep)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-1.")) {
		t.Fatalf("not a PDF: %q", data[:min(8, len(data))])
	}
	if !bytes.Contains(data, []byte("%%EOF")) {
		t.Fatal("missing EOF marker")
	}
	if n := pageCount(data); n != 1 {
		t.Errorf("pages = %d, want 1 for a small report", n)
	}
}

func TestRenderPaginates(t *testing.T) {
	s := testStore(t)
	cash, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	cat := mustCategory(t, s, "Groceries")
	for i := 0; i < 120; i++ {
		date := fmt.Sprintf("2026-12-%02d", i%28+1)
		add(t, s, cash.ID, cat, int64(100+i), "out", fmt.Sprintf("Row %d", i), date)
	}
	rep, err := Build(s, "2026-12", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	data, err := Render(rep)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if n := pageCount(data); n < 2 {
		t.Errorf("pages = %d, want multiple pages for 120 transactions", n)
	}
}

func TestRenderEmptyMonth(t *testing.T) {
	s := testStore(t)
	rep, err := Build(s, "2020-01", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Render(rep); err != nil {
		t.Fatalf("render empty: %v", err)
	}
}

func TestRenderRupeeSymbol(t *testing.T) {
	s := testStore(t)
	if err := s.SetSetting("currency", "INR"); err != nil {
		t.Fatal(err)
	}
	fixture(t, s)
	rep, err := Build(s, "2026-12", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Render(rep); err != nil {
		t.Fatalf("render INR: %v", err)
	}
}

func TestWrite(t *testing.T) {
	s := testStore(t)
	fixture(t, s)
	path := filepath.Join(t.TempDir(), "reports", "2026-12.pdf")
	if err := Write(s, "2026-12", path); err != nil {
		t.Fatalf("write: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("written file is not a PDF")
	}
}
