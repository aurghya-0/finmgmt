# finmgmt remediation plan

Status: Sprints 1–7 complete — all planned items (Phase 0, Phase 1, 2.1–2.7, Phase 3 3.1–3.6) done.

## Guiding constraints

- **Migrations are append-only**: schema changes start at **v3** in `internal/db/schema.go`; never edit v1/v2. Each PR adding a migration also adds the pre-migration backup (0.3) first.
- **Feature parity**: every new feature gets a CLI command and a TUI path, per project convention.
- **No new SQLite deps**: stay on `modernc.org/sqlite`.
- **Every phase ends green**: `gofmt`, `go vet`, `go test -race -shuffle=on ./...`, `golangci-lint run`.

---

## Phase 0 — Quick wins & correctness hardening (1–2 days)

| # | Item | Files | Approach | Verification | Status |
|---|------|-------|----------|--------------|--------|
| 0.1 | FK errors by code, not text | `store/store.go` | Pre-check referencing rows with `SELECT COUNT(*)` inside a tx; return friendly `errInvalid(...)`; remove `strings.Contains("FOREIGN KEY")` | `store_test.go`: in-use account/category delete returns friendly error | DONE |
| 0.2 | Connection-safe pragmas | `db/db.go` | Put `_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)` in the DSN; drop post-open `Exec` loop | `db_test.go`: reconnect still enforces FK | DONE |
| 0.3 | Backup before migrating | `db/db.go`, `backup/backup.go` | If pending migrations on an existing non-empty DB, `VACUUM INTO <dir>/pre-migrate-<stamp>.db` before running them | Test: v1 DB file opened with v2 pending produces snapshot | DONE |
| 0.4 | Integrity check in doctor & restore | `store/store.go`, `cli/doctor.go`, `backup/backup.go` | `PRAGMA quick_check` surfaced in doctor; `backup.Restore` validates staged file and refuses swap on failure; add `doctor_test.go` | Corrupt copy fails restore; doctor prints check line | DONE |
| 0.5 | Atomic CSV import | `csvio/csvio.go`, `store/store.go` | Run all inserts in one tx; parse errors stay counted/skipped; any DB error rolls back; dedupe inside the tx | Test: DB error leaves 0 rows; valid import counts unchanged | DONE |
| 0.6 | Transfer atomicity regression test | `store/store_test.go` | `AddTransfer` already uses a tx — add failing-second-insert test asserting no orphan leg | `TestAddTransferRollback` | DONE |
| 0.7 | Housekeeping | `.gitignore`, `README.md` | Add `.idea/`; document `finmgmt category add/list/rm` in README CLI reference | `git status` clean | DONE |

---

## Phase 1 — TUI/UX polish (2–3 days)

| # | Item | Files | Approach | Verification | Status |
|---|------|-------|----------|--------------|--------|
| 1.1 | Status messages auto-clear | `tui/app.go` | `statusSeq`/`statusUntil`; `tea.Tick(3s)` after setting; clear on matching tick | `app_test.go`: status clears after tick | DONE |
| 1.2 | Palette fuzzy matching + broader actions | `tui/app.go`, `tui/util.go` | `fuzzyMatch` (subsequence + prefix bonus, ranked); add budget/goal/contribute/pay-due/export-PDF/backup commands | Matcher unit tests; palette actions | DONE |
| 1.3 | Narrow-terminal layout | `tui/app.go`, `tui/util.go` | Under 70 cols replace sidebar with compact tab strip + key hints; audit 40/60/69 col widths | Render tests at multiple widths | DONE |
| 1.4 | Theme / accessibility | `tui/styles.go`, `tui/settings.go`, `store/store.go` | `theme` setting: `default`, `high-contrast`, `mono`; verify `NO_COLOR`, override in mono if needed | Snapshot tests per theme | DONE |
| 1.5 | Inline form validation | `tui/form.go` + call sites | `Validate func(string) error` on `fieldSpec`, run on tab/enter | Form unit tests | DONE |
| 1.6 | Undo stack | `tui/app.go` | Bounded stack (20) of undo closures for delete/edit/payment | LIFO order + bound tests | DONE |

Note on 1.4: verified `termenv` already honours `NO_COLOR`; no override needed. Theme setting (`default`, `high-contrast`, `mono`) added to Settings. `tui.SetClock` provides deterministic time for tests/screenshots.
Note on 1.6: undo stack (limit 20) covers deletes, transaction/bill/account/goal/budget edits and goal contributions. Bill payment undo is deferred (needs a store-level reversal helper for `bill_payments` + `next_due`).

