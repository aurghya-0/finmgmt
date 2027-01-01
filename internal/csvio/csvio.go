// Package csvio imports bank CSV statements and exports transactions.
package csvio

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// ImportOptions controls how a statement is interpreted.
type ImportOptions struct {
	AccountID int64
	Sign      string // "auto" (default), "out" or "in"
	Invert    bool
	DryRun    bool
}

// ImportResult summarises an import run.
type ImportResult struct {
	Imported int
	Skipped  int // duplicates
	Failed   int
	Errors   []string
}

type columns struct {
	date, description, amount, debit, credit, category, direction int
}

func (c columns) ok() bool {
	return c.date >= 0 && (c.amount >= 0 || c.debit >= 0 || c.credit >= 0)
}

var aliases = map[string][]string{
	"date":        {"date", "transaction date", "txn date", "trans date", "posted date", "posting date", "value date", "book date"},
	"description": {"description", "particulars", "narration", "remarks", "payee", "memo", "name", "details", "narrative", "transaction", "transaction details"},
	"amount":      {"amount", "value", "transaction amount"},
	"debit":       {"debit", "withdrawal", "withdrawals", "money out", "paid out"},
	"credit":      {"credit", "deposit", "deposits", "money in", "paid in"},
	"category":    {"category", "categories"},
	"direction":   {"dr / cr", "dr/cr", "drcr", "dr cr", "cr / dr", "cr/dr", "debit/credit", "debit / credit", "type", "transaction type"},
	"balance":     {"balance", "closing balance", "running balance"},
}

func normalizeHeader(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, ".", " ")
	return strings.Join(strings.Fields(s), " ")
}

func matchColumn(header []string, kind string) int {
	for i, h := range header {
		for _, alias := range aliases[kind] {
			if h == alias {
				return i
			}
		}
	}
	return -1
}

func matchAlias(h string, list []string) bool {
	for _, a := range list {
		if h == a {
			return true
		}
	}
	return false
}

// matchDirection finds the transaction-direction column (e.g. "Dr / Cr"). Some
// statements repeat "Dr / Cr" after "Balance"; skip columns after the balance
// column when possible and prefer the one closest to Amount.
func matchDirection(header []string) int {
	amount := matchColumn(header, "amount")
	balance := matchColumn(header, "balance")
	best := -1
	for i, h := range header {
		if !matchAlias(h, aliases["direction"]) {
			continue
		}
		if balance >= 0 && i > balance {
			continue
		}
		if amount >= 0 {
			if best < 0 || absInt(i-amount) < absInt(best-amount) {
				best = i
			}
		} else if best < 0 {
			best = i
		}
	}
	return best
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func mapColumns(header []string) columns {
	return columns{
		date:        matchColumn(header, "date"),
		description: matchColumn(header, "description"),
		amount:      matchColumn(header, "amount"),
		debit:       matchColumn(header, "debit"),
		credit:      matchColumn(header, "credit"),
		category:    matchColumn(header, "category"),
		direction:   matchDirection(header),
	}
}

func sniffDelimiter(data string) rune {
	line := data
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = line[:i]
	}
	best, bestCount := ',', 0
	for _, d := range []rune{',', ';', '\t'} {
		if n := strings.Count(line, string(d)); n > bestCount {
			best, bestCount = d, n
		}
	}
	return best
}

var dateLayouts = []string{
	"2006-01-02", "2006/01/02", "01/02/2006", "1/2/2006",
	"02-01-2006", "2 Jan 2006", "Jan 2, 2006", "Jan 2 2006", "02.01.2006",
}

// timeSuffix matches a trailing clock time such as " 13:00", ":05" or
// "T09:12:33", including optional fractional seconds and AM/PM.
var timeSuffix = regexp.MustCompile(`[ T]\d{1,2}:\d{2}(?::\d{2})?(?:\.\d+)?(?:\s*(?i:[ap]m))?$`)

