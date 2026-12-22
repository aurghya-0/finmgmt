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
		"2027-01-05", "01/05/2027", "5 Jan 2027", "Jan 5, 2027", "02.01.2027", "", "bad",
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