---

## Phase 2 — Features

Each epic = **one migration (v3, v4, …) + store + CLI + TUI + tests + README**.

Note on 2.1: implemented as migration v3 (`import_rules`), `store/rules.go` (`AddRule`, `Rules`, `RuleByID`, `DeleteRule`, `NewRuleMatcher`, `MatchRule`), CLI `rule add|list|rm`, TUI Settings → Import rules (`n` new, `d` delete with undo). Confirmed precedence: first rule by `priority` (lower first, then id) wins over the CSV category column; `contains`/`equals` are case-insensitive, `regex` uses Go syntax and is case-sensitive; `direction` is `any`/`in`/`out`. Rules cascade-delete with their category.
Note on 2.2: implemented as migration v4 (`bills.direction` default `'out'`, CHECK in/out). `PayBill` posts in the bill's direction; CLI `bill add/edit -in|-out` with `recurring` alias; TUI Recurring screen has a Direction selector and signed amounts; `forecast` nets recurring income against bills; dashboard lists upcoming recurring items signed. TUI screen label changed from "Bills" to "Recurring".

### 2.1 Import rules / auto-categorization — DONE
- **v3**: `import_rules(id, pattern, match_kind CHECK in ('contains','equals','regex'), category_id, direction, priority)`.
- `store/rules.go`: CRUD + `MatchRule(desc, direction)`; compiled regexes cached per import.
- `csvio.Import`: rule match before CSV category column.
- CLI: `rule add -pattern ... -category ...`, `rule list`, `rule rm`. TUI: Settings screen.
- Tests: precedence, invalid regex rejected, import integration.
- Decision: rule > CSV category.

### 2.2 Recurring transactions for income too — DONE
- **v4**: `ALTER TABLE bills ADD COLUMN direction TEXT NOT NULL DEFAULT 'out' CHECK (direction IN ('in','out'))`; label "Bills" → "Recurring" (`bill` CLI stays alias).
- `PayBill` inserts `direction = b.Direction`; forecast nets income; CLI `-in`/`-out`; TUI selector.
- Tests: income posting, mixed forecast, migration default 'out'.

Note on 2.3: implemented as migration v5 (`transaction_splits(id, transaction_id ON DELETE CASCADE, category_id, amount CHECK > 0, note)` with indexes). Decisions applied: ≥2 legs required and legs must sum exactly to the transaction amount; non-positive amounts and missing/unknown categories rejected; transaction `category_id` is stored NULL when splits exist; edits replace all legs atomically (a failed edit leaves the original untouched); `edit -category`/TUI single category clears splits; transaction delete cascades legs; deleting a category used only by a split leg is refused ("still used by transactions or bills (including split legs)"). Reports (`CategoryBreakdown`) and budgets read through shared `categoryLegsSQL`; the category filter matches any leg; CLI `add -split`/`edit -split` and TUI transaction-form Split field (`Category:Amount, ...`) share `store.ParseSplitSpec`; TUI edit/undo/delete-undo preserve splits; PDF transactions table renders indented split leg rows (`splitLegRows`).

### 2.3 Split transactions — DONE
- **v5**: `transaction_splits(id, transaction_id REFERENCES transactions ON DELETE CASCADE, category_id, amount, note)`; invariant `SUM(amount) == transactions.amount`.
- Store accepts `Splits []model.Split`; rejects sum mismatch, non-positive legs, transfers.
- Reporting reads splits through one shared SQL fragment/helper.
- CLI `add -split "Groceries:30,Dining:15"`; TUI sub-form; PDF shows split lines.
- Tests: invariant, totals equal, budgets include splits, PDF rows.
- Decisions: ≥2 legs required; edit behavior.

Note on 2.4: migration v6 adds `budgets.period` (`monthly`/`quarterly`/`yearly`, default monthly) and `budgets.rollover` (0/1). `Budgets(month)` computes the period window containing the month (`Start`/`End`) and spending via `categoryLegsSQL` (split legs included); rollover carry iterates earlier periods from the category's earliest transaction and floors at zero after every period (overspending is absorbed, never carried as debt). `SetBudget` preserves existing period/rollover; `SetBudgetWith` + `BudgetSetting` expose the settings. CLI `budget set -period ... -rollover`, `budget list` prints PERIOD and CARRY; TUI budget form has Period and Rollover selectors, list shows markers (`[q+]`) and the available pool (amount + carry); PDF/CLI/TUI percentages use available. Tests cover window boundaries, 3-month carry, overspend floor, period switch, legacy migration defaults.