func parseDateLayouts(s string) (string, bool) {
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func parseDate(s string) (string, error) {
	s = strings.TrimSpace(s)
	if out, ok := parseDateLayouts(s); ok {
		return out, nil
	}
	if base := timeSuffix.ReplaceAllString(s, ""); base != s {
		if out, ok := parseDateLayouts(strings.TrimSpace(base)); ok {
			return out, nil
		}
	}
	return "", fmt.Errorf("unrecognized date %q", s)
}

// parseDrCr reads a DR/CR style direction cell. DR means money out, CR money in.
func parseDrCr(s string) (string, bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ".")
	switch s {
	case "DR", "D", "DEBIT", "OUT", "WITHDRAWAL", "WITHDRAW":
		return "out", true
	case "CR", "C", "CREDIT", "IN", "DEPOSIT":
		return "in", true
	}
	return "", false
}

// parseAmount reads a statement amount, tolerating currency symbols, thousands
// separators, decimal commas and accounting-style parentheses for negatives.
func parseAmount(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	neg := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		neg = true
		s = s[1 : len(s)-1]
	}
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '.' || r == ',' || r == '-' {
			b.WriteRune(r)
		}
	}
	raw := b.String()
	if raw == "" {
		return 0, fmt.Errorf("unrecognized amount %q", s)
	}
	if strings.Contains(raw, ",") && !strings.Contains(raw, ".") {
		if i := strings.LastIndex(raw, ","); len(raw)-i-1 == 2 {
			raw = raw[:i] + "." + raw[i+1:]
		}
	}
	v, err := money.Parse(raw)
	if err != nil {
		return 0, fmt.Errorf("unrecognized amount %q", s)
	}
	if neg {
		v = -v
	}
	return v, nil
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return row[i]
}

