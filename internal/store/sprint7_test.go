package store

import (
	"errors"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestFXRateParsingAndConversion(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"0.92", 920000, true},
		{"1.5", 1500000, true},
		{"2", 2000000, true},
		{"0.000001", 1, true},
		{"1.2345678", 1234568, true}, // 7th decimal rounds up
		{" 0.5 ", 500000, true},
		{"", 0, false},
		{"0", 0, false},
		{"-1", 0, false},
		{"abc", 0, false},
		{"1.2.3", 0, false},
	}
	for _, c := range cases {
		got, err := ParseFXRate(c.in)
		if c.ok {
			if err != nil || got != c.want {
				t.Errorf("ParseFXRate(%q) = %d, %v; want %d", c.in, got, err, c.want)
			}
		} else if err == nil {
			t.Errorf("ParseFXRate(%q) should fail, got %d", c.in, got)
		}
	}
	for micros, want := range map[int64]string{920000: "0.92", 1000000: "1", 1: "0.000001", 1500000: "1.5"} {
		if got := FormatFXRate(micros); got != want {
			t.Errorf("FormatFXRate(%d) = %q, want %q", micros, got, want)
		}
	}

	s := testStore(t)
	if err := s.SetFXRate("EUR", "EUR", 1000000, "2027-01-01"); err == nil {
		t.Error("SetFXRate with identical pair should fail")
	}
	if err := s.SetFXRate("EUR", "XYZ", 1000000, "2027-01-01"); err == nil {
		t.Error("SetFXRate with unknown currency should fail")
	}
	if err := s.SetFXRate("EUR", "USD", 0, "2027-01-01"); err == nil {
		t.Error("SetFXRate with zero rate should fail")
	}
	if err := s.SetFXRate("EUR", "USD", 1000000, "bad"); err == nil {
		t.Error("SetFXRate with bad date should fail")
	}
	if err := s.SetFXRate("EUR", "USD", 1050000, "2000-01-01"); err != nil {
		t.Fatal(err)
	}

	// Direct conversion with half-away-from-zero rounding: 0.10 EUR * 1.05 = 0.105 USD -> 0.11.
	got, ok, err := s.ConvertCents(10, "EUR", "USD", "2026-01-01")
	if err != nil || !ok || got != 11 {
		t.Errorf("ConvertCents(10 EUR->USD) = %d, %v, %v; want 11, true, nil", got, ok, err)
	}
	got, ok, err = s.ConvertCents(-10, "EUR", "USD", "2026-01-01")
	if err != nil || !ok || got != -11 {
		t.Errorf("ConvertCents(-10 EUR->USD) = %d, %v, %v; want -11 (half away from zero)", got, ok, err)
	}
	// Missing rate falls back 1:1 with ok=false.
	got, ok, err = s.ConvertCents(777, "EUR", "USD", "1999-01-01")
	if err != nil || ok || got != 777 {
		t.Errorf("missing rate = %d, %v, %v; want 777, false, nil", got, ok, err)
	}

	// Latest rate on or before the date wins; future rates are ignored.
	if err := s.SetFXRate("EUR", "USD", 1100000, "2025-01-01"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFXRate("EUR", "USD", 1200000, "2026-01-01"); err != nil {
		t.Fatal(err)
	}
	got, _, _ = s.ConvertCents(100, "EUR", "USD", "2025-06-01")
	if got != 110 {
		t.Errorf("rate at 2025-06-01 -> %d, want 110", got)
	}
	got, _, _ = s.ConvertCents(100, "EUR", "USD", "2025-12-31")
	if got != 110 {
		t.Errorf("rate at 2025-12-31 -> %d, want 110", got)
	}
	got, _, _ = s.ConvertCents(100, "EUR", "USD", "2026-06-01")
	if got != 120 {
		t.Errorf("rate at 2026-06-01 -> %d, want 120", got)
	}

	// Inverse lookup with rounding: 1 USD = 0.4 GBP, so 0.05 GBP = 0.125 USD -> 0.13.
	if err := s.SetFXRate("USD", "GBP", 400000, "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	got, ok, err = s.ConvertCents(5, "GBP", "USD", "2026-01-01")
	if err != nil || !ok || got != 13 {
		t.Errorf("inverse ConvertCents(5 GBP->USD) = %d, %v, %v; want 13", got, ok, err)
	}
	// Direct rates take precedence over inverse rates for the same pair.
	if err := s.SetFXRate("USD", "EUR", 500000, "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	got, _, _ = s.ConvertCents(100, "EUR", "USD", "2026-06-01")
	if got != 120 {
		t.Errorf("direct rate should win over inverse: got %d, want 120", got)
	}

	rates, err := s.FXRates()
	if err != nil || len(rates) < 4 {
		t.Fatalf("FXRates = %+v (err=%v)", rates, err)
	}
	if err := s.DeleteFXRate("EUR", "USD", "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFXRate("EUR", "USD", "2000-01-01"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete err = %v, want ErrNotFound", err)
	}
}

func TestMultiCurrencyAggregates(t *testing.T) {
	s := testStore(t)
	display := s.DisplayCurrency()
	if display != "USD" {
		t.Fatalf("display currency = %q, want USD", display)
	}
	usdID, err := s.AddAccount("Cash USD", "checking", 1000_00)
	if err != nil {
		t.Fatal(err)
	}
	eurID, err := s.AddAccountFull("Euro", "checking", 100_00, true, "EUR")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := s.CategoryByName("Groceries")

	// Missing rate: falls back 1:1 and is flagged.
	assets, liabilities, err := s.NetWorthTotals()
	if err != nil {
		t.Fatal(err)
	}
	if assets != 1100_00 || liabilities != 0 {
		t.Errorf("missing-rate totals = %d/%d, want 110000/0 (1:1 fallback)", assets, liabilities)
	}
	missing, err := s.MissingFXRates()
	if err != nil || len(missing) != 1 || missing[0] != "EUR→USD" {
		t.Errorf("MissingFXRates = %v (err=%v), want [EUR→USD]", missing, err)
	}

	if err := s.SetFXRate("EUR", "USD", 1100000, "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	missing, _ = s.MissingFXRates()
	if len(missing) != 0 {
		t.Errorf("missing rates after setting = %v, want none", missing)
	}

	// Native account balances stay in the account currency.
	balances, err := s.AccountBalances()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]model.AccountBalance{}
	for _, b := range balances {
		byName[b.Name] = b
	}
	if byName["Euro"].Balance != 100_00 || byName["Euro"].Currency != "EUR" {
		t.Errorf("Euro balance = %+v, want native EUR 100.00", byName["Euro"])
	}
	if byName["Cash USD"].Currency != "USD" {
		t.Errorf("USD account currency = %q", byName["Cash USD"].Currency)
	}

	// Net worth converts to the display currency.
	assets, liabilities, err = s.NetWorthTotals()
	if err != nil {
		t.Fatal(err)
	}
	if assets != 1110_00 || liabilities != 0 {
		t.Errorf("totals = %d/%d, want 111000/0", assets, liabilities)
	}
	if total, _ := s.TotalBalance(); total != 1110_00 {
		t.Errorf("TotalBalance = %d, want 111000", total)
	}

	// Cross-currency month summary, categories and budgets.
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: usdID, CategoryID: &cat.ID, Amount: 50_00, Direction: "out",
		Description: "US groceries", Date: "2027-01-10",
	}); err != nil {
		t.Fatal(err)
	}
	eurTxID, err := s.AddTransaction(model.NewTransaction{
		AccountID: eurID, CategoryID: &cat.ID, Amount: 50_00, Direction: "out",
		Description: "EU groceries", Date: "2027-01-12",
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.TransactionByID(eurTxID)
	if err != nil || tx.Currency != "EUR" {
		t.Errorf("transaction currency = %+v (err=%v), want EUR", tx, err)
	}

	sum, err := s.MonthSummary("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Income != 0 || sum.Expense != 105_00 {
		t.Errorf("summary = %+v, want expense 105.00 (50 USD + 50 EUR*1.1)", sum)
	}
	breakdown, err := s.CategoryBreakdown("2027-01", "out")
	if err != nil {
		t.Fatal(err)
	}
	if len(breakdown) != 1 || breakdown[0].Category != "Groceries" || breakdown[0].Total != 105_00 {
		t.Errorf("breakdown = %+v, want Groceries 105.00", breakdown)
	}
	if err := s.SetBudgetWith(cat.ID, 200_00, "monthly", false); err != nil {
		t.Fatal(err)
	}
	budgets, err := s.Budgets("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(budgets) != 1 || budgets[0].Spent != 105_00 || budgets[0].Remaining() != 95_00 {
		t.Errorf("budget = %+v, want spent 105.00 remaining 95.00", budgets)
	}

	// Net worth at month end converts account balances at the as-of date.
	worth, err := s.NetWorthAt("2027-01-31")
	if err != nil {
		t.Fatal(err)
	}
	// USD: 1000 - 50 = 950; EUR: (100 - 50) * 1.1 = 55; total 1005.
	if worth != 1005_00 {
		t.Errorf("net worth at month end = %d, want 100500", worth)
	}

	// Switching the display currency converts the other way via the inverse rate.
	if err := s.SetSetting("currency", "EUR"); err != nil {
		t.Fatal(err)
	}
	if got := s.DisplayCurrency(); got != "EUR" {
		t.Fatalf("display currency after switch = %q, want EUR", got)
	}
	// USD: 950 * (1/1.1) = 863.636... USD cents -> 863.64 EUR? 95000/1.1 = 86363.63 -> 86364 cents.
	assets, liabilities, err = s.NetWorthTotals()
	if err != nil {
		t.Fatal(err)
	}
	// EUR account native 50.00 -> 5000 cents; USD 950.00 -> 95000 / 1.1 = 86364 cents. Total 91364.
	if liabilities != 0 || assets != 913_64 {
		t.Errorf("EUR display totals = %d/%d, want 91364/0", assets, liabilities)
	}
}

func TestMultiCurrencyConversionDates(t *testing.T) {
	s := testStore(t)
	eurID, err := s.AddAccountFull("Euro", "checking", 0, true, "EUR")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := s.CategoryByName("Dining")
	if err := s.SetFXRate("EUR", "USD", 1000000, "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFXRate("EUR", "USD", 1100000, "2027-01-20"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: eurID, CategoryID: &cat.ID, Amount: 10_00, Direction: "out",
		Description: "Before rate change", Date: "2027-01-10",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: eurID, CategoryID: &cat.ID, Amount: 10_00, Direction: "out",
		Description: "After rate change", Date: "2027-01-25",
	}); err != nil {
		t.Fatal(err)
	}
	sum, err := s.MonthSummary("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	// 10.00 EUR at 1.0 = 10.00 USD; 10.00 EUR at 1.1 = 11.00 USD.
	if sum.Expense != 21_00 {
		t.Errorf("expense = %d, want 2100 (converted at each transaction date)", sum.Expense)
	}
	// Net worth at month end uses the latest rate on or before 2027-01-31 (1.1).
	worth, err := s.NetWorthAt("2027-01-31")
	if err != nil {
		t.Fatal(err)
	}
	// Balance -20 EUR at 1.1 = -22 USD.
	if worth != -22_00 {
		t.Errorf("net worth = %d, want -2200", worth)
	}
}
