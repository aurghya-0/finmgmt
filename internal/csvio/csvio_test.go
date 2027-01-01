package csvio

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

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
	t.Cleanup(func() { d.Close() })
	s := store.New(d)
	if err := s.Seed(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return s
}

func TestImportBankCSV(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	csv := `Date,Description,Amount,Category
2027-01-05,Coffee shop,-4.50,Dining
2027-01-06,Salary,3200.00,Salary
2027-01-05,Coffee shop,-4.50,Dining
`
	res, err := Import(s, *acc, strings.NewReader(csv), ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 2 || res.Skipped != 1 || res.Failed != 0 {
		t.Errorf("result = %+v, want 2 imported, 1 skipped, 0 failed", res)
	}
	txs, err := s.Transactions(store.TransactionFilter{Month: "2027-01"})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 {
		t.Fatalf("got %d transactions", len(txs))
	}
	var in, out int
	for _, tx := range txs {
		if tx.Direction == "in" {
			in++
		} else {
			out++
		}
	}
	if in != 1 || out != 1 {
		t.Errorf("directions in=%d out=%d", in, out)
	}
}

func TestImportDebitCreditColumns(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	csv := `Date,Description,Debit,Credit
01/05/2027,Groceries,25.00,
01/06/2027,Refund,,10.00
`
	res, err := Import(s, *acc, strings.NewReader(csv), ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 2 || res.Failed != 0 {
		t.Errorf("result = %+v", res)
	}
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var in, out int
	for _, tx := range txs {
		if tx.Direction == "in" {
			in++
		} else {
			out++
		}
	}
	if in != 1 || out != 1 {
		t.Errorf("directions in=%d out=%d", in, out)
	}
}

func TestImportSignOverrideAndDryRun(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	csv := "Date,Description,Amount\n2027-01-05,Coffee,-4.50\n"
	res, err := Import(s, *acc, strings.NewReader(csv), ImportOptions{Sign: "in", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 {
		t.Errorf("dry run imported = %d, want 1", res.Imported)
	}
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 0 {
		t.Errorf("dry run wrote %d transactions", len(txs))
	}
}

func TestImportRollsBackOnDBError(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_boom BEFORE INSERT ON transactions
		WHEN NEW.description = 'BOOM' BEGIN SELECT RAISE(ABORT, 'forced failure'); END;`); err != nil {
		t.Fatal(err)
	}
	csv := "Date,Description,Amount\n2027-01-05,Good one,-4.50\n2027-01-06,BOOM,-5.00\n"
	res, err := Import(s, *acc, strings.NewReader(csv), ImportOptions{})
	if err == nil {
		t.Fatal("Import succeeded despite forced DB error")
	}
	if res.Imported != 0 {
		t.Errorf("Imported on rollback = %d, want 0", res.Imported)
	}
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 0 {
		t.Errorf("transactions after rolled-back import = %d, want 0", len(txs))
	}
}

func TestImportDryRunDedupesWithinFile(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	csv := "Date,Description,Amount\n2027-01-05,Coffee,-4.50\n2027-01-05,Coffee,-4.50\n"
	res, err := Import(s, *acc, strings.NewReader(csv), ImportOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 || res.Skipped != 1 {
		t.Errorf("dry run result = %+v, want 1 imported, 1 skipped", res)
	}
}

func TestImportDrCrStatementWithTimestamps(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	// Bank statement layout: serial number, timestamped transaction date,
	// separate value date, reference column, positive amount + DR/CR column,
	// and a repeated balance side column that must be ignored.
	statement := `Sl. No.,Transaction Date,Value Date,Description,Chq./Ref.No.,Amount,Dr / Cr,Balance,Dr / Cr
1,17-11-2026 13:00,17-11-2026,KOTAK811/63214364,,"5,000.00",CR,"5,000.00",CR
2,17-11-2026 15:22,17-11-2026,Ac xfr from gl 11997 to,,"5,000.00",DR,0,CR
3,17-11-2026 15:22,17-11-2026,Ac xfr from gl 11997 to,,"5,000.00",CR,"5,000.00",CR
4,17-11-2026 15:22,17-11-2026,811 SUPEF SUPER517,,499.00,DR,"4,501.00",CR
5,17-11-2026 15:27,17-11-2026,KOTAK811/63211388,,"25,000.00",CR,"29,501.00",CR
6,17-11-2026 15:33,17-11-2026,UPI/AURG/ UPI-29004,,1,DR,"29,500.00",CR
7,17-11-2026 15:34,17-11-2026,CASHBAC/ ONBF-677,,6,CR,"29,506.00",CR
8,17-11-2026 17:04,17-11-2026,UPI/SAVIT/ UPI-06004,,210,DR,"29,296.00",CR
9,17-11-2026 17:05,17-11-2026,UPI/Miss M/ UPI-16004,,53,CR,"29,349.00",CR
10,17-11-2026 17:05,17-11-2026,UPI/SAMET/ UPI-28004,,53,CR,"29,402.00",CR
11,19-11-2026 09:12,19-11-2026,UPI/AURG/ UPI-03004,,200,DR,"29,202.00",CR
`
	res, err := Import(s, *acc, strings.NewReader(statement), ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 11 || res.Skipped != 0 || res.Failed != 0 {
		t.Fatalf("result = %+v, want 11 imported, 0 skipped, 0 failed", res)
	}
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 11 {
		t.Fatalf("got %d transactions, want 11", len(txs))
	}
	got := map[string]model.Transaction{}
	in, out := 0, 0
	for _, tx := range txs {
		got[tx.Description] = tx
		if tx.Direction == "in" {
			in++
		} else {
			out++
		}
	}
	if in != 6 || out != 5 {
		t.Errorf("directions in=%d out=%d, want 6 in and 5 out", in, out)
	}
	checks := []struct {
		desc, date, dir string
		amount          int64
	}{
		{"KOTAK811/63214364", "2026-11-17", "in", 5000_00},
		{"Ac xfr from gl 11997 to", "2026-11-17", "out", 5000_00},
		{"811 SUPEF SUPER517", "2026-11-17", "out", 499_00},
		{"KOTAK811/63211388", "2026-11-17", "in", 25000_00},
		{"UPI/AURG/ UPI-29004", "2026-11-17", "out", 1_00},
		{"CASHBAC/ ONBF-677", "2026-11-17", "in", 6_00},
		{"UPI/SAVIT/ UPI-06004", "2026-11-17", "out", 210_00},
		{"UPI/Miss M/ UPI-16004", "2026-11-17", "in", 53_00},
		{"UPI/SAMET/ UPI-28004", "2026-11-17", "in", 53_00},
		{"UPI/AURG/ UPI-03004", "2026-11-19", "out", 200_00},
	}
	for _, c := range checks {
		tx, ok := got[c.desc]
		if !ok {
			t.Errorf("missing transaction %q", c.desc)
			continue
		}
		if tx.Date != c.date || tx.Direction != c.dir || tx.Amount != c.amount {
			t.Errorf("%q = date %s dir %s amount %d; want %s %s %d",
				c.desc, tx.Date, tx.Direction, tx.Amount, c.date, c.dir, c.amount)
		}
	}

	// Re-importing the same statement skips every row as a duplicate.
	res, err = Import(s, *acc, strings.NewReader(statement), ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 0 || res.Skipped != 11 || res.Failed != 0 {
		t.Errorf("re-import result = %+v, want 0 imported, 11 skipped", res)
	}
}

func TestImportDrCrSignOverrideAndInvert(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	csv := `Transaction Date,Particulars,Amount,DR/CR,Balance,DR/CR
17-11-2026 13:00,Coffee,4.50,DR,100.00,CR
17-11-2026 15:22,Refund,10.00,CR,110.00,CR
`
	res, err := Import(s, *acc, strings.NewReader(csv), ImportOptions{Invert: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 2 || res.Failed != 0 {
		t.Fatalf("result = %+v", res)
	}
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tx := range txs {
		switch tx.Description {
		case "Coffee":
			if tx.Direction != "in" || tx.Amount != 4_50 {
				t.Errorf("inverted Coffee = %+v", tx)
			}
		case "Refund":
			if tx.Direction != "out" || tx.Amount != 10_00 {
				t.Errorf("inverted Refund = %+v", tx)
			}
		}
	}
}

func TestParseDateWithTimeAndDrCr(t *testing.T) {
	dates := map[string]string{
		"17-11-2026 13:00":      "2026-11-17",
		"17-11-2026 13:00:05":   "2026-11-17",
		"2026-11-17T09:12:33":   "2026-11-17",
		"2026-11-17 09:12":      "2026-11-17",
		"Jan 5, 2027 4:05 PM":   "2027-01-05",
		"2 Jan 2006 13:00":      "2006-01-02",
		"17-11-2026 13:00:05.1": "2026-11-17",
	}
	for in, want := range dates {
		got, err := parseDate(in)
		if err != nil || got != want {
			t.Errorf("parseDate(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := parseDate("17-11-2026 nope"); err == nil {
		t.Error("invalid time suffix should fail")
	}
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"DR", "out", true}, {"dr", "out", true}, {"Dr.", "out", true},
		{" CR ", "in", true}, {"Cr", "in", true}, {"credit", "in", true},
		{"", "", false}, {"x", "", false},
	}
	for _, c := range cases {
		got, ok := parseDrCr(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("parseDrCr(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestExport(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := s.CategoryByName("Dining")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: 12_50, Direction: "out",
		Description: "Lunch", Date: "2027-01-05",
	}); err != nil {
		t.Fatal(err)
	}
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Export(&buf, txs); err != nil {
		t.Fatal(err)
	}
	want := "date,account,category,direction,amount,description,notes\n2027-01-05,Cash,Dining,out,12.50,Lunch,\n"
	if buf.String() != want {
		t.Errorf("export = %q, want %q", buf.String(), want)
	}
}

func FuzzParseAmount(f *testing.F) {
	for _, s := range []string{
		"", "-4.50", "1,234.56", "(45.00)", "$12.50", "12,50", "1.234,56", "abc", "1,234",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = parseAmount(s)
	})
}

func FuzzParseDate(f *testing.F) {
	for _, s := range []string{
		"2027-01-05", "01/05/2027", "5 Jan 2027", "Jan 5, 2027", "02.01.2027",
		"17-11-2026 13:00", "2026-11-17T09:12:33", "17-11-2026 nope", "", "bad",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		_, _ = parseDate(s)
	})
}

func FuzzSniffDelimiter(f *testing.F) {
	for _, s := range []string{"", "a,b,c", "a;b;c", "a\tb\tc", "a,b;c", "no-delimiter"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d := sniffDelimiter(s)
		if d != ',' && d != ';' && d != '\t' {
			t.Fatalf("sniffDelimiter(%q) = %q", s, d)
		}
	})
}

func TestImportRulesOverrideCSVCategory(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	dining, _ := s.CategoryByName("Dining")
	groceries, _ := s.CategoryByName("Groceries")
	salary, _ := s.CategoryByName("Salary")

	// Rule (contains) beats the CSV's own category column.
	if _, err := s.AddRule(model.NewImportRule{Pattern: "starbucks", CategoryID: dining.ID, Priority: 10}); err != nil {
		t.Fatal(err)
	}
	// Regex rule scoped to income.
	if _, err := s.AddRule(model.NewImportRule{
		Pattern: `^ACME\s+PAY`, MatchKind: "regex", CategoryID: salary.ID, Direction: "in", Priority: 20,
	}); err != nil {
		t.Fatal(err)
	}
	// Outgoing-only rule must not touch an incoming row.
	if _, err := s.AddRule(model.NewImportRule{
		Pattern: "refund", CategoryID: groceries.ID, Direction: "out", Priority: 30,
	}); err != nil {
		t.Fatal(err)
	}

	csv := `Date,Description,Amount,Category
2027-01-05,STARBUCKS #42,-4.50,Groceries
2027-01-06,ACME PAY 100,3000.00,
2027-01-07,Refund bonus,2500.00,Dining
`
	res, err := Import(s, *acc, strings.NewReader(csv), ImportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 3 || res.Failed != 0 {
		t.Fatalf("result = %+v, want 3 imported", res)
	}
	txs, err := s.Transactions(store.TransactionFilter{Month: "2027-01"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, tx := range txs {
		got[tx.Description] = tx.CategoryName
	}
	if got["STARBUCKS #42"] != "Dining" {
		t.Errorf("rule did not override CSV category: got %q, want Dining", got["STARBUCKS #42"])
	}
	if got["ACME PAY 100"] != "Salary" {
		t.Errorf("regex rule category = %q, want Salary", got["ACME PAY 100"])
	}
	if got["Refund bonus"] != "Dining" {
		t.Errorf("direction-scoped rule should be ignored for income row: got %q, want CSV category Dining", got["Refund bonus"])
	}
}

func FuzzImport(f *testing.F) {
	for _, csv := range []string{
		"Date,Description,Amount,Category\n2027-01-05,Coffee,-4.50,Dining\n",
		"date;description;debit;credit\n01/05/2027;Shop;25,00;\n",
		"Date,Description,Amount\nbad,row,x\n",
		"",
		"Description,Amount\nno date,1.00\n",
	} {
		f.Add(csv)
	}
	f.Fuzz(func(t *testing.T, data string) {
		if len(data) > 64*1024 {
			t.Skip()
		}
		s := testStore(t)
		acc, err := s.AccountByName("Cash")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = Import(s, *acc, strings.NewReader(data), ImportOptions{})
	})
}
