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

- **Accounts** with opening balances and live computed balances: asset types (`checking`, `savings`, `cash`, `investment`, `asset`) and liability types (`credit`, `loan`, whose balance is the amount owed), each optionally excluded from net worth and held in its own currency
- **Multi-currency**: per-account ISO currency, dated exchange rates (`fx`), native balances and conversion into the display currency for net worth, reports, budgets and forecasts
- **Transactions** with categories, income/expense and notes
- **Transfers** between accounts: paired entries that are excluded from income/expense reports
- **Split transactions**: one payment spread across several categories, counted per leg in reports and budgets
- **Tags** on transactions with AND filtering (`-tag`, `tag:name`) and **saved filters**
- **CSV import/export** for bank statements, with auto-categorization rules
- **Friends & split expenses**: split any outgoing transaction among saved names (evenly or by custom shares), track who owes you and whom you owe, and record loans, borrowings and repayments — settlements post to your account ledger

**Planning**

- **Recurring bills and income** with due tracking, one-key posting and post-all-due
- **Budgets**: monthly, quarterly or yearly limits per category with spent, left, usage and optional rollover (unused money carries forward, floored at zero)
- **Savings goals** with contributions, deadlines and progress
- **Balance forecast** netting upcoming bills against recurring income

**Insights**

- **Reports**: monthly summary cards with savings rate, a 6-month cash-flow column chart with net and net-worth sparklines, category breakdown bars with percentage shares, a daily-spending heatmap calendar, top expenses, and full-year and range reports
- **PDF reports**: printable monthly statements with summary cards, assets vs liabilities, category breakdowns, budgets, trend and every transaction, plus annual summaries

**Terminal-first**

- **Search, filters and sorting** in the transaction list
- **Editing everywhere**: transactions, bills, accounts and goals
- **Undo** for deletes, a **command palette**, **quick add** and full **mouse support** (sidebar/tab clicks, click-to-select and double-click to open rows, wheel scrolling, clickable form fields and selectors, right-click to go back)
- **Built-in calculator**: press `=` in the TUI (or run `finmgmt calc`) for arithmetic, percentages, variables and quick splits
- **Configurable currency** (`USD`, `EUR`, `GBP`, `INR`, `JPY`, ...)

**Remote & AI (optional)**

- **Self-hosted two-way sync**: push local edits immediately, pull MCP changes automatically, queue offline edits until online, and track state in the TUI bottom bar
- **Read-only web dashboard**: KPI cards with month-over-month deltas, sparklines and a savings-rate gauge; net worth and cash-flow charts; a daily-spending heatmap calendar; a category donut breakdown; accounts, recent transactions, budgets with usage percentages, goals, bills with due countdowns and friends; selectable month, Auto/Light/Dark theme switch, yearly reports with downloadable monthly/yearly PDFs — all from any browser
- **MCP endpoint**: the hosted web server exposes MCP tools at `/mcp` so AI clients can query and update your synced finances, with changes syncing back to the desktop app

## Screenshots

![Transactions](docs/screenshots/transactions.svg)

![New transaction form](docs/screenshots/new-transaction.svg)

![Recurring bills](docs/screenshots/bills.svg)

![Budgets](docs/screenshots/budgets.svg)

![Reports](docs/screenshots/reports.svg)

![Friends & splits](docs/screenshots/friends.svg)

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

Screens: `1` Dashboard · `2` Transactions · `3` Accounts · `4` Recurring · `5` Reports · `6` Budgets · `7` Goals · `8` Friends · `9` Settings.

