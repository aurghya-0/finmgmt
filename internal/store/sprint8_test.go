package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func addOutTx(t *testing.T, s *Store, desc string, amount int64, date string) int64 {
	t.Helper()
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: amount, Direction: "out", Description: desc, Date: date,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestParseShareSpec(t *testing.T) {
	shares, err := ParseShareSpec("Alice=12, Bob=12.5, me=5.5")
	if err != nil {
		t.Fatal(err)
	}
	if len(shares) != 3 {
		t.Fatalf("shares = %+v", shares)
	}
	if shares[0] != (model.ShareInput{Name: "Alice", Amount: 1200}) ||
		shares[1] != (model.ShareInput{Name: "Bob", Amount: 1250}) ||
		shares[2] != (model.ShareInput{Name: "Me", Amount: 550}) {
		t.Errorf("unexpected shares: %+v", shares)
	}
	bad := []struct {
		spec string
		want string
	}{
		{"", "at least one share"},
		{"Alice 12", "Invalid share"},
		{"=12", "name is required"},
		{"Alice=nope", "invalid amount"},
		{"Alice=0", "greater than zero"},
		{"Alice=-5", "greater than zero"},
		{"Alice=5, alice=5", "duplicate participant"},
		{"Me=5, me=5", "duplicate participant"},
	}
	for _, c := range bad {
		if _, err := ParseShareSpec(c.spec); err == nil ||
			!strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.want)) {
			t.Errorf("ParseShareSpec(%q) err = %v, want %q", c.spec, err, c.want)
		}
	}
}

