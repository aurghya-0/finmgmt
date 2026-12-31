package store

import (
	"errors"
	"fmt"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
)

// errInvalid marks bad user input.
func errInvalid(msg string) error { return errors.New(msg) }

// ValidFrequencies are the supported bill recurrence intervals.
var ValidFrequencies = []string{"weekly", "biweekly", "monthly", "quarterly", "yearly"}

// ValidFrequency reports whether f is a supported recurrence interval.
func ValidFrequency(f string) bool {
	for _, v := range ValidFrequencies {
		if v == f {
			return true
		}
	}
	return false
}

// AddMonths shifts t by n months, clamping the day to the end of the target
// month (Jan 31 + 1 month = Feb 28/29).
func AddMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	if last := first.AddDate(0, 1, -1).Day(); d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
}

// NextDue advances a due date (YYYY-MM-DD) by one recurrence interval.
func NextDue(due, frequency string) (string, error) {
	t, err := time.Parse("2006-01-02", due)
	if err != nil {
		return "", fmt.Errorf("invalid due date %q: %w", due, err)
	}
	switch frequency {
	case "weekly":
		t = t.AddDate(0, 0, 7)
	case "biweekly":
		t = t.AddDate(0, 0, 14)
	case "monthly":
		t = AddMonths(t, 1)
	case "quarterly":
		t = AddMonths(t, 3)
	case "yearly":
		t = AddMonths(t, 12)
	default:
		return "", fmt.Errorf("unknown frequency %q", frequency)
	}
	return t.Format("2006-01-02"), nil
}

const billColumns = `
	b.id, b.name, b.account_id, a.name, b.category_id, COALESCE(c.name, ''),
	b.amount, b.direction, b.frequency, b.next_due, b.active, b.notes
	FROM bills b
	JOIN accounts a ON a.id = b.account_id
	LEFT JOIN categories c ON c.id = b.category_id`

func scanBill(scan func(...any) error) (model.Bill, error) {
	var b model.Bill
	var catID *int64
	var active int
	err := scan(&b.ID, &b.Name, &b.AccountID, &b.AccountName, &catID, &b.CategoryName,
		&b.Amount, &b.Direction, &b.Frequency, &b.NextDue, &active, &b.Notes)
	if err != nil {
		return b, err
	}
	b.CategoryID = catID
	b.Active = active != 0
	return b, nil
}

func normalizeBill(b model.NewBill) (model.NewBill, error) {
	if b.Name == "" {
		return b, errInvalid("bill name is required")
	}
	if b.Amount <= 0 {
		return b, errInvalid("amount must be greater than zero")
	}
	if b.Frequency == "" {
		b.Frequency = "monthly"
	}
	if !ValidFrequency(b.Frequency) {
		return b, fmt.Errorf("frequency must be one of %v", ValidFrequencies)
	}
	if _, err := time.Parse("2006-01-02", b.NextDue); err != nil {
		return b, fmt.Errorf("invalid due date %q (use YYYY-MM-DD)", b.NextDue)
	}
	if b.Direction == "" {
		b.Direction = "out"
	}
	if b.Direction != "in" && b.Direction != "out" {
		return b, errInvalid(`direction must be "in" or "out"`)
	}
	if b.AccountID == 0 {
		return b, errInvalid("an account is required")
	}
	return b, nil
}

