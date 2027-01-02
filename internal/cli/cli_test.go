package cli

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/version"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return runCaptured(t, func() error { return Run(args) })
}

func runCaptured(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = old }()

	done := make(chan struct{})
	var out []byte
	var readErr error
	go func() {
		out, readErr = io.ReadAll(r)
		close(done)
	}()
	runErr := fn()
	w.Close()
	os.Stdout = old
	<-done
	r.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(out), runErr
}

func setupCLI(t *testing.T) {
	t.Helper()
	t.Setenv("FINMGMT_DIR", t.TempDir())
}

func initCLI(t *testing.T) {
	t.Helper()
	setupCLI(t)
	if _, err := run(t, "init"); err != nil {
		t.Fatalf("init: %v", err)
	}
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	path, err := config.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return store.New(d)
}

func wantErr(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Errorf("error = %q, want it to contain %q", err, substr)
	}
}

func wantContains(t *testing.T, out string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(out, sub) {
			t.Errorf("output %q does not contain %q", out, sub)
		}
	}
}

func TestRunHelpAndUnknownCommand(t *testing.T) {
	out, err := run(t, "help")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "finmgmt - personal finance manager", "finmgmt version", "finmgmt doctor", "finmgmt completion")

	for _, arg := range []string{"-h", "--help"} {
		if _, err := run(t, arg); err != nil {
			t.Errorf("%s: %v", arg, err)
		}
	}

	_, err = run(t, "nope")
	wantErr(t, err, "unknown command")
}

func TestVersionCommand(t *testing.T) {
	oldV, oldC, oldD := version.Version, version.Commit, version.Date
	t.Cleanup(func() { version.Version, version.Commit, version.Date = oldV, oldC, oldD })
	version.Version, version.Commit, version.Date = "0.1.0", "abcdef123456", "2026-12-22T10:00:00Z"

	want := "finmgmt v0.1.0 (abcdef1, 2026-12-22)"
	for _, arg := range []string{"version", "--version", "-v"} {
		out, err := run(t, arg)
		if err != nil {
			t.Errorf("%s: %v", arg, err)
		}
		if strings.TrimSpace(out) != want {
			t.Errorf("%s output = %q, want %q", arg, strings.TrimSpace(out), want)
		}
	}
}

func TestCompletionCommand(t *testing.T) {
	cases := map[string]string{
		"bash":       "complete -F _finmgmt_completions finmgmt",
		"zsh":        "#compdef finmgmt",
		"fish":       "complete -c finmgmt",
		"powershell": "Register-ArgumentCompleter",
		"pwsh":       "Register-ArgumentCompleter",
	}
	for shell, want := range cases {
		out, err := run(t, "completion", shell)
		if err != nil {
			t.Errorf("%s: %v", shell, err)
		}
		if !strings.Contains(out, want) {
			t.Errorf("%s completion missing %q", shell, want)
		}
	}
	if _, err := run(t, "completion"); err == nil {
		t.Error("completion without shell should fail")
	}
	_, err := run(t, "completion", "tcsh")
	wantErr(t, err, "unknown shell")
}

func TestInitAndDoctor(t *testing.T) {
	setupCLI(t)
	out, err := run(t, "init")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Database ready at", "account(s)", "currency USD")

	path, err := config.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database not created: %v", err)
	}

	out, err = run(t, "doctor")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "finmgmt ", "database", path, "(ok)", "integrity  ok", "backups", "records", "currency")
}

func TestAccountCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "account", "add", "-name", "Checking", "-type", "checking", "-balance", "2500")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added account", "Checking", "$2,500.00")

	s := openTestStore(t)
	acc, err := s.AccountByName("Checking")
	if err != nil {
		t.Fatal(err)
	}
	if acc.OpeningBalance != 250_000 {
		t.Errorf("opening balance = %d, want 250000", acc.OpeningBalance)
	}

	out, err = run(t, "account", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Checking", "checking", "$2,500.00", "Total:")

	out, err = run(t, "account", "edit", "Checking", "-name", "Main Checking", "-type", "savings", "-balance", "3000")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Updated account", "Main Checking", "savings", "$3,000.00")

	out, err = run(t, "account", "rm", "Main Checking")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Deleted account")

	if _, err := run(t, "account", "add"); err == nil {
		t.Error("account add without -name should fail")
	}
	_, err = run(t, "account", "add", "-name", "Bad", "-balance", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "account", "rm")
	wantErr(t, err, "required")
	_, err = run(t, "account", "rm", "Missing")
	wantErr(t, err, "no account named")
	_, err = run(t, "account", "rm", "999")
	wantErr(t, err, "no account with id")
	_, err = run(t, "account", "bogus")
	wantErr(t, err, "unknown account subcommand")
}

func TestCategoryCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "category", "add", "-name", "Travel", "-kind", "expense")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added expense category", "Travel")

	out, err = run(t, "category", "add", "-name", "Bonus", "-kind", "income")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added income category")

	out, err = run(t, "category", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Travel", "Bonus")

	if _, err := run(t, "category", "add"); err == nil {
		t.Error("category add without -name should fail")
	}
	_, err = run(t, "category", "add", "-name", "Bad", "-kind", "other")
	wantErr(t, err, "kind must be")
	_, err = run(t, "category", "rm")
	wantErr(t, err, "required")
	_, err = run(t, "category", "rm", "Missing")
	wantErr(t, err, "no category named")
	_, err = run(t, "category", "rm", "999")
	wantErr(t, err, "no category with id")
	_, err = run(t, "category", "bogus")
	wantErr(t, err, "unknown category subcommand")

	out, err = run(t, "category", "rm", "Travel")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Deleted category")
}

func TestTransactionCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "add", "-amount", "12.50", "-desc", "Coffee", "-account", "Cash", "-category", "Dining", "-date", "2027-01-15")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added transaction #1", "-$12.50", "Coffee", "2027-01-15")

	out, err = run(t, "add", "-amount", "3200", "-desc", "Salary", "-account", "Cash", "-category", "Salary", "-in", "-date", "2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added transaction #2", "+$3,200.00", "Salary")

	out, err = run(t, "list", "-month", "2027-01", "-search", "coffee")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Coffee", "-$12.50", "1 transaction(s)")

	out, err = run(t, "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "2 transaction(s)", "in $3,200.00", "out $12.50", "net +$3,187.50")

	out, err = run(t, "list", "-month", "2027-02")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No transactions.")

	out, err = run(t, "edit", "1", "-desc", "Tea", "-amount", "15", "-category", "Groceries", "-date", "2027-01-16", "-notes", "hot")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Updated transaction #1", "-$15.00", "Tea", "2027-01-16")

	s := openTestStore(t)
	tx, err := s.TransactionByID(1)
	if err != nil {
		t.Fatal(err)
	}
	if tx.Description != "Tea" || tx.Amount != 1500 || tx.Date != "2027-01-16" || tx.Notes != "hot" {
		t.Errorf("updated transaction = %+v", tx)
	}

	if _, err := run(t, "list", "-month", "bad"); err == nil {
		t.Error("list with bad month should fail")
	}
	_, err = run(t, "list", "-direction", "sideways")
	wantErr(t, err, "direction must be")
	_, err = run(t, "list", "-account", "Missing")
	wantErr(t, err, "no account named")
	_, err = run(t, "list", "-category", "Missing")
	wantErr(t, err, "no category named")
	_, err = run(t, "list", "-from", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "add")
	wantErr(t, err, "-amount is required")
	_, err = run(t, "add", "-amount", "10")
	wantErr(t, err, "-account is required")
	_, err = run(t, "add", "-amount", "abc", "-account", "Cash")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "add", "-amount", "0", "-account", "Cash")
	wantErr(t, err, "greater than zero")
	_, err = run(t, "add", "-amount", "10", "-account", "Cash", "-date", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "add", "-amount", "10", "-account", "Missing")
	wantErr(t, err, "no account named")
	_, err = run(t, "add", "-amount", "10", "-account", "Cash", "-category", "Missing")
	wantErr(t, err, "no category named")
	_, err = run(t, "edit")
	wantErr(t, err, "transaction id is required")
	_, err = run(t, "edit", "abc")
	wantErr(t, err, "invalid id")
	_, err = run(t, "edit", "1")
	wantErr(t, err, "at least one flag")
	_, err = run(t, "edit", "1", "-amount", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "edit", "1", "-account", "Missing")
	wantErr(t, err, "no account named")
	_, err = run(t, "edit", "1", "-category", "Missing")
	wantErr(t, err, "no category named")
	_, err = run(t, "edit", "1", "-date", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "edit", "999", "-desc", "x")
	wantErr(t, err, "not found")

	// Clearing the category and setting direction flags.
	out, err = run(t, "edit", "1", "-category", "", "-in")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "+$15.00")
	tx, err = s.TransactionByID(1)
	if err != nil {
		t.Fatal(err)
	}
	if tx.CategoryID != nil || tx.Direction != "in" {
		t.Errorf("edit clear/in = %+v", tx)
	}
	out, err = run(t, "edit", "1", "-out")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "-$15.00")

	out, err = run(t, "rm", "1")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Deleted transaction #1")
	_, err = run(t, "rm")
	wantErr(t, err, "id is required")
	_, err = run(t, "rm", "abc")
	wantErr(t, err, "invalid id")
	_, err = run(t, "rm", "1")
	wantErr(t, err, "no transaction with id 1")
}

func TestTransferCommand(t *testing.T) {
	initCLI(t)
	if _, err := run(t, "account", "add", "-name", "Savings", "-type", "savings"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "transfer", "-from", "Cash", "-to", "Savings", "-amount", "5", "-date", "2027-01-20", "-notes", "move")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Transferred $5.00 from Cash to Savings on 2027-01-20")

	out, err = run(t, "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "2 transaction(s)", "net $0.00")

	s := openTestStore(t)
	txs, err := s.Transactions(store.TransactionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 2 || txs[0].TransferGroup == "" {
		t.Fatalf("transfer entries = %+v", txs)
	}
	_, err = run(t, "edit", "1", "-desc", "nope")
	wantErr(t, err, "belongs to a transfer")

	_, err = run(t, "transfer", "-from", "Cash", "-to", "Savings")
	wantErr(t, err, "required")
	_, err = run(t, "transfer", "-from", "Cash", "-to", "Savings", "-amount", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "transfer", "-from", "Cash", "-to", "Savings", "-amount", "5", "-date", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "transfer", "-from", "Missing", "-to", "Savings", "-amount", "5")
	wantErr(t, err, "no account named")
}

func TestBillCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "bill", "add", "-name", "Rent", "-amount", "1200", "-due", "2027-01-01", "-account", "Cash", "-category", "Housing")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added bill", "Rent", "$1,200.00", "monthly", "2027-01-01")

	out, err = run(t, "bill", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Rent", "$1,200.00", "Cash", "Housing", "active")

	out, err = run(t, "bill", "list", "-all")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Rent")

	out, err = run(t, "bill", "edit", "1", "-amount", "1250", "-name", "Rent2", "-due", "2027-01-05", "-freq", "monthly", "-account", "Cash", "-category", "", "-notes", "n")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Updated bill #1", "Rent2", "$1,250.00", "2027-01-05")

	out, err = run(t, "bill", "due", "-days", "5000")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Rent2", "$1,250.00")

	out, err = run(t, "bill", "toggle", "1")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "now inactive")
	out, err = run(t, "bill", "toggle", "1")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "now active")

	out, err = run(t, "bill", "pay", "1", "-date", "2027-01-06")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Paid", "Rent2", "$1,250.00", "2027-01-06", "next due 2027-02-05")

	out, err = run(t, "bill", "post-due", "-date", "2027-02-10", "-dry-run")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Rent2")

	out, err = run(t, "bill", "post-due", "-date", "2027-02-10")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Posted 1 bill payment")

	out, err = run(t, "bill", "post-due", "-date", "2027-02-10")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No due bills.")

	if _, err := run(t, "bill", "add", "-amount", "1"); err == nil {
		t.Error("bill add without -name should fail")
	}
	_, err = run(t, "bill", "add", "-name", "X")
	wantErr(t, err, "-amount is required")
	_, err = run(t, "bill", "add", "-name", "X", "-amount", "0", "-account", "Cash")
	wantErr(t, err, "greater than zero")
	_, err = run(t, "bill", "add", "-name", "X", "-amount", "1", "-account", "Cash", "-freq", "hourly")
	wantErr(t, err, "frequency must be")
	_, err = run(t, "bill", "add", "-name", "X", "-amount", "1", "-account", "Cash", "-due", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "bill", "add", "-name", "X", "-amount", "1", "-account", "Missing")
	wantErr(t, err, "no account named")
	_, err = run(t, "bill", "add", "-name", "X", "-amount", "1", "-account", "Cash", "-category", "Missing")
	wantErr(t, err, "no category named")
	_, err = run(t, "bill", "edit")
	wantErr(t, err, "bill id is required")
	_, err = run(t, "bill", "edit", "abc")
	wantErr(t, err, "invalid bill id")
	_, err = run(t, "bill", "edit", "999", "-amount", "1")
	wantErr(t, err, "not found")
	_, err = run(t, "bill", "edit", "1", "-amount", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "bill", "edit", "1", "-due", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "bill", "edit", "1", "-freq", "hourly")
	wantErr(t, err, "frequency must be")
	_, err = run(t, "bill", "edit", "1", "-account", "Missing")
	wantErr(t, err, "no account named")
	_, err = run(t, "bill", "edit", "1", "-category", "Missing")
	wantErr(t, err, "no category named")
	_, err = run(t, "bill", "pay")
	wantErr(t, err, "bill id is required")
	_, err = run(t, "bill", "pay", "abc")
	wantErr(t, err, "invalid bill id")
	_, err = run(t, "bill", "pay", "999")
	wantErr(t, err, "not found")
	_, err = run(t, "bill", "pay", "1", "-date", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "bill", "toggle")
	wantErr(t, err, "bill id is required")
	_, err = run(t, "bill", "toggle", "abc")
	wantErr(t, err, "invalid bill id")
	_, err = run(t, "bill", "toggle", "999")
	wantErr(t, err, "not found")
	_, err = run(t, "bill", "post-due", "-date", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "bill", "bogus")
	wantErr(t, err, "unknown bill subcommand")
}

func TestBudgetAndGoalCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "budget", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No budgets")

	out, err = run(t, "budget", "set", "-category", "Groceries", "-amount", "400")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Budget for Groceries set to $400.00/month")

	out, err = run(t, "budget", "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Budgets for January 2027", "Groceries", "$400.00")

	out, err = run(t, "budget", "rm", "-category", "Groceries")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Removed budget for Groceries")

	_, err = run(t, "budget", "set", "-category", "Groceries")
	wantErr(t, err, "required")
	_, err = run(t, "budget", "set", "-category", "Groceries", "-amount", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "budget", "set", "-category", "Groceries", "-amount", "-1")
	wantErr(t, err, "must not be negative")
	_, err = run(t, "budget", "set", "-category", "Missing", "-amount", "1")
	wantErr(t, err, "no category named")
	_, err = run(t, "budget", "list", "-month", "bad")
	wantErr(t, err, "invalid month")
	_, err = run(t, "budget", "rm")
	wantErr(t, err, "required")
	_, err = run(t, "budget", "rm", "-category", "Missing")
	wantErr(t, err, "no category named")
	_, err = run(t, "budget", "bogus")
	wantErr(t, err, "unknown budget subcommand")

	out, err = run(t, "goal", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No goals")

	out, err = run(t, "goal", "add", "-name", "Trip", "-target", "2000", "-saved", "100", "-due", "2027-06-01", "-notes", "summer")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added goal", "Trip", "#1", "$100.00", "$2,000.00")

	out, err = run(t, "goal", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Trip", "$2,000.00", "$100.00", "2027-06-01")

	out, err = run(t, "goal", "contribute", "1", "-amount", "150")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Goal", "Trip", "$250.00", "$2,000.00")

	out, err = run(t, "goal", "edit", "1", "-name", "Big Trip", "-target", "2500", "-saved", "300", "-due", "", "-notes", "x")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Updated goal #1", "Big Trip", "$300.00", "$2,500.00")

	_, err = run(t, "goal", "add")
	wantErr(t, err, "required")
	_, err = run(t, "goal", "add", "-name", "X", "-target", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "goal", "add", "-name", "X", "-target", "10", "-saved", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "goal", "add", "-name", "X", "-target", "10", "-due", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "goal", "contribute")
	wantErr(t, err, "goal id is required")
	_, err = run(t, "goal", "contribute", "abc")
	wantErr(t, err, "invalid goal id")
	_, err = run(t, "goal", "contribute", "1")
	wantErr(t, err, "required")
	_, err = run(t, "goal", "contribute", "1", "-amount", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "goal", "edit")
	wantErr(t, err, "goal id is required")
	_, err = run(t, "goal", "edit", "abc")
	wantErr(t, err, "invalid goal id")
	_, err = run(t, "goal", "edit", "999", "-name", "x")
	wantErr(t, err, "not found")
	_, err = run(t, "goal", "edit", "1", "-target", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "goal", "edit", "1", "-saved", "nope")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "goal", "edit", "1", "-due", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "goal", "rm")
	wantErr(t, err, "goal id is required")
	_, err = run(t, "goal", "rm", "abc")
	wantErr(t, err, "invalid goal id")
	_, err = run(t, "goal", "bogus")
	wantErr(t, err, "unknown goal subcommand")
	_, err = run(t, "goal", "contribute", "1", "-amount", "0")
	wantErr(t, err, "must not be zero")

	out, err = run(t, "goal", "rm", "1")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Deleted goal #1")
	_, err = run(t, "goal", "contribute", "1", "-amount", "5")
	wantErr(t, err, "not found")
}

func TestReportForecastImportExportCommands(t *testing.T) {
	initCLI(t)
	if _, err := run(t, "add", "-amount", "3200", "-desc", "Salary", "-account", "Cash", "-category", "Salary", "-in", "-date", "2027-01-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "add", "-amount", "1200", "-desc", "Rent", "-account", "Cash", "-category", "Housing", "-date", "2027-01-02"); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "report", "-month", "2027-01", "-trend", "2")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Report for January 2027", "$3,200.00", "$1,200.00", "+$2,000.00", "Net worth")
	wantContains(t, out, "Last 2 months", "Net trend")

	out, err = run(t, "report", "-year", "2027")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Report January 2027 – December 2027 (12 months)")

	out, err = run(t, "report", "-from", "2027-01", "-to", "2027-03")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Report January 2027 – March 2027 (3 months)")

	pdf := filepath.Join(t.TempDir(), "report.pdf")
	out, err = run(t, "report", "-month", "2027-01", "-pdf", pdf)
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Wrote PDF report for January 2027")
	if fi, err := os.Stat(pdf); err != nil || fi.Size() == 0 {
		t.Errorf("PDF not written: %v", err)
	}

	_, err = run(t, "report", "-year", "bad")
	wantErr(t, err, "invalid year")
	_, err = run(t, "report", "-from", "2027-06", "-to", "2027-01")
	wantErr(t, err, "is after")
	_, err = run(t, "report", "-month", "bad")
	wantErr(t, err, "invalid month")
	annual := filepath.Join(t.TempDir(), "annual.pdf")
	out, err = run(t, "report", "-year", "2027", "-pdf", annual)
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Wrote PDF report for 2027")
	if fi, err := os.Stat(annual); err != nil || fi.Size() == 0 {
		t.Errorf("annual PDF not written: %v", err)
	}
	_, err = run(t, "report", "-from", "2027-01", "-to", "2027-03", "-pdf", annual)
	wantErr(t, err, "-pdf supports")
	_, err = run(t, "report", "-from", "bad", "-to", "2027-03")
	wantErr(t, err, "invalid month")
	_, err = run(t, "report", "-from", "2027-01", "-to", "bad")
	wantErr(t, err, "invalid month")
	_, err = run(t, "report", "-from", "2000-01", "-to", "2027-12")
	wantErr(t, err, "range too long")

	out, err = run(t, "forecast", "-days", "30")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Balance today", "Bills next 30 days", "Projected balance")

	csvPath := filepath.Join(t.TempDir(), "statement.csv")
	csvData := "Date,Description,Amount,Category\n2027-02-05,Coffee shop,-4.50,Dining\n2027-02-06,Salary,10.00,Salary\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "import", csvPath, "-account", "Cash", "-dry-run")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Would import 2 row(s)")

	out, err = run(t, "import", csvPath, "-account", "Cash")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Imported 2 row(s) into Cash")

	exportPath := filepath.Join(t.TempDir(), "out.csv")
	out, err = run(t, "export", "-out", exportPath, "-month", "2027-02")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, string(data), "date,account,category,direction,amount,description,notes", "Coffee shop")
	_ = out

	_, err = run(t, "import")
	wantErr(t, err, "CSV file path is required")
	_, err = run(t, "import", csvPath)
	wantErr(t, err, "-account is required")
	_, err = run(t, "import", filepath.Join(t.TempDir(), "nope.csv"), "-account", "Cash")
	wantErr(t, err, "nope.csv")
	_, err = run(t, "import", csvPath, "-account", "Cash", "-sign", "sideways")
	wantErr(t, err, "sign")
	_, err = run(t, "export", "-month", "bad")
	wantErr(t, err, "invalid month")
	_, err = run(t, "export", "-account", "Missing")
	wantErr(t, err, "no account named")
}

func TestBackupCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "backup", "create")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Backup written to")

	out, err = run(t, "backup", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "CREATED", "SIZE", "FILE", "finmgmt-", "Folder:")

	out, err = run(t, "backup")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Backup written to")

	out, err = run(t, "backup", "restore", "latest")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Restored", "Previous database saved at")

	_, err = run(t, "backup", "restore")
	wantErr(t, err, "required")
	_, err = run(t, "backup", "restore", filepath.Join(t.TempDir(), "missing.db"))
	wantErr(t, err, "backup")
	_, err = run(t, "backup", "bogus")
	wantErr(t, err, "unknown backup subcommand")
}

func TestConfigAndDBCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "config")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "currency = USD ($)")

	out, err = run(t, "config", "set", "currency", "inr")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "currency = INR (₹)")

	out, err = run(t, "config", "get", "currency")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "INR" {
		t.Errorf("currency = %q, want INR", strings.TrimSpace(out))
	}

	out, err = run(t, "config", "set", "default_account", "Cash")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "default_account = Cash")
	out, err = run(t, "config", "get", "default_account")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "Cash" {
		t.Errorf("default_account = %q, want Cash", strings.TrimSpace(out))
	}

	_, err = run(t, "config", "get")
	wantErr(t, err, "key is required")
	_, err = run(t, "config", "set", "currency")
	wantErr(t, err, "key and value are required")
	_, err = run(t, "config", "bogus")
	wantErr(t, err, "unknown config subcommand")

	out, err = run(t, "db", "path")
	if err != nil {
		t.Fatal(err)
	}
	path, err := config.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != path {
		t.Errorf("db path = %q, want %q", strings.TrimSpace(out), path)
	}
	_, err = run(t, "db", "bogus")
	wantErr(t, err, "unknown db subcommand")
}

