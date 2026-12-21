// Package model holds the plain data types shared across finmgmt.
package model

// Account is a place money lives: a bank account, cash, a credit card, ...
type Account struct {
	ID             int64
	Name           string
	Kind           string
	OpeningBalance int64
	Archived       bool
}

// AccountBalance is an account together with its current computed balance.
type AccountBalance struct {
	Account
	Balance int64
}

// Category classifies transactions as income or expense.
type Category struct {
	ID    int64
	Name  string
	Kind  string // "expense" or "income"
	Color string
}

// Transaction is a single movement of money in or out of an account.
type Transaction struct {
	ID            int64
	AccountID     int64
	AccountName   string
	CategoryID    *int64
	CategoryName  string
	BillID        *int64
	TransferGroup string // non-empty for the two sides of a transfer
	Amount        int64  // always positive, in cents
	Direction     string // "in" or "out"
	Description   string
	Date          string // YYYY-MM-DD
	Notes         string
}

// NewTransaction is the input for creating a transaction.
type NewTransaction struct {
	AccountID   int64
	CategoryID  *int64
	BillID      *int64
	Amount      int64
	Direction   string
	Description string
	Date        string
	Notes       string
}

// Bill is a recurring expense such as rent or a subscription.
type Bill struct {
	ID           int64
	Name         string
	AccountID    int64
	AccountName  string
	CategoryID   *int64
	CategoryName string
	Amount       int64
	Frequency    string // weekly, biweekly, monthly, quarterly, yearly
	NextDue      string // YYYY-MM-DD
	Active       bool
	Notes        string
}

// NewBill is the input for creating a recurring bill.
type NewBill struct {
	Name       string
	AccountID  int64
	CategoryID *int64
	Amount     int64
	Frequency  string
	NextDue    string
	Notes      string
}

// MonthSummary aggregates income and expenses for one month.
type MonthSummary struct {
	Month   string // YYYY-MM
	Income  int64
	Expense int64
}

// Net returns income minus expenses.
func (m MonthSummary) Net() int64 { return m.Income - m.Expense }

// CategoryTotal is spending or income for one category within a month.
type CategoryTotal struct {
	Category string
	Kind     string
	Total    int64
}

// Budget is a monthly spending limit for one category plus this month's
// actual spending.
type Budget struct {
	CategoryID int64
	Category   string
	Amount     int64
	Spent      int64
}

// Remaining is the unspent part of the budget (may be negative).
func (b Budget) Remaining() int64 { return b.Amount - b.Spent }

// Goal is a savings target.
type Goal struct {
	ID      int64
	Name    string
	Target  int64
	Saved   int64
	DueDate string
	Notes   string
}

// Remaining is how much is still missing to reach the target.
func (g Goal) Remaining() int64 {
	if g.Target <= g.Saved {
		return 0
	}
	return g.Target - g.Saved
}

// MonthPoint is a net-worth value at the end of a month.
type MonthPoint struct {
	Month string // YYYY-MM
	Worth int64
}
