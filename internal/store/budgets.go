package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
)

// ValidBudgetPeriods are the supported budget windows.
var ValidBudgetPeriods = []string{"monthly", "quarterly", "yearly"}

// ValidBudgetPeriod reports whether p is a supported budget period.
func ValidBudgetPeriod(p string) bool {
	for _, v := range ValidBudgetPeriods {
		if v == p {
			return true
		}
	}
	return false
}

func normalizeBudgetPeriod(p string) (string, error) {
	p = strings.ToLower(strings.TrimSpace(p))
	if p == "" {
		p = "monthly"
	}
	if !ValidBudgetPeriod(p) {
		return "", fmt.Errorf("period must be one of %v", ValidBudgetPeriods)
	}
	return p, nil
}

// BudgetSetting is the stored configuration of a category budget, without
// spending calculations.
type BudgetSetting struct {
	CategoryID int64
	Amount     int64
	Period     string
	Rollover   bool
}

// BudgetSetting fetches the stored budget configuration for a category.
func (s *Store) BudgetSetting(categoryID int64) (*BudgetSetting, error) {
	var st BudgetSetting
	var roll int
	err := s.DB.QueryRow(`SELECT category_id, amount, period, rollover FROM budgets WHERE category_id = ?`, categoryID).
		Scan(&st.CategoryID, &st.Amount, &st.Period, &roll)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if st.Period == "" {
		st.Period = "monthly"
	}
	st.Rollover = roll != 0
	return &st, nil
}

// SetBudgetWith creates or updates a category budget with its period and
// rollover settings.
func (s *Store) SetBudgetWith(categoryID, amount int64, period string, rollover bool) error {
	if amount < 0 {
		return errInvalid("budget must not be negative")
	}
	p, err := normalizeBudgetPeriod(period)
	if err != nil {
		return err
	}
	roll := 0
	if rollover {
		roll = 1
	}
	_, err = s.DB.Exec(`INSERT INTO budgets(category_id, amount, period, rollover) VALUES(?, ?, ?, ?)
		ON CONFLICT(category_id) DO UPDATE SET amount = excluded.amount, period = excluded.period, rollover = excluded.rollover`,
		categoryID, amount, p, roll)
	return err
}

// SetBudget creates or updates the monthly budget for a category, preserving
// any existing period and rollover settings.
func (s *Store) SetBudget(categoryID, amount int64) error {
	period, rollover := "monthly", false
	if st, err := s.BudgetSetting(categoryID); err == nil {
		period, rollover = st.Period, st.Rollover
	}
	return s.SetBudgetWith(categoryID, amount, period, rollover)
}

// DeleteBudget removes a category's budget.
func (s *Store) DeleteBudget(categoryID int64) error {
	_, err := s.DB.Exec(`DELETE FROM budgets WHERE category_id = ?`, categoryID)
	return err
}

