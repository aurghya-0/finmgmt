package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/pdfreport"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func cmdInit() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	path, err := config.DBPath()
	if err != nil {
		return err
	}
	accounts, _ := s.Accounts()
	categories, _ := s.Categories()
	fmt.Printf("Database ready at %s\n", path)
	fmt.Printf("  %d account(s), %d categories, currency %s\n", len(accounts), len(categories), s.Currency())
	return nil
}

// ---------- accounts ----------

func cmdAccount(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return accountList()
	}
	switch args[0] {
	case "add":
		return accountAdd(args[1:])
	case "edit":
		return accountEdit(args[1:])
	case "rm", "remove", "delete":
		return accountRm(args[1:])
	default:
		return fmt.Errorf("unknown account subcommand %q (use add, list, edit or rm)", args[0])
	}
}

func accountAdd(args []string) error {
	fs := newFS("account add")
	name := fs.String("name", "", "account name")
	kind := fs.String("type", "checking", "checking, savings, cash, credit, loan, investment or asset")
	balance := fs.String("balance", "0", "opening balance (amount owed for credit/loan)")
	include := fs.Bool("include", true, "include this account in net-worth totals")
	currency := fs.String("currency", "", "ISO currency code (default: display currency)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("account add: -name is required")
	}
	opening, err := money.Parse(*balance)
	if err != nil {
		return fmt.Errorf("balance: %w", err)
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := s.AddAccountFull(*name, *kind, opening, *include, *currency)
	if err != nil {
		return err
	}
	acc, err := s.AccountByName(*name)
	if err != nil {
		return err
	}
	fmt.Printf("Added account %q (#%d) with opening balance %s\n", *name, id,
		money.Format(opening, money.Symbol(acc.Currency)))
	return nil
}

func accountList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	balances, err := s.AccountBalances()
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(balances))
	for _, a := range balances {
		typ := a.Kind
		if !a.IncludeInNetWorth {
			typ += " (excluded)"
		}
		cur := a.Currency
		sym := s.CurrencySymbol()
		if cur != "" {
			sym = money.Symbol(cur)
		}
		rows = append(rows, []string{
			strconv.FormatInt(a.ID, 10), a.Name, typ, orDash(cur), money.Format(a.Balance, sym),
		})
	}
	printTable([]string{"ID", "NAME", "TYPE", "CURRENCY", "BALANCE"}, rows)
	assets, liabilities, err := s.NetWorthTotals()
	if err != nil {
		return err
	}
	fmt.Printf("\nAssets: %s · Liabilities: %s\n",
		money.Format(assets, s.CurrencySymbol()), money.Format(liabilities, s.CurrencySymbol()))
	fmt.Printf("Total: %s (net worth)\n", money.Format(assets-liabilities, s.CurrencySymbol()))
	return nil
}

func accountRm(args []string) error {
	if len(args) == 0 {
		return errors.New("account rm: name or id is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	acc, err := findAccount(s, args[0])
	if err != nil {
		return err
	}
	if err := s.DeleteAccount(acc.ID); err != nil {
		return err
	}
	fmt.Printf("Deleted account %q\n", acc.Name)
	return nil
}

// ---------- categories ----------

func cmdCategory(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return categoryList()
	}
	switch args[0] {
	case "add":
		return categoryAdd(args[1:])
	case "rm", "remove", "delete":
		return categoryRm(args[1:])
	default:
		return fmt.Errorf("unknown category subcommand %q (use add, list or rm)", args[0])
	}
}

func categoryAdd(args []string) error {
	fs := newFS("category add")
	name := fs.String("name", "", "category name")
	kind := fs.String("kind", "expense", "expense or income")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("category add: -name is required")
	}
	if *kind != "expense" && *kind != "income" {
		return fmt.Errorf("kind must be expense or income")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := s.AddCategory(*name, *kind)
	if err != nil {
		return err
	}
	fmt.Printf("Added %s category %q (#%d)\n", *kind, *name, id)
	return nil
}

func categoryList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	cats, err := s.Categories()
	if err != nil {
		return err
	}
	rows := make([][]string, 0, len(cats))
	for _, c := range cats {
		rows = append(rows, []string{strconv.FormatInt(c.ID, 10), c.Name, c.Kind})
	}
	printTable([]string{"ID", "NAME", "KIND"}, rows)
	return nil
}

