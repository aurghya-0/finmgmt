package tui

import (
	"testing"
)

func TestAccountFormTypesIncludeAndDashboardCards(t *testing.T) {
	a := testApp(t)
	// New account form: Name (text, focused), Type (select), Opening (text),
	// Include in net worth (select). Pick "credit" from the type options.
	a = send(t, a, "3", "n", "Card", "tab", "right", "right", "right", "tab", "500", "tab", "enter")
	if a.form != nil {
		t.Fatalf("account form still open: %q", a.form.err)
	}
	acc, err := a.store.AccountByName("Card")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Kind != "credit" || acc.OpeningBalance != 500_00 || !acc.IncludeInNetWorth {
		t.Fatalf("saved account = %+v, want credit 500.00 included", acc)
	}

	// Dashboard shows the assets vs liabilities cards and net worth drops.
	a = send(t, a, "1")
	out := a.View()
	if !containsAll(out, "ASSETS", "LIABILITIES", "$500.00", "-$500.00") {
		t.Errorf("dashboard missing asset/liability cards:\n%s", out)
	}

	// Exclude the card via the edit form; undo restores inclusion.
	a = send(t, a, "3", "e")
	if a.form == nil {
		t.Fatal("edit form did not open")
	}
	if got := a.form.fields[1].value(); got != "credit" {
		t.Errorf("type prefill = %q, want credit", got)
	}
	a = send(t, a, "tab", "tab", "tab", "right", "enter")
	if a.form != nil {
		t.Fatalf("edit form still open: %q", a.form.err)
	}
	acc, _ = a.store.AccountByName("Card")
	if acc.IncludeInNetWorth {
		t.Fatal("account should be excluded from net worth")
	}
	if out := a.View(); !containsAll(out, "credit (excl)") {
		t.Errorf("accounts view missing exclusion marker:\n%s", out)
	}
	a = send(t, a, "u")
	acc, _ = a.store.AccountByName("Card")
	if !acc.IncludeInNetWorth {
		t.Errorf("undo did not restore include flag: %+v", acc)
	}

	// Report screen also shows net worth / assets / liabilities cards.
	a = send(t, a, "5")
	if out := a.View(); !containsAll(out, "NET WORTH", "ASSETS", "LIABILITIES") {
		t.Errorf("report view missing net worth cards:\n%s", out)
	}
}
