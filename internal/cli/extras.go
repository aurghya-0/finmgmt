package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/backup"
	"github.com/aurghya-0/finmgmt/internal/chart"
	"github.com/aurghya-0/finmgmt/internal/csvio"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// ---------- reports ----------

func reportMonth(s *store.Store, month, sym string, trendN int) error {
	sum, err := s.MonthSummary(month)
	if err != nil {
		return err
	}
	fmt.Printf("Report for %s\n\n", monthName(month))
	fmt.Printf("  Income     %s\n", money.Format(sum.Income, sym))
	fmt.Printf("  Expenses   %s\n", money.Format(sum.Expense, sym))
	fmt.Printf("  Net        %s\n", signedMoney(sum.Net(), sym))
	if sum.Income > 0 {
		fmt.Printf("  Savings    %.0f%% of income\n", savingsRate(sum))
	}
	worth, err := s.NetWorthAt(monthEnd(month))
	if err != nil {
		return err
	}
	fmt.Printf("  Net worth  %s at month end\n", money.Format(worth, sym))

	expenses, err := s.CategoryBreakdown(month, "out")
	if err != nil {
		return err
	}
	if len(expenses) > 0 {
		fmt.Println("\nExpenses by category")
		printBars(expenses, sym)
	}
	income, err := s.CategoryBreakdown(month, "in")
	if err != nil {
		return err
	}
	if len(income) > 0 {
		fmt.Println("\nIncome by category")
		printBars(income, sym)
	}

	if trendN > 0 {
		trend, err := s.MonthlyTotals(trendN, month)
		if err != nil {
			return err
		}
		points, err := s.NetWorthHistory(month, trendN)
		if err != nil {
			return err
		}
		fmt.Printf("\nLast %d months\n", trendN)
		rows := make([][]string, 0, len(trend))
		nets := make([]int64, 0, len(trend))
		for i, t := range trend {
			var worth int64
			if i < len(points) {
				worth = points[i].Worth
			}
			nets = append(nets, t.Net())
			rows = append(rows, []string{
				t.Month, money.Format(t.Income, sym), money.Format(t.Expense, sym),
				signedMoney(t.Net(), sym), money.Format(worth, sym),
			})
		}
		printTable([]string{"MONTH", "INCOME", "EXPENSES", "NET", "NET WORTH"}, rows)
		if len(nets) > 1 {
			fmt.Printf("\nNet trend: %s\n", chart.Sparkline(nets))
		}
	}
	return nil
}

func reportRange(s *store.Store, from, to, sym string) error {
	months, err := monthsBetween(from, to)
	if err != nil {
		return err
	}
	if len(months) > 120 {
		return errors.New("range too long (max 120 months)")
	}
	rows := make([][]string, 0, len(months))
	nets := make([]int64, 0, len(months))
	var total model.MonthSummary
	for _, m := range months {
		sum, err := s.MonthSummary(m)
		if err != nil {
			return err
		}
		total.Income += sum.Income
		total.Expense += sum.Expense
		nets = append(nets, sum.Net())
		rows = append(rows, []string{
			m, money.Format(sum.Income, sym), money.Format(sum.Expense, sym), signedMoney(sum.Net(), sym),
		})
	}
	fmt.Printf("Report %s – %s (%d months)\n\n", monthName(from), monthName(to), len(months))
	printTable([]string{"MONTH", "INCOME", "EXPENSES", "NET"}, rows)
	fmt.Printf("\n  Income    %s\n", money.Format(total.Income, sym))
	fmt.Printf("  Expenses  %s\n", money.Format(total.Expense, sym))
	fmt.Printf("  Net       %s\n", signedMoney(total.Net(), sym))
	if total.Income > 0 {
		fmt.Printf("  Savings   %.0f%% of income\n", savingsRate(total))
	}
	worth, err := s.NetWorthAt(monthEnd(to))
	if err != nil {
		return err
	}
	fmt.Printf("  Net worth %s at %s\n", money.Format(worth, sym), monthEnd(to))
	if len(nets) > 1 {
		fmt.Printf("\nNet trend: %s\n", chart.Sparkline(nets))
	}
	return nil
}

