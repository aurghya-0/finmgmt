package store

import (
	"database/sql"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
)

var sqlErrNoRows = sql.ErrNoRows

// MonthSummary aggregates income and expenses for a month (YYYY-MM),
// excluding transfers between accounts.
func (s *Store) MonthSummary(month string) (model.MonthSummary, error) {
	m := model.MonthSummary{Month: month}
	err := s.DB.QueryRow(`
		SELECT COALESCE(SUM(CASE WHEN direction = 'in'  THEN amount ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN direction = 'out' THEN amount ELSE 0 END), 0)
		FROM transactions
		WHERE substr(date, 1, 7) = ? AND transfer_group IS NULL`, month).
		Scan(&m.Income, &m.Expense)
	return m, err
}

// CategoryBreakdown totals transactions per category for a month, largest
// first. direction is "in" or "out".
func (s *Store) CategoryBreakdown(month, direction string) ([]model.CategoryTotal, error) {
	rows, err := s.DB.Query(`
		SELECT COALESCE(c.name, 'Uncategorized'), COALESCE(c.kind, 'expense'), SUM(t.amount)
		FROM transactions t
		LEFT JOIN categories c ON c.id = t.category_id
		WHERE substr(t.date, 1, 7) = ? AND t.direction = ? AND t.transfer_group IS NULL
		GROUP BY t.category_id
		ORDER BY SUM(t.amount) DESC`, month, direction)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.CategoryTotal
	for rows.Next() {
		var c model.CategoryTotal
		if err := rows.Scan(&c.Category, &c.Kind, &c.Total); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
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

// NetWorthAt returns total account value (opening balances plus every
// transaction) as of the end of date (YYYY-MM-DD, inclusive).
func (s *Store) NetWorthAt(date string) (int64, error) {
	var worth int64
	err := s.DB.QueryRow(`
		SELECT (SELECT COALESCE(SUM(opening_balance), 0) FROM accounts) +
		       COALESCE((SELECT SUM(CASE WHEN direction = 'in' THEN amount ELSE -amount END)
		                 FROM transactions WHERE date <= ?), 0)`, date).Scan(&worth)
	return worth, err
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
