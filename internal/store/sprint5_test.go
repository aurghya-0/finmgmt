package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/model"
)

func addOut(t *testing.T, s *Store, accID int64, cat *model.Category, amount int64, desc, date string) int64 {
	t.Helper()
	nt := model.NewTransaction{AccountID: accID, Amount: amount, Direction: "out", Description: desc, Date: date}
	if cat != nil {
		nt.CategoryID = &cat.ID
	}
	id, err := s.AddTransaction(nt)
	if err != nil {
		t.Fatalf("add %s: %v", date, err)
	}
	return id
}

func TestBudgetPeriodWindows(t *testing.T) {
	s := testStore(t)
	acc, _ := s.AccountByName("Cash")
	groceries, _ := s.CategoryByName("Groceries")

	// Transactions across quarter/year boundaries: 2026-12-31, 2027-01-01,
	// 2027-03-31, 2027-04-01.
	addOut(t, s, acc.ID, groceries, 10_00, "dec", "2026-12-31")
	addOut(t, s, acc.ID, groceries, 20_00, "jan", "2027-01-01")
	addOut(t, s, acc.ID, groceries, 30_00, "mar", "2027-03-31")
	addOut(t, s, acc.ID, groceries, 40_00, "apr", "2027-04-01")

	if err := s.SetBudgetWith(groceries.ID, 100_00, "monthly", false); err != nil {
		t.Fatal(err)
	}
	b, err := s.Budgets("2027-01")
	if err != nil {
		t.Fatal(err)
	}
	if b[0].Period != "monthly" || b[0].Start != "2027-01-01" || b[0].End != "2027-01-31" {
		t.Errorf("monthly window = %+v, want 2027-01-01..2027-01-31", b[0])
	}
	if b[0].Spent != 20_00 {
		t.Errorf("monthly spent = %d, want 2000", b[0].Spent)
	}

	if err := s.SetBudgetWith(groceries.ID, 100_00, "quarterly", false); err != nil {
		t.Fatal(err)
	}
	for _, month := range []string{"2027-01", "2027-02", "2027-03"} {
		b, err = s.Budgets(month)
		if err != nil {
			t.Fatal(err)
		}
		if b[0].Start != "2027-01-01" || b[0].End != "2027-03-31" {
			t.Errorf("%s quarterly window = %s..%s, want 2027-01-01..2027-03-31", month, b[0].Start, b[0].End)
		}
		if b[0].Spent != 50_00 {
			t.Errorf("%s quarterly spent = %d, want 5000", month, b[0].Spent)
		}
	}
	b, err = s.Budgets("2027-05")
	if err != nil {
		t.Fatal(err)
	}
	if b[0].Start != "2027-04-01" || b[0].End != "2027-06-30" || b[0].Spent != 40_00 {
		t.Errorf("Q2 budget = %+v, want 2027-04-01..2027-06-30 spent 4000", b[0])
	}

	if err := s.SetBudgetWith(groceries.ID, 500_00, "yearly", false); err != nil {
		t.Fatal(err)
	}
	b, err = s.Budgets("2027-06")
	if err != nil {
		t.Fatal(err)
	}
	if b[0].Start != "2027-01-01" || b[0].End != "2027-12-31" || b[0].Spent != 90_00 {
		t.Errorf("yearly budget = %+v, want 2027 window spent 9000", b[0])
	}

	if err := s.SetBudgetWith(groceries.ID, 100, "weekly", false); err == nil {
		t.Error("SetBudgetWith weekly should fail")
	}
	if err := s.SetBudgetWith(groceries.ID, -1, "monthly", false); err == nil {
		t.Error("negative budget should fail")
	}
	if _, err := s.Budgets("bad"); err == nil {
		t.Error("Budgets with bad month should fail")
	}
	if !ValidBudgetPeriod("quarterly") || ValidBudgetPeriod("weekly") {
		t.Error("ValidBudgetPeriod results are wrong")
	}
}

