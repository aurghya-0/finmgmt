// Package cli implements finmgmt's command line interface.
package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/aurghya-0/finmgmt/internal/backup"
	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncer"
	"github.com/aurghya-0/finmgmt/internal/tui"
	"github.com/aurghya-0/finmgmt/internal/version"
)

// Run dispatches a finmgmt command.
func Run(args []string) error {
	if len(args) == 0 {
		return runTUI()
	}
	switch args[0] {
	case "tui":
		return runTUI()
	case "init":
		return cmdInit()
	case "account":
		return cmdAccount(args[1:])
	case "category":
		return cmdCategory(args[1:])
	case "add":
		return cmdAdd(args[1:])
	case "edit":
		return cmdEdit(args[1:])
	case "transfer":
		return cmdTransfer(args[1:])
	case "list", "ls":
		return cmdList(args[1:])
	case "rm", "delete":
		return cmdDelete(args[1:])
	case "import":
		return cmdImport(args[1:])
	case "rule", "rules":
		return cmdRule(args[1:])
	case "tag", "tags":
		return cmdTag(args[1:])
	case "filter", "filters":
		return cmdFilter(args[1:])
	case "fx":
		return cmdFX(args[1:])
	case "friend", "friends":
		return cmdFriend(args[1:])
	case "split":
		return cmdSplit(args[1:])
	case "lend":
		return cmdLend(args[1:])
	case "borrow":
		return cmdBorrow(args[1:])
	case "settle":
		return cmdSettle(args[1:])
	case "calc":
		return cmdCalc(args[1:])
	case "sync":
		return cmdSync(args[1:])
	case "serve", "server":
		return cmdServe(args[1:])
	case "mcp":
		return cmdMCP(args[1:])
	case "export":
		return cmdExport(args[1:])
	case "report":
		return cmdReport(args[1:])
	case "forecast":
		return cmdForecast(args[1:])
	case "budget":
		return cmdBudget(args[1:])
	case "goal":
		return cmdGoal(args[1:])
	case "bill", "recurring":
		return cmdBill(args[1:])
	case "backup":
		return cmdBackup(args[1:])
	case "config":
		return cmdConfig(args[1:])
	case "db":
		return cmdDB(args[1:])
	case "version", "--version", "-v":
		fmt.Printf("finmgmt %s\n", version.String())
		return nil
	case "completion":
		return cmdCompletion(args[1:])
	case "doctor":
		return cmdDoctor()
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown command %q (try: finmgmt help)", args[0])
	}
}

// open connects to the database, creating and seeding it on first use. It
// also makes at most one automatic backup per day.
func open() (*store.Store, error) {
	path, err := config.DBPath()
	if err != nil {
		return nil, err
	}
	d, err := db.Open(path)
	if err != nil {
		return nil, err
	}
	s := store.New(d)
	if err := s.Seed(); err != nil {
		d.Close()
		return nil, err
	}
	_, _ = backup.AutoOnce(d) // best effort
	return s, nil
}

func runTUI() error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	var opts []tui.Option
	mgr, err := syncer.NewManager(s.DB)
	if err != nil {
		return err
	}
	if mgr.Enabled() {
		opts = append(opts, tui.WithSync(mgr))
	}
	return tui.Run(s, opts...)
}

func newFS(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// setFlags returns the names of flags that were explicitly passed.
func setFlags(fs *flag.FlagSet) map[string]bool {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	return set
}

// parseArgs parses flags that may appear before or after positional
// arguments, since the standard flag package stops at the first positional.
// It returns the positional arguments.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional, flags []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}
		flags = append(flags, arg)
		name := strings.TrimLeft(arg, "-")
		if strings.Contains(name, "=") {
			continue
		}
		f := fs.Lookup(name)
		if f == nil {
			continue
		}
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			continue
		}
		if i+1 < len(args) {
			flags = append(flags, args[i+1])
			i++
		}
	}
	return positional, fs.Parse(flags)
}

func usage() { fmt.Print(usageText) }