func categoryRm(args []string) error {
	if len(args) == 0 {
		return errors.New("category rm: name or id is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	cat, err := findCategory(s, args[0])
	if err != nil {
		return err
	}
	if err := s.DeleteCategory(cat.ID); err != nil {
		return err
	}
	fmt.Printf("Deleted category %q\n", cat.Name)
	return nil
}

// ---------- transactions ----------

func cmdAdd(args []string) error {
	fs := newFS("add")
	amount := fs.String("amount", "", "amount, e.g. 12.50")
	desc := fs.String("desc", "", "description")
	account := fs.String("account", "", "account name")
	category := fs.String("category", "", "category name")
	date := fs.String("date", "", "date (YYYY-MM-DD), default today")
	in := fs.Bool("in", false, "money received instead of spent")
	notes := fs.String("notes", "", "notes")
	split := fs.String("split", "", `split legs as "Category:Amount, Category:Amount"`)
	tags := fs.String("tags", "", "comma-separated tags")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *amount == "" {
		return errors.New("add: -amount is required")
	}
	if *split != "" && *category != "" {
		return errors.New("add: use either -category or -split, not both")
	}
	if *account == "" {
		return errors.New("add: -account is required")
	}
	cents, err := money.Parse(*amount)
	if err != nil {
		return err
	}
	if cents <= 0 {
		return errors.New("amount must be greater than zero")
	}
	when, err := normDate(*date)
	if err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	acc, err := findAccount(s, *account)
	if err != nil {
		return err
	}
	var catID *int64
	if *category != "" {
		cat, err := findCategory(s, *category)
		if err != nil {
			return err
		}
		catID = &cat.ID
	}
	var splits []model.Split
	if *split != "" {
		splits, err = s.ParseSplitSpec(*split)
		if err != nil {
			return err
		}
	}
	dir := "out"
	if *in {
		dir = "in"
	}
	id, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: catID, Amount: cents, Direction: dir,
		Description: *desc, Date: when, Notes: *notes, Splits: splits, Tags: splitCSV(*tags),
	})
	if err != nil {
		return err
	}
	fmt.Printf("Added transaction #%d: %s %s (%s)\n", id, money.Signed(cents, dir, money.Symbol(acc.Currency)), *desc, when)
	return nil
}