| Key | Action |
| --- | --- |
| `1`-`9`, `tab` / `shift+tab` | Switch screens |
| `j` / `k`, `↑` / `↓` | Move selection (the mouse wheel scrolls three rows at a time) |
| `n` | New item on the current screen |
| `e` | Edit selected item |
| `d` | Delete selected item |
| `t` | Transfer between accounts |
| `+` | Quick add (`12.50 coffee @Cash #Dining !work`) |
| `/` `f` `F` `x` `s` | Search, filter, save filter, clear filters, cycle sort |
| `[` `]` | Previous / next month |
| `a` | All time (transactions) / show all (recurring) |
| `p` | Pay or record (Recurring) · export PDF (Reports) · settle up (Friends) |
| `P` | Post all due recurring items |
| `S` | Split the selected outgoing transaction with friends (Transactions) |
| `c` | Contribute to goal |
| `i` | Import a CSV statement |
| `=` | Open the calculator |
| `ctrl+s` | Sync now (when a server is configured) |
| `ctrl+k` | Command palette |
| `u` | Undo the last action |
| `enter` / `esc` | Submit / cancel a form |
| `q` | Quit |

In forms, `tab` moves between fields, `←`/`→` change select options, `space` toggles multi-select options (used for friends on the split form), and amount fields accept arithmetic like `12.50*3+4.99`, `1200*18%` or `1200+18%`. The optional **Split** field takes legs as `Category:Amount, Category:Amount` (at least two, summing to the transaction amount); it replaces the single category. The **Tags** field takes comma-separated tag names and creates any new ones.

**Mouse**: click a sidebar item (or a tab on narrow terminals) to switch screens. Click a list row to select it, and double-click a row to run its primary action — edit on Transactions, Accounts, Recurring, Budgets and Goals; open the person's history on Friends; open the setting on Settings. The mouse wheel scrolls lists by three rows. In a form, click a field's label or input to focus it, click the `‹` / `›` arrows on a selector to change its option, click the value of a multi-select to toggle it, and right-click to cancel the form. Right-click also closes the calculator and backs out of Friends history and Settings sub-lists (same as `esc`).

The **Reports** screen (`5`) is chart-driven: cards for income, expenses, net, savings rate, net worth, assets and liabilities; a 6-month cash-flow column chart (income vs expenses per month) with averages and net / net-worth sparklines; expense and income category bars with percentage shares; a daily-spending heatmap calendar with active-day average, peak day and no-spend day stats; and the month's top expenses. Charts adapt to the terminal width and follow the selected theme (including the mono theme, where the glyphs carry the intensity).

Press `=` (or pick **Calculator** from the command palette) for the calculator overlay. It evaluates `+ - * / ( )`, contextual percentages (`1200 + 18%`, `1200 * 18%`), variables (`total = 1200/4`, then `total*3`), `ans` (the last saved result) and commas (`1,200/3`). The preview shows the exact result plus the rounded display-currency amount; `enter` saves to history, `↑`/`↓` recall earlier expressions and `esc` closes. For quick splits just type `1200/3`. The same engine powers `finmgmt calc "1200/3"` and all amount fields.

The **Friends** screen (`8`) lists saved friends with their balance, opens a person's split/loan history with `enter`, and uses `n` friend · `s` split a transaction · `l` lend · `b` borrow · `p` settle · `d` delete friend. Splits are attached to a real outgoing transaction: choose it in the picker form (or press `S` on a selected transaction on the Transactions screen), then split it evenly or with custom shares. In a person's history, `x` deletes the selected entry or split (undo with `u`) and `esc` returns to the list. Saved friends appear as selectable checkboxes in the split form and as selectors for lending, borrowing and settling; new names typed into a split are saved automatically. Settling a friend records a matching account transaction (income when they pay you, expense when you pay them); deleting a settlement removes that transaction too.