func TestBudgetRollover(t *testing.T) {
	s := testStore(t)
	acc, _ := s.AccountByName("Cash")
	groceries, _ := s.CategoryByName("Groceries")

	// Jan spend 20 (carry 80), Feb spend 30 (carry 150), Mar spend 10 (carry 240).
	addOut(t, s, acc.ID, groceries, 20_00, "jan", "2027-01-10")
	addOut(t, s, acc.ID, groceries, 30_00, "feb", "2027-02-10")
	addOut(t, s, acc.ID, groceries, 10_00, "mar", "2027-03-10")

	if err := s.SetBudgetWith(groceries.ID, 100_00, "monthly", true); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		month     string
		spent     int64
		carry     int64
		remaining int64
	}{
		{"2027-01", 20_00, 0, 80_00},
		{"2027-02", 30_00, 80_00, 150_00},
		{"2027-03", 10_00, 150_00, 240_00},
		{"2027-04", 0, 240_00, 340_00},
	}
	for _, c := range cases {
		b, err := s.Budgets(c.month)
		if err != nil {
			t.Fatal(err)
		}
		if b[0].Spent != c.spent || b[0].Carry != c.carry || b[0].Remaining() != c.remaining {
			t.Errorf("%s rollover = %+v (spent %d, carry %d, rem %d); want spent %d carry %d rem %d",
				c.month, b[0], b[0].Spent, b[0].Carry, b[0].Remaining(), c.spent, c.carry, c.remaining)
		}
		if !b[0].Rollover || b[0].Available() != 100_00+c.carry {
			t.Errorf("%s available = %d, want %d", c.month, b[0].Available(), 100_00+c.carry)
		}
	}

	// Overspending absorbs the carry and floors at zero rather than carrying debt.
	addOut(t, s, acc.ID, groceries, 500_00, "apr overspend", "2027-04-20")
	b, err := s.Budgets("2027-05")
	if err != nil {
		t.Fatal(err)
	}
	if b[0].Carry != 0 {
		t.Errorf("carry after overspend = %d, want 0", b[0].Carry)
	}
	if b[0].Remaining() != 100_00 {
		t.Errorf("remaining after overspend next month = %d, want 10000", b[0].Remaining())
	}

	// Non-rollover budgets never carry.
	if err := s.SetBudgetWith(groceries.ID, 100_00, "monthly", false); err != nil {
		t.Fatal(err)
	}
	b, err = s.Budgets("2027-05")
	if err != nil {
		t.Fatal(err)
	}
	if b[0].Carry != 0 || b[0].Rollover {
		t.Errorf("non-rollover budget = %+v, want carry 0", b[0])
	}

	// SetBudget preserves period and rollover settings.
	if err := s.SetBudgetWith(groceries.ID, 100_00, "quarterly", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudget(groceries.ID, 250_00); err != nil {
		t.Fatal(err)
	}
	st, err := s.BudgetSetting(groceries.ID)
	if err != nil {
		t.Fatal(err)
	}
	if st.Amount != 250_00 || st.Period != "quarterly" || !st.Rollover {
		t.Errorf("setting after SetBudget = %+v, want quarterly rollover 25000", st)
	}
	if _, err := s.BudgetSetting(9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing budget setting err = %v, want ErrNotFound", err)
	}
}