// budgetWindow returns the period window containing anchorDate.
func budgetWindow(period, anchorDate string) (start, end time.Time, err error) {
	t, err := time.Parse("2006-01-02", anchorDate)
	if err != nil {
		return start, end, fmt.Errorf("invalid date %q", anchorDate)
	}
	switch period {
	case "quarterly":
		firstMonth := time.Month(((int(t.Month())-1)/3)*3 + 1)
		start = time.Date(t.Year(), firstMonth, 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(0, 3, -1)
	case "yearly":
		start = time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
		end = time.Date(t.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)
	default: // monthly
		start = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		end = start.AddDate(0, 1, -1)
	}
	return start, end, nil
}

func nextBudgetWindow(period string, start time.Time) (time.Time, time.Time) {
	var next time.Time
	switch period {
	case "quarterly":
		next = start.AddDate(0, 3, 0)
	case "yearly":
		next = start.AddDate(1, 0, 0)
	default:
		next = start.AddDate(0, 1, 0)
	}
	_, end, _ := budgetWindow(period, next.Format("2006-01-02"))
	return next, end
}

// spentBetween totals outgoing spending allocated to categoryID in the
// inclusive date range, counting split legs individually and converting foreign
// accounts into the display currency at each transaction's date.
func (s *Store) spentBetween(categoryID int64, start, end string) (int64, error) {
	foreign, err := s.hasForeignAccounts()
	if err != nil {
		return 0, err
	}
	if !foreign {
		var spent int64
		err := s.DB.QueryRow(`SELECT COALESCE(SUM(l.amount), 0)
			FROM (`+categoryLegsSQL+`) l
			WHERE l.category_id = ?
			  AND l.direction = 'out'
			  AND l.transfer_group IS NULL
			  AND l.date >= ? AND l.date <= ?`, categoryID, start, end).Scan(&spent)
		return spent, err
	}
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`SELECT l.date, l.amount, COALESCE(a.currency, '')
		FROM (`+categoryLegsSQL+`) l
		JOIN accounts a ON a.id = l.account_id
		WHERE l.category_id = ?
		  AND l.direction = 'out'
		  AND l.transfer_group IS NULL
		  AND l.date >= ? AND l.date <= ?`, categoryID, start, end)
	if err != nil {
		return 0, err
	}
	type raw struct {
		date, currency string
		amount         int64
	}
	var entries []raw
	for rows.Next() {
		var e raw
		if err := rows.Scan(&e.date, &e.amount, &e.currency); err != nil {
			rows.Close()
			return 0, err
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	var spent int64
	for _, e := range entries {
		converted, _, err := s.ConvertCents(e.amount, e.currency, display, e.date)
		if err != nil {
			return 0, err
		}
		spent += converted
	}
	return spent, nil
}

// budgetCarry computes unused money rolled forward from all periods before
// currentStart. The carry never drops below zero (an overspent period is
// absorbed, not carried as debt).
func (s *Store) budgetCarry(categoryID, amount int64, period string, currentStart time.Time) (int64, error) {
	var earliest string
	err := s.DB.QueryRow(`SELECT COALESCE(MIN(l.date), '')
		FROM (`+categoryLegsSQL+`) l
		WHERE l.category_id = ? AND l.direction = 'out' AND l.transfer_group IS NULL`, categoryID).Scan(&earliest)
	if err != nil {
		return 0, err
	}
	if earliest == "" {
		return 0, nil
	}
	start, end, err := budgetWindow(period, earliest)
	if err != nil {
		return 0, nil // unexpected stored date; treat as no history
	}
	var carry int64
	for i := 0; start.Before(currentStart) && i < 5000; i++ {
		spent, err := s.spentBetween(categoryID, start.Format("2006-01-02"), end.Format("2006-01-02"))
		if err != nil {
			return 0, err
		}
		carry += amount - spent
		if carry < 0 {
			carry = 0
		}
		start, end = nextBudgetWindow(period, start)
	}
	return carry, nil
}

// Budgets lists budgets with their spending for the period containing month
// (YYYY-MM). Rollover budgets include unused money from earlier periods, floored
// at zero.
func (s *Store) Budgets(month string) ([]model.Budget, error) {
	if _, err := time.Parse("2006-01", month); err != nil {
		return nil, fmt.Errorf("invalid month %q (use YYYY-MM)", month)
	}
	rows, err := s.DB.Query(`
		SELECT b.category_id, c.name, b.amount, b.period, b.rollover
		FROM budgets b
		JOIN categories c ON c.id = b.category_id
		ORDER BY c.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	type rawBudget struct {
		model.Budget
	}
	var raw []rawBudget
	for rows.Next() {
		var b rawBudget
		var period string
		var roll int
		if err := rows.Scan(&b.CategoryID, &b.Category, &b.Amount, &period, &roll); err != nil {
			rows.Close()
			return nil, err
		}
		p, err := normalizeBudgetPeriod(period)
		if err != nil {
			rows.Close()
			return nil, err
		}
		b.Period = p
		b.Rollover = roll != 0
		raw = append(raw, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	anchor := month + "-01"
	out := make([]model.Budget, 0, len(raw))
	for _, rb := range raw {
		b := rb.Budget
		start, end, err := budgetWindow(b.Period, anchor)
		if err != nil {
			return nil, err
		}
		b.Start, b.End = start.Format("2006-01-02"), end.Format("2006-01-02")
		b.Spent, err = s.spentBetween(b.CategoryID, b.Start, b.End)
		if err != nil {
			return nil, err
		}
		if b.Rollover {
			b.Carry, err = s.budgetCarry(b.CategoryID, b.Amount, b.Period, start)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, b)
	}
	return out, nil
}