The bottom bar always shows sync status. Before sync is configured it reads `○ local only`; once configured it shows `● unsynced`, `● synced HH:MM` after a successful push, `⟳ syncing…` while working, `○ offline · queued` when the server cannot be reached, or a conflict/error badge. The TUI pushes immediately after every saved entry, delete, action or undo. If the connection is unavailable, changes stay in the local database and the badge shows `queued`; the TUI retries automatically with backoff while open, and on the next launch pushes any pending entries as soon as the server is reachable. `ctrl+s` (or **Sync now** in the command palette) retries immediately. Conflicts are never overwritten automatically — resolve them from the CLI with `finmgmt sync pull -force` or `finmgmt sync push -force`.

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
finmgmt account add -name "Visa" -type credit -balance 500
finmgmt account add -name "Side hustle" -type savings -balance 100 -include=false
finmgmt account add -name "Euro" -type checking -balance 100 -currency EUR
finmgmt fx set -base EUR -quote USD -rate 1.1 -date 2000-01-01
finmgmt fx list
finmgmt fx rm -base EUR -quote USD -date 2000-01-01
finmgmt account list
finmgmt account edit Checking -name "Main Checking"
finmgmt account rm Checking

finmgmt category add -name Freelance -kind income
finmgmt category list
finmgmt category rm Freelance

finmgmt add -amount 45.90 -desc "Groceries" -account Checking -category Groceries
finmgmt add -amount 3200 -desc Salary -account Checking -category Salary -in
finmgmt add -amount 12.50 -desc "Coffee" -account Checking -category Dining -tags work,trip
finmgmt edit 12 -amount 50 -desc "Lunch" -tags work
finmgmt add -amount 45 -desc "Weekly shop" -account Checking -split "Groceries:30, Dining:15"
finmgmt edit 12 -split "Groceries:20, Dining:25"
finmgmt transfer -from Checking -to Savings -amount 500
finmgmt list -month 2027-01 -search coffee
finmgmt list -tag work -tag trip
finmgmt rm 12

finmgmt friend add Alice
finmgmt friend list
finmgmt friend show Alice
finmgmt friend rm Alice
finmgmt split add -tx 42 -with Alice,Bob
finmgmt split add -tx 43 -with Alice,Bob -no-me
finmgmt split add -tx 44 -shares "Me=20,Alice=30"
finmgmt split list
finmgmt split show 1
finmgmt split rm 1
finmgmt lend Alice -amount 50 -desc "Concert ticket"
finmgmt borrow Bob -amount 20
finmgmt settle Alice -amount 15
finmgmt settle Bob -amount 10 -direction out -account Checking
finmgmt calc "1200/3"

finmgmt sync setup -url https://finance.example.com -token TOKEN [-device laptop]
finmgmt sync status
finmgmt sync push [-force]
finmgmt sync pull [-force]
finmgmt sync now
finmgmt sync clear
finmgmt serve [-addr 127.0.0.1:8787] [-db server.db] [-token TOKEN]

finmgmt tag add -name work
finmgmt tag list
finmgmt tag rm work

finmgmt filter save -name "Work coffee" -month 2027-01 -search coffee -tag work
finmgmt filter list
finmgmt filter apply "Work coffee"
finmgmt filter rm "Work coffee"

finmgmt bill add -name Rent -amount 1200 -due 2027-01-01 -account Checking -category Housing
finmgmt bill add -name Salary -amount 3200 -due 2027-01-01 -account Checking -category Salary -in -freq monthly
finmgmt bill list
finmgmt bill edit 1 -amount 1250
finmgmt bill due
finmgmt bill pay 1
finmgmt bill post-due
finmgmt bill toggle 1

finmgmt budget set -category Groceries -amount 400 [-period monthly|quarterly|yearly] [-rollover]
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
finmgmt report -year 2027 -pdf annual.pdf
finmgmt report -from 2027-01 -to 2027-06
finmgmt forecast -days 30

finmgmt import statement.csv -account Checking
finmgmt rule add -pattern "starbucks" -category Dining
finmgmt rule add -pattern "^ACME\s+PAY" -match regex -direction in -category Salary
finmgmt rule list
finmgmt rule rm 1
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

The importer detects the delimiter (comma, semicolon or tab) and finds columns by common header names:

- Date: `date`, `transaction date`, `txn date`, `posted date`, `posting date`, `value date`, `book date` — timestamps like `17-11-2026 13:00` are reduced to their date
- Description: `description`, `particulars`, `narration`, `remarks`, `payee`, `memo`, `name`, `details`, `narrative`, `transaction`
- Amount: `amount`, `value`, `transaction amount` — or separate `debit`/`withdrawal` and `credit`/`deposit` columns
- Direction: a `Dr / Cr` (or `DR/CR`, `debit/credit`) column used with a positive amount column — `DR` is money out, `CR` is money in; a repeated `Dr / Cr` after `Balance` is ignored
- Category: `category`, `categories` (optional)

Other columns such as `Sl. No.`, `Value Date`, `Chq./Ref.No.` and `Balance` are ignored. Dates and numbers can use several formats (including `1,234.56`, `12,50` and `(45.00)` for negatives). Rows identical to an existing transaction (same date, amount, direction and description) are skipped, so importing the same statement twice is safe. Use `-sign out|in` to force a direction (overrides `Dr / Cr`), `-invert` to flip it, and `-dry-run` to preview.

Example statement with a `Dr / Cr` column:

```csv
Sl. No.,Transaction Date,Value Date,Description,Chq./Ref.No.,Amount,Dr / Cr,Balance,Dr / Cr
1,17-11-2026 13:00,17-11-2026,KOTAK811/63214364,,5000.00,CR,5000.00,CR
2,17-11-2026 15:22,17-11-2026,Ac xfr from gl 11997 to,,5000.00,DR,0,CR
3,17-11-2026 15:27,17-11-2026,UPI/AURG/ UPI-29004,,1.00,DR,29500.00,CR
```

Import rules auto-categorize rows by description. Add them with `finmgmt rule add -pattern "starbucks" -category Dining` or in the TUI under **Settings → Import rules**. A rule matches by `contains` (case-insensitive, default), `equals` (case-insensitive) or `regex` (Go syntax), can be limited to `in` or `out` rows, and runs in priority order (lowest number first → then oldest). The first matching rule wins over the CSV `category` column.

### Multi-currency

Every account carries an ISO currency code (default: the display currency). Account balances, transaction lists and exports stay in the account's own currency, while aggregated values (net worth and its assets/liabilities split, monthly income/expense, category breakdowns, budgets, forecasts and the PDF report) convert into the display currency (`finmgmt config set currency EUR`).

Set a rate with `finmgmt fx set -base USD -quote EUR -rate 0.92 [-date 2027-01-01]`, meaning **1 USD = 0.92 EUR** on that date. Conversions look up the latest rate on or before the relevant date (transaction date for income/expense/budgets, as-of date for net worth), prefer a direct pair and fall back to the inverse pair. Rounding is half away from zero. If no rate exists, values fall back to 1:1 and `finmgmt doctor` reports `rates missing EUR→USD` and fails until a rate is added.

### Splitting expenses with friends

Friends you mention in a split, loan or borrowing are saved automatically and can be selected later (the TUI shows saved friends as checkboxes/selectors in the Friends forms, and `finmgmt friend add NAME` saves one explicitly). Names are case-insensitive; `Me` always refers to you.