func TestTagsStore(t *testing.T) {
	s := testStore(t)
	acc, _ := s.AccountByName("Cash")
	groceries, _ := s.CategoryByName("Groceries")

	id, err := s.AddTag("  Work ")
	if err != nil || id == 0 {
		t.Fatalf("AddTag = %d, %v", id, err)
	}
	if _, err := s.AddTag("work"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("duplicate tag err = %v, want already exists", err)
	}
	if _, err := s.AddTag("  "); err == nil {
		t.Error("empty tag should fail")
	}
	if _, err := s.TagByName("WORK"); err != nil {
		t.Errorf("TagByName case-insensitive: %v", err)
	}

	tx1, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &groceries.ID, Amount: 10_00, Direction: "out",
		Description: "Coffee shop", Date: "2027-01-05", Tags: []string{"Work", "trip", "work"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx2, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &groceries.ID, Amount: 20_00, Direction: "out",
		Description: "Bus ticket", Date: "2027-01-06", Tags: []string{"work"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &groceries.ID, Amount: 30_00, Direction: "out",
		Description: "Beach", Date: "2027-01-07", Tags: []string{"trip"},
	}); err != nil {
		t.Fatal(err)
	}

	got, err := s.TransactionByID(tx1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "trip" || got.Tags[1] != "Work" {
		t.Errorf("tx1 tags = %v, want [trip Work]", got.Tags)
	}
	tags, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, tg := range tags {
		counts[tg.Name] = tg.Count
	}
	if len(tags) != 2 || counts["Work"] != 2 || counts["trip"] != 2 {
		t.Errorf("tags = %+v, want Work:2 trip:2", tags)
	}

	// AND semantics for multiple tags.
	both, err := s.Transactions(TransactionFilter{Tags: []string{"work", "trip"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(both) != 1 || both[0].ID != tx1 {
		t.Errorf("AND filter = %+v, want only tx1", both)
	}
	work, err := s.Transactions(TransactionFilter{Tags: []string{"work"}})
	if err != nil || len(work) != 2 {
		t.Errorf("work filter = %d rows (err=%v), want 2", len(work), err)
	}
	// tag: tokens in search.
	search, err := s.Transactions(TransactionFilter{Search: "tag:work"})
	if err != nil || len(search) != 2 {
		t.Errorf("search tag:work = %d rows (err=%v), want 2", len(search), err)
	}
	combo, err := s.Transactions(TransactionFilter{Search: "tag:work coffee"})
	if err != nil || len(combo) != 1 || combo[0].ID != tx1 {
		t.Errorf("search 'tag:work coffee' = %+v (err=%v), want tx1", combo, err)
	}
	combo2, err := s.Transactions(TransactionFilter{Search: "tag:work tag:trip"})
	if err != nil || len(combo2) != 1 || combo2[0].ID != tx1 {
		t.Errorf("search two tags = %+v (err=%v), want tx1", combo2, err)
	}

	// Update replaces tags; a plain edit clears them if omitted.
	upd := model.NewTransaction{
		AccountID: acc.ID, CategoryID: &groceries.ID, Amount: 10_00, Direction: "out",
		Description: "Coffee shop", Date: "2027-01-05", Tags: []string{"coffee"},
	}
	if err := s.UpdateTransaction(tx1, upd); err != nil {
		t.Fatal(err)
	}
	got, _ = s.TransactionByID(tx1)
	if len(got.Tags) != 1 || got.Tags[0] != "coffee" {
		t.Errorf("updated tags = %v, want [coffee]", got.Tags)
	}

	if err := s.SetTransactionTags(tx2, []string{"work", "urgent"}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.TransactionByID(tx2)
	if len(got.Tags) != 2 {
		t.Errorf("SetTransactionTags tags = %v, want 2", got.Tags)
	}
	if err := s.SetTransactionTags(9999, []string{"x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetTransactionTags missing tx err = %v, want ErrNotFound", err)
	}

	// Deleting a tag detaches it from transactions; deleting a transaction
	// removes its links.
	urgent, _ := s.TagByName("urgent")
	if err := s.DeleteTag(urgent.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTag(urgent.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second DeleteTag err = %v, want ErrNotFound", err)
	}
	got, _ = s.TransactionByID(tx2)
	if len(got.Tags) != 1 || got.Tags[0] != "Work" {
		t.Errorf("tags after deleting urgent = %v, want [Work]", got.Tags)
	}
	if err := s.DeleteTransaction(tx2); err != nil {
		t.Fatal(err)
	}
	workTag, _ := s.TagByName("work")
	if err := s.DeleteTag(workTag.ID); err != nil {
		t.Fatal(err)
	}
	if names := s.TagNames(); len(names) != 2 || names[0] != "coffee" || names[1] != "trip" {
		t.Errorf("TagNames = %v, want [coffee trip]", names)
	}
}

func TestSavedFilters(t *testing.T) {
	s := testStore(t)
	acc, _ := s.AccountByName("Cash")
	groceries, _ := s.CategoryByName("Groceries")
	tx1, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &groceries.ID, Amount: 10_00, Direction: "out",
		Description: "Coffee", Date: "2027-01-05", Tags: []string{"work"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &groceries.ID, Amount: 20_00, Direction: "in",
		Description: "Refund", Date: "2027-02-05", Tags: []string{"trip"},
	}); err != nil {
		t.Fatal(err)
	}

	spec := FilterSpec{
		Month: "2027-01", Account: "Cash", Category: "Groceries", Direction: "out",
		Search: "coffee", Tags: []string{"work"}, Sort: "amount",
	}
	id, err := s.SaveFilter("  Coffee January ", spec)
	if err != nil {
		t.Fatal(err)
	}
	sf, err := s.SavedFilterByName("coffee january")
	if err != nil {
		t.Fatal(err)
	}
	if sf.ID != id || sf.Name != "Coffee January" || sf.Spec.Summary() == "" {
		t.Errorf("saved filter = %+v", sf)
	}
	wantSummary := "month=2027-01 account=Cash category=Groceries direction=out tags=work search=coffee sort=amount"
	if got := sf.Spec.Summary(); got != wantSummary {
		t.Errorf("summary = %q, want %q", got, wantSummary)
	}

	// Saving with the same name (case-insensitively) updates in place.
	if id2, err := s.SaveFilter("coffee january", FilterSpec{Month: "2027-02", Tags: []string{"trip"}}); err != nil || id2 != id {
		t.Errorf("upsert = %d, %v; want same id %d", id2, err, id)
	}
	sf, _ = s.SavedFilterByID(id)
	if sf.Spec.Month != "2027-02" || len(sf.Spec.Tags) != 1 || sf.Spec.Tags[0] != "trip" {
		t.Errorf("upserted spec = %+v", sf.Spec)
	}
	// Restore original spec for apply checks.
	if _, err := s.SaveFilter("Coffee January", spec); err != nil {
		t.Fatal(err)
	}

	tf, err := s.ResolveFilter(spec)
	if err != nil {
		t.Fatal(err)
	}
	if tf.Month != "2027-01" || tf.AccountID != acc.ID || tf.CategoryID != groceries.ID ||
		tf.Direction != "out" || tf.Search != "coffee" || len(tf.Tags) != 1 || tf.Sort != "amount" {
		t.Errorf("resolved filter = %+v", tf)
	}
	txs, err := s.Transactions(tf)
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 || txs[0].ID != tx1 {
		t.Errorf("applied filter rows = %+v, want tx1", txs)
	}

	list, err := s.SavedFilters()
	if err != nil || len(list) != 1 || list[0].Name != "Coffee January" {
		t.Errorf("SavedFilters = %+v (err=%v)", list, err)
	}

	// Validation errors.
	bad := []struct {
		name string
		spec FilterSpec
		want string
	}{
		{"", FilterSpec{}, "name is required"},
		{"x", FilterSpec{Month: "bad"}, "invalid month"},
		{"x", FilterSpec{StartDate: "bad"}, "invalid from date"},
		{"x", FilterSpec{EndDate: "bad"}, "invalid to date"},
		{"x", FilterSpec{Direction: "sideways"}, "direction must be"},
		{"x", FilterSpec{Sort: "bogus"}, "sort must be"},
		{"x", FilterSpec{Account: "Missing"}, "unknown account"},
		{"x", FilterSpec{Category: "Missing"}, "unknown category"},
	}
	for _, c := range bad {
		if _, err := s.SaveFilter(c.name, c.spec); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("SaveFilter(%q, %+v) err = %v, want %q", c.name, c.spec, err, c.want)
		}
	}
	if !(FilterSpec{}).IsEmpty() || spec.IsEmpty() {
		t.Error("FilterSpec.IsEmpty wrong")
	}
	if (FilterSpec{}).Summary() != "(all transactions)" {
		t.Error("empty FilterSpec summary wrong")
	}

	if err := s.DeleteSavedFilter(id); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSavedFilter(id); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete err = %v, want ErrNotFound", err)
	}
	if _, err := s.SavedFilterByID(id); !errors.Is(err, ErrNotFound) {
		t.Errorf("SavedFilterByID after delete err = %v, want ErrNotFound", err)
	}
	if _, err := s.SavedFilterByName("Coffee January"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SavedFilterByName after delete err = %v, want ErrNotFound", err)
	}
}
