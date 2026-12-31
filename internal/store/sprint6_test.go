package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestAccountKindsAndNetWorth(t *testing.T) {
	s := testStore(t)
	if !ValidAccountKind("credit") || !ValidAccountKind("loan") || ValidAccountKind("wallet") {
		t.Error("ValidAccountKind results are wrong")
	}
	if _, err := s.AddAccount("Bad", "wallet", 0); err == nil || !strings.Contains(err.Error(), "account type must be one of") {
		t.Errorf("invalid kind err = %v, want type error", err)
	}
	if err := s.UpdateAccountWith(1, "Cash", "wallet", 0, true); err == nil {
		t.Error("UpdateAccountWith invalid kind should fail")
	}

	checkingID, err := s.AddAccount("Checking", "checking", 1000_00)
	if err != nil {
		t.Fatal(err)
	}
	cardID, err := s.AddAccount("Card", "credit", 200_00)
	if err != nil {
		t.Fatal(err)
	}

	byName := func() map[string]model.AccountBalance {
		balances, err := s.AccountBalances()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]model.AccountBalance{}
		for _, b := range balances {
			out[b.Name] = b
		}
		return out
	}
	b := byName()
	if b["Card"].Balance != 200_00 {
		t.Errorf("credit balance = %d, want 20000 owed", b["Card"].Balance)
	}
	if b["Card"].NetWorthValue() != -200_00 || b["Checking"].NetWorthValue() != 1000_00 {
		t.Errorf("net worth values = %d, %d", b["Card"].NetWorthValue(), b["Checking"].NetWorthValue())
	}
	assets, liabilities, err := s.NetWorthTotals()
	if err != nil {
		t.Fatal(err)
	}
	if assets != 1000_00 || liabilities != 200_00 {
		t.Errorf("totals = assets %d liabilities %d, want 100000/20000", assets, liabilities)
	}
	if total, err := s.TotalBalance(); err != nil || total != 800_00 {
		t.Errorf("TotalBalance = %d (err=%v), want 80000", total, err)
	}

	// A credit expense raises the amount owed and lowers net worth.
	cat, _ := s.CategoryByName("Groceries")
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: cardID, CategoryID: &cat.ID, Amount: 50_00, Direction: "out",
		Description: "Groceries on card", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	b = byName()
	if b["Card"].Balance != 250_00 {
		t.Errorf("credit balance after expense = %d, want 25000", b["Card"].Balance)
	}
	worth, err := s.NetWorthAt("2027-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if worth != 750_00 {
		t.Errorf("net worth after credit expense = %d, want 75000", worth)
	}

	// Paying the card from checking moves money without changing net worth.
	if _, err := s.AddTransfer(checkingID, cardID, 100_00, "2027-01-10", "card payment"); err != nil {
		t.Fatal(err)
	}
	b = byName()
	if b["Checking"].Balance != 900_00 || b["Card"].Balance != 150_00 {
		t.Errorf("after payment checking=%d card=%d, want 90000/15000", b["Checking"].Balance, b["Card"].Balance)
	}
	worth, err = s.NetWorthAt("2027-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if worth != 750_00 {
		t.Errorf("net worth after transfer payment = %d, want 75000", worth)
	}
	// Historical value before the transactions.
	worth, err = s.NetWorthAt("2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if worth != 800_00 {
		t.Errorf("net worth on 2027-01-01 = %d, want 80000", worth)
	}

	// Excluded accounts are left out of totals; UpdateAccount preserves the flag.
	loanID, err := s.AddAccountWith("Loan", "loan", 500_00, false)
	if err != nil {
		t.Fatal(err)
	}
	assets, liabilities, err = s.NetWorthTotals()
	if err != nil || assets != 900_00 || liabilities != 150_00 {
		t.Errorf("totals with excluded loan = %d/%d (err=%v), want 90000/15000", assets, liabilities, err)
	}
	if err := s.UpdateAccount(loanID, "Loan", "loan", 600_00); err != nil {
		t.Fatal(err)
	}
	acc, _ := s.AccountByName("Loan")
	if acc.IncludeInNetWorth {
		t.Error("UpdateAccount should preserve include_in_networth=false")
	}
	if err := s.UpdateAccountWith(loanID, "Loan", "loan", 600_00, true); err != nil {
		t.Fatal(err)
	}
	acc, _ = s.AccountByName("Loan")
	if !acc.IncludeInNetWorth {
		t.Error("UpdateAccountWith should enable include_in_networth")
	}
	assets, liabilities, err = s.NetWorthTotals()
	if err != nil || assets != 900_00 || liabilities != 750_00 {
		t.Errorf("totals with included loan = %d/%d (err=%v), want 90000/75000", assets, liabilities, err)
	}
	if _, _, err := s.NetWorthTotalsAt("bad"); err == nil {
		t.Error("NetWorthTotalsAt with bad date should fail")
	}
	// Loan is a liability kind too: a loan expense increases debt.
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: loanID, Amount: 25_00, Direction: "out", Description: "Interest", Date: "2027-01-15",
	}); err != nil {
		t.Fatal(err)
	}
	_, liabilities, _ = s.NetWorthTotals()
	if liabilities != 775_00 {
		t.Errorf("liabilities after loan charge = %d, want 77500", liabilities)
	}
	if _, err := s.BudgetSetting(9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing budget setting err = %v", err)
	}
}