- Splits are attached to an existing **outgoing transaction** (in the display currency, not a transfer): the split takes the transaction's amount, date and description. `finmgmt split add -tx 42 -with Alice,Bob` splits that transaction **evenly** among you and the named friends (Me, Alice and Bob: $12 each for a $36 transaction). Add `-no-me` to pay for friends without including yourself.
- `-shares "Me=20,Alice=30"` sets exact amounts (they must add up to the transaction amount) and may include `Me`.
- Even splits distribute leftover cents to the earliest participants (`Me` first, then names in the order given), so shares always sum exactly to the total. Each transaction can have only one friend split; edit its description/date and the split follows, and remove the split before changing its amount or direction.
- In the TUI, press `S` on a transaction (Transactions screen, `2`) or use **Friends → `s`** to pick an unsplit outgoing transaction. Deleting the transaction removes its split too.
- Balances are relative to you: positive means the friend owes you, negative means you owe them. `finmgmt friend list` shows every balance plus totals owed to you and owed by you; `finmgmt friend show Alice` shows their full history with signed changes.
- Record direct IOUs with `finmgmt lend Alice -amount 50` (Alice owes you) and `finmgmt borrow Bob -amount 20` (you owe Bob). `finmgmt settle Alice -amount 15` automatically picks the direction from the current balance; pass `-direction in` (they paid you) or `-direction out` (you paid them) to override it, and `-account Checking` to choose the account.
- Settling also posts a real transaction to that account (defaults to your default account): income when they pay you, expense when you pay them. Deleting the settlement removes both the ledger entry and the account transaction; deleting the transaction directly from Transactions removes the settlement too.
- Friend amounts are shown in the display currency; splits require a transaction whose account is in the display currency. Deleting a friend is blocked while they still have splits or loans.

### PDF reports

`finmgmt report -month 2027-01 -pdf report.pdf` writes a printable monthly statement: income, expense and net cards, net worth, spending and income by category, budgets, the six-month trend and the full transaction list. `finmgmt report -year 2027 -pdf annual.pdf` writes an annual report with monthly totals and yearly category breakdowns. In the TUI, press `p` on the Reports screen to save the monthly report under `~/finmgmt/reports/`.

Long reports paginate automatically, with the table header repeated on every page and a page number in the footer.

### Sync, web dashboard and MCP

`finmgmt` syncs its SQLite database with a self-hosted **finmgmt server** on a VPS. The server keeps a mirror database and serves a read-only web dashboard, the sync API and a hosted MCP endpoint. Local edits and MCP writes merge: the desktop pushes snapshots, while MCP mutations made on the server are recorded as operations and applied locally on the next sync before the merged snapshot is pushed back.

**How sync works**

- A push takes a consistent snapshot with SQLite `VACUUM INTO` and uploads it. A trigger-maintained generation counter makes detecting local changes cheap.
- The server validates the snapshot, migrates it if needed, atomically swaps its mirror and increments its revision. The web dashboard and hosted MCP query that mirror.
- MCP write tools (transactions and goals) update the mirror, bump the server revision and append an operation to the server's operation log. Transactions and goals carry stable UUIDs, so clients can apply those operations locally without relying on auto-increment IDs that might differ between devices. Desktop clients poll for these operations even when they have no local edits, so server-side MCP updates appear automatically.
- Each sync starts by asking `GET /api/v1/changes?since=REV`. Any server MCP operations are applied to the local database; then the client snapshots the merged database and uploads it. The merged push replaces the previous operation log for that revision. A local edit made while offline and an MCP write made online are both preserved.
- Each client records the last synced revision and generation in `~/finmgmt/sync-state.json`; connection settings live in `~/finmgmt/sync.json` (owner-only, never included in the snapshot).
- Pushes carry the last synced revision. If a different client replaced the server snapshot (or the server is otherwise at a non-mergeable revision), uploads return a conflict instead of silently overwriting; use `finmgmt sync now` to merge MCP operations, or `sync push -force` / `sync pull -force` to resolve real conflicts explicitly. A pull saves the previous database to `~/finmgmt/backups/pre-restore-*.db`.
- Connection settings can also come from `FINMGMT_SERVER_URL`, `FINMGMT_SERVER_TOKEN` and `FINMGMT_DEVICE` (environment overrides win over `sync.json`). Non-loopback URLs must use HTTPS.

**Connect from your computer**

```sh
finmgmt sync setup -url https://finance.example.com -token "$TOKEN" -device laptop
finmgmt sync push            # first upload; later pushes apply MCP operations first
finmgmt sync status          # local and remote revision, up-to-date check
finmgmt sync now             # merge MCP changes / push if needed, pull if safe
```