func cmdList(args []string) error {
	fs := newFS("list")
	month := fs.String("month", "", "month (YYYY-MM)")
	account := fs.String("account", "", "account name")
	category := fs.String("category", "", "category name")
	search := fs.String("search", "", "text to match in description, notes, account or category")
	direction := fs.String("direction", "", "in or out")
	from := fs.String("from", "", "first date (YYYY-MM-DD)")
	to := fs.String("to", "", "last date (YYYY-MM-DD)")
	sortBy := fs.String("sort", "date", "date, amount, account or category")
	limit := fs.Int("limit", 20, "maximum rows (0 = all)")
	var tagFlags stringList
	fs.Var(&tagFlags, "tag", "require tag (repeatable or comma-separated)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	filter := store.TransactionFilter{Limit: *limit, Search: *search, Sort: *sortBy, Tags: []string(tagFlags)}
	if *month != "" {
		m, err := normMonth(*month)
		if err != nil {
			return err
		}
		filter.Month = m
	}
	if *account != "" {
		acc, err := findAccount(s, *account)
		if err != nil {
			return err
		}
		filter.AccountID = acc.ID
	}
	if *category != "" {
		cat, err := findCategory(s, *category)
		if err != nil {
			return err
		}
		filter.CategoryID = cat.ID
	}
	if *direction != "" {
		if *direction != "in" && *direction != "out" {
			return errors.New("direction must be in or out")
		}
		filter.Direction = *direction
	}
	if *from != "" {
		d, err := normDate(*from)
		if err != nil {
			return err
		}
		filter.StartDate = d
	}
	if *to != "" {
		d, err := normDate(*to)
		if err != nil {
			return err
		}
		filter.EndDate = d
	}
	txs, err := s.Transactions(filter)
	if err != nil {
		return err
	}
	return printTransactions(s, txs)
}

// printTransactions renders a transaction table and its in/out totals.
func printTransactions(s *store.Store, txs []model.Transaction) error {
	if len(txs) == 0 {
		fmt.Println("No transactions.")
		return nil
	}
	rows := make([][]string, 0, len(txs))
	var in, out int64
	for _, t := range txs {
		sym := s.CurrencySymbol()
		if t.Currency != "" {
			sym = money.Symbol(t.Currency)
		}
		rows = append(rows, []string{
			strconv.FormatInt(t.ID, 10), t.Date, t.AccountName,
			orDash(t.CategoryName), orDash(t.Description), orDash(strings.Join(t.Tags, ",")),
			money.Signed(t.Amount, t.Direction, sym),
		})
		if t.Direction == "in" {
			if t.TransferGroup == "" {
				in += t.Amount
			}
		} else {
			if t.TransferGroup == "" {
				out += t.Amount
			}
		}
	}
	printTable([]string{"ID", "DATE", "ACCOUNT", "CATEGORY", "DESCRIPTION", "TAGS", "AMOUNT"}, rows)
	fmt.Printf("\n%d transaction(s) · in %s · out %s · net %s\n", len(txs),
		money.Format(in, s.CurrencySymbol()), money.Format(out, s.CurrencySymbol()),
		signedMoney(in-out, s.CurrencySymbol()))
	return nil
}

func cmdDelete(args []string) error {
	if len(args) == 0 {
		return errors.New("rm: transaction id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid id %q", args[0])
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.DeleteTransaction(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no transaction with id %d", id)
		}
		return err
	}
	fmt.Printf("Deleted transaction #%d\n", id)
	return nil
}

// ---------- reports ----------

func cmdReport(args []string) error {
	fs := newFS("report")
	monthFlag := fs.String("month", "", "month (YYYY-MM), default this month")
	yearFlag := fs.String("year", "", "whole year (YYYY)")
	fromFlag := fs.String("from", "", "first month of a range (YYYY-MM)")
	toFlag := fs.String("to", "", "last month of a range (YYYY-MM)")
	trendN := fs.Int("trend", 6, "months of trend history (0 = off)")
	pdfOut := fs.String("pdf", "", "write a PDF report to this file (month or year report)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pdfOut != "" && (*fromFlag != "" || *toFlag != "") {
		return errors.New("report: -pdf supports -month or -year, not -from/-to")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	sym := s.CurrencySymbol()

	switch {
	case *yearFlag != "":
		if _, err := time.Parse("2006", *yearFlag); err != nil {
			return fmt.Errorf("invalid year %q (use YYYY)", *yearFlag)
		}
		if *pdfOut != "" {
			if err := pdfreport.WriteYear(s, *yearFlag, *pdfOut); err != nil {
				return err
			}
			fmt.Printf("Wrote PDF report for %s to %s\n", *yearFlag, *pdfOut)
			return nil
		}
		return reportRange(s, *yearFlag+"-01", *yearFlag+"-12", sym)
	case *fromFlag != "" || *toFlag != "":
		from, err := normMonth(*fromFlag)
		if err != nil {
			return err
		}
		to, err := normMonth(*toFlag)
		if err != nil {
			return err
		}
		if from > to {
			return fmt.Errorf("from month %s is after to month %s", from, to)
		}
		return reportRange(s, from, to, sym)
	default:
		month, err := normMonth(*monthFlag)
		if err != nil {
			return err
		}
		if *pdfOut != "" {
			if err := pdfreport.Write(s, month, *pdfOut); err != nil {
				return err
			}
			fmt.Printf("Wrote PDF report for %s to %s\n", monthName(month), *pdfOut)
			return nil
		}
		return reportMonth(s, month, sym, *trendN)
	}
}

func printBars(items []model.CategoryTotal, sym string) {
	var max int64
	for _, it := range items {
		if it.Total > max {
			max = it.Total
		}
	}
	for _, it := range items {
		fmt.Printf("  %-16s %12s  %s\n", truncate(it.Category, 16), money.Format(it.Total, sym), bar(it.Total, max, 30))
	}
}

// ---------- bills ----------

func cmdBill(args []string) error {
	if len(args) == 0 {
		return billList(nil)
	}
	switch args[0] {
	case "add":
		return billAdd(args[1:])
	case "edit":
		return billEdit(args[1:])
	case "list", "ls":
		return billList(args[1:])
	case "pay":
		return billPay(args[1:])
	case "due":
		return billDue(args[1:])
	case "post-due":
		return billPostDue(args[1:])
	case "toggle":
		return billToggle(args[1:])
	default:
		return fmt.Errorf("unknown bill subcommand %q (use add, list, edit, pay, due, post-due or toggle)", args[0])
	}
}

func billAdd(args []string) error {
	fs := newFS("bill add")
	name := fs.String("name", "", "bill name")
	amount := fs.String("amount", "", "amount, e.g. 1200")
	due := fs.String("due", "", "next due date (YYYY-MM-DD), default today")
	freq := fs.String("freq", "monthly", "weekly, biweekly, monthly, quarterly or yearly")
	account := fs.String("account", "", "account name (defaults to the first account)")
	category := fs.String("category", "", "category name")
	notes := fs.String("notes", "", "notes")
	in := fs.Bool("in", false, "recurring income instead of an expense")
	out := fs.Bool("out", false, "recurring bill/expense (default)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in && *out {
		return errors.New("bill add: -in and -out cannot be used together")
	}
	direction := "out"
	if *in {
		direction = "in"
	}
	if *name == "" {
		return errors.New("bill add: -name is required")
	}
	if *amount == "" {
		return errors.New("bill add: -amount is required")
	}
	cents, err := money.Parse(*amount)
	if err != nil {
		return err
	}
	if cents <= 0 {
		return errors.New("amount must be greater than zero")
	}
	if !store.ValidFrequency(*freq) {
		return fmt.Errorf("frequency must be one of %v", store.ValidFrequencies)
	}
	when, err := normDate(*due)
	if err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()

	accName := *account
	if accName == "" {
		accName = s.DefaultAccountName()
		if accName == "" {
			return errors.New("no accounts yet: create one with finmgmt account add")
		}
	}
	acc, err := findAccount(s, accName)
	if err != nil {
		return err
	}
	var catID *int64
	if *category != "" {
		cat, err := findCategory(s, *category)
		if err != nil {
			return err
		}
		catID = &cat.ID
	}
	id, err := s.AddBill(model.NewBill{
		Name: *name, AccountID: acc.ID, CategoryID: catID, Amount: cents,
		Direction: direction, Frequency: *freq, NextDue: when, Notes: *notes,
	})
	if err != nil {
		return err
	}
	kind := "bill"
	if direction == "in" {
		kind = "recurring income"
	}
	fmt.Printf("Added %s %q (#%d): %s every %s, next due %s\n", kind, *name, id, money.Format(cents, s.CurrencySymbol()), *freq, when)
	return nil
}

func billList(args []string) error {
	fs := newFS("bill list")
	all := fs.Bool("all", false, "include inactive bills")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	bills, err := s.Bills(*all)
	if err != nil {
		return err
	}
	if len(bills) == 0 {
		fmt.Println("No bills. Add one with: finmgmt bill add -name Rent -amount 1200 -due 2027-01-01")
		return nil
	}
	today := time.Now().Format("2006-01-02")
	rows := make([][]string, 0, len(bills))
	for _, b := range bills {
		due := b.NextDue
		if b.NextDue < today {
			due += " (overdue)"
		}
		status := "active"
		if !b.Active {
			status = "inactive"
		}
		rows = append(rows, []string{
			strconv.FormatInt(b.ID, 10), due, b.Name,
			money.Format(b.Amount, s.CurrencySymbol()), b.Direction, b.Frequency, b.AccountName,
			orDash(b.CategoryName), status,
		})
	}
	printTable([]string{"ID", "DUE", "NAME", "AMOUNT", "DIR", "FREQ", "ACCOUNT", "CATEGORY", "STATUS"}, rows)
	return nil
}

func billPay(args []string) error {
	fs := newFS("bill pay")
	date := fs.String("date", "", "payment date (YYYY-MM-DD), default today")
	positional, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(positional) == 0 {
		return errors.New("bill pay: bill id is required")
	}
	id, err := strconv.ParseInt(positional[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid bill id %q", positional[0])
	}
	when, err := normDate(*date)
	if err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	b, err := s.BillByID(id)
	if err != nil {
		return fmt.Errorf("bill #%d not found", id)
	}
	txID, err := s.PayBill(id, when)
	if err != nil {
		return err
	}
	next, err := s.BillByID(id)
	if err != nil {
		return err
	}
	fmt.Printf("Paid %q (%s) on %s → transaction #%d, next due %s\n",
		b.Name, money.Format(b.Amount, s.CurrencySymbol()), when, txID, next.NextDue)
	return nil
}

func billDue(args []string) error {
	fs := newFS("bill due")
	days := fs.Int("days", 30, "look-ahead window in days")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	today := time.Now().Format("2006-01-02")
	bills, err := s.UpcomingBills(today, *days)
	if err != nil {
		return err
	}
	if len(bills) == 0 {
		fmt.Printf("No bills due in the next %d days.\n", *days)
		return nil
	}
	rows := make([][]string, 0, len(bills))
	for _, b := range bills {
		due := b.NextDue
		if b.NextDue < today {
			due += " (overdue)"
		}
		rows = append(rows, []string{due, b.Name, money.Format(b.Amount, s.CurrencySymbol()), b.AccountName})
	}
	printTable([]string{"DUE", "NAME", "AMOUNT", "ACCOUNT"}, rows)
	return nil
}

func billToggle(args []string) error {
	if len(args) == 0 {
		return errors.New("bill toggle: bill id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid bill id %q", args[0])
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	b, err := s.BillByID(id)
	if err != nil {
		return fmt.Errorf("bill #%d not found", id)
	}
	if err := s.SetBillActive(id, !b.Active); err != nil {
		return err
	}
	state := "active"
	if b.Active {
		state = "inactive"
	}
	fmt.Printf("Bill %q is now %s\n", b.Name, state)
	return nil
}

// ---------- config / db ----------

func cmdConfig(args []string) error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if len(args) == 0 {
		fmt.Printf("currency = %s (%s)\n", s.Currency(), money.Symbol(s.Currency()))
		return nil
	}
	switch args[0] {
	case "get":
		if len(args) < 2 {
			return errors.New("config get: key is required")
		}
		if args[1] == "currency" {
			fmt.Println(s.Currency())
		} else {
			fmt.Println(s.GetSetting(args[1], ""))
		}
	case "set":
		if len(args) < 3 {
			return errors.New("config set: key and value are required")
		}
		key, value := args[1], args[2]
		if key == "currency" {
			value = strings.ToUpper(value)
			fmt.Printf("currency = %s (%s)\n", value, money.Symbol(value))
		} else {
			fmt.Printf("%s = %s\n", key, value)
		}
		return s.SetSetting(key, value)
	default:
		return fmt.Errorf("unknown config subcommand %q (use get or set)", args[0])
	}
	return nil
}

func cmdDB(args []string) error {
	if len(args) > 0 && args[0] != "path" {
		return fmt.Errorf("unknown db subcommand %q (use db path)", args[0])
	}
	path, err := config.DBPath()
	if err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

// ---------- helpers ----------

func findAccount(s *store.Store, ref string) (*model.Account, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		accounts, err := s.Accounts()
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			if a.ID == id {
				return &a, nil
			}
		}
		return nil, fmt.Errorf("no account with id %d", id)
	}
	a, err := s.AccountByName(ref)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no account named %q", ref)
	}
	return a, err
}

func findCategory(s *store.Store, ref string) (*model.Category, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		cats, err := s.Categories()
		if err != nil {
			return nil, err
		}
		for _, c := range cats {
			if c.ID == id {
				return &c, nil
			}
		}
		return nil, fmt.Errorf("no category with id %d", id)
	}
	c, err := s.CategoryByName(ref)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no category named %q", ref)
	}
	return c, err
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