// Import reads a bank statement and adds its rows to account. Rows that match
// an existing transaction (same date, amount, direction and description) are
// skipped. Categories are assigned from the first matching import rule, then
// from the CSV category column; rules take precedence over the file.
func Import(s *store.Store, account model.Account, r io.Reader, opts ImportOptions) (ImportResult, error) {
	var res ImportResult
	data, err := io.ReadAll(r)
	if err != nil {
		return res, err
	}
	reader := csv.NewReader(strings.NewReader(string(data)))
	reader.Comma = sniffDelimiter(string(data))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return res, err
	}
	if len(records) == 0 {
		return res, fmt.Errorf("empty CSV file")
	}

	header := make([]string, len(records[0]))
	for i, h := range records[0] {
		header[i] = normalizeHeader(h)
	}
	cols := mapColumns(header)
	rows := records[1:]
	if !cols.ok() {
		// No recognizable header: assume date, description, amount columns.
		cols = columns{date: 0, description: 1, amount: 2, debit: -1, credit: -1, category: -1}
		rows = records
		if !cols.ok() {
			return res, fmt.Errorf("could not find date/amount columns (header row expected)")
		}
	}

	sign := opts.Sign
	if sign == "" {
		sign = "auto"
	}

	matcher, err := s.NewRuleMatcher()
	if err != nil {
		return res, err
	}

	// Parse and validate all rows first. Category lookups run before the write
	// transaction because the connection pool has a single connection.
	type pending struct {
		rowNum int
		tx     model.NewTransaction
	}
	var pendingRows []pending
	for i, row := range rows {
		rowNum := i + 2
		if i == 0 && len(rows) == len(records) {
			rowNum = i + 1
		}
		date, err := parseDate(cell(row, cols.date))
		if err != nil {
			res.Failed++
			if len(res.Errors) < 10 {
				res.Errors = append(res.Errors, fmt.Sprintf("row %d: %v", rowNum, err))
			}
			continue
		}
		desc := strings.TrimSpace(cell(row, cols.description))

		var amount int64
		var direction string
		if cols.amount >= 0 {
			v, err := parseAmount(cell(row, cols.amount))
			if err != nil {
				res.Failed++
				if len(res.Errors) < 10 {
					res.Errors = append(res.Errors, fmt.Sprintf("row %d: %v", rowNum, err))
				}
				continue
			}
			if v == 0 {
				continue
			}
			amount = abs(v)
			if cols.direction >= 0 {
				if d, ok := parseDrCr(cell(row, cols.direction)); ok {
					direction = d
				}
			}
			if direction == "" {
				if v < 0 {
					direction = "out"
				} else {
					direction = "in"
				}
			}
			switch sign {
			case "out":
				direction = "out"
			case "in":
				direction = "in"
			}
		} else {
			debit, _ := parseAmount(cell(row, cols.debit))
			credit, _ := parseAmount(cell(row, cols.credit))
			switch {
			case debit != 0:
				direction, amount = "out", abs(debit)
			case credit != 0:
				direction, amount = "in", abs(credit)
			default:
				continue
			}
		}
		if opts.Invert {
			if direction == "in" {
				direction = "out"
			} else {
				direction = "in"
			}
		}

		var catID *int64
		if ruleCat, ok := matcher.Match(desc, direction); ok {
			id := ruleCat
			catID = &id
		} else if name := strings.TrimSpace(cell(row, cols.category)); name != "" {
			if c, err := s.CategoryByName(name); err == nil {
				catID = &c.ID
			}
		}

		pendingRows = append(pendingRows, pending{rowNum: rowNum, tx: model.NewTransaction{
			AccountID: account.ID, CategoryID: catID, Amount: amount,
			Direction: direction, Description: desc, Date: date,
		}})
	}

	// Dedupe against the database and rows already accepted in this run. The
	// whole write is one transaction: any database error rolls back the batch.
	seen := map[string]bool{}
	dedupeKey := func(t model.NewTransaction) string {
		return fmt.Sprintf("%s\x00%d\x00%s\x00%s", t.Date, t.Amount, t.Direction, t.Description)
	}
	exists := func(check func() (bool, error), key string) (bool, error) {
		if seen[key] {
			return true, nil
		}
		return check()
	}

	if opts.DryRun {
		for _, p := range pendingRows {
			key := dedupeKey(p.tx)
			dup, err := exists(func() (bool, error) {
				return s.TransactionExists(account.ID, p.tx.Date, p.tx.Amount, p.tx.Direction, p.tx.Description)
			}, key)
			if err != nil {
				return res, err
			}
			if dup {
				res.Skipped++
				continue
			}
			seen[key] = true
			res.Imported++
		}
		return res, nil
	}

	imported, skipped := 0, 0
	err = s.WithTx(func(tx *sql.Tx) error {
		for _, p := range pendingRows {
			key := dedupeKey(p.tx)
			dup, err := exists(func() (bool, error) {
				return s.TransactionExistsTx(tx, account.ID, p.tx.Date, p.tx.Amount, p.tx.Direction, p.tx.Description)
			}, key)
			if err != nil {
				return err
			}
			if dup {
				skipped++
				continue
			}
			if _, err := s.AddTransactionTx(tx, p.tx); err != nil {
				res.Failed++
				if len(res.Errors) < 10 {
					res.Errors = append(res.Errors, fmt.Sprintf("row %d: %v", p.rowNum, err))
				}
				return err
			}
			seen[key] = true
			imported++
		}
		return nil
	})
	if err != nil {
		res.Imported = 0
		return res, err
	}
	res.Imported += imported
	res.Skipped += skipped
	return res, nil
}

// Export writes transactions as CSV with amounts in major units.
func Export(w io.Writer, txs []model.Transaction) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"date", "account", "category", "direction", "amount", "description", "notes"}); err != nil {
		return err
	}
	for _, t := range txs {
		amount := strconv.FormatInt(t.Amount/100, 10) + "." + fmt.Sprintf("%02d", t.Amount%100)
		if err := cw.Write([]string{
			t.Date, t.AccountName, t.CategoryName, t.Direction, amount, t.Description, t.Notes,
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