Open the TUI afterwards: every saved entry is pushed immediately and the bottom bar shows `● synced 14:03` (or unsynced/offline queued/conflict/error). If you go offline, entries are saved locally and queued; the next successful connection (or next TUI launch with pending changes) syncs them. While the local database is clean the TUI also checks the server on every sync tick, so MCP writes made on the VPS are pulled, applied locally and reflected on screen within a few seconds automatically. `ctrl+s` syncs immediately. To restore a new device from the server, run `finmgmt sync pull`.

**Host on a VPS**

The server is the same binary: `finmgmt serve` listens on `127.0.0.1:8787` by default. Set a long random token (`openssl rand -hex 32`) via `-token` or `FINMGMT_SERVER_TOKEN`; binding a non-loopback address refuses to start without one. Put it behind a TLS reverse proxy (Caddy is simplest — see `deploy/Caddyfile`).

With systemd on Debian/Ubuntu:

```sh
go build -trimpath -o finmgmt .          # or download a release binary
sudo useradd --system --home /var/lib/finmgmt --shell /usr/sbin/nologin finmgmt
sudo install -m 755 finmgmt /usr/local/bin/finmgmt
sudo cp deploy/finmgmt.service /etc/systemd/system/finmgmt.service
sudoedit /etc/systemd/system/finmgmt.service   # replace the token placeholder
sudo systemctl daemon-reload && sudo systemctl enable --now finmgmt
sudo cp deploy/Caddyfile /etc/caddy/Caddyfile  # set your domain
sudo systemctl reload caddy
```

**Docker one-command setup**

On a fresh Linux VPS with DNS pointing at it and ports 22/80/443 open:

```sh
git clone https://github.com/aurghya-0/finmgmt /opt/finmgmt
cd /opt/finmgmt
sudo bash deploy/docker-setup.sh -d finance.example.com
```

If Docker is not installed yet, add `--install-docker` (installs Docker from `get.docker.com`). The script generates a server token and writes it to `deploy/.env` (mode 600, gitignored), builds the server image, starts the stack, waits for `/healthz`, and prints the token plus ready-to-run client commands.

**If ports 80/443 are free** it bundles Caddy (`deploy/docker-compose.caddy.yml`) for automatic HTTPS. **If another service already owns port 80 or 443**, the script detects that, skips Caddy, and publishes finmgmt on `127.0.0.1:8787` (or the next free loopback port up to `8797` if 8787 is already taken). The chosen port is saved as `FINMGMT_PORT` in `deploy/.env`; override it with `--port PORT` if needed. You can also force either mode with `--with-caddy` or `--no-caddy`.

When the existing service on 80/443 is a **host Caddy** (or a Caddy container with a bind-mounted Caddyfile), the script configures it automatically: it inserts a marker-delimited managed site block for your domain pointing at `127.0.0.1:FINMGMT_PORT`, validates the config, backs it up to `<Caddyfile>.finmgmt.bak`, reloads Caddy and waits for HTTPS. Use `FINMGMT_CADDYFILE=/path/to/Caddyfile` if your Caddy config lives elsewhere, or `--manual-proxy` to skip automatic edits. For other reverse proxies (for example nginx), print the instructions and proxy the domain to `http://127.0.0.1:FINMGMT_PORT` (set `Host` and `X-Forwarded-Proto https`). Rerunning the script updates the same managed block instead of duplicating it.

Manage the stack with (include `-f deploy/docker-compose.caddy.yml` when using bundled Caddy; the script prints the exact commands for the selected mode):

```sh
# bundled Caddy mode
sudo docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.caddy.yml --env-file deploy/.env logs -f
sudo docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.caddy.yml --env-file deploy/.env up -d --build   # after pulling updates
sudo docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.caddy.yml --env-file deploy/.env down

# external reverse proxy mode
sudo docker compose -f deploy/docker-compose.yml --env-file deploy/.env logs -f
sudo docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d --build
```