func savingsRate(m model.MonthSummary) float64 {
	if m.Income <= 0 {
		return 0
	}
	return float64(m.Net()) / float64(m.Income) * 100
}

// ---------- transfers ----------

func cmdTransfer(args []string) error {
	fs := newFS("transfer")
	from := fs.String("from", "", "source account")
	to := fs.String("to", "", "destination account")
	amount := fs.String("amount", "", "amount, e.g. 500")
	date := fs.String("date", "", "date (YYYY-MM-DD), default today")
	notes := fs.String("notes", "", "notes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *from == "" || *to == "" {
		return errors.New("transfer: -from and -to are required")
	}
	if *amount == "" {
		return errors.New("transfer: -amount is required")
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
	fromAcc, err := findAccount(s, *from)
	if err != nil {
		return err
	}
	toAcc, err := findAccount(s, *to)
	if err != nil {
		return err
	}
	if _, err := s.AddTransfer(fromAcc.ID, toAcc.ID, cents, when, *notes); err != nil {
		return err
	}
	fmt.Printf("Transferred %s from %s to %s on %s\n",
		money.Format(cents, s.CurrencySymbol()), fromAcc.Name, toAcc.Name, when)
	return nil
}

// ---------- editing ----------

func cmdEdit(args []string) error {
	if len(args) == 0 {
		return errors.New("edit: transaction id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid id %q", args[0])
	}
	fs := newFS("edit")
	amount := fs.String("amount", "", "new amount")
	desc := fs.String("desc", "", "new description")
	account := fs.String("account", "", "new account")
	category := fs.String("category", "", "new category (empty clears it)")
	date := fs.String("date", "", "new date (YYYY-MM-DD)")
	in := fs.Bool("in", false, "mark as income")
	out := fs.Bool("out", false, "mark as expense")
	notes := fs.String("notes", "", "new notes")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	set := setFlags(fs)
	if len(set) == 0 {
		return errors.New("edit: pass at least one flag, e.g. -desc \"Coffee\"")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	t, err := s.TransactionByID(id)
	if err != nil {
		return fmt.Errorf("transaction #%d not found", id)
	}
	if t.TransferGroup != "" {
		return errors.New("that entry belongs to a transfer; delete the transfer instead")
	}
	nt := model.NewTransaction{
		AccountID: t.AccountID, CategoryID: t.CategoryID, Amount: t.Amount,
		Direction: t.Direction, Description: t.Description, Date: t.Date, Notes: t.Notes,
	}
	if set["amount"] {
		v, err := money.Parse(*amount)
		if err != nil {
			return err
		}
		nt.Amount = v
	}
	if set["desc"] {
		nt.Description = *desc
	}
	if set["account"] {
		acc, err := findAccount(s, *account)
		if err != nil {
			return err
		}
		nt.AccountID = acc.ID
	}
	if set["category"] {
		if strings.TrimSpace(*category) == "" {
			nt.CategoryID = nil
		} else {
			c, err := findCategory(s, *category)
			if err != nil {
				return err
			}
			nt.CategoryID = &c.ID
		}
	}
	if set["date"] {
		d, err := normDate(*date)
		if err != nil {
			return err
		}
		nt.Date = d
	}
	if *in && !*out {
		nt.Direction = "in"
	}
	if *out && !*in {
		nt.Direction = "out"
	}
	if set["notes"] {
		nt.Notes = *notes
	}
	if err := s.UpdateTransaction(id, nt); err != nil {
		return err
	}
	fmt.Printf("Updated transaction #%d: %s %s (%s)\n",
		id, money.Signed(nt.Amount, nt.Direction, s.CurrencySymbol()), nt.Description, nt.Date)
	return nil
}

func accountEdit(args []string) error {
	if len(args) == 0 {
		return errors.New("account edit: name or id is required")
	}
	fs := newFS("account edit")
	name := fs.String("name", "", "new name")
	kind := fs.String("type", "", "new type")
	balance := fs.String("balance", "", "new opening balance")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	set := setFlags(fs)
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	acc, err := findAccount(s, args[0])
	if err != nil {
		return err
	}
	newName, newKind, newOpening := acc.Name, acc.Kind, acc.OpeningBalance
	if set["name"] {
		newName = *name
	}
	if set["type"] {
		newKind = *kind
	}
	if set["balance"] {
		v, err := money.Parse(*balance)
		if err != nil {
			return err
		}
		newOpening = v
	}
	if err := s.UpdateAccount(acc.ID, newName, newKind, newOpening); err != nil {
		return err
	}
	fmt.Printf("Updated account #%d: %s (%s, opening %s)\n",
		acc.ID, newName, newKind, money.Format(newOpening, s.CurrencySymbol()))
	return nil
}

func billEdit(args []string) error {
	if len(args) == 0 {
		return errors.New("bill edit: bill id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid bill id %q", args[0])
	}
	fs := newFS("bill edit")
	name := fs.String("name", "", "new name")
	amount := fs.String("amount", "", "new amount")
	due := fs.String("due", "", "new next due date")
	freq := fs.String("freq", "", "new frequency")
	account := fs.String("account", "", "new account")
	category := fs.String("category", "", "new category (empty clears it)")
	notes := fs.String("notes", "", "new notes")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	set := setFlags(fs)
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	b, err := s.BillByID(id)
	if err != nil {
		return fmt.Errorf("bill #%d not found", id)
	}
	nb := model.NewBill{
		Name: b.Name, AccountID: b.AccountID, CategoryID: b.CategoryID, Amount: b.Amount,
		Frequency: b.Frequency, NextDue: b.NextDue, Notes: b.Notes,
	}
	if set["name"] {
		nb.Name = *name
	}
	if set["amount"] {
		v, err := money.Parse(*amount)
		if err != nil {
			return err
		}
		nb.Amount = v
	}
	if set["due"] {
		d, err := normDate(*due)
		if err != nil {
			return err
		}
		nb.NextDue = d
	}
	if set["freq"] {
		if !store.ValidFrequency(*freq) {
			return fmt.Errorf("frequency must be one of %v", store.ValidFrequencies)
		}
		nb.Frequency = *freq
	}
	if set["account"] {
		acc, err := findAccount(s, *account)
		if err != nil {
			return err
		}
		nb.AccountID = acc.ID
	}
	if set["category"] {
		if strings.TrimSpace(*category) == "" {
			nb.CategoryID = nil
		} else {
			c, err := findCategory(s, *category)
			if err != nil {
				return err
			}
			nb.CategoryID = &c.ID
		}
	}
	if set["notes"] {
		nb.Notes = *notes
	}
	if err := s.UpdateBill(id, nb); err != nil {
		return err
	}
	fmt.Printf("Updated bill #%d: %s %s every %s, next due %s\n",
		id, nb.Name, money.Format(nb.Amount, s.CurrencySymbol()), nb.Frequency, nb.NextDue)
	return nil
}

func billPostDue(args []string) error {
	fs := newFS("bill post-due")
	dry := fs.Bool("dry-run", false, "only show what would be posted")
	date := fs.String("date", "", "date (YYYY-MM-DD), default today")
	if err := fs.Parse(args); err != nil {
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
	due, err := s.DueBills(when)
	if err != nil {
		return err
	}
	if len(due) == 0 {
		fmt.Println("No due bills.")
		return nil
	}
	for _, b := range due {
		fmt.Printf("  %s  %-24s %s\n", b.NextDue, b.Name, money.Format(b.Amount, s.CurrencySymbol()))
	}
	if *dry {
		return nil
	}
	n, err := s.PostDueBills(when)
	if err != nil {
		return err
	}
	fmt.Printf("\nPosted %d bill payment(s) as expenses dated %s.\n", n, when)
	return nil
}

// ---------- CSV ----------

func cmdImport(args []string) error {
	fs := newFS("import")
	account := fs.String("account", "", "account to import into")
	sign := fs.String("sign", "auto", "auto, out or in")
	invert := fs.Bool("invert", false, "flip the direction of every row")
	dry := fs.Bool("dry-run", false, "parse and match but do not insert")
	positional, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(positional) == 0 {
		return errors.New("import: CSV file path is required")
	}
	if *account == "" {
		return errors.New("import: -account is required")
	}
	if *sign != "auto" && *sign != "out" && *sign != "in" {
		return errors.New("import: -sign must be auto, out or in")
	}
	f, err := os.Open(positional[0])
	if err != nil {
		return err
	}
	defer f.Close()
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	acc, err := findAccount(s, *account)
	if err != nil {
		return err
	}
	res, err := csvio.Import(s, *acc, f, csvio.ImportOptions{
		AccountID: acc.ID, Sign: *sign, Invert: *invert, DryRun: *dry,
	})
	if err != nil {
		return err
	}
	verb := "Imported"
	if *dry {
		verb = "Would import"
	}
	fmt.Printf("%s %d row(s) into %s: skipped %d duplicate(s), failed %d\n",
		verb, res.Imported, acc.Name, res.Skipped, res.Failed)
	for _, e := range res.Errors {
		fmt.Println("  " + e)
	}
	return nil
}

func cmdExport(args []string) error {
	fs := newFS("export")
	out := fs.String("out", "", "output file (default stdout)")
	month := fs.String("month", "", "month (YYYY-MM)")
	account := fs.String("account", "", "account name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	filter := store.TransactionFilter{}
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
	txs, err := s.Transactions(filter)
	if err != nil {
		return err
	}
	w := os.Stdout
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	if err := csvio.Export(w, txs); err != nil {
		return err
	}
	if *out != "" {
		fmt.Fprintf(os.Stderr, "Exported %d transaction(s) to %s\n", len(txs), *out)
	}
	return nil
}

// ---------- budgets ----------

func cmdBudget(args []string) error {
	if len(args) == 0 {
		return budgetList(nil)
	}
	switch args[0] {
	case "list", "ls":
		return budgetList(args[1:])
	case "set":
		return budgetSet(args[1:])
	case "rm", "remove", "delete":
		return budgetRm(args[1:])
	default:
		return fmt.Errorf("unknown budget subcommand %q (use set, list or rm)", args[0])
	}
}

func budgetSet(args []string) error {
	fs := newFS("budget set")
	category := fs.String("category", "", "category name")
	amount := fs.String("amount", "", "monthly budget")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *category == "" || *amount == "" {
		return errors.New("budget set: -category and -amount are required")
	}
	cents, err := money.Parse(*amount)
	if err != nil {
		return err
	}
	if cents < 0 {
		return errors.New("budget must not be negative")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	cat, err := findCategory(s, *category)
	if err != nil {
		return err
	}
	if err := s.SetBudget(cat.ID, cents); err != nil {
		return err
	}
	fmt.Printf("Budget for %s set to %s/month\n", cat.Name, money.Format(cents, s.CurrencySymbol()))
	return nil
}

func budgetList(args []string) error {
	fs := newFS("budget list")
	month := fs.String("month", "", "month (YYYY-MM), default this month")
	if err := fs.Parse(args); err != nil {
		return err
	}
	m, err := normMonth(*month)
	if err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	sym := s.CurrencySymbol()
	budgets, err := s.Budgets(m)
	if err != nil {
		return err
	}
	if len(budgets) == 0 {
		fmt.Println("No budgets. Set one with: finmgmt budget set -category Groceries -amount 400")
		return nil
	}
	var totalBudget, totalSpent int64
	rows := make([][]string, 0, len(budgets))
	for _, b := range budgets {
		totalBudget += b.Amount
		totalSpent += b.Spent
		usage := "-"
		if b.Amount > 0 {
			usage = fmt.Sprintf("%.0f%%", float64(b.Spent)/float64(b.Amount)*100)
		}
		rows = append(rows, []string{
			b.Category, money.Format(b.Amount, sym), money.Format(b.Spent, sym),
			money.Format(b.Remaining(), sym), usage,
		})
	}
	fmt.Printf("Budgets for %s\n\n", monthName(m))
	printTable([]string{"CATEGORY", "BUDGET", "SPENT", "LEFT", "USAGE"}, rows)
	fmt.Printf("\n  Budget %s · spent %s · left %s\n",
		money.Format(totalBudget, sym), money.Format(totalSpent, sym),
		money.Format(totalBudget-totalSpent, sym))
	return nil
}

func budgetRm(args []string) error {
	fs := newFS("budget rm")
	category := fs.String("category", "", "category name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *category == "" {
		return errors.New("budget rm: -category is required")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	cat, err := findCategory(s, *category)
	if err != nil {
		return err
	}
	if err := s.DeleteBudget(cat.ID); err != nil {
		return err
	}
	fmt.Printf("Removed budget for %s\n", cat.Name)
	return nil
}

// ---------- goals ----------

func cmdGoal(args []string) error {
	if len(args) == 0 {
		return goalList()
	}
	switch args[0] {
	case "list", "ls":
		return goalList()
	case "add":
		return goalAdd(args[1:])
	case "edit":
		return goalEdit(args[1:])
	case "contribute":
		return goalContribute(args[1:])
	case "rm", "remove", "delete":
		return goalRm(args[1:])
	default:
		return fmt.Errorf("unknown goal subcommand %q (use add, list, edit, contribute or rm)", args[0])
	}
}

func goalList() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	goals, err := s.Goals()
	if err != nil {
		return err
	}
	if len(goals) == 0 {
		fmt.Println("No goals. Add one with: finmgmt goal add -name \"Trip\" -target 2000")
		return nil
	}
	sym := s.CurrencySymbol()
	rows := make([][]string, 0, len(goals))
	for _, g := range goals {
		pct := "-"
		if g.Target > 0 {
			pct = fmt.Sprintf("%.0f%%", float64(g.Saved)/float64(g.Target)*100)
		}
		rows = append(rows, []string{
			strconv.FormatInt(g.ID, 10), g.Name, money.Format(g.Target, sym),
			money.Format(g.Saved, sym), money.Format(g.Remaining(), sym), pct, orDash(g.DueDate),
		})
	}
	printTable([]string{"ID", "NAME", "TARGET", "SAVED", "LEFT", "DONE", "DUE"}, rows)
	return nil
}

func goalAdd(args []string) error {
	fs := newFS("goal add")
	name := fs.String("name", "", "goal name")
	target := fs.String("target", "", "target amount")
	saved := fs.String("saved", "0", "amount already saved")
	due := fs.String("due", "", "target date (YYYY-MM-DD)")
	notes := fs.String("notes", "", "notes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" || *target == "" {
		return errors.New("goal add: -name and -target are required")
	}
	targetCents, err := money.Parse(*target)
	if err != nil {
		return err
	}
	savedCents, err := money.Parse(*saved)
	if err != nil {
		return err
	}
	dueDate := ""
	if *due != "" {
		dueDate, err = normDate(*due)
		if err != nil {
			return err
		}
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	id, err := s.AddGoal(*name, targetCents, savedCents, dueDate, *notes)
	if err != nil {
		return err
	}
	fmt.Printf("Added goal %q (#%d): %s of %s\n", *name, id,
		money.Format(savedCents, s.CurrencySymbol()), money.Format(targetCents, s.CurrencySymbol()))
	return nil
}

func goalContribute(args []string) error {
	if len(args) == 0 {
		return errors.New("goal contribute: goal id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid goal id %q", args[0])
	}
	fs := newFS("goal contribute")
	amount := fs.String("amount", "", "amount to add (negative withdraws)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *amount == "" {
		return errors.New("goal contribute: -amount is required")
	}
	cents, err := money.Parse(*amount)
	if err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.ContributeGoal(id, cents); err != nil {
		return err
	}
	g, err := s.GoalByID(id)
	if err != nil {
		return err
	}
	fmt.Printf("Goal %q now has %s of %s\n", g.Name,
		money.Format(g.Saved, s.CurrencySymbol()), money.Format(g.Target, s.CurrencySymbol()))
	return nil
}

func goalEdit(args []string) error {
	if len(args) == 0 {
		return errors.New("goal edit: goal id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid goal id %q", args[0])
	}
	fs := newFS("goal edit")
	name := fs.String("name", "", "new name")
	target := fs.String("target", "", "new target")
	saved := fs.String("saved", "", "new saved amount")
	due := fs.String("due", "", "new target date (empty clears)")
	notes := fs.String("notes", "", "new notes")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	set := setFlags(fs)
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	g, err := s.GoalByID(id)
	if err != nil {
		return fmt.Errorf("goal #%d not found", id)
	}
	if set["name"] {
		g.Name = *name
	}
	if set["target"] {
		v, err := money.Parse(*target)
		if err != nil {
			return err
		}
		g.Target = v
	}
	if set["saved"] {
		v, err := money.Parse(*saved)
		if err != nil {
			return err
		}
		g.Saved = v
	}
	if set["due"] {
		if strings.TrimSpace(*due) == "" {
			g.DueDate = ""
		} else {
			d, err := normDate(*due)
			if err != nil {
				return err
			}
			g.DueDate = d
		}
	}
	if set["notes"] {
		g.Notes = *notes
	}
	if err := s.UpdateGoal(*g); err != nil {
		return err
	}
	fmt.Printf("Updated goal #%d: %s (%s of %s)\n", g.ID, g.Name,
		money.Format(g.Saved, s.CurrencySymbol()), money.Format(g.Target, s.CurrencySymbol()))
	return nil
}

func goalRm(args []string) error {
	if len(args) == 0 {
		return errors.New("goal rm: goal id is required")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid goal id %q", args[0])
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.DeleteGoal(id); err != nil {
		return err
	}
	fmt.Printf("Deleted goal #%d\n", id)
	return nil
}

// ---------- backup / forecast ----------

func cmdBackup(args []string) error {
	if len(args) == 0 {
		return backupCreate()
	}
	switch args[0] {
	case "create":
		return backupCreate()
	case "list", "ls":
		return backupList()
	case "restore":
		return backupRestore(args[1:])
	default:
		return fmt.Errorf("unknown backup subcommand %q (use list, create or restore)", args[0])
	}
}

func backupCreate() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	path, err := backup.Create(s.DB)
	if err != nil {
		return err
	}
	fmt.Printf("Backup written to %s\n", path)
	return nil
}

func backupList() error {
	files, err := backup.List()
	if err != nil {
		return err
	}
	dir, _ := backup.Dir()
	if len(files) == 0 {
		fmt.Println("No backups yet.")
		return nil
	}
	rows := make([][]string, 0, len(files))
	for _, f := range files {
		fi, err := os.Stat(f)
		if err != nil {
			continue
		}
		rows = append(rows, []string{
			fi.ModTime().Format("2006-01-02 15:04"), humanSize(fi.Size()), filepath.Base(f),
		})
	}
	printTable([]string{"CREATED", "SIZE", "FILE"}, rows)
	fmt.Printf("\nFolder: %s\n", dir)
	return nil
}

func backupRestore(args []string) error {
	if len(args) == 0 {
		return errors.New("backup restore: file path or 'latest' is required")
	}
	src := args[0]
	if src == "latest" {
		latest, err := backup.Latest()
		if err != nil {
			return err
		}
		if latest == "" {
			return errors.New("no backups found")
		}
		src = latest
	}
	safety, err := backup.Restore(src)
	if err != nil {
		return err
	}
	fmt.Printf("Restored %s\n", src)
	if safety != "" {
		fmt.Printf("Previous database saved at %s\n", safety)
	}
	return nil
}

func cmdForecast(args []string) error {
	fs := newFS("forecast")
	days := fs.Int("days", 30, "look-ahead window in days")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	sym := s.CurrencySymbol()
	balance, err := s.TotalBalance()
	if err != nil {
		return err
	}
	due, err := s.UpcomingBills(time.Now().Format("2006-01-02"), *days)
	if err != nil {
		return err
	}
	var bills int64
	for _, b := range due {
		bills += b.Amount
	}
	fmt.Printf("Balance today          %s\n", money.Format(balance, sym))
	fmt.Printf("Bills next %d days     %s (%d bill(s))\n", *days, money.Format(bills, sym), len(due))
	fmt.Printf("Projected balance      %s\n", money.Format(balance-bills, sym))
	return nil
}