func TestPeopleAndSplitExpenses(t *testing.T) {
	s := testStore(t)
	alice, err := s.AddPerson("Alice")
	if err != nil || alice == 0 {
		t.Fatalf("AddPerson Alice = %d, %v", alice, err)
	}
	if _, err := s.AddPerson("alice"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("duplicate friend err = %v", err)
	}
	if _, err := s.AddPerson("  "); err == nil {
		t.Error("blank friend name should fail")
	}
	if _, err := s.AddPerson("Me"); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Errorf("reserved Me err = %v", err)
	}
	tmp, err := s.AddPerson("Temp")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePerson(tmp); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePerson(tmp); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeletePerson err = %v, want ErrNotFound", err)
	}
	if _, err := s.PersonByName("Temp"); !errors.Is(err, ErrNotFound) {
		t.Errorf("PersonByName deleted err = %v, want ErrNotFound", err)
	}

	// $36 pizza split evenly between Me, Alice and Bob (both new names saved).
	pizzaTx := addOutTx(t, s, "Pizza", 36_00, "2027-01-01")
	pizzaID, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: pizzaTx, With: []string{"Alice", "Bob"}, IncludeMe: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	pizza, err := s.SharedExpenseByID(pizzaID)
	if err != nil {
		t.Fatal(err)
	}
	if pizza.TransactionID != pizzaTx || pizza.PayerID != nil || pizza.PayerName != "Me" ||
		pizza.Amount != 36_00 || pizza.Description != "Pizza" || pizza.Date != "2027-01-01" {
		t.Errorf("pizza = %+v", pizza)
	}
	wantShares := []model.Share{
		{Name: "Me", Amount: 12_00},
		{Name: "Alice", Amount: 12_00},
		{Name: "Bob", Amount: 12_00},
	}
	if len(pizza.Shares) != len(wantShares) {
		t.Fatalf("pizza shares = %+v", pizza.Shares)
	}
	for i, w := range wantShares {
		if pizza.Shares[i].Name != w.Name || pizza.Shares[i].Amount != w.Amount {
			t.Errorf("share %d = %+v, want %+v", i, pizza.Shares[i], w)
		}
	}
	names := strings.Join(s.PersonNames(), ",")
	if names != "Alice,Bob" {
		t.Errorf("saved people = %q, want Alice,Bob", names)
	}
	byTx, err := s.SharedExpenseByTransactionID(pizzaTx)
	if err != nil || byTx.ID != pizzaID {
		t.Errorf("SharedExpenseByTransactionID = %+v, %v", byTx, err)
	}

	// Candidate transactions exclude already-split entries and incoming ones.
	coffeeTx := addOutTx(t, s, "Coffee", 10_00, "2027-01-02")
	candidates, err := s.EligibleSplitTransactions()
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].ID != coffeeTx {
		t.Errorf("eligible transactions = %+v, want only #%d", candidates, coffeeTx)
	}

	// Rounding: $10 / 3 = Me 3.34, Alice 3.33, Bob 3.33 (remainder to Me first).
	coffeeID, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: coffeeTx, With: []string{"Alice", "Bob"}, IncludeMe: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	coffee, _ := s.SharedExpenseByID(coffeeID)
	if len(coffee.Shares) != 3 || coffee.Shares[0].Amount != 334 ||
		coffee.Shares[1].Amount != 333 || coffee.Shares[2].Amount != 333 {
		t.Errorf("rounding shares = %+v", coffee.Shares)
	}

	// I paid for Alice and Bob without eating: -no-me.
	snacksTx := addOutTx(t, s, "Snacks", 18_00, "2027-01-03")
	noMeID, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: snacksTx, With: []string{"Alice", "Bob"}, IncludeMe: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	noMe, _ := s.SharedExpenseByID(noMeID)
	if len(noMe.Shares) != 2 || noMe.Shares[0].Name != "Alice" || noMe.Shares[0].Amount != 900 ||
		noMe.Shares[1].Name != "Bob" || noMe.Shares[1].Amount != 900 {
		t.Errorf("no-me shares = %+v", noMe.Shares)
	}

	// Explicit shares, including the user's own portion.
	dinnerTx := addOutTx(t, s, "Dinner", 50_00, "2027-01-04")
	dinnerID, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: dinnerTx,
		Shares:        []model.ShareInput{{Name: "Me", Amount: 20_00}, {Name: "Alice", Amount: 30_00}},
	})
	if err != nil {
		t.Fatal(err)
	}
	dinner, _ := s.SharedExpenseByID(dinnerID)
	if len(dinner.Shares) != 2 || dinner.Shares[0].Name != "Me" || dinner.Shares[1].Name != "Alice" ||
		dinner.Shares[1].Amount != 30_00 {
		t.Errorf("custom shares = %+v", dinner.Shares)
	}

	sum, err := s.FriendBalances()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, fb := range sum.People {
		got[fb.Name] = fb.Balance
	}
	// Alice: 1200 + 333 + 900 + 3000 = 5433; Bob: 1200 + 333 + 900 = 2433.
	if got["Alice"] != 5433 || got["Bob"] != 2433 {
		t.Errorf("balances = %v, want Alice 5433 Bob 2433", got)
	}
	if sum.Receivable != 5433+2433 || sum.Payable != 0 || sum.Net() != 5433+2433 {
		t.Errorf("summary = %+v", sum)
	}

	expenses, err := s.SharedExpenses()
	if err != nil {
		t.Fatal(err)
	}
	if len(expenses) != 4 || expenses[0].Description != "Dinner" || expenses[len(expenses)-1].Description != "Pizza" {
		t.Errorf("expense order = %+v", expenses)
	}

	act, err := s.FriendActivity(alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(act) != 4 {
		t.Fatalf("Alice activity = %+v", act)
	}
	var pizzaAct, dinnerAct bool
	for _, a := range act {
		if a.Kind == "split" && a.Description == "Pizza" && a.Amount == 12_00 && a.RefID == pizzaID {
			pizzaAct = true
		}
		if a.Kind == "split" && a.Description == "Dinner" && a.Amount == 30_00 && a.RefID == dinnerID {
			dinnerAct = true
		}
	}
	if !pizzaAct || !dinnerAct {
		t.Errorf("Alice activity missing expected splits: %+v", act)
	}

	// Splitting a transaction twice or splitting non-outgoing/transfer entries fails.
	if _, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: pizzaTx, With: []string{"Alice"}, IncludeMe: true,
	}); err == nil || !strings.Contains(err.Error(), "already split") {
		t.Errorf("duplicate split err = %v", err)
	}
	acc, _ := s.AccountByName("Cash")
	inTx, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 10_00, Direction: "in", Description: "Refund", Date: "2027-01-06",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: inTx, With: []string{"Alice"}, IncludeMe: true,
	}); err == nil || !strings.Contains(err.Error(), "only outgoing") {
		t.Errorf("incoming split err = %v", err)
	}
	savings, err := s.AddAccount("Savings", "savings", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransfer(acc.ID, savings, 25_00, "2027-01-06", ""); err != nil {
		t.Fatal(err)
	}
	var transferTx int64
	if err := s.DB.QueryRow(`SELECT id FROM transactions WHERE transfer_group IS NOT NULL LIMIT 1`).Scan(&transferTx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: transferTx, With: []string{"Alice"}, IncludeMe: true,
	}); err == nil || !strings.Contains(err.Error(), "transfers cannot") {
		t.Errorf("transfer split err = %v", err)
	}
	euro, err := s.AddAccountFull("Euro", "checking", 0, true, "EUR")
	if err != nil {
		t.Fatal(err)
	}
	euroTx, err := s.AddTransaction(model.NewTransaction{
		AccountID: euro, Amount: 10_00, Direction: "out", Description: "Euro lunch", Date: "2027-01-06",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSharedExpense(model.NewSharedExpense{
		TransactionID: euroTx, With: []string{"Alice"}, IncludeMe: true,
	}); err == nil || !strings.Contains(err.Error(), "splitting requires a transaction in USD") {
		t.Errorf("foreign split err = %v", err)
	}

	// Input validation.
	badCases := []struct {
		name string
		in   model.NewSharedExpense
		want string
	}{
		{"no tx", model.NewSharedExpense{With: []string{"Alice"}, IncludeMe: true}, "transaction is required"},
		{"missing tx", model.NewSharedExpense{TransactionID: 9999, With: []string{"Alice"}, IncludeMe: true}, "transaction #9999 not found"},
		{"friend payer", model.NewSharedExpense{TransactionID: addOutTx(t, s, "x1", 10_00, "2027-01-07"), Payer: "Alice", With: []string{"Alice"}, IncludeMe: true}, "paid by you"},
		{"both forms", model.NewSharedExpense{TransactionID: addOutTx(t, s, "x2", 10_00, "2027-01-07"), With: []string{"Alice"}, IncludeMe: true, Shares: []model.ShareInput{{Name: "Me", Amount: 5_00}, {Name: "Alice", Amount: 5_00}}}, "either With or explicit Shares"},
		{"one participant", model.NewSharedExpense{TransactionID: addOutTx(t, s, "x3", 10_00, "2027-01-07"), With: []string{"Alice"}, IncludeMe: false}, "at least two participants"},
		{"too small", model.NewSharedExpense{TransactionID: addOutTx(t, s, "x4", 1, "2027-01-07"), With: []string{"Alice", "Bob"}, IncludeMe: true}, "too small"},
		{"sum mismatch", model.NewSharedExpense{TransactionID: addOutTx(t, s, "x5", 50_00, "2027-01-07"), Shares: []model.ShareInput{{Name: "Me", Amount: 20_00}, {Name: "Alice", Amount: 25_00}}}, "shares add up to 45.00 but the expense is 50.00"},
		{"duplicate", model.NewSharedExpense{TransactionID: addOutTx(t, s, "x6", 10_00, "2027-01-07"), Shares: []model.ShareInput{{Name: "Me", Amount: 5_00}, {Name: "me", Amount: 5_00}}}, "duplicate participant"},
		{"custom one participant", model.NewSharedExpense{TransactionID: addOutTx(t, s, "x7", 10_00, "2027-01-07"), Shares: []model.ShareInput{{Name: "Me", Amount: 10_00}}}, "at least two participants"},
	}
	for _, c := range badCases {
		if _, err := s.AddSharedExpense(c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
	if _, err := s.EligibleSplitTransactions(); err != nil {
		t.Fatal(err)
	}

	// Payer "Me" is treated as the user, not a friend named Me.
	if _, err := s.PersonByName("Me"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Me should not be saved as a person: %v", err)
	}

	// Editing a split transaction: description/date/notes sync, but amount or
	// direction changes are blocked until the split is removed.
	if err := s.UpdateTransaction(dinnerTx, model.NewTransaction{
		AccountID: acc.ID, Amount: 50_00, Direction: "out",
		Description: "Dinner out", Date: "2027-01-05", Notes: "team",
	}); err != nil {
		t.Fatal(err)
	}
	dinner, _ = s.SharedExpenseByID(dinnerID)
	if dinner.Description != "Dinner out" || dinner.Date != "2027-01-05" {
		t.Errorf("split not synced after edit: %+v", dinner)
	}
	if err := s.UpdateTransaction(dinnerTx, model.NewTransaction{
		AccountID: acc.ID, Amount: 40_00, Direction: "out", Description: "Dinner out", Date: "2027-01-05",
	}); err == nil || !strings.Contains(err.Error(), "split with friends") {
		t.Errorf("amount edit err = %v", err)
	}
	if err := s.UpdateTransaction(dinnerTx, model.NewTransaction{
		AccountID: acc.ID, Amount: 50_00, Direction: "in", Description: "Dinner out", Date: "2027-01-05",
	}); err == nil {
		t.Error("direction edit of split transaction should fail")
	}

	// Delete cascades shares; people with history cannot be deleted.
	if err := s.DeleteSharedExpense(dinnerID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSharedExpense(dinnerID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteSharedExpense err = %v, want ErrNotFound", err)
	}
	if _, err := s.SharedExpenseByID(dinnerID); !errors.Is(err, ErrNotFound) {
		t.Errorf("SharedExpenseByID deleted err = %v, want ErrNotFound", err)
	}
	if err := s.DeletePerson(alice); err == nil || !strings.Contains(err.Error(), "recorded splits or loans") {
		t.Errorf("deleting friend with history err = %v", err)
	}

	// Restore brings a deleted split back; deleting the transaction cascades
	// the split too.
	if _, err := s.RestoreSharedExpense(*dinner); err != nil {
		t.Fatal(err)
	}
	if tx, err := s.SharedExpenseByTransactionID(dinnerTx); err != nil || tx.TransactionID != dinnerTx {
		t.Errorf("restored split = %+v, %v", tx, err)
	}
	if err := s.DeleteTransaction(pizzaTx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SharedExpenseByTransactionID(pizzaTx); !errors.Is(err, ErrNotFound) {
		t.Errorf("split after transaction delete err = %v, want ErrNotFound", err)
	}
}

func TestLoansBorrowingsAndSettle(t *testing.T) {
	s := testStore(t)
	add := func(in model.NewLedgerEntry) int64 {
		t.Helper()
		id, err := s.AddLedgerEntry(in)
		if err != nil {
			t.Fatalf("AddLedgerEntry(%+v): %v", in, err)
		}
		return id
	}
	lendID := add(model.NewLedgerEntry{Person: "Alice", Kind: model.LedgerLend, Amount: 50_00, Date: "2027-01-10", Description: "Concert"})
	add(model.NewLedgerEntry{Person: "Bob", Kind: model.LedgerBorrow, Amount: 20_00, Date: "2027-01-11"})
	add(model.NewLedgerEntry{Person: "Alice", Kind: model.LedgerRepayIn, Amount: 10_00, Date: "2027-01-12"})
	add(model.NewLedgerEntry{Person: "Bob", Kind: model.LedgerRepayOut, Amount: 5_00, Date: "2027-01-13"})

	// Names are saved automatically by lend/borrow.
	if names := strings.Join(s.PersonNames(), ","); names != "Alice,Bob" {
		t.Errorf("people = %q, want Alice,Bob", names)
	}

	balanceOf := func(name string) int64 {
		t.Helper()
		sum, err := s.FriendBalances()
		if err != nil {
			t.Fatal(err)
		}
		for _, fb := range sum.People {
			if fb.Name == name {
				return fb.Balance
			}
		}
		t.Fatalf("no balance for %s", name)
		return 0
	}
	if got := balanceOf("Alice"); got != 40_00 {
		t.Errorf("Alice balance = %d, want 4000", got)
	}
	if got := balanceOf("Bob"); got != -15_00 {
		t.Errorf("Bob balance = %d, want -1500", got)
	}
	sum, _ := s.FriendBalances()
	if sum.Receivable != 40_00 || sum.Payable != 15_00 || sum.Net() != 25_00 {
		t.Errorf("summary = %+v", sum)
	}

	entries, err := s.LedgerEntries()
	if err != nil || len(entries) != 4 {
		t.Fatalf("LedgerEntries = %+v (err=%v)", entries, err)
	}
	if entries[0].Kind != model.LedgerRepayOut || entries[0].PersonName != "Bob" {
		t.Errorf("entries[0] = %+v", entries[0])
	}
	aliceEntries, err := s.LedgerEntriesForPerson(entries[3].PersonID)
	if err != nil || len(aliceEntries) != 2 {
		t.Fatalf("Alice ledger = %+v (err=%v)", aliceEntries, err)
	}
	gotLend, err := s.LedgerEntryByID(lendID)
	if err != nil || gotLend.PersonName != "Alice" || gotLend.Amount != 50_00 || gotLend.Description != "Concert" || gotLend.TransactionID != 0 {
		t.Errorf("LedgerEntryByID = %+v (err=%v)", gotLend, err)
	}

	// Alice activity: sign indicates change to what she owes me.
	alice, _ := s.PersonByName("Alice")
	act, err := s.FriendActivity(alice.ID)
	if err != nil || len(act) != 2 {
		t.Fatalf("Alice activity = %+v (err=%v)", act, err)
	}
	if act[0].Kind != model.LedgerRepayIn || act[0].Amount != -10_00 || act[0].Date != "2027-01-12" {
		t.Errorf("activity[0] = %+v", act[0])
	}
	if act[1].Kind != model.LedgerLend || act[1].Amount != 50_00 || act[1].Date != "2027-01-10" {
		t.Errorf("activity[1] = %+v", act[1])
	}

	// Settle auto-detects direction from the balance and adds an account
	// transaction (money in).
	cash, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	beforeCash := cashBalance(t, s, cash.ID)
	settleID, err := s.Settle("Alice", 15_00, "2027-01-14", "Payback", "")
	if err != nil {
		t.Fatal(err)
	}
	se, _ := s.LedgerEntryByID(settleID)
	if se.Kind != model.LedgerRepayIn || se.PersonName != "Alice" || se.Amount != 15_00 || se.TransactionID == 0 {
		t.Errorf("settle Alice entry = %+v", se)
	}
	linked, err := s.TransactionByID(se.TransactionID)
	if err != nil {
		t.Fatal(err)
	}
	if linked.Direction != "in" || linked.Amount != 15_00 || linked.AccountID != cash.ID || linked.Description != "Payback" {
		t.Errorf("settlement transaction = %+v", linked)
	}
	if got := cashBalance(t, s, cash.ID); got != beforeCash+15_00 {
		t.Errorf("Cash balance after settle = %d, want %d", got, beforeCash+15_00)
	}
	if got := balanceOf("Alice"); got != 25_00 {
		t.Errorf("Alice balance after settle = %d, want 2500", got)
	}
	// Settlement transactions cannot be edited, and deleting the ledger entry
	// removes the linked transaction.
	if err := s.UpdateTransaction(se.TransactionID, model.NewTransaction{
		AccountID: cash.ID, Amount: 15_00, Direction: "in", Description: "Edited", Date: "2027-01-14",
	}); err == nil || !strings.Contains(err.Error(), "friend settlement") {
		t.Errorf("edit settlement tx err = %v", err)
	}

	settleBob, err := s.Settle("Bob", 5_00, "2027-01-15", "", "")
	if err != nil {
		t.Fatal(err)
	}
	bobEntry, _ := s.LedgerEntryByID(settleBob)
	bobTx, _ := s.TransactionByID(bobEntry.TransactionID)
	if bobTx.Direction != "out" || bobTx.Amount != 5_00 || bobTx.Description != "Settlement to Bob" {
		t.Errorf("Bob settlement transaction = %+v", bobTx)
	}
	if got := balanceOf("Bob"); got != -10_00 {
		t.Errorf("Bob balance after settle = %d, want -1000", got)
	}

	// Deleting a settlement ledger entry removes its account transaction too.
	if err := s.DeleteLedgerEntry(settleID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TransactionByID(se.TransactionID); !errors.Is(err, ErrNotFound) {
		t.Errorf("linked tx after ledger delete err = %v, want ErrNotFound", err)
	}
	if got := balanceOf("Alice"); got != 40_00 {
		t.Errorf("Alice balance after settlement delete = %d, want 4000", got)
	}

	// Settlement can use a specific account in display currency.
	checking, err := s.AddAccount("Checking", "checking", 0)
	if err != nil {
		t.Fatal(err)
	}
	erin, err := s.AddPerson("Erin")
	if err != nil {
		t.Fatal(err)
	}
	add(model.NewLedgerEntry{Person: "Erin", Kind: model.LedgerLend, Amount: 10_00, Date: "2027-01-01"})
	settleErin, err := s.SettleInAccount("Erin", 10_00, "2027-01-02", "", "", checking)
	if err != nil {
		t.Fatal(err)
	}
	erinEntry, _ := s.LedgerEntryByID(settleErin)
	erinTx, _ := s.TransactionByID(erinEntry.TransactionID)
	if erinTx.AccountID != checking || erinTx.AccountName != "Checking" {
		t.Errorf("Erin settlement account = %+v", erinTx)
	}
	if got := balanceOf("Erin"); got != 0 {
		t.Fatalf("Erin balance = %d, want 0", got)
	}
	if _, err := s.Settle("Erin", 5_00, "2027-01-03", "", ""); err == nil || !strings.Contains(err.Error(), "no outstanding balance") {
		t.Errorf("settle zero balance err = %v", err)
	}
	if _, err := s.Settle("Erin", 5_00, "2027-01-03", "", "in"); err != nil {
		t.Fatal(err)
	}
	if got := balanceOf("Erin"); got != -5_00 {
		t.Errorf("Erin balance after explicit in = %d, want -500", got)
	}

	// Foreign-currency settlement accounts are rejected.
	euro, err := s.AddAccountFull("Euro", "checking", 0, true, "EUR")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SettleInAccount("Erin", 1_00, "2027-01-04", "", "in", euro); err == nil || !strings.Contains(err.Error(), "settlement account") {
		t.Errorf("foreign settlement account err = %v", err)
	}

	// Validation errors.
	if _, err := s.Settle("Nobody", 5_00, "2027-01-01", "", ""); err == nil || !strings.Contains(err.Error(), "no friend named") {
		t.Errorf("settle unknown err = %v", err)
	}
	if _, err := s.Settle("Alice", 5_00, "2027-01-01", "", "sideways"); err == nil || !strings.Contains(err.Error(), "direction") {
		t.Errorf("settle bad direction err = %v", err)
	}
	if _, err := s.Settle("Alice", 0, "2027-01-01", "", ""); err == nil {
		t.Error("settle zero amount should fail")
	}
	if _, err := s.Settle("Alice", 5_00, "bad", "", ""); err == nil {
		t.Error("settle bad date should fail")
	}
	if _, err := s.SettleInAccount("Alice", 5_00, "2027-01-01", "", "in", 9999); err == nil {
		t.Error("settle unknown account should fail")
	}
	if _, err := s.AddLedgerEntry(model.NewLedgerEntry{Person: "Alice", Kind: "gift", Amount: 5_00, Date: "2027-01-01"}); err == nil {
		t.Error("invalid kind should fail")
	}
	if _, err := s.AddLedgerEntry(model.NewLedgerEntry{Person: "Alice", Kind: model.LedgerLend, Amount: 0, Date: "2027-01-01"}); err == nil {
		t.Error("zero amount should fail")
	}
	if _, err := s.AddLedgerEntry(model.NewLedgerEntry{Person: "Alice", Kind: model.LedgerLend, Amount: 5_00, Date: "bad"}); err == nil {
		t.Error("bad date should fail")
	}
	if _, err := s.AddLedgerEntry(model.NewLedgerEntry{Person: "Me", Kind: model.LedgerLend, Amount: 5_00, Date: "2027-01-01"}); err == nil {
		t.Error("Me should not be accepted as a ledger person")
	}

	// Deleting entries; people with history still cannot be deleted.
	if err := s.DeleteLedgerEntry(lendID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteLedgerEntry(lendID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteLedgerEntry err = %v, want ErrNotFound", err)
	}
	if err := s.DeletePerson(alice.ID); err == nil {
		t.Error("deleting Alice with remaining history should fail")
	}
	// Erin has only ledger entries; remove them all then delete succeeds.
	erinEntries, _ := s.LedgerEntriesForPerson(erin)
	for _, e := range erinEntries {
		if err := s.DeleteLedgerEntry(e.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeletePerson(erin); err != nil {
		t.Errorf("deleting Erin after clearing history: %v", err)
	}
}

func cashBalance(t *testing.T, s *Store, accountID int64) int64 {
	t.Helper()
	balances, err := s.AccountBalances()
	if err != nil {
		t.Fatal(err)
	}
	for _, ab := range balances {
		if ab.ID == accountID {
			return ab.Balance
		}
	}
	t.Fatalf("account #%d not found", accountID)
	return 0
}

// TestLegacyFriendPaidSplit verifies splits recorded before v12 (no linked
// transaction, friend payer) can still be restored, listed and balanced.
func TestLegacyFriendPaidSplit(t *testing.T) {
	s := testStore(t)
	if _, err := s.AddPerson("Alice"); err != nil {
		t.Fatal(err)
	}
	id, err := s.RestoreSharedExpense(model.SharedExpense{
		Description: "Lunch", Date: "2027-02-01", Amount: 30_00, PayerName: "Alice",
		Shares: []model.Share{{Name: "Me", Amount: 15_00}, {Name: "Bob", Amount: 15_00}},
	})
	if err != nil {
		t.Fatal(err)
	}
	exp, err := s.SharedExpenseByID(id)
	if err != nil || exp.TransactionID != 0 || exp.PayerName != "Alice" {
		t.Errorf("legacy split = %+v, %v", exp, err)
	}
	sum, err := s.FriendBalances()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, fb := range sum.People {
		got[fb.Name] = fb.Balance
	}
	if got["Alice"] != -15_00 || got["Bob"] != 0 {
		t.Errorf("balances = %v, want Alice -1500 Bob 0", got)
	}
	if sum.Payable != 15_00 || sum.Receivable != 0 || sum.Net() != -15_00 {
		t.Errorf("summary = %+v", sum)
	}
	alice, _ := s.PersonByName("Alice")
	act, _ := s.FriendActivity(alice.ID)
	if len(act) != 1 || act[0].Kind != "split" || act[0].Amount != -15_00 {
		t.Errorf("Alice activity = %+v", act)
	}
}
