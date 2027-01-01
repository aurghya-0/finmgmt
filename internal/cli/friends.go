package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// ---------- friends ----------

func cmdFriend(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return friendList()
	}
	switch args[0] {
	case "add":
		return friendAdd(args[1:])
	case "show", "history":
		return friendShow(args[1:])
	case "rm", "remove", "delete":
		return friendRm(args[1:])
	default:
		return fmt.Errorf("unknown friend subcommand %q (use add, list, show or rm)", args[0])
	}
}

func personArg(flagName string, pos []string) string {
	name := strings.TrimSpace(flagName)
	if name == "" && len(pos) > 0 {
		name = strings.TrimSpace(strings.Join(pos, " "))
	}
	return name
}

func friendAdd(args []string) error {
	fs := newFS("friend add")
	name := fs.String("name", "", "friend name")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	full := personArg(*name, pos)
	if full == "" {
		return errors.New("friend add: name is required (e.g. finmgmt friend add Alice)")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := s.AddPerson(full)
	if err != nil {
		return err
	}
	p, err := s.PersonByID(id)
	if err != nil {
		return err
	}
	fmt.Printf("Added friend %q (#%d)\n", p.Name, id)
	return nil
}

func friendList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	summary, err := s.FriendBalances()
	if err != nil {
		return err
	}
	if len(summary.People) == 0 {
		fmt.Println(`No friends yet. Add one with: finmgmt friend add Alice`)
		return nil
	}
	sym := s.CurrencySymbol()
	rows := make([][]string, 0, len(summary.People))
	for _, fb := range summary.People {
		status := "settled"
		switch {
		case fb.Balance > 0:
			status = "owes you"
		case fb.Balance < 0:
			status = "you owe"
		}
		rows = append(rows, []string{fb.Name, signedMoney(fb.Balance, sym), status})
	}
	printTable([]string{"NAME", "BALANCE", "STATUS"}, rows)
	fmt.Printf("\nOwed to you: %s · You owe: %s · Net: %s\n",
		money.Format(summary.Receivable, sym),
		money.Format(summary.Payable, sym),
		signedMoney(summary.Net(), sym))
	return nil
}

func friendBalanceText(name string, balance int64, sym string) string {
	switch {
	case balance > 0:
		return fmt.Sprintf("%s owes you %s", name, money.Format(balance, sym))
	case balance < 0:
		return fmt.Sprintf("you owe %s %s", name, money.Format(-balance, sym))
	default:
		return fmt.Sprintf("%s is settled up", name)
	}
}

func friendShow(args []string) error {
	fs := newFS("friend show")
	name := fs.String("name", "", "friend name")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	full := personArg(*name, pos)
	if full == "" {
		return errors.New("friend show: name is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	p, err := s.PersonByName(full)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no friend named %q", full)
		}
		return err
	}
	summary, err := s.FriendBalances()
	if err != nil {
		return err
	}
	var balance int64
	for _, fb := range summary.People {
		if fb.ID == p.ID {
			balance = fb.Balance
			break
		}
	}
	sym := s.CurrencySymbol()
	fmt.Printf("%s\n\n", friendBalanceText(p.Name, balance, sym))
	activity, err := s.FriendActivity(p.ID)
	if err != nil {
		return err
	}
	if len(activity) == 0 {
		fmt.Println("No activity yet.")
		return nil
	}
	rows := make([][]string, 0, len(activity))
	for _, a := range activity {
		desc := a.Description
		if desc == "" {
			desc = "-"
		}
		rows = append(rows, []string{
			a.Date, model.LedgerKindLabel(a.Kind), desc, signedMoney(a.Amount, sym),
		})
	}
	printTable([]string{"DATE", "TYPE", "DESCRIPTION", "CHANGE"}, rows)
	return nil
}

func friendRm(args []string) error {
	fs := newFS("friend rm")
	name := fs.String("name", "", "friend name")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	full := personArg(*name, pos)
	if full == "" {
		return errors.New("friend rm: name is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	p, err := s.PersonByName(full)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no friend named %q", full)
		}
		return err
	}
	if err := s.DeletePerson(p.ID); err != nil {
		return err
	}
	fmt.Printf("Deleted friend %s\n", p.Name)
	return nil
}

