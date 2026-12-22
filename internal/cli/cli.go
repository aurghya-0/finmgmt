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
	case "bill":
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
	return tui.Run(s)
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

  finmgmt add -amount 12.50 -desc "Coffee" -account Cash -category Dining
  finmgmt edit <id> [-amount] [-desc] [-account] [-category] [-date] [-in|-out] [-notes]
  finmgmt transfer -from Checking -to Savings -amount 500
  finmgmt list [-month 2027-01] [-account Cash] [-category Dining] [-search coffee]
                 [-direction in|out] [-from 2027-01-01] [-to 2027-01-31]
                 [-sort date|amount|account|category] [-limit 20]
  finmgmt rm <id>                  delete a transaction (or both sides of a transfer)

  finmgmt import statement.csv -account Checking [-sign auto|out|in] [-invert] [-dry-run]
  finmgmt export [-out file.csv] [-month 2027-01] [-account Cash]

  finmgmt report [-month 2027-01] [-trend 6] [-pdf report.pdf]
  finmgmt report -year 2027
  finmgmt report -from 2027-01 -to 2027-06
  finmgmt forecast [-days 30]      projected balance after upcoming bills

  finmgmt budget set -category Groceries -amount 400
  finmgmt budget list [-month 2027-01]
  finmgmt budget rm -category Groceries
  finmgmt goal add -name "Trip" -target 2000 [-saved 100] [-due 2027-06-01]
  finmgmt goal list
  finmgmt goal contribute <id> -amount 150
  finmgmt goal edit <id> [-name] [-target] [-saved] [-due] [-notes]
  finmgmt goal rm <id>

  finmgmt account add|list|edit|rm ...
  finmgmt category add|list|rm ...
  finmgmt bill add|list|edit|pay|due|post-due|toggle ...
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