The mirror database lives in the `finmgmt-data` Docker volume. To set it up manually instead, write `FINMGMT_DOMAIN` and `FINMGMT_SERVER_TOKEN` into `deploy/.env`, then run `docker compose -f deploy/docker-compose.yml [-f deploy/docker-compose.caddy.yml] --env-file deploy/.env up -d --build` from the repository root.

The server stores its mirror at `<data dir>/server.db` (`-db` overrides) with sidecars `server.db.meta.json` for revision metadata and `server.db.ops.json` for pending MCP operation logs, and persists backups of replaced snapshots as `server.db.prev` only during a swap. **Web dashboard endpoints:** `/` (overview with selectable `?month=YYYY-MM` and the five most recent transactions), `/transactions` (search/filter), `/reports` (yearly summaries and category totals with `?year=YYYY`), `/reports/monthly.pdf?month=YYYY-MM`, `/reports/yearly.pdf?year=YYYY`, `/friends`. When a token is configured, the web UI uses a login form and cookie session; API and MCP clients use `Authorization: Bearer TOKEN`. `GET /healthz` is public. The web dashboard itself is read-only; updates can come from MCP write tools or from synced CLI/TUI snapshots.

**MCP**

The web server hosts the MCP endpoint — there is no separate local MCP process. `finmgmt serve` exposes Streamable HTTP MCP at `https://finance.example.com/mcp` (Bearer token required), backed by the synced database mirror:

```json
{
  "mcpServers": {
    "finmgmt": {
      "type": "http",
      "url": "https://finance.example.com/mcp",
      "headers": { "Authorization": "Bearer YOUR_TOKEN" }
    }
  }
}
```

Read tools: `get_overview`, `list_accounts`, `list_transactions`, `get_transaction`, `list_categories`, `get_report`, `list_budgets`, `list_goals`, `list_bills`, `get_friends`.

Write tools: `add_transaction`, `edit_transaction`, `delete_transaction`, `add_goal`, `contribute_goal`. Writes update the server mirror immediately, are recorded in the server operation log, and sync back to the desktop app on the next sync (which applies them locally and pushes the merged snapshot back). Transactions and goals include a stable `uuid`; pass `uuid` to edit/delete/read calls when possible because numeric IDs can change after merging snapshots. Monetary values in MCP results are decimal strings in major units; summaries include the `currency` code and `symbol`.

## Settings

The Settings screen (`9`) manages:

- **Currency** - display currency for the whole app (aggregates and symbols)
- **Default account** - pre-filled in new entry forms
- **Theme** - `default`, `high-contrast` or `mono` (colour-free)
- **Import rules** - manage CSV auto-categorization rules
- **Tags** - add, list and delete transaction tags
- **Saved filters** - delete saved filters (apply them from the Transactions filter form)
- **Backup now** - creates a snapshot on demand
- **Data folder / Database** - read-only locations

## Data and backups

- The database uses SQLite in WAL mode with schema migrations applied automatically.
- At most one backup is made per day, the first time the app runs, and the last 14 are kept. `finmgmt backup restore <file|latest>` replaces the live database (the current one is saved aside first).
- Optional sync metadata lives beside the database: `sync.json` (server URL/token/device, mode 0600) and `sync-state.json` (last synced revision/generation). They are local files and are never included in database snapshots or backups.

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
  mcp/        MCP tool registry and Streamable HTTP handler used by the web server
  pdfreport/  monthly PDF report rendering
  server/     self-hosted sync API, web dashboard and hosted MCP
  store/      all database queries
  syncapi/    sync wire types and headers shared by client and server
  syncer/     sync client, config/state and snapshot apply
  tui/        Bubble Tea interface
  version/    build metadata injected at release time
deploy/       Dockerfile, compose stack, docker-setup.sh, systemd unit and Caddyfiles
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
task test:short            # fast unit loop (go test -short)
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