// ---------- loans, borrowings and settlements ----------

func cmdLend(args []string) error {
	return cmdLoan(model.LedgerLend, args)
}

func cmdBorrow(args []string) error {
	return cmdLoan(model.LedgerBorrow, args)
}

func cmdLoan(kind string, args []string) error {
	verb, prep := "lend", "to"
	if kind == model.LedgerBorrow {
		verb, prep = "borrow", "from"
	}
	fs := newFS(verb)
	name := fs.String("name", "", "friend name")
	amount := fs.String("amount", "", "amount, e.g. 50")
	desc := fs.String("desc", "", "description")
	date := fs.String("date", "", "date (YYYY-MM-DD), default today")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	person := personArg(*name, pos)
	if person == "" {
		return fmt.Errorf("%s: friend name is required (e.g. finmgmt %s Alice -amount 50)", verb, verb)
	}
	if *amount == "" {
		return fmt.Errorf("%s: -amount is required", verb)
	}
	cents, err := money.Parse(*amount)
	if err != nil {
		return err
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
	id, err := s.AddLedgerEntry(model.NewLedgerEntry{
		Person: person, Kind: kind, Amount: cents, Date: when, Description: *desc,
	})
	if err != nil {
		return err
	}
	entry, err := s.LedgerEntryByID(id)
	if err != nil {
		return err
	}
	sym := s.CurrencySymbol()
	done := "Lent"
	if kind == model.LedgerBorrow {
		done = "Borrowed"
	}
	fmt.Printf("%s %s %s %s (#%d)\n", done, money.Format(entry.Amount, sym), prep, entry.PersonName, id)
	return nil
}

func cmdSettle(args []string) error {
	fs := newFS("settle")
	name := fs.String("name", "", "friend name")
	amount := fs.String("amount", "", "amount, e.g. 20")
	direction := fs.String("direction", "", "auto, in (they paid you) or out (you paid them)")
	account := fs.String("account", "", "account for the settlement transaction (default: default account)")
	desc := fs.String("desc", "", "description")
	date := fs.String("date", "", "date (YYYY-MM-DD), default today")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	person := personArg(*name, pos)
	if person == "" {
		return errors.New("settle: friend name is required (e.g. finmgmt settle Alice -amount 20)")
	}
	if *amount == "" {
		return errors.New("settle: -amount is required")
	}
	cents, err := money.Parse(*amount)
	if err != nil {
		return err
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
	accName := strings.TrimSpace(*account)
	if accName == "" {
		accName = s.DefaultAccountName()
	}
	if accName == "" {
		return errors.New("settle: create an account first to record settlements")
	}
	acc, err := findAccount(s, accName)
	if err != nil {
		return err
	}
	id, err := s.SettleInAccount(person, cents, when, *desc, *direction, acc.ID)
	if err != nil {
		return err
	}
	entry, err := s.LedgerEntryByID(id)
	if err != nil {
		return err
	}
	sym := s.CurrencySymbol()
	verb := "from"
	if entry.Kind != model.LedgerRepayIn {
		verb = "to"
	}
	fmt.Printf("Recorded payment %s %s: %s · transaction #%d in %s\n",
		verb, entry.PersonName, money.Format(entry.Amount, sym), entry.TransactionID, acc.Name)
	return nil
}

// ---------- shared expenses ----------

func cmdSplit(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return splitList()
	}
	switch args[0] {
	case "add":
		return splitAdd(args[1:])
	case "show":
		return splitShow(args[1:])
	case "rm", "remove", "delete":
		return splitRm(args[1:])
	default:
		return fmt.Errorf("unknown split subcommand %q (use add, list, show or rm)", args[0])
	}
}

func shareText(shares []model.Share, sym string) string {
	parts := make([]string, 0, len(shares))
	for _, sh := range shares {
		parts = append(parts, sh.Name+" "+money.Format(sh.Amount, sym))
	}
	return strings.Join(parts, ", ")
}

func splitAdd(args []string) error {
	fs := newFS("split add")
	txFlag := fs.String("tx", "", "id of the outgoing transaction to split")
	shares := fs.String("shares", "", "explicit shares: Name=amount, ...")
	noMe := fs.Bool("no-me", false, "exclude yourself from an even split")
	notes := fs.String("notes", "", "notes")
	var with stringList
	fs.Var(&with, "with", "names sharing the expense (comma separated, repeatable)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return errors.New("split add: splits are attached to a transaction; use -tx <transaction-id> -with Alice,Bob")
	}
	txText := strings.TrimSpace(*txFlag)
	if txText == "" {
		return errors.New("split add: -tx transaction id is required (choose the transaction to split)")
	}
	txID, err := strconv.ParseInt(txText, 10, 64)
	if err != nil || txID <= 0 {
		return fmt.Errorf("split add: invalid transaction id %q", txText)
	}
	if *shares != "" && len(with) > 0 {
		return errors.New("split add: use either -with or -shares, not both")
	}
	if *shares == "" && len(with) == 0 {
		return errors.New("split add: -with names (or -shares) is required")
	}
	in := model.NewSharedExpense{
		TransactionID: txID,
		With:          []string(with), IncludeMe: !*noMe, Notes: *notes,
	}
	if *shares != "" {
		parsed, err := store.ParseShareSpec(*shares)
		if err != nil {
			return err
		}
		in.Shares = parsed
		in.IncludeMe = false
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := s.AddSharedExpense(in)
	if err != nil {
		return err
	}
	exp, err := s.SharedExpenseByID(id)
	if err != nil {
		return err
	}
	sym := s.CurrencySymbol()
	fmt.Printf("Added split #%d on transaction #%d %q %s: %s\n",
		exp.ID, exp.TransactionID, exp.Description, money.Format(exp.Amount, sym), shareText(exp.Shares, sym))
	return nil
}

func splitList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	expenses, err := s.SharedExpenses()
	if err != nil {
		return err
	}
	if len(expenses) == 0 {
		fmt.Println(`No shared expenses. Split an outgoing transaction with: finmgmt split add -tx <id> -with Alice,Bob`)
		return nil
	}
	sym := s.CurrencySymbol()
	rows := make([][]string, 0, len(expenses))
	for _, e := range expenses {
		tx := "-"
		if e.TransactionID != 0 {
			tx = "#" + strconv.FormatInt(e.TransactionID, 10)
		}
		rows = append(rows, []string{
			strconv.FormatInt(e.ID, 10), tx, e.Date, e.Description,
			money.Format(e.Amount, sym), e.PayerName, shareText(e.Shares, sym),
		})
	}
	printTable([]string{"ID", "TX", "DATE", "DESCRIPTION", "AMOUNT", "PAID BY", "SHARES"}, rows)
	return nil
}

func splitShow(args []string) error {
	if len(args) == 0 {
		return errors.New("split show: split id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid split id %q", args[0])
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	e, err := s.SharedExpenseByID(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no split with id %d", id)
		}
		return err
	}
	sym := s.CurrencySymbol()
	fmt.Printf("Split #%d: %s\n", e.ID, e.Description)
	if e.TransactionID != 0 {
		fmt.Printf("  Transaction #%d\n", e.TransactionID)
	} else {
		fmt.Printf("  Transaction - (legacy)\n")
	}
	fmt.Printf("  Date    %s\n", e.Date)
	fmt.Printf("  Amount  %s\n", money.Format(e.Amount, sym))
	fmt.Printf("  Paid by %s\n", e.PayerName)
	if e.Notes != "" {
		fmt.Printf("  Notes   %s\n", e.Notes)
	}
	fmt.Println("  Shares")
	for _, sh := range e.Shares {
		fmt.Printf("    %-12s %s\n", sh.Name, money.Format(sh.Amount, sym))
	}
	return nil
}

func splitRm(args []string) error {
	if len(args) == 0 {
		return errors.New("split rm: split id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid split id %q", args[0])
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.DeleteSharedExpense(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no split with id %d", id)
		}
		return err
	}
	fmt.Printf("Deleted split #%d\n", id)
	return nil
}
