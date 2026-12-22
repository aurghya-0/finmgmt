<p align="center">
  <img src="docs/logo.svg" alt="finmgmt" width="620">
</p>

<p align="center">
  <b>Personal finance in your terminal.</b><br>
  Accounts, transactions, bills, budgets, goals and reports in a fast Go TUI,<br>
  with a scriptable CLI and everything in a single SQLite file.
</p>

<p align="center">
  <a href="https://github.com/aurghya-0/finmgmt/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/aurghya-0/finmgmt/actions/workflows/ci.yml/badge.svg"></a>
  <img alt="Go 1.27+" src="https://img.shields.io/badge/go-1.27%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Linux, macOS and Windows" src="https://img.shields.io/badge/platforms-linux%20%7C%20macOS%20%7C%20windows-6e7681">
  <img alt="SQLite storage" src="https://img.shields.io/badge/storage-SQLite-003B57?logo=sqlite&logoColor=white">
</p>

![Dashboard](docs/screenshots/dashboard.svg)

## Features

**Money in, money out**

- **Accounts** with opening balances and live computed balances
- **Transactions** with categories, income/expense and notes
- **Transfers** between accounts: paired entries that are excluded from income/expense reports
- **CSV import/export** for bank statements

**Planning**

- **Recurring bills** with due tracking, one-key payment and posting all due bills
- **Budgets**: a monthly limit per category with spent, left and usage
- **Savings goals** with contributions, deadlines and progress
- **Balance forecast** after upcoming bills

**Insights**

- **Reports**: monthly summary, category breakdown, net worth, savings rate, 6-month trend with sparklines, full-year and range reports
- **PDF monthly reports**: printable statements with summary cards, category breakdowns, budgets, trend and every transaction

**Terminal-first**

- **Search, filters and sorting** in the transaction list
- **Editing everywhere**: transactions, bills, accounts and goals
- **Undo** for deletes, a **command palette**, **quick add**, mouse wheel and sidebar clicks
- **Configurable currency** (`USD`, `EUR`, `GBP`, `INR`, `JPY`, ...)

## Screenshots

![Transactions](docs/screenshots/transactions.svg)

![New transaction form](docs/screenshots/new-transaction.svg)

![Recurring bills](docs/screenshots/bills.svg)

![Budgets](docs/screenshots/budgets.svg)

![Reports](docs/screenshots/reports.svg)

## Getting started

Requires Go 1.27.5 or newer (see `go.mod`). The SQLite driver is pure Go, so no C compiler is needed.

```sh
git clone https://github.com/aurghya-0/finmgmt
cd finmgmt
go build -o finmgmt .
./finmgmt
```

On Windows the binary is `finmgmt.exe`. With Go installed you can also:

```sh
go install github.com/aurghya-0/finmgmt@latest
```

Or with Homebrew:

```sh
brew install aurghya-0/tap/finmgmt
```

The first run creates `~/finmgmt/finmgmt.db` and seeds common categories and a Cash account. Set `FINMGMT_DIR` to keep the data somewhere else.

## The TUI

```sh
finmgmt        # or: finmgmt tui
```

Screens: `1` Dashboard · `2` Transactions · `3` Accounts · `4` Bills · `5` Reports · `6` Budgets · `7` Goals · `8` Settings.

| Key | Action |
| --- | --- |
| `1`-`8`, `tab` / `shift+tab` | Switch screens |
| `j` / `k`, `↑` / `↓` | Move selection (mouse wheel works too) |
| `n` | New item on the current screen |
| `e` | Edit selected item |
| `d` | Delete selected item |
| `t` | Transfer between accounts |
| `+` | Quick add (`12.50 coffee @Cash #Dining`) |
| `/` `f` `x` `s` | Search, filter, clear filters, cycle sort |
| `[` `]` | Previous / next month |
| `a` | All time (transactions) / show all (bills) |
| `p` | Pay bill (Bills) · export PDF (Reports) |
| `P` | Post all due bills |
| `c` | Contribute to goal |
| `i` | Import a CSV statement |
| `ctrl+k` | Command palette |
| `u` | Undo the last delete |
| `enter` / `esc` | Submit / cancel a form |
| `q` | Quit |