### 2.4 Budget rollover + periods — DONE
- **v6**: `ALTER TABLE budgets ADD COLUMN period TEXT NOT NULL DEFAULT 'monthly'`; `ADD COLUMN rollover INTEGER NOT NULL DEFAULT 0`.
- Store computes period window and rollover (recommend floor at 0, document).
- CLI `-period`, `-rollover`; TUI options.
- Tests: boundaries, 3-month carry, period switch.

Note on 2.5: migration v7 adds `tags` (UNIQUE COLLATE NOCASE), `transaction_tags` (both FKs ON DELETE CASCADE) and `saved_filters`. Store: tag CRUD with usage counts; tags are normalized/deduped case-insensitively, auto-created by `AddTransaction`/`UpdateTransaction`/`SetTransactionTags`, loaded with `Transactions`/`TransactionByID`; `TransactionFilter.Tags` uses AND semantics and `tag:name` tokens inside `Search` are extracted as tag requirements. Saved filters store canonical JSON of `store.FilterSpec` (name-based: month/account/category/direction/search/tags/from/to/sort), validated and resolved via `ResolveFilter`, upserted by case-insensitive name. CLI `tag add|list|rm`, `add/edit -tags`, `list -tag` (repeatable/comma), `filter save|list|apply|rm`; TUI form Tags field, quick add `!tag`, filter form Tag + Saved filter selectors, `F` saves the current filter, Settings → Tags and Saved filters managers (delete + undo). Tests: AND semantics, `tag:` search, cascade deletes, JSON round-trip/upsert, validation errors, CLI/TUI flows.

### 2.5 Tags + saved filters — DONE
- **v7**: `tags`, `transaction_tags`, `saved_filters`.
- Store tag CRUD, `TransactionFilter.Tags` (AND), saved-filter CRUD; `tag:foo` in search.
- CLI `tag add/list/rm`, `add -tags`, `list -tag`, `filter save/list/apply`.
- Tests: AND semantics, cascade, JSON round-trip.

Note on 2.6: migration v8 adds `accounts.include_in_networth` (0/1, default 1); account kinds are validated in Go (`checking`, `savings`, `cash`, `credit`, `loan`, `investment`, `asset`). Liability kinds (`credit`, `loan`) report the amount owed: `AccountBalances` grows the balance with outflows and shrinks it with inflows, while asset accounts keep `opening + in - out`. Net worth is assets minus liabilities; `AccountBalance.NetWorthValue()` handles exclusions and `TotalBalance`/`TotalBalance`-based forecast use it. `NetWorthTotalsAt(date)` / `NetWorthTotals()` are the shared helper used by `NetWorthAt`, CLI `account list`/`report`, dashboard/report TUI cards and the PDF report; accounts with `include_in_networth = 0` are ignored. CLI `account add/edit -type ... -include=false`; TUI account form has all kinds plus an Include in net worth selector, dashboard and report screens show ASSETS/LIABILITIES cards, accounts view marks `(excl)`. Tests: credit charge lowers net worth, card payment transfer leaves net worth unchanged, historical totals, exclusion + preserve flag on update, legacy migration default.

### 2.6 Assets vs liabilities in net worth — DONE
- **v8**: account kinds (checking, savings, cash, credit, loan, investment, asset), `include_in_networth` flag; positive credit/loan balance subtracts.
- Dashboard/reports/PDF section assets vs liabilities; one shared query helper.
- CLI `-type credit`; TUI type options + stacked card.
- Tests: credit expense lowers net worth; transfer payment raises correctly.

