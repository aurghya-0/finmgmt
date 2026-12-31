package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
)

// benchStore seeds a store with 10,000 transactions across two accounts and
// 730 days, plus a rolling budget, for benchmark setup.
func benchStore(b *testing.B) (*Store, int64) {
	b.Helper()
	d, err := db.Open(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = d.Close() })
	s := New(d)
	if err := s.Seed(); err != nil {
		b.Fatal(err)
	}
	cash, err := s.AccountByName("Cash")
	if err != nil {
		b.Fatal(err)
	}
	checkingID, err := s.AddAccount("Checking", "checking", 0)
	if err != nil {
		b.Fatal(err)
	}
	groceries, err := s.CategoryByName("Groceries")
	if err != nil {
		b.Fatal(err)
	}
	if err := s.SetBudgetWith(groceries.ID, 50_000, "monthly", true); err != nil {
		b.Fatal(err)
	}
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	catID := groceries.ID
	if err := s.WithTx(func(tx *sql.Tx) error {
		for i := 0; i < 10_000; i++ {
			date := start.AddDate(0, 0, i%730).Format("2006-01-02")
			account := cash.ID
			if i%2 == 0 {
				account = checkingID
			}
			dir := "out"
			if i%5 == 0 {
				dir = "in"
			}
			if _, err := s.AddTransactionTx(tx, model.NewTransaction{
				AccountID: account, CategoryID: &catID, Amount: int64(100 + i%5000),
				Direction: dir, Description: fmt.Sprintf("bench %d", i), Date: date,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	return s, checkingID
}

func BenchmarkAccountBalances(b *testing.B) {
	s, _ := benchStore(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.AccountBalances(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTransactions(b *testing.B) {
	s, accountID := benchStore(b)
	filter := TransactionFilter{AccountID: accountID, StartDate: "2025-01-01", EndDate: "2025-12-31", Limit: 50}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.Transactions(filter); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBudgets(b *testing.B) {
	s, _ := benchStore(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.Budgets("2026-12"); err != nil {
			b.Fatal(err)
		}
	}
}