const usageText = `finmgmt - personal finance manager

Usage:
  finmgmt                          launch the TUI
  finmgmt tui                      launch the TUI
  finmgmt init                     create the database and seed defaults

  finmgmt add -amount 12.50 -desc "Coffee" -account Cash -category Dining [-tags work,trip]
  finmgmt add -amount 45 -desc "Weekly shop" -account Cash -split "Groceries:30, Dining:15"
  finmgmt edit <id> [-amount] [-desc] [-account] [-category|-split] [-date] [-in|-out] [-notes] [-tags]
  finmgmt transfer -from Checking -to Savings -amount 500
  finmgmt list [-month 2027-01] [-account Cash] [-category Dining] [-search coffee]
                 [-direction in|out] [-tag work] [-from 2027-01-01] [-to 2027-01-31]
                 [-sort date|amount|account|category] [-limit 20]
  finmgmt rm <id>                  delete a transaction (or both sides of a transfer)

  finmgmt import statement.csv -account Checking [-sign auto|out|in] [-invert] [-dry-run]
  finmgmt rule add -pattern "starbucks" -category Dining [-match contains|equals|regex]
                     [-direction any|in|out] [-priority 100]
  finmgmt rule list
  finmgmt rule rm <id>
  finmgmt export [-out file.csv] [-month 2027-01] [-account Cash]

  finmgmt tag add -name work
  finmgmt tag list
  finmgmt tag rm work
  finmgmt filter save -name "Coffee" -month 2027-01 -search coffee [-tag work]
  finmgmt filter list
  finmgmt filter apply "Coffee"
  finmgmt filter rm "Coffee"

  finmgmt report [-month 2027-01] [-trend 6] [-pdf report.pdf]
  finmgmt report -year 2027
  finmgmt report -from 2027-01 -to 2027-06
  finmgmt forecast [-days 30]      projected balance after upcoming bills

  finmgmt budget set -category Groceries -amount 400 [-period monthly|quarterly|yearly] [-rollover]
  finmgmt budget list [-month 2027-01]
  finmgmt budget rm -category Groceries
  finmgmt goal add -name "Trip" -target 2000 [-saved 100] [-due 2027-06-01]
  finmgmt goal list
  finmgmt goal contribute <id> -amount 150
  finmgmt goal edit <id> [-name] [-target] [-saved] [-due] [-notes]
  finmgmt goal rm <id>

  finmgmt account add -name "Card" -type credit -balance 500 [-include=false] [-currency EUR]
  finmgmt account list|edit|rm ...   (types: checking, savings, cash, credit, loan, investment, asset)
  finmgmt fx set -base USD -quote EUR -rate 0.92 [-date 2027-01-01]
  finmgmt fx list
  finmgmt fx rm -base USD -quote EUR -date 2027-01-01

  finmgmt friend add Alice         (names entered in splits/loans are saved automatically)
  finmgmt friend list              balances: who owes you / whom you owe
  finmgmt friend show Alice        full split and loan history
  finmgmt friend rm Alice
  finmgmt split add -tx <transaction-id> -with Alice,Bob [-no-me]
                     [-shares "Alice=12,Bob=12,Me=12"] [-notes ...]
  finmgmt split list|show <id>|rm <id>
  finmgmt lend Alice -amount 50 [-desc "Concert ticket"] [-date 2027-01-01]
  finmgmt borrow Bob -amount 20 [-desc ...] [-date ...]
  finmgmt settle Alice -amount 15 [-direction in|out] [-account Cash] [-desc ...] [-date ...]
  finmgmt calc "1200/3"            quick calculator (percentages, variables)

  finmgmt sync setup -url https://finance.example.com -token TOKEN [-device NAME]
  finmgmt sync [status|push [-force]|pull [-force]|now|clear]
                                   sync the local database with a hosted server
  finmgmt serve [-addr 127.0.0.1:8787] [-db server.db] [-token TOKEN]
                                   host the web dashboard, sync API and hosted MCP
  finmgmt mcp [-read-only]         run an MCP server on stdio for local tools
  finmgmt category add|list|rm ...
  finmgmt bill add|list|edit|pay|due|post-due|toggle ...   (alias: recurring)
  finmgmt bill add -name Salary -amount 3200 -due 2027-01-01 -in -freq monthly
  finmgmt backup [list|create|restore <file|latest>]
  finmgmt config [get|set] ...
  finmgmt db path                  print the database location
  finmgmt version                  print version, commit and build date
  finmgmt doctor                   check the database and backup locations
  finmgmt completion bash|zsh|fish|powershell
                                   print shell completion script

Data lives in ~/finmgmt/finmgmt.db (override the folder with FINMGMT_DIR).
Backups are kept in ~/finmgmt/backups (automatic, once a day, last 14 kept).
`