func TestHelperFunctions(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	if got, err := normDate(""); err != nil || got != today {
		t.Errorf("normDate(\"\") = %q, %v; want %q", got, err, today)
	}
	for _, in := range []string{"2027-12-31", "12/31/2027", "2027/12/31"} {
		if got, err := normDate(in); err != nil || got != "2027-12-31" {
			t.Errorf("normDate(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := normDate("bad"); err == nil {
		t.Error("normDate(bad) should fail")
	}

	thisMonth := time.Now().Format("2006-01")
	if got, err := normMonth(""); err != nil || got != thisMonth {
		t.Errorf("normMonth(\"\") = %q, %v; want %q", got, err, thisMonth)
	}
	for _, in := range []string{"2027-01", "2027-01-15"} {
		if got, err := normMonth(in); err != nil || got != "2027-01" {
			t.Errorf("normMonth(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := normMonth("bad"); err == nil {
		t.Error("normMonth(bad) should fail")
	}

	if got := monthEnd("2024-02"); got != "2024-02-29" {
		t.Errorf("monthEnd = %q", got)
	}
	if got := monthEnd("bad"); got != "bad" {
		t.Errorf("monthEnd(bad) = %q", got)
	}

	months, err := monthsBetween("2027-01", "2027-03")
	if err != nil || len(months) != 3 || months[0] != "2027-01" || months[2] != "2027-03" {
		t.Errorf("monthsBetween = %v, %v", months, err)
	}
	if _, err := monthsBetween("bad", "2027-03"); err == nil {
		t.Error("monthsBetween bad start should fail")
	}
	if _, err := monthsBetween("2027-01", "bad"); err == nil {
		t.Error("monthsBetween bad end should fail")
	}

	if got := truncate("hello", 4); got != "hel…" {
		t.Errorf("truncate = %q", got)
	}
	if got := truncate("hello", 10); got != "hello" {
		t.Errorf("truncate wide = %q", got)
	}
	if got := truncate("hello", 1); got != "hello" {
		t.Errorf("truncate narrow = %q", got)
	}

	if got := bar(5, 10, 20); got != strings.Repeat("█", 10) {
		t.Errorf("bar = %q", got)
	}
	if got := bar(1, 1000, 20); got != "█" {
		t.Errorf("bar min = %q", got)
	}
	if got := bar(0, 10, 20); got != "" {
		t.Errorf("bar zero = %q", got)
	}
	if got := bar(5, 0, 20); got != "" {
		t.Errorf("bar max zero = %q", got)
	}

	if got := signedMoney(0, "$"); got != "$0.00" {
		t.Errorf("signedMoney(0) = %q", got)
	}
	if got := signedMoney(100, "$"); got != "+$1.00" {
		t.Errorf("signedMoney(100) = %q", got)
	}

	if got := humanSize(999); got != "999 B" {
		t.Errorf("humanSize(999) = %q", got)
	}
	if got := humanSize(1200); got != "1.2 kB" {
		t.Errorf("humanSize(1200) = %q", got)
	}
	if got := humanSize(1_500_000); got != "1.5 MB" {
		t.Errorf("humanSize(1500000) = %q", got)
	}

	if got := orDash(""); got != "-" {
		t.Errorf("orDash empty = %q", got)
	}
	if got := orDash("x"); got != "x" {
		t.Errorf("orDash = %q", got)
	}

	if got := savingsRate(model.MonthSummary{Income: 100, Expense: 40}); got != 60 {
		t.Errorf("savingsRate = %v, want 60", got)
	}
	if got := savingsRate(model.MonthSummary{Income: 0}); got != 0 {
		t.Errorf("savingsRate zero income = %v", got)
	}
}

func TestParseArgsAndFlags(t *testing.T) {
	fs := newFS("test")
	limit := fs.Int("limit", 20, "")
	all := fs.Bool("all", false, "")

	positional, err := parseArgs(fs, []string{"bill", "42", "-limit", "5", "-all"})
	if err != nil {
		t.Fatal(err)
	}
	if len(positional) != 2 || positional[0] != "bill" || positional[1] != "42" {
		t.Errorf("positional = %v", positional)
	}
	if *limit != 5 || !*all {
		t.Errorf("flags limit=%d all=%v", *limit, *all)
	}
	set := setFlags(fs)
	if !set["limit"] || !set["all"] || set["missing"] {
		t.Errorf("setFlags = %v", set)
	}

	fs2 := newFS("test2")
	limit2 := fs2.Int("limit", 20, "")
	positional, err = parseArgs(fs2, []string{"-limit=7", "a", "-"})
	if err != nil {
		t.Fatal(err)
	}
	if len(positional) != 2 || positional[0] != "a" || positional[1] != "-" {
		t.Errorf("positional2 = %v", positional)
	}
	if *limit2 != 7 {
		t.Errorf("limit2 = %d, want 7", *limit2)
	}

	fs3 := newFS("test3")
	if _, err := parseArgs(fs3, []string{"-bogus"}); err == nil {
		t.Error("unknown flag should fail")
	}
}

func TestPrintTableAndBars(t *testing.T) {
	out, err := runCaptured(t, func() error {
		printTable([]string{"A", "B"}, nil)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "(nothing to show)")

	out, err = runCaptured(t, func() error {
		printTable([]string{"ID", "NAME"}, [][]string{{"1", "Cash"}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "ID", "NAME", "Cash")

	out, err = runCaptured(t, func() error {
		printBars([]model.CategoryTotal{{Category: "Dining", Total: 1200}, {Category: "Groceries", Total: 2400}}, "$")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Dining", "Groceries", "$12.00", "$24.00")
}

func TestRuleCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "rule", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No import rules")

	out, err = run(t, "rule", "add", "-pattern", "starbucks", "-category", "Dining", "-priority", "10")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added rule #1", "starbucks", "Dining", "contains", "any")

	out, err = run(t, "rule", "add", "-pattern", "^ACME\\s+PAY", "-match", "regex", "-direction", "in", "-category", "Salary")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "regex", "in", "Salary")

	out, err = run(t, "rule", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "starbucks", "Dining", "regex", "Salary")

	// Import integration: the rule wins over the CSV Category column.
	csvPath := filepath.Join(t.TempDir(), "stmt.csv")
	if err := os.WriteFile(csvPath, []byte("Date,Description,Amount,Category\n2027-01-05,Starbucks downtown,-4.50,Groceries\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "import", csvPath, "-account", "Cash"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "list", "-search", "Starbucks")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Dining")

	_, err = run(t, "rule", "add", "-category", "Dining")
	wantErr(t, err, "-pattern is required")
	_, err = run(t, "rule", "add", "-pattern", "x")
	wantErr(t, err, "-category is required")
	_, err = run(t, "rule", "add", "-pattern", "x", "-category", "Dining", "-match", "glob")
	wantErr(t, err, "match must be")
	_, err = run(t, "rule", "add", "-pattern", "x", "-category", "Dining", "-direction", "sideways")
	wantErr(t, err, "direction must be")
	_, err = run(t, "rule", "add", "-pattern", "(", "-match", "regex", "-category", "Dining")
	wantErr(t, err, "invalid regex")
	_, err = run(t, "rule", "add", "-pattern", "x", "-category", "Missing")
	wantErr(t, err, "no category named")

	out, err = run(t, "rule", "rm", "1")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Deleted rule #1")
	_, err = run(t, "rule", "rm", "999")
	wantErr(t, err, "no rule with id")
	_, err = run(t, "rule", "rm", "abc")
	wantErr(t, err, "invalid rule id")
	_, err = run(t, "rule", "rm")
	wantErr(t, err, "rule id is required")
	_, err = run(t, "rule", "bogus")
	wantErr(t, err, "unknown rule subcommand")
}

func TestRecurringIncomeCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "bill", "add", "-name", "Salary", "-amount", "3200", "-due", "2027-01-01",
		"-account", "Cash", "-category", "Salary", "-in", "-freq", "monthly")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "recurring income", "Salary", "$3,200.00")

	out, err = run(t, "bill", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Salary", "$3,200.00", "in")

	out, err = run(t, "recurring", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Salary")

	out, err = run(t, "bill", "pay", "1", "-date", "2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Paid", "Salary", "next due 2027-02-01")

	out, err = run(t, "list", "-direction", "in")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Salary", "3,200.00")

	out, err = run(t, "bill", "edit", "1", "-name", "Paycheck")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Paycheck", "in")

	out, err = run(t, "bill", "edit", "1", "-out")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "out")
	out, err = run(t, "bill", "edit", "1", "-in")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "in")

	_, err = run(t, "bill", "add", "-name", "X", "-amount", "1", "-account", "Cash", "-in", "-out")
	wantErr(t, err, "cannot be used together")
	_, err = run(t, "bill", "edit", "1", "-in", "-out")
	wantErr(t, err, "cannot be used together")

	// Forecast nets recurring income against bills. Deactivate the monthly
	// salary first so its next occurrence cannot fall inside the 30-day window
	// depending on the calendar date the tests run.
	if _, err := run(t, "bill", "toggle", "1"); err != nil {
		t.Fatal(err)
	}
	today := time.Now().Format("2006-01-02")
	if _, err := run(t, "bill", "add", "-name", "Bonus", "-amount", "1000", "-due", today, "-account", "Cash", "-in"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "bill", "add", "-name", "Rent", "-amount", "300", "-due", today, "-account", "Cash"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "forecast", "-days", "30")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Income next 30 days", "$1,000.00", "Bills next 30 days", "$300.00", "Projected balance", "$3,900.00")
}

func TestSplitCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "add", "-amount", "45", "-desc", "Weekly shop", "-account", "Cash",
		"-split", "Groceries:30, Dining:15", "-date", "2027-01-15")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added transaction #1")

	out, err = run(t, "list", "-month", "2027-01", "-search", "Weekly shop")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Split:", "Groceries", "Dining", "-$45.00")

	out, err = run(t, "list", "-month", "2027-01", "-category", "Dining")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Weekly shop")

	if _, err := run(t, "budget", "set", "-category", "Groceries", "-amount", "100"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "budget", "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Groceries", "$100.00", "$30.00", "$70.00")

	out, err = run(t, "report", "-month", "2027-01", "-trend", "0")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Groceries", "Dining", "$30.00", "$15.00")

	// Edit replaces the split legs.
	out, err = run(t, "edit", "1", "-split", "Groceries:20, Dining:25")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Updated transaction #1", "-$45.00")

	_, err = run(t, "edit", "1", "-amount", "50")
	wantErr(t, err, "add up to")

	// Editing to a plain category clears the splits.
	if _, err := run(t, "edit", "1", "-category", "Groceries"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Weekly shop", "Groceries")
	if strings.Contains(out, "Split:") {
		t.Errorf("transaction should no longer be split:\n%s", out)
	}

	_, err = run(t, "add", "-amount", "45", "-account", "Cash", "-category", "Groceries",
		"-split", "Groceries:20, Dining:25")
	wantErr(t, err, "either -category or -split")
	_, err = run(t, "add", "-amount", "45", "-account", "Cash", "-split", "Groceries:99, Dining:1")
	wantErr(t, err, "add up to")
	_, err = run(t, "add", "-amount", "45", "-account", "Cash", "-split", "Groceries:10")
	wantErr(t, err, "at least two")
	_, err = run(t, "add", "-amount", "45", "-account", "Cash", "-split", "Groceries:30, Missing:15")
	wantErr(t, err, "unknown category")
	_, err = run(t, "edit", "1", "-category", "Groceries", "-split", "Groceries:20, Dining:25")
	wantErr(t, err, "either -category or -split")
}

func TestBudgetPeriodAndRolloverCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "budget", "set", "-category", "Groceries", "-amount", "100",
		"-period", "quarterly", "-rollover")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Budget for Groceries set to $100.00/quarter with rollover")

	if _, err := run(t, "add", "-amount", "20", "-desc", "Jan shop", "-account", "Cash",
		"-category", "Groceries", "-date", "2027-01-10"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "add", "-amount", "30", "-desc", "Feb shop", "-account", "Cash",
		"-category", "Groceries", "-date", "2027-02-10"); err != nil {
		t.Fatal(err)
	}

	out, err = run(t, "budget", "list", "-month", "2027-05")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Budgets for May 2027", "Groceries", "quarterly", "$100.00", "$50.00", "$150.00")

	out, err = run(t, "budget", "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Groceries", "quarterly", "$50.00")

	// Changing the amount without flags preserves period and rollover.
	out, err = run(t, "budget", "set", "-category", "Groceries", "-amount", "200")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Budget for Groceries set to $200.00/quarter with rollover")

	_, err = run(t, "budget", "set", "-category", "Groceries", "-amount", "1", "-period", "weekly")
	wantErr(t, err, "period must be one of")
}

func TestTagCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "tag", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No tags")

	out, err = run(t, "tag", "add", "-name", "work")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Added tag "work"`)
	_, err = run(t, "tag", "add", "-name", "WORK")
	wantErr(t, err, "already exists")
	_, err = run(t, "tag", "add")
	wantErr(t, err, "-name is required")

	if _, err := run(t, "add", "-amount", "12.50", "-desc", "Coffee", "-account", "Cash",
		"-category", "Dining", "-date", "2027-01-15", "-tags", "work, trip"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "tag", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "work", "trip")

	out, err = run(t, "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "TAGS", "trip,work")

	out, err = run(t, "list", "-month", "2027-01", "-tag", "work")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Coffee")
	out, err = run(t, "list", "-month", "2027-01", "-tag", "work,trip")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Coffee")
	out, err = run(t, "list", "-month", "2027-01", "-search", "tag:work")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Coffee")
	out, err = run(t, "list", "-tag", "work", "-tag", "missing")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No transactions.")

	if _, err := run(t, "edit", "1", "-tags", "work"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "list", "-month", "2027-01", "-tag", "trip")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No transactions.")
	if _, err := run(t, "edit", "1", "-tags", ""); err != nil {
		t.Fatal(err)
	}

	out, err = run(t, "tag", "rm", "work")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Deleted tag "work"`)
	_, err = run(t, "tag", "rm", "work")
	wantErr(t, err, "no tag named")
	_, err = run(t, "tag", "rm", "999")
	wantErr(t, err, "no tag with id")
	_, err = run(t, "tag", "rm")
	wantErr(t, err, "required")
	_, err = run(t, "tag", "bogus")
	wantErr(t, err, "unknown tag subcommand")
}

func TestSavedFilterCommands(t *testing.T) {
	initCLI(t)

	if _, err := run(t, "add", "-amount", "12.50", "-desc", "Coffee", "-account", "Cash",
		"-category", "Dining", "-date", "2027-01-15", "-tags", "work"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "add", "-amount", "20", "-desc", "Bus", "-account", "Cash",
		"-category", "Dining", "-date", "2027-01-16", "-tags", "trip"); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "filter", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No saved filters")

	out, err = run(t, "filter", "save", "-name", "Coffee", "-month", "2027-01", "-search", "coffee", "-tag", "work")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Saved filter "Coffee"`, "month=2027-01 tags=work search=coffee")

	out, err = run(t, "filter", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Coffee", "month=2027-01")

	out, err = run(t, "filter", "apply", "Coffee")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Applied filter "Coffee"`, "Coffee", "1 transaction(s)")

	out, err = run(t, "filter", "apply", "1")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Applied filter "Coffee"`, "1 transaction(s)")

	// Saving with a different case updates in place.
	out, err = run(t, "filter", "save", "-name", "coffee", "-month", "2027-01", "-search", "bus")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "(#1)", "search=bus")
	out, err = run(t, "filter", "apply", "Coffee")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Bus", "1 transaction(s)")

	out, err = run(t, "filter", "rm", "Coffee")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Deleted filter "Coffee"`)
	_, err = run(t, "filter", "apply", "Coffee")
	wantErr(t, err, "no saved filter named")
	_, err = run(t, "filter", "apply", "1")
	wantErr(t, err, "no saved filter with id")
	_, err = run(t, "filter", "rm", "Coffee")
	wantErr(t, err, "no saved filter named")
	_, err = run(t, "filter", "apply")
	wantErr(t, err, "required")
	_, err = run(t, "filter", "rm")
	wantErr(t, err, "required")
	_, err = run(t, "filter", "save", "-search", "x")
	wantErr(t, err, "-name is required")
	_, err = run(t, "filter", "save", "-name", "x", "-account", "Missing")
	wantErr(t, err, "unknown account")
	_, err = run(t, "filter", "save", "-name", "x", "-month", "bad")
	wantErr(t, err, "invalid month")
	_, err = run(t, "filter", "save", "-name", "x", "-direction", "sideways")
	wantErr(t, err, "direction must be")
	_, err = run(t, "filter", "save", "-name", "x", "-sort", "bogus")
	wantErr(t, err, "sort must be")
	_, err = run(t, "filter", "save", "-name", "x", "-from", "bad")
	wantErr(t, err, "invalid from date")
	_, err = run(t, "filter", "bogus")
	wantErr(t, err, "unknown filter subcommand")
}

