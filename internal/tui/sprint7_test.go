package tui

import (
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func TestAccountCurrencyFormAndConversion(t *testing.T) {
	a := testApp(t)
	// New account form fields: Name, Type, Opening, Include, Currency (default
	// display currency USD). Move left four times in the currency list to EUR.
	a = send(t, a, "3", "n", "Euro", "tab", "tab", "100", "tab", "tab",
		"left", "left", "left", "left", "enter")
	if a.form != nil {
		t.Fatalf("account form still open: %q", a.form.err)
	}
	acc, err := a.store.AccountByName("Euro")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Currency != "EUR" || acc.OpeningBalance != 100_00 {
		t.Fatalf("saved account = %+v, want EUR 100.00", acc)
	}
	out := a.View()
	if !containsAll(out, "EUR", "€100.00") {
		t.Errorf("accounts view missing EUR account:\n%s", out)
	}

	// Without a rate net worth uses the 1:1 fallback; after setting a rate it
	// converts in the dashboard cards.
	if err := a.store.SetFXRate("EUR", "USD", 1100000, "2000-01-01"); err != nil {
		t.Fatal(err)
	}
	a = send(t, a, "1")
	out = a.View()
	if !containsAll(out, "ASSETS", "LIABILITIES", "$110.00") {
		t.Errorf("dashboard missing converted assets:\n%s", out)
	}

	// Transactions on the EUR account show their own currency symbol.
	cat, _ := a.store.CategoryByName("Dining")
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: 10_00, Direction: "out",
		Description: "Cafe", Date: time.Now().Format("2006-01-02"),
	}); err != nil {
		t.Fatal(err)
	}
	a = send(t, a, "2")
	out = a.View()
	if !containsAll(out, "Cafe", "-€10.00") {
		t.Errorf("transactions view missing native currency amount:\n%s", out)
	}

	// Edit form prefills the account currency (Cash sorts before Euro).
	a = send(t, a, "3", "j", "e")
	if a.form == nil {
		t.Fatal("edit form did not open")
	}
	if got := a.form.fields[4].value(); got != "EUR" {
		t.Errorf("currency prefill = %q, want EUR", got)
	}
}