// AddBill creates a recurring bill (or recurring income when Direction is
// "in") and returns its ID.
func (s *Store) AddBill(b model.NewBill) (int64, error) {
	b, err := normalizeBill(b)
	if err != nil {
		return 0, err
	}
	res, err := s.DB.Exec(`INSERT INTO bills(name, account_id, category_id, amount, direction, frequency, next_due, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		b.Name, b.AccountID, b.CategoryID, b.Amount, b.Direction, b.Frequency, b.NextDue, b.Notes)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Bills lists recurring bills ordered by next due date. Inactive bills are
// included only when all is true.
func (s *Store) Bills(all bool) ([]model.Bill, error) {
	q := `SELECT` + billColumns
	if !all {
		q += ` WHERE b.active = 1`
	}
	q += ` ORDER BY b.next_due, b.name COLLATE NOCASE`
	rows, err := s.DB.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Bill
	for rows.Next() {
		b, err := scanBill(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BillByID fetches one bill.
func (s *Store) BillByID(id int64) (*model.Bill, error) {
	row := s.DB.QueryRow(`SELECT`+billColumns+` WHERE b.id = ?`, id)
	b, err := scanBill(row.Scan)
	if err != nil {
		if errors.Is(err, sqlErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &b, nil
}

// UpcomingBills lists active bills due on or before fromDate+days, including
// overdue ones, ordered by due date.
func (s *Store) UpcomingBills(fromDate string, days int) ([]model.Bill, error) {
	start, err := time.Parse("2006-01-02", fromDate)
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 0, days).Format("2006-01-02")
	rows, err := s.DB.Query(`SELECT`+billColumns+` WHERE b.active = 1 AND b.next_due <= ? ORDER BY b.next_due`, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Bill
	for rows.Next() {
		b, err := scanBill(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// PayBill records a payment for a bill on paidOn: it creates a transaction in
// the bill's direction (expense for bills, income for recurring income),
// stores the payment and advances the bill's next due date past paidOn. It
// returns the new transaction ID.
func (s *Store) PayBill(id int64, paidOn string) (int64, error) {
	if _, err := time.Parse("2006-01-02", paidOn); err != nil {
		return 0, fmt.Errorf("invalid payment date %q", paidOn)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRow(`SELECT`+billColumns+` WHERE b.id = ?`, id)
	b, err := scanBill(row.Scan)
	if err != nil {
		if errors.Is(err, sqlErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}

	res, err := tx.Exec(`INSERT INTO transactions
			(account_id, category_id, bill_id, amount, direction, description, date)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		b.AccountID, b.CategoryID, b.ID, b.Amount, b.Direction, b.Name, paidOn)
	if err != nil {
		return 0, err
	}
	txID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO bill_payments(bill_id, amount, paid_on, transaction_id) VALUES (?, ?, ?, ?)`,
		b.ID, b.Amount, paidOn, txID); err != nil {
		return 0, err
	}

	due, err := NextDue(b.NextDue, b.Frequency)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`UPDATE bills SET next_due = ? WHERE id = ?`, due, id); err != nil {
		return 0, err
	}
	return txID, tx.Commit()
}

// UpdateBill replaces a bill's editable fields.
func (s *Store) UpdateBill(id int64, b model.NewBill) error {
	b, err := normalizeBill(b)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(`UPDATE bills SET name = ?, account_id = ?, category_id = ?, amount = ?,
		direction = ?, frequency = ?, next_due = ?, notes = ? WHERE id = ?`,
		b.Name, b.AccountID, b.CategoryID, b.Amount, b.Direction, b.Frequency, b.NextDue, b.Notes, id)
	return err
}

// DueBills lists active bills whose next due date is on or before today.
func (s *Store) DueBills(today string) ([]model.Bill, error) {
	rows, err := s.DB.Query(`SELECT`+billColumns+` WHERE b.active = 1 AND b.next_due <= ? ORDER BY b.next_due`, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Bill
	for rows.Next() {
		b, err := scanBill(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// PostDueBills pays every due bill once (each payment advances that bill one
// cycle) and returns how many were posted.
func (s *Store) PostDueBills(today string) (int, error) {
	bills, err := s.DueBills(today)
	if err != nil {
		return 0, err
	}
	for _, b := range bills {
		if _, err := s.PayBill(b.ID, today); err != nil {
			return 0, fmt.Errorf("pay %q: %w", b.Name, err)
		}
	}
	return len(bills), nil
}

// SetBillActive enables or disables a recurring bill.
func (s *Store) SetBillActive(id int64, active bool) error {
	v := 0
	if active {
		v = 1
	}
	_, err := s.DB.Exec(`UPDATE bills SET active = ? WHERE id = ?`, v, id)
	return err
}
