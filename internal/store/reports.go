package store

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
)

var sqlErrNoRows = sql.ErrNoRows

// MonthSummary aggregates income and expenses for a month (YYYY-MM) in the
// display currency, converting each transaction at its date and excluding
// transfers between accounts.
func (s *Store) MonthSummary(month string) (model.MonthSummary, error) {
	m := model.MonthSummary{Month: month}
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`
		SELECT t.date, t.amount, t.direction, COALESCE(a.currency, '')
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE substr(t.date, 1, 7) = ? AND t.transfer_group IS NULL`, month)
	if err != nil {
		return m, err
	}
	type raw struct {
		date, direction, currency string
		amount                    int64
	}
	var entries []raw
	for rows.Next() {
		var e raw
		if err := rows.Scan(&e.date, &e.amount, &e.direction, &e.currency); err != nil {
			rows.Close()
			return m, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return m, err
	}
	rows.Close()
	for _, e := range entries {
		converted, _, err := s.ConvertCents(e.amount, e.currency, display, e.date)
		if err != nil {
			return m, err
		}
		if e.direction == "in" {
			m.Income += converted
		} else {
			m.Expense += converted
		}
	}
	return m, nil
}

// CategoryBreakdown totals transactions per category for a month in the
// display currency, largest first. direction is "in" or "out".
func (s *Store) CategoryBreakdown(month, direction string) ([]model.CategoryTotal, error) {
	return s.categoryBreakdown(`substr(l.date, 1, 7) = ?`, direction, month)
}

// CategoryBreakdownYear totals transactions per category for a calendar year
// (YYYY) in the display currency, largest first.
func (s *Store) CategoryBreakdownYear(year, direction string) ([]model.CategoryTotal, error) {
	return s.categoryBreakdown(`substr(l.date, 1, 4) = ?`, direction, year)
}

func (s *Store) categoryBreakdown(dateWhere, direction, dateValue string) ([]model.CategoryTotal, error) {
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`
		SELECT l.category_id, COALESCE(c.name, 'Uncategorized'), COALESCE(c.kind, 'expense'),
		       l.date, l.amount, COALESCE(a.currency, '')
		FROM (`+categoryLegsSQL+`) l
		JOIN accounts a ON a.id = l.account_id
		LEFT JOIN categories c ON c.id = l.category_id
		WHERE `+dateWhere+` AND l.direction = ? AND l.transfer_group IS NULL
		ORDER BY l.category_id`, dateValue, direction)
	if err != nil {
		return nil, err
	}
	type raw struct {
		catID          sql.NullInt64
		name, kind     string
		date, currency string
		amount         int64
	}
	var entries []raw
	for rows.Next() {
		var e raw
		if err := rows.Scan(&e.catID, &e.name, &e.kind, &e.date, &e.amount, &e.currency); err != nil {
			rows.Close()
			return nil, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	type agg struct {
		total int64
		name  string
		kind  string
	}
	byCat := map[int64]*agg{}
	var order []int64
	for _, e := range entries {
		converted, _, err := s.ConvertCents(e.amount, e.currency, display, e.date)
		if err != nil {
			return nil, err
		}
		key := int64(0)
		if e.catID.Valid {
			key = e.catID.Int64
		}
		a, ok := byCat[key]
		if !ok {
			a = &agg{name: e.name, kind: e.kind}
			byCat[key] = a
			order = append(order, key)
		}
		a.total += converted
	}
	out := make([]model.CategoryTotal, 0, len(order))
	for _, key := range order {
		a := byCat[key]
		out = append(out, model.CategoryTotal{Category: a.name, Kind: a.kind, Total: a.total})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Total > out[j].Total })
	return out, nil
}

// MonthlyTotals returns summaries for the n months ending at endMonth
// (inclusive), oldest first, including empty months.
func (s *Store) MonthlyTotals(n int, endMonth string) ([]model.MonthSummary, error) {
	end, err := time.Parse("2006-01", endMonth)
	if err != nil {
		return nil, err
	}
	out := make([]model.MonthSummary, 0, n)
	for i := n - 1; i >= 0; i-- {
		month := end.AddDate(0, -i, 0).Format("2006-01")
		m, err := s.MonthSummary(month)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// NetWorthTotalsAt returns total assets and total liabilities (positive
// amounts owed) as of the end of date (YYYY-MM-DD, inclusive). Accounts with
// include_in_networth = 0 are ignored; liability kinds (credit, loan) report
// their balance owed, asset kinds their value.
func (s *Store) NetWorthTotalsAt(date string) (assets, liabilities int64, err error) {
	if _, perr := time.Parse("2006-01-02", date); perr != nil {
		return 0, 0, fmt.Errorf("invalid date %q", date)
	}
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`
		SELECT a.kind, a.include_in_networth, COALESCE(a.currency, ''),
		       a.opening_balance + COALESCE((SELECT SUM(CASE
		           WHEN a.kind IN ('credit', 'loan')
		                THEN CASE WHEN t.direction = 'out' THEN t.amount ELSE -t.amount END
		                ELSE CASE WHEN t.direction = 'in' THEN t.amount ELSE -t.amount END
		           END)
		           FROM transactions t WHERE t.account_id = a.id AND t.date <= ?), 0)
		FROM accounts a`, date)
	if err != nil {
		return 0, 0, err
	}
	type raw struct {
		kind, currency string
		inc            int
		balance        int64
	}
	var entries []raw
	for rows.Next() {
		var e raw
		if err := rows.Scan(&e.kind, &e.inc, &e.currency, &e.balance); err != nil {
			rows.Close()
			return 0, 0, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, 0, err
	}
	rows.Close()
	for _, e := range entries {
		if e.inc == 0 {
			continue
		}
		currency := e.currency
		if strings.TrimSpace(currency) == "" {
			currency = display
		}
		converted, _, err := s.ConvertCents(e.balance, currency, display, date)
		if err != nil {
			return 0, 0, err
		}
		if e.kind == "credit" || e.kind == "loan" {
			liabilities += converted
		} else {
			assets += converted
		}
	}
	return assets, liabilities, nil
}

// NetWorthTotals returns today's assets and liabilities using the same shared
// calculation as the historical helpers.
func (s *Store) NetWorthTotals() (assets, liabilities int64, err error) {
	return s.NetWorthTotalsAt("9999-12-31")
}

// NetWorthAt returns total net worth (assets minus liabilities) as of the end
// of date (YYYY-MM-DD, inclusive).
func (s *Store) NetWorthAt(date string) (int64, error) {
	assets, liabilities, err := s.NetWorthTotalsAt(date)
	if err != nil {
		return 0, err
	}
	return assets - liabilities, nil
}

// NetWorthHistory returns net worth at the end of each of the last n months
// ending at endMonth, oldest first.
func (s *Store) NetWorthHistory(endMonth string, n int) ([]model.MonthPoint, error) {
	end, err := time.Parse("2006-01", endMonth)
	if err != nil {
		return nil, err
	}
	out := make([]model.MonthPoint, 0, n)
	for i := n - 1; i >= 0; i-- {
		month := end.AddDate(0, -i, 0)
		lastDay := time.Date(month.Year(), month.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		worth, err := s.NetWorthAt(lastDay.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		out = append(out, model.MonthPoint{Month: month.Format("2006-01"), Worth: worth})
	}
	return out, nil
}
