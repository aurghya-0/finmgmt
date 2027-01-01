// Package model holds the plain data types shared across finmgmt.
package model

// Account is a place money lives: a bank account, cash, a credit card, ...
// IncludeInNetWorth controls whether the account participates in net-worth
// totals. For liability kinds (credit, loan) Balance is the amount owed.
type Account struct {
	ID                int64
	Name              string
	Kind              string
	OpeningBalance    int64
	Archived          bool
	IncludeInNetWorth bool
	Currency          string // ISO code, e.g. USD
}

// IsLiability reports whether the account kind is credit or loan.
func (a Account) IsLiability() bool { return a.Kind == "credit" || a.Kind == "loan" }

// AccountBalance is an account together with its current computed balance.
type AccountBalance struct {
	Account
	Balance int64
}

// NetWorthValue is the signed contribution to net worth: asset accounts add
// their balance, liability accounts (credit, loan) subtract the amount owed,
// and accounts excluded from net worth contribute zero.
func (a AccountBalance) NetWorthValue() int64 {
	if !a.IncludeInNetWorth {
		return 0
	}
	if a.IsLiability() {
		return -a.Balance
	}
	return a.Balance
}

// Category classifies transactions as income or expense.
type Category struct {
	ID    int64
	Name  string
	Kind  string // "expense" or "income"
	Color string
}

// Split is one category leg of a split transaction. Amounts are positive cents
// and the legs of a transaction must sum to its amount.
type Split struct {
	ID            int64
	TransactionID int64
	CategoryID    int64
	CategoryName  string
	Amount        int64
	Note          string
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
	Currency      string  // account currency at read time (ISO code)
	Splits        []Split // non-empty for split transactions
	Tags          []string
}

// NewTransaction is the input for creating a transaction. When Splits is
// non-empty (at least two legs whose amounts sum to Amount), the transaction's
// own CategoryID is ignored and categories live on the legs.
type NewTransaction struct {
	AccountID   int64
	CategoryID  *int64
	BillID      *int64
	Amount      int64
	Direction   string
	Description string
	Date        string
	Notes       string
	Splits      []Split
	Tags        []string
}

// Tag is a label attachable to transactions.
type Tag struct {
	ID    int64
	Name  string
	Count int // number of transactions carrying this tag (filled by Tags)
}

// Bill is a recurring transaction such as rent, a subscription or a salary.
// Direction is "out" for bills/expenses and "in" for recurring income.
type Bill struct {
	ID           int64
	Name         string
	AccountID    int64
	AccountName  string
	CategoryID   *int64
	CategoryName string
	Amount       int64
	Direction    string // "in" or "out"
	Frequency    string // weekly, biweekly, monthly, quarterly, yearly
	NextDue      string // YYYY-MM-DD
	Active       bool
	Notes        string
}

// NewBill is the input for creating a recurring bill or income.
type NewBill struct {
	Name       string
	AccountID  int64
	CategoryID *int64
	Amount     int64
	Direction  string // "in" or "out"; empty defaults to "out"
	Frequency  string
	NextDue    string
	Notes      string
}

// ImportRule assigns a category to imported CSV rows whose description matches
// Pattern. MatchKind is "contains" (case-insensitive substring), "equals"
// (case-insensitive whole string) or "regex" (Go regular expression).
// Direction restricts the rule to "in", "out" or "any". Lower priority values
// are tried first; ties break by ID.
type ImportRule struct {
	ID           int64
	Pattern      string
	MatchKind    string
	CategoryID   int64
	CategoryName string
	Direction    string
	Priority     int
}