func TestAssetLiabilityCommands(t *testing.T) {
	initCLI(t)

	if _, err := run(t, "account", "add", "-name", "Checking", "-type", "checking", "-balance", "1000"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "account", "add", "-name", "Card", "-type", "credit", "-balance", "500")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added account", "Card", "$500.00")

	out, err = run(t, "account", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Card", "credit", "$500.00", "Assets:", "Liabilities:", "Total:")

	// A credit charge increases the amount owed and lowers net worth.
	if _, err := run(t, "add", "-amount", "100", "-desc", "Groceries", "-account", "Card",
		"-category", "Groceries", "-date", "2027-01-15"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "account", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Card", "credit", "$600.00", "Assets: $1,000.00", "Liabilities: $600.00", "$400.00")

	out, err = run(t, "report", "-month", "2027-01", "-trend", "0")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Assets", "$1,000.00", "Liabilities", "$600.00", "Net worth", "$400.00")

	// Paying the card from checking keeps net worth unchanged.
	if _, err := run(t, "transfer", "-from", "Checking", "-to", "Card", "-amount", "200",
		"-date", "2027-01-16"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "account", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Assets: $800.00", "Liabilities: $400.00", "$400.00")

	// Exclude an account from net worth.
	out, err = run(t, "account", "edit", "Card", "-include=false")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "excluded from net worth")
	out, err = run(t, "account", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "credit (excluded)", "Assets: $800.00", "Liabilities: $0.00", "$800.00")

	_, err = run(t, "account", "add", "-name", "Bad", "-type", "wallet")
	wantErr(t, err, "account type must be one of")
	_, err = run(t, "account", "edit", "Card", "-type", "wallet")
	wantErr(t, err, "account type must be one of")
}

func TestMultiCurrencyCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "account", "add", "-name", "Euro", "-type", "checking", "-balance", "100", "-currency", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Euro", "€100.00")

	out, err = run(t, "fx", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No exchange rates")

	// Doctor flags the missing rate for the foreign account.
	out, err = run(t, "doctor")
	wantErr(t, err, "missing exchange rates")
	wantContains(t, out, "rates", "missing EUR→USD")

	// Validation errors.
	_, err = run(t, "fx", "set", "-base", "EUR", "-quote", "USD")
	wantErr(t, err, "required")
	_, err = run(t, "fx", "set", "-base", "EUR", "-quote", "USD", "-rate", "nope")
	wantErr(t, err, "invalid rate")
	_, err = run(t, "fx", "set", "-base", "EUR", "-quote", "EUR", "-rate", "1")
	wantErr(t, err, "must differ")
	_, err = run(t, "fx", "set", "-base", "EUR", "-quote", "XYZ", "-rate", "1")
	wantErr(t, err, "unknown currency")
	_, err = run(t, "fx", "set", "-base", "EUR", "-quote", "USD", "-rate", "1", "-date", "bad")
	wantErr(t, err, "invalid date")

	out, err = run(t, "fx", "set", "-base", "EUR", "-quote", "USD", "-rate", "1.1", "-date", "2000-01-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Set FX rate: 1 EUR = 1.1 USD on 2000-01-01")

	out, err = run(t, "fx", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "EUR", "USD", "1.1", "2000-01-01")

	out, err = run(t, "doctor")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "rates      ok")

	// Account list shows native balances and converted net worth.
	out, err = run(t, "account", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "CURRENCY", "EUR", "€100.00", "Assets: $110.00", "Liabilities: $0.00", "Total: $110.00 (net worth)")

	// Transactions show their account's currency; reports/budgets convert.
	if _, err := run(t, "add", "-amount", "10", "-desc", "US lunch", "-account", "Cash",
		"-category", "Groceries", "-date", "2027-01-10"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "add", "-amount", "10", "-desc", "EU lunch", "-account", "Euro",
		"-category", "Groceries", "-date", "2027-01-12")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "-€10.00")

	out, err = run(t, "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "-$10.00", "-€10.00")

	out, err = run(t, "report", "-month", "2027-01", "-trend", "0")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Expenses   $21.00", "Assets", "Liabilities", "Net worth")

	if _, err := run(t, "budget", "set", "-category", "Groceries", "-amount", "100"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "budget", "list", "-month", "2027-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Groceries", "$100.00", "$21.00", "$79.00")

	// Changing the display currency converts via the inverse rate.
	out, err = run(t, "config", "set", "currency", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "currency = EUR")
	out, err = run(t, "account", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "€90.00", "-$10.00", "Assets: €80.91", "Total: €80.91 (net worth)")

	out, err = run(t, "fx", "rm", "-base", "EUR", "-quote", "USD", "-date", "2000-01-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Deleted FX rate EUR→USD on 2000-01-01")
	_, err = run(t, "fx", "rm", "-base", "EUR", "-quote", "USD", "-date", "2000-01-01")
	wantErr(t, err, "no rate for")
	_, err = run(t, "fx", "rm", "-base", "EUR")
	wantErr(t, err, "required")
	_, err = run(t, "fx", "bogus")
	wantErr(t, err, "unknown fx subcommand")
	_, err = run(t, "account", "add", "-name", "Bad", "-currency", "XYZ")
	wantErr(t, err, "unknown currency")
}

func TestFriendsAndSplitsCommands(t *testing.T) {
	initCLI(t)

	out, err := run(t, "friend", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "No friends yet")

	out, err = run(t, "friend", "add", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Added friend "Alice" (#1)`)
	_, err = run(t, "friend", "add", "alice")
	wantErr(t, err, "already exists")
	_, err = run(t, "friend", "add")
	wantErr(t, err, "name is required")

	// Splits are attached to an existing outgoing transaction.
	out, err = run(t, "add", "-amount", "36", "-desc", "Pizza", "-account", "Cash", "-date", "2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added transaction #1")
	out, err = run(t, "split", "add", "-tx", "1", "-with", "Alice,Bob")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, `Added split #1 on transaction #1 "Pizza" $36.00:`,
		"Me $12.00", "Alice $12.00", "Bob $12.00")

	out, err = run(t, "friend", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Alice", "Bob", "+$12.00", "owes you",
		"Owed to you: $24.00 · You owe: $0.00 · Net: +$24.00")

	out, err = run(t, "split", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "ID", "TX", "DATE", "DESCRIPTION", "AMOUNT", "PAID BY", "SHARES",
		"#1", "Pizza", "$36.00", "Me $12.00, Alice $12.00, Bob $12.00")

	out, err = run(t, "split", "show", "1")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Split #1: Pizza", "Transaction #1", "Date    ", "Amount  $36.00",
		"Paid by Me", "Shares", "Me           $12.00", "Alice        $12.00", "Bob          $12.00")

	// Rounding remainder goes to Me first; -no-me pays for friends only;
	// custom shares must add up to the transaction amount.
	for _, spec := range []struct{ amount, desc string }{
		{"10", "Coffee"}, {"18", "Snacks"}, {"50", "Dinner"},
	} {
		if _, err := run(t, "add", "-amount", spec.amount, "-desc", spec.desc, "-account", "Cash", "-date", "2027-01-02"); err != nil {
			t.Fatal(err)
		}
	}
	out, err = run(t, "split", "add", "-tx", "2", "-with", "Alice,Bob")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Me $3.34, Alice $3.33, Bob $3.33")
	out, err = run(t, "split", "add", "-tx", "3", "-with", "Alice,Bob", "-no-me")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Alice $9.00, Bob $9.00")
	out, err = run(t, "split", "add", "-tx", "4", "-shares", "Me=20,Alice=30")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Me $20.00, Alice $30.00")

	out, err = run(t, "friend", "list")
	if err != nil {
		t.Fatal(err)
	}
	// Alice: 12 + 3.33 + 9 + 30 = 54.33; Bob: 12 + 3.33 + 9 = 24.33.
	wantContains(t, out, "+$54.33", "+$24.33",
		"Owed to you: $78.66 · You owe: $0.00 · Net: +$78.66")

	out, err = run(t, "friend", "show", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Alice owes you $54.33", "DATE", "TYPE", "DESCRIPTION", "CHANGE",
		"split", "Pizza", "+$12.00", "Dinner", "+$30.00")

	// Lending and borrowing.
	out, err = run(t, "lend", "Alice", "-amount", "50", "-desc", "Concert")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Lent $50.00 to Alice (#1)")
	out, err = run(t, "borrow", "Bob", "-amount", "30", "-desc", "Fuel")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Borrowed $30.00 from Bob (#2)")

	out, err = run(t, "friend", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "+$104.33", "-$5.67", "owes you", "you owe",
		"Owed to you: $104.33 · You owe: $5.67 · Net: +$98.66")

	out, err = run(t, "friend", "show", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Alice owes you $104.33", "lent", "Concert", "+$50.00")

	// Settle auto-chooses direction and adds an account transaction.
	out, err = run(t, "settle", "Alice", "-amount", "40", "-desc", "Payback")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Recorded payment from Alice: $40.00", "transaction #", "in Cash")
	out, err = run(t, "settle", "Bob", "-amount", "5.67")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Recorded payment to Bob: $5.67", "transaction #", "in Cash")
	_, err = run(t, "settle", "Bob", "-amount", "5")
	wantErr(t, err, "no outstanding balance")
	out, err = run(t, "settle", "Bob", "-amount", "5", "-direction", "in", "-account", "Cash")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Recorded payment from Bob: $5.00")

	// Verify the settlement transactions landed in the account ledger.
	s := openTestStore(t)
	txs, err := s.Transactions(store.TransactionFilter{Search: "Payback"})
	if err != nil || len(txs) != 1 || txs[0].Direction != "in" || txs[0].Amount != 40_00 ||
		txs[0].AccountName != "Cash" || txs[0].Description != "Payback" {
		t.Errorf("Payback transaction = %+v (err=%v)", txs, err)
	}
	txs, err = s.Transactions(store.TransactionFilter{Search: "Settlement to Bob"})
	if err != nil || len(txs) != 1 || txs[0].Direction != "out" || txs[0].Amount != 5_67 {
		t.Errorf("settlement to Bob transaction = %+v (err=%v)", txs, err)
	}

	out, err = run(t, "friend", "show", "Bob")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "you owe Bob $5.00", "borrowed", "-$30.00",
		"you paid", "+$5.67", "they paid", "-$5.00")
	out, err = run(t, "friend", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Alice", "+$64.33", "Bob", "-$5.00", "you owe",
		"Owed to you: $64.33 · You owe: $5.00 · Net: +$59.33")

	// Explicit "out" settles Bob back to zero.
	out, err = run(t, "settle", "Bob", "-amount", "5", "-direction", "out", "-desc", "Paid")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Recorded payment to Bob: $5.00")
	out, err = run(t, "friend", "list")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Bob", "$0.00", "settled",
		"Owed to you: $64.33 · You owe: $0.00 · Net: +$64.33")

	// A split transaction cannot be edited in its amount; settlement
	// transactions cannot be edited at all.
	_, err = run(t, "edit", "1", "-amount", "40")
	wantErr(t, err, "split with friends")
	_, err = run(t, "edit", "1", "-desc", "Team pizza", "-date", "2027-01-03")
	if err != nil {
		t.Fatal(err)
	}
	tx1, err := openTestStore(t).TransactionByID(1)
	if err != nil {
		t.Fatal(err)
	}
	if tx1.Description != "Team pizza" || tx1.Date != "2027-01-03" {
		t.Errorf("edited transaction = %+v", tx1)
	}
	var settlementTx int64
	if err := openTestStore(t).DB.QueryRow(`SELECT transaction_id FROM person_ledger WHERE kind = 'repay_in' AND description = 'Payback'`).Scan(&settlementTx); err != nil {
		t.Fatal(err)
	}
	_, err = run(t, "edit", strconv.FormatInt(settlementTx, 10), "-desc", "Nope")
	wantErr(t, err, "friend settlement")

	// Validation and removal.
	_, err = run(t, "split", "add", "-with", "Alice")
	wantErr(t, err, "-tx transaction id is required")
	_, err = run(t, "split", "add", "-tx", "abc", "-with", "Alice")
	wantErr(t, err, "invalid transaction id")
	_, err = run(t, "split", "add", "Pizza", "-tx", "1", "-with", "Alice")
	wantErr(t, err, "attached to a transaction")
	_, err = run(t, "split", "add", "-tx", "1", "-with", "Alice")
	wantErr(t, err, "already split")
	_, err = run(t, "split", "add", "-tx", "999", "-with", "Alice")
	wantErr(t, err, "transaction #999 not found")
	_, err = run(t, "split", "add", "-tx", "1")
	wantErr(t, err, "-with names")
	_, err = run(t, "split", "add", "-tx", "1", "-with", "Alice", "-shares", "Alice=36")
	wantErr(t, err, "not both")
	// Incoming transactions cannot be split.
	out, err = run(t, "add", "-amount", "5", "-desc", "Refund", "-account", "Cash", "-in", "-date", "2027-01-02")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Added transaction #")
	refundTxs, err := openTestStore(t).Transactions(store.TransactionFilter{Search: "Refund"})
	if err != nil || len(refundTxs) != 1 {
		t.Fatalf("Refund tx = %+v, %v", refundTxs, err)
	}
	_, err = run(t, "split", "add", "-tx", strconv.FormatInt(refundTxs[0].ID, 10), "-with", "Alice")
	wantErr(t, err, "only outgoing")
	// Too few participants and shares that do not add up.
	if _, err := run(t, "add", "-amount", "10", "-desc", "Snack", "-account", "Cash", "-date", "2027-01-02"); err != nil {
		t.Fatal(err)
	}
	snackTxs, err := openTestStore(t).Transactions(store.TransactionFilter{Search: "Snack"})
	if err != nil {
		t.Fatalf("Snack tx = %+v, %v", snackTxs, err)
	}
	var snackTxID int64
	for _, tx := range snackTxs {
		if tx.Description == "Snack" {
			snackTxID = tx.ID
		}
	}
	if snackTxID == 0 {
		t.Fatalf("Snack tx not found in %+v", snackTxs)
	}
	snackID := strconv.FormatInt(snackTxID, 10)
	_, err = run(t, "split", "add", "-tx", snackID, "-with", "Alice", "-no-me")
	wantErr(t, err, "at least two participants")
	_, err = run(t, "split", "add", "-tx", snackID, "-shares", "Me=5,Alice=4")
	wantErr(t, err, "add up to 9.00 but the expense is 10.00")
	_, err = run(t, "split", "rm", "2")
	if err != nil {
		t.Fatal(err)
	}
	_, err = run(t, "split", "rm", "2")
	wantErr(t, err, "no split with id 2")
	_, err = run(t, "split", "rm", "abc")
	wantErr(t, err, "invalid split id")
	_, err = run(t, "split", "show", "999")
	wantErr(t, err, "no split with id 999")
	_, err = run(t, "split", "show")
	wantErr(t, err, "split id is required")
	_, err = run(t, "split", "bogus")
	wantErr(t, err, "unknown split subcommand")

	_, err = run(t, "friend", "rm", "Alice")
	wantErr(t, err, "recorded splits or loans")
	_, err = run(t, "friend", "show", "Nobody")
	wantErr(t, err, "no friend named")
	_, err = run(t, "friend", "show")
	wantErr(t, err, "name is required")
	_, err = run(t, "friend", "rm")
	wantErr(t, err, "name is required")
	_, err = run(t, "friend", "bogus")
	wantErr(t, err, "unknown friend subcommand")
	if _, err := run(t, "friend", "add", "Temp"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "friend", "rm", "Temp")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Deleted friend Temp")

	_, err = run(t, "lend")
	wantErr(t, err, "friend name is required")
	_, err = run(t, "lend", "Alice")
	wantErr(t, err, "-amount is required")
	_, err = run(t, "lend", "Alice", "-amount", "bad")
	wantErr(t, err, "invalid amount")
	_, err = run(t, "lend", "Alice", "-amount", "10", "-date", "bad")
	wantErr(t, err, "invalid date")
	_, err = run(t, "settle")
	wantErr(t, err, "friend name is required")
	_, err = run(t, "settle", "Alice")
	wantErr(t, err, "-amount is required")
	_, err = run(t, "settle", "Nobody", "-amount", "5")
	wantErr(t, err, "no friend named")
	_, err = run(t, "settle", "Alice", "-amount", "5", "-direction", "sideways")
	wantErr(t, err, "direction")
	_, err = run(t, "settle", "Alice", "-amount", "5", "-account", "Missing")
	wantErr(t, err, "no account named")
}

func TestCalcCommand(t *testing.T) {
	cases := map[string]string{
		"1200/3":     "400",
		"1200 + 18%": "1416",
		"(1+2)*3":    "9",
		"100/3":      "33.333333",
		"X = 1200/4": "300",
		"$1,200/4":   "300",
	}
	for expr, want := range cases {
		out, err := run(t, append([]string{"calc"}, strings.Fields(expr)...)...)
		if err != nil {
			t.Errorf("calc %q: %v", expr, err)
			continue
		}
		if strings.TrimSpace(out) != want {
			t.Errorf("calc %q = %q, want %q", expr, strings.TrimSpace(out), want)
		}
	}
	out, err := run(t, "calc", "1200 + 18%")
	if err != nil || strings.TrimSpace(out) != "1416" {
		t.Errorf("calc quoted = %q, %v", strings.TrimSpace(out), err)
	}
	if _, err := run(t, "calc"); err == nil {
		t.Error("calc without expression should fail")
	}
	if _, err := run(t, "calc", "1/0"); err == nil {
		t.Error("division by zero should fail")
	}
	if _, err := run(t, "calc", "1+"); err == nil {
		t.Error("invalid expression should fail")
	}
}
