# finmgmt

A personal finance manager for the terminal: a Go TUI built on
[Bubble Tea](https://github.com/charmbracelet/bubbletea) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss), backed by SQLite,
with a scriptable CLI.

All data lives in one file: `~/finmgmt/finmgmt.db`
(override the folder with the `FINMGMT_DIR` environment variable).
Automatic backups are kept in `~/finmgmt/backups/`.

## Screenshots

![Dashboard](docs/screenshots/dashboard.svg)

![Transactions](docs/screenshots/transactions.svg)

![New transaction form](docs/screenshots/new-transaction.svg)

![Recurring bills](docs/screenshots/bills.svg)

![Budgets](docs/screenshots/budgets.svg)

![Reports](docs/screenshots/reports.svg)

## Features

- **Accounts** with opening balances and live computed balances
- **Transactions** with categories, income/expense, notes
- **Transfers** between accounts (paired entries, excluded from reports)
- **Recurring bills**: due tracking, one-key payment, posting all due bills
- **Budgets**: monthly limit per category with spent/left/usage
- **Savings goals** with contributions and progress
- **Reports**: monthly summary, category breakdown, net worth, savings rate,
  6-month trend with sparklines, full-year and range reports, balance forecast
- **PDF monthly reports**: printable statements with summary cards, category
  breakdowns, budgets, trend and every transaction
- **CSV import/export** for bank statements
- **Search, filters and sorting** in the transaction list
- **Editing everywhere**: transactions, bills and accounts
- **Undo** for deletes, a **command palette**, **quick add**, mouse wheel and
  sidebar clicks
- **Configurable currency** (`USD`, `EUR`, `GBP`, `INR`, `JPY`, ...)

## Build

Requires Go 1.21+.

```sh
go build -o finmgmt.exe .
```

The SQLite driver is pure Go, so no C compiler is needed.

## Run

```sh
finmgmt            # launch the TUI
finmgmt tui
```

### TUI keys

| Key | Action |
| --- | --- |
| `1`-`8`, `tab` | Switch screens |
| `j`/`k`, `↑`/`↓` | Move selection (mouse wheel works too) |
| `n` | New item on the current screen |
| `e` | Edit selected item |
| `d` | Delete selected item |
| `t` | Transfer between accounts |
| `+` | Quick add (`12.50 coffee @Cash #Dining`) |
| `/` `f` `x` `s` | Search, filter, clear filters, cycle sort |
| `[` `]` | Previous / next month |
| `a` | All time (transactions) / show all (bills) |
| `p` / `P` | Pay bill / post all due bills |
| `p` | Export the month as a PDF (Reports screen) |
| `c` | Contribute to goal |
| `i` | Import a CSV statement |
| `enter` / `esc` | Submit / cancel a form |
| `ctrl+k` | Command palette |
| `u` | Undo the last delete |
| `q` | Quit |

In forms, `tab` moves between fields, `←`/`→` change select options, and
amount fields accept arithmetic like `12.50*3+4.99`.

## CLI

```sh
finmgmt init

finmgmt account add -name Checking -type checking -balance 2500
finmgmt account list
finmgmt account edit Checking -name "Main Checking"
finmgmt account rm Checking

finmgmt add -amount 45.90 -desc "Groceries" -account Checking -category Groceries
finmgmt add -amount 3200 -desc Salary -account Checking -category Salary -in
finmgmt edit 12 -amount 50 -desc "Lunch"
finmgmt transfer -from Checking -to Savings -amount 500
finmgmt list -month 2027-01 -search coffee
finmgmt rm 12

finmgmt bill add -name Rent -amount 1200 -due 2027-01-01 -account Checking -category Housing
finmgmt bill list
finmgmt bill edit 1 -amount 1250
finmgmt bill due
finmgmt bill pay 1
finmgmt bill post-due
finmgmt bill toggle 1

finmgmt budget set -category Groceries -amount 400
finmgmt budget list
finmgmt budget rm -category Groceries

finmgmt goal add -name "Trip" -target 2000 -due 2027-06-01
finmgmt goal contribute 1 -amount 150
finmgmt goal list
finmgmt goal edit 1 -target 2500
finmgmt goal rm 1

finmgmt report
finmgmt report -month 2027-01 -trend 12
finmgmt report -month 2027-01 -pdf report.pdf
finmgmt report -year 2027
finmgmt report -from 2027-01 -to 2027-06
finmgmt forecast -days 30

finmgmt import statement.csv -account Checking
finmgmt export -out backup.csv
finmgmt backup list
finmgmt backup restore latest

finmgmt config set currency INR
finmgmt config set default_account Checking
finmgmt db path
```

Run `finmgmt help` for the full summary. Dates are `YYYY-MM-DD`, months
`YYYY-MM`.

### CSV import

The importer detects the delimiter, finds columns by common header names
(`date`, `description`/`payee`/`memo`, `amount`, `debit`/`credit`,
`category`) and understands several date and number formats (including
`1,234.56`, `12,50` and `(45.00)` for negatives). Rows identical to an
existing transaction (same date, amount, direction and description) are
skipped, so importing the same statement twice is safe. Use `-sign out|in`
to force a direction, `-invert` to flip it, and `-dry-run` to preview.

### PDF reports

`finmgmt report -month 2027-01 -pdf report.pdf` writes a printable monthly
statement: income, expense and net cards, net worth, spending and income by
category, budgets, the six-month trend and the full transaction list. In the
TUI, press `p` on the Reports screen to save it under `~/finmgmt/reports/`.

Long reports paginate automatically, with the table header repeated on every
page and a page number in the footer.

## Settings

The Settings screen (`8`) manages:

- **Currency** - display symbol for the whole app
- **Default account** - pre-filled in new entry forms
- **Backup now** - creates a snapshot on demand
- **Data folder / Database** - read-only locations

## Data and backups

- The database uses SQLite in WAL mode with schema migrations applied
  automatically.
- At most one backup is made per day, the first time the app runs, and the
  last 14 are kept. `finmgmt backup restore <file|latest>` replaces the live
  database (the current one is saved aside first).

## Project layout

```
main.go
internal/
  backup/   snapshots and restore
  chart/    sparklines
  cli/      command line interface
  config/   data directory resolution
  csvio/    CSV import/export
  db/       SQLite opening and schema migrations
  model/    shared data types
  money/    cents parsing, arithmetic and formatting
  pdfreport/ monthly PDF report rendering
  store/    all database queries
  tui/      Bubble Tea interface
```

## Development

```sh
go vet ./...
go test ./...
```

The README screenshots are generated from the real TUI rendering:

```sh
go run ./tools/screenshots
```

CI runs vet, tests and build on Linux, Windows and macOS
(`.github/workflows/ci.yml`). Releases are built with GoReleaser
(`.goreleaser.yaml`).