// NewImportRule is the input for creating an import rule.
type NewImportRule struct {
	Pattern    string
	MatchKind  string
	CategoryID int64
	Direction  string
	Priority   int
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

// Budget is a spending limit for one category over a period (monthly,
// quarterly or yearly), plus the actual spending in that period. When
// Rollover is enabled, unused money from earlier periods is carried forward
// (never below zero) into Carry.
type Budget struct {
	CategoryID int64
	Category   string
	Amount     int64
	Spent      int64
	Period     string // monthly, quarterly or yearly
	Rollover   bool
	Carry      int64  // unused budget carried in from earlier periods
	Start      string // period window start, YYYY-MM-DD
	End        string // period window end, YYYY-MM-DD
}

// Available is the total budget pool for the period: the base amount plus any
// rollover carry.
func (b Budget) Available() int64 { return b.Amount + b.Carry }

// Remaining is the unspent part of the budget (may be negative).
func (b Budget) Remaining() int64 { return b.Available() - b.Spent }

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

// MeName is the display name used for the user in shared-expense splits.
const MeName = "Me"

// Person is a saved friend or contact in the split-expense and loan ledger.
type Person struct {
	ID   int64
	Name string
}

// Share is one participant's portion of a shared expense. PersonID is nil for
// the user ("Me").
type Share struct {
	PersonID *int64
	Name     string
	Amount   int64
}

// SharedExpense is a bill paid by the user or a friend and shared among
// participants.
type SharedExpense struct {
	ID            int64
	TransactionID int64 // 0 for legacy splits not attached to a transaction
	Description   string
	Date          string
	Amount        int64
	PayerID       *int64 // nil means the user ("Me")
	PayerName     string
	Notes         string
	Shares        []Share
}

// ShareInput is an explicit participant amount. Name may be "Me" for the user;
// other names are saved automatically if they are new.
type ShareInput struct {
	Name   string
	Amount int64
}

// NewSharedExpense is the input for creating a shared expense. Either With
// (even split, optionally including the user) or Shares (explicit amounts) is
// used. Payer is empty or "Me" for the user, otherwise a friend's name.
type NewSharedExpense struct {
	TransactionID int64 // required: the outgoing transaction being split
	Description   string
	Date          string
	Amount        int64
	Payer         string
	With          []string
	IncludeMe     bool
	Shares        []ShareInput
	Notes         string
}

// LedgerEntry kinds, from the user's point of view.
const (
	LedgerLend     = "lend"      // user lent money to the person (they owe more)
	LedgerBorrow   = "borrow"    // user borrowed from the person (user owes more)
	LedgerRepayIn  = "repay_in"  // person paid the user back
	LedgerRepayOut = "repay_out" // user paid the person back
)

// LedgerEntry is a loan, borrowing or repayment between the user and one
// person.
type LedgerEntry struct {
	ID            int64
	PersonID      int64
	PersonName    string
	Date          string
	Kind          string // lend, borrow, repay_in, repay_out
	Amount        int64
	Description   string
	TransactionID int64 // linked account transaction for settlements; 0 otherwise
}

// NewLedgerEntry is the input for adding a ledger entry. Person is saved
// automatically if missing.
type NewLedgerEntry struct {
	Person      string
	Kind        string
	Amount      int64
	Date        string
	Description string
}

// FriendBalance is a saved person together with their net balance relative to
// the user: positive means the person owes the user, negative means the user
// owes the person.
type FriendBalance struct {
	Person
	Balance int64
}

// FriendsSummary aggregates every person's balance relative to the user.
type FriendsSummary struct {
	People     []FriendBalance
	Receivable int64 // sum of positive balances (owed to you)
	Payable    int64 // sum of negative balances as a positive amount (you owe)
}

// Net is the net amount owed to the user (receivable minus payable).
func (f FriendsSummary) Net() int64 { return f.Receivable - f.Payable }

// FriendActivity is one event affecting a person's balance. Amount is the
// signed change to what they owe the user: positive means they owe you more,
// negative means you owe them more. RefID identifies the shared expense
// (Kind "split") or ledger entry that produced the event.
type FriendActivity struct {
	Date        string
	Kind        string // split, lend, borrow, repay_in, repay_out
	Description string
	Amount      int64
	RefID       int64
}

// LedgerKindLabel returns a short human label for a ledger entry or friend
// activity kind.
func LedgerKindLabel(kind string) string {
	switch kind {
	case LedgerLend:
		return "lent"
	case LedgerBorrow:
		return "borrowed"
	case LedgerRepayIn:
		return "they paid"
	case LedgerRepayOut:
		return "you paid"
	case "split":
		return "split"
	default:
		return kind
	}
}