In forms, `tab` moves between fields, `←`/`→` change select options, and amount fields accept arithmetic like `12.50*3+4.99`.

## CLI

Every screen has a command-line equivalent, so the same data can be scripted:

```sh
finmgmt add -amount 45.90 -desc "Groceries" -account Checking -category Groceries
finmgmt list -month 2027-01 -search coffee
finmgmt report -month 2027-01 -pdf report.pdf
```

<details>
<summary><b>Full CLI reference</b></summary>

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

finmgmt version
finmgmt doctor
finmgmt completion bash|zsh|fish|powershell
```

</details>

Run `finmgmt help` for the full summary. Dates are `YYYY-MM-DD`, months `YYYY-MM`.

### CSV import

The importer detects the delimiter, finds columns by common header names (`date`, `description`/`payee`/`memo`, `amount`, `debit`/`credit`, `category`) and understands several date and number formats (including `1,234.56`, `12,50` and `(45.00)` for negatives). Rows identical to an existing transaction (same date, amount, direction and description) are skipped, so importing the same statement twice is safe. Use `-sign out|in` to force a direction, `-invert` to flip it, and `-dry-run` to preview.

### PDF reports

`finmgmt report -month 2027-01 -pdf report.pdf` writes a printable monthly statement: income, expense and net cards, net worth, spending and income by category, budgets, the six-month trend and the full transaction list. In the TUI, press `p` on the Reports screen to save it under `~/finmgmt/reports/`.

Long reports paginate automatically, with the table header repeated on every page and a page number in the footer.

## Settings

The Settings screen (`8`) manages:

- **Currency** - display symbol for the whole app
- **Default account** - pre-filled in new entry forms
- **Backup now** - creates a snapshot on demand
- **Data folder / Database** - read-only locations

## Data and backups

- The database uses SQLite in WAL mode with schema migrations applied automatically.
- At most one backup is made per day, the first time the app runs, and the last 14 are kept. `finmgmt backup restore <file|latest>` replaces the live database (the current one is saved aside first).

## Project layout

```
main.go
internal/
  backup/     snapshots and restore
  chart/      sparklines
  cli/        command line interface
  config/     data directory resolution
  csvio/      CSV import/export
  db/         SQLite opening and schema migrations
  model/      shared data types
  money/      cents parsing, arithmetic and formatting
  pdfreport/  monthly PDF report rendering
  store/      all database queries
  tui/        Bubble Tea interface
  version/    build metadata injected at release time
```

## Development

```sh
go vet ./...
go test ./...
go test -race -shuffle=on ./...
golangci-lint run
govulncheck ./...
```

The same tasks (plus coverage, builds, screenshots and release checks) are available through `Taskfile.yml`:

```sh
task install:tools         # golangci-lint and govulncheck
task build                 # trimpath build for the current platform
task test                  # tests
task cover                 # coverage profile and summary
task lint                  # golangci-lint
task vuln                  # govulncheck
task fmt:check             # gofmt check
task screenshots           # regenerate the README SVGs
task release:snapshot      # local GoReleaser snapshot build
```

The README screenshots are generated from the real TUI rendering:

```sh
go run ./tools/screenshots
```

The version, commit and build date are injected with `-ldflags` at release time (`finmgmt version`), and `go build` without them falls back to `dev` plus VCS info.

CI runs gofmt, `go mod tidy`, vet, tests (with the race detector on Linux), golangci-lint, govulncheck, builds on Linux, Windows and macOS, and a GoReleaser snapshot (`.github/workflows/ci.yml`). Pushing a `v*` tag runs GoReleaser to publish the release (`.github/workflows/release.yml`).