Note on 2.7: shipped as migration **v10** (v9 was the index): `accounts.currency` backfilled from `display_currency`/`currency` (default USD) and `fx_rates(base, quote, date, rate_micros)` with `CHECK (rate_micros > 0)`. Rate semantics: 1 base = rate_micros/1e6 quote on date; lookups use the latest rate on or before the date, prefer the direct pair then the inverse, convert cents with half-away-from-zero rounding (`ParseFXRate` handles up to 6 decimals). Account balances, transaction lists/exports keep native currency (transaction lists show the account's own symbol; `Transaction.Currency` is populated); aggregations convert to `DisplayCurrency()` (`display_currency` setting else existing `currency`): `NetWorthTotalsAt`/`NetWorthAt`/`TotalBalance`, `MonthSummary`, `CategoryBreakdown`, budget `spentBetween` (fast SQL path when no foreign accounts), forecast bills. Missing rates fall back to 1:1 and `MissingFXRates()` surfaces them in `doctor` (`rates missing EUR→USD`, non-zero exit) until a rate exists. CLI: `account add/edit -currency`, `fx set|list|rm`, `config set currency`; TUI account form has a Currency selector and shows native balances/currencies. Tests cover rate parsing/formatting, half-away-from-zero rounding (direct and inverse), date precedence, direct-over-inverse, cross-currency totals/month summary/category/budgets/net worth and display-currency inversion, missing-rate 1:1 fallback + doctor flag, legacy v9→v10 backfill, CLI/TUI flows.

### 2.7 Multi-currency accounts — DONE
- **v9**: `accounts.currency`, `fx_rates(base, quote, date, rate_micros)`, `display_currency` setting.
- Conversion at aggregation boundaries; integer rates; missing rate fallback flagged in doctor.
- CLI `account add -currency`, `fx set`, `config set currency`. TUI currency field.
- Tests: rounding (document half-up), missing rate, cross-currency report total.
- Decision: defer until 2.1–2.6, or narrow per-account version with manual rates.

---

## Phase 3 — Testing, CI & performance

| # | Item | Files | Approach | Verification | Status |
|---|------|-------|----------|--------------|--------|
| 3.1 | Fuzz tests | `money/money_test.go`, `csvio/csvio_test.go` | `FuzzParse`, `FuzzEval`, `FuzzParseAmount`, `FuzzParseDate`, `FuzzSniffDelimiter` already exist; add `FuzzImport` and a 30s CI fuzz run on Linux | No panics | DONE |
| 3.2 | Index + benchmarks | migration **v10** index `(account_id, date)`; `store/benchmark_test.go` | Bench `AccountBalances`, `Transactions`, `Budgets` at ~10k tx | `-benchmem` before/after | DONE |
| 3.3 | PDF golden test | `pdfreport/pdfreport_test.go` | Deterministic `Generated` date; golden text/bytes | Golden check | DONE |
| 3.4 | Screenshot drift check | `tools/screenshots/main.go`, CI | Inject fixed date (line ~92 uses `time.Now()`); CI runs `go run ./tools/screenshots && git diff --exit-code -- docs/screenshots` | No local diff on rerun | DONE |
| 3.5 | Short test mode | `Taskfile.yml` | `test:short` with `-short`; honor `testing.Short()` | Quick local loop | DONE |
| 3.6 | Doctor tests | `cli/doctor_test.go` | Healthy + integrity failure paths | `go test ./internal/cli` | DONE |

---

Note on Phase 3: 3.1 added `FuzzImport` and a 30s Linux CI fuzz step (`go test ./internal/csvio -run=^$ -fuzz=FuzzImport -fuzztime=30s`). 3.2 shipped the composite index as migration **v9** (`idx_transactions_account_date` on `transactions(account_id, date)`), the next free version at the time; multi-currency will use the following free version. Benchmarks live in `internal/store/benchmark_test.go` (`BenchmarkAccountBalances`, `BenchmarkTransactions`, `BenchmarkBudgets`, 10k transactions, `task bench`). 3.3 golden test `TestGoldenReport` uses a fixed `Generated` date, `SetModificationDate`/`SetCatalogSort(true)` for byte determinism and `testdata/report-golden.pdf` (regenerate with `UPDATE_GOLDEN=1 go test ./internal/pdfreport -run TestGoldenReport`). 3.6 doctor tests cover healthy output and a corrupted-data-page integrity failure; `cmdDoctor` now reports the integrity error before querying records.

## Execution order

1. **Sprint 1 (~2d)** — Phase 0 (0.1–0.7).
2. **Sprint 2 (~3d)** — Phase 1 (1.1–1.6) + 3.4, 3.5.
3. **Sprint 3 (~2d)** — 2.1 + 2.2 (v3–v4).
4. **Sprint 4 (~4d)** — 2.3 splits (v5).
5. **Sprint 5 (~3d)** — 2.4 + 2.5 (v6–v7).
6. **Sprint 6 (~3d)** — 2.6 + Phase 3 fuzz/bench/golden/doctor (v8, v10).
7. **Sprint 7 (separate milestone)** — 2.7 multi-currency (v9) after go-ahead.

## Open decisions

- Import rule precedence (recommend: rule > CSV category).
- Splits: minimum 2 legs and edit behavior.
- Budget rollover floor at zero?
- Multi-currency: in scope now or deferred?
