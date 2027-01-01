package store

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
)

// ---------- people ----------

func normalizePersonName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errInvalid("name is required")
	}
	if strings.EqualFold(name, model.MeName) {
		return "", errInvalid(fmt.Sprintf("%q is reserved for you", model.MeName))
	}
	return name, nil
}

// ensurePersonQ returns the canonical person matching name case-insensitively,
// creating and saving the name when it is new.
func ensurePersonQ(q execQueryer, raw string) (int64, string, error) {
	name, err := normalizePersonName(raw)
	if err != nil {
		return 0, "", err
	}
	var id int64
	var canonical string
	err = q.QueryRow(`SELECT id, name FROM people WHERE name = ? COLLATE NOCASE`, name).Scan(&id, &canonical)
	if err == nil {
		return id, canonical, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, "", err
	}
	res, err := q.Exec(`INSERT INTO people(name) VALUES(?)`, name)
	if err != nil {
		return 0, "", err
	}
	id, err = res.LastInsertId()
	if err != nil {
		return 0, "", err
	}
	return id, name, nil
}

// AddPerson saves a new friend and returns their ID.
func (s *Store) AddPerson(name string) (int64, error) {
	name, err := normalizePersonName(name)
	if err != nil {
		return 0, err
	}
	var existing string
	err = s.DB.QueryRow(`SELECT name FROM people WHERE name = ? COLLATE NOCASE`, name).Scan(&existing)
	if err == nil {
		return 0, errInvalid(fmt.Sprintf("friend %q already exists", existing))
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := s.DB.Exec(`INSERT INTO people(name) VALUES(?)`, name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// People lists saved friends ordered by name.
func (s *Store) People() ([]model.Person, error) {
	rows, err := s.DB.Query(`SELECT id, name FROM people ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Person
	for rows.Next() {
		var p model.Person
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PersonByName looks up a saved friend case-insensitively.
func (s *Store) PersonByName(name string) (*model.Person, error) {
	var p model.Person
	err := s.DB.QueryRow(`SELECT id, name FROM people WHERE name = ? COLLATE NOCASE`, strings.TrimSpace(name)).
		Scan(&p.ID, &p.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// PersonByID looks up a saved friend by ID.
func (s *Store) PersonByID(id int64) (*model.Person, error) {
	var p model.Person
	err := s.DB.QueryRow(`SELECT id, name FROM people WHERE id = ?`, id).Scan(&p.ID, &p.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// PersonNames returns just the saved names, in display order.
func (s *Store) PersonNames() []string {
	people, err := s.People()
	if err != nil {
		return nil
	}
	out := make([]string, len(people))
	for i, p := range people {
		out[i] = p.Name
	}
	return out
}

// DeletePerson removes a friend that has no splits or loans.
func (s *Store) DeletePerson(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var name string
	err = tx.QueryRow(`SELECT name FROM people WHERE id = ?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	refs, err := countRows(tx,
		`SELECT (SELECT COUNT(*) FROM shared_shares WHERE person_id = ?) +
		        (SELECT COUNT(*) FROM shared_expenses WHERE payer_id = ?) +
		        (SELECT COUNT(*) FROM person_ledger WHERE person_id = ?)`, id, id, id)
	if err != nil {
		return err
	}
	if refs > 0 {
		return fmt.Errorf("%s has recorded splits or loans; remove those first", name)
	}
	if _, err := tx.Exec(`DELETE FROM people WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- shared expenses ----------

// ParseShareSpec parses explicit shares such as "Alice=12, Bob=12, Me=12".
// Amounts are major units and "Me" refers to the user.
func ParseShareSpec(spec string) ([]model.ShareInput, error) {
	var out []model.ShareInput
	seen := map[string]bool{}
	parts := strings.Split(spec, ",")
	anyPart := false
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		anyPart = true
		eq := strings.Index(part, "=")
		if eq < 0 {
			return nil, fmt.Errorf("invalid share %q (use Name=amount)", part)
		}
		name := strings.TrimSpace(part[:eq])
		amtStr := strings.TrimSpace(part[eq+1:])
		if name == "" {
			return nil, fmt.Errorf("invalid share %q: name is required", part)
		}
		if strings.EqualFold(name, model.MeName) {
			name = model.MeName
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, fmt.Errorf("duplicate participant %q", name)
		}
		seen[key] = true
		amt, err := money.Parse(amtStr)
		if err != nil {
			return nil, fmt.Errorf("share for %s: %w", name, err)
		}
		if amt <= 0 {
			return nil, fmt.Errorf("share for %s must be greater than zero", name)
		}
		out = append(out, model.ShareInput{Name: name, Amount: amt})
	}
	if !anyPart {
		return nil, errors.New("at least one share is required (use Name=amount)")
	}
	return out, nil
}

type sharePlan struct {
	isMe   bool
	name   string
	amount int64
}

func planExplicitShares(shares []model.ShareInput, total int64) ([]sharePlan, error) {
	if len(shares) < 2 {
		return nil, errInvalid("split needs at least two participants")
	}
	seen := map[string]bool{}
	var plan []sharePlan
	var sum int64
	for _, sh := range shares {
		name := strings.TrimSpace(sh.Name)
		if name == "" {
			return nil, errInvalid("participant name is required")
		}
		isMe := strings.EqualFold(name, model.MeName)
		if isMe {
			name = model.MeName
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, fmt.Errorf("duplicate participant %q", name)
		}
		seen[key] = true
		if sh.Amount <= 0 {
			return nil, fmt.Errorf("share for %s must be greater than zero", name)
		}
		sum += sh.Amount
		plan = append(plan, sharePlan{isMe: isMe, name: name, amount: sh.Amount})
	}
	if sum != total {
		return nil, fmt.Errorf("shares add up to %s but the expense is %s",
			money.Format(sum, ""), money.Format(total, ""))
	}
	return plan, nil
}

func planEvenSplit(total int64, includeMe bool, with []string) ([]sharePlan, error) {
	type participant struct {
		isMe bool
		name string
	}
	seen := map[string]bool{}
	var people []participant

	for _, raw := range with {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if strings.EqualFold(name, model.MeName) {
			includeMe = true
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		people = append(people, participant{name: name})
	}

	var all []participant
	if includeMe {
		all = append(all, participant{isMe: true, name: model.MeName})
	}
	all = append(all, people...)
	if len(all) < 2 {
		return nil, errInvalid("split needs at least two participants")
	}
	base := total / int64(len(all))
	rem := total % int64(len(all))
	if base == 0 {
		return nil, fmt.Errorf("amount %s is too small to split among %d participants",
			money.Format(total, ""), len(all))
	}
	plan := make([]sharePlan, len(all))
	for i, p := range all {
		amt := base
		if int64(i) < rem {
			amt++
		}
		plan[i] = sharePlan{isMe: p.isMe, name: p.name, amount: amt}
	}
	return plan, nil
}

// AddSharedExpense splits an existing outgoing transaction among friends. The
// transaction's amount, date and description are used; new names are saved as
// friends automatically. An even split gives leftover cents to the earliest
// participants ("Me" first, then names in the order given). Only one split
// can be attached to a transaction.
func (s *Store) AddSharedExpense(in model.NewSharedExpense) (int64, error) {
	if in.TransactionID <= 0 {
		return 0, errInvalid("a transaction is required; choose the outgoing transaction to split")
	}
	if payer := strings.TrimSpace(in.Payer); payer != "" && !strings.EqualFold(payer, model.MeName) {
		return 0, errInvalid("splits are paid by you from the selected transaction")
	}
	if len(in.Shares) > 0 && len(in.With) > 0 {
		return 0, errInvalid("use either With or explicit Shares, not both")
	}
	display := s.DisplayCurrency()

	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var amount int64
	var direction, desc, date, transferGroup, accountCurrency string
	err = tx.QueryRow(`SELECT t.amount, t.direction, t.description, t.date,
			COALESCE(t.transfer_group, ''), COALESCE(a.currency, '')
		FROM transactions t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.id = ?`, in.TransactionID).
		Scan(&amount, &direction, &desc, &date, &transferGroup, &accountCurrency)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("transaction #%d not found", in.TransactionID)
	}
	if err != nil {
		return 0, err
	}
	if transferGroup != "" {
		return 0, errInvalid("transfers cannot be split among friends")
	}
	if direction != "out" {
		return 0, errInvalid("only outgoing transactions can be split among friends")
	}
	if accountCurrency == "" {
		accountCurrency = display
	}
	if accountCurrency != display {
		return 0, fmt.Errorf("splitting requires a transaction in %s (this one is in %s)", display, accountCurrency)
	}
	var existing int64
	err = tx.QueryRow(`SELECT id FROM shared_expenses WHERE transaction_id = ?`, in.TransactionID).Scan(&existing)
	if err == nil {
		return 0, fmt.Errorf("transaction #%d is already split (split #%d)", in.TransactionID, existing)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	var plan []sharePlan
	if len(in.Shares) > 0 {
		plan, err = planExplicitShares(in.Shares, amount)
	} else {
		plan, err = planEvenSplit(amount, in.IncludeMe, in.With)
	}
	if err != nil {
		return 0, err
	}

	res, err := tx.Exec(`INSERT INTO shared_expenses(description, date, amount, payer_id, notes, transaction_id)
		VALUES(?, ?, ?, NULL, ?, ?)`, desc, date, amount, strings.TrimSpace(in.Notes), in.TransactionID)
	if err != nil {
		return 0, err
	}
	expID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	var total int64
	for _, p := range plan {
		var personArg any
		if !p.isMe {
			pid, _, err := ensurePersonQ(tx, p.name)
			if err != nil {
				return 0, err
			}
			personArg = pid
		}
		if _, err := tx.Exec(`INSERT INTO shared_shares(expense_id, person_id, amount) VALUES(?, ?, ?)`,
			expID, personArg, p.amount); err != nil {
			return 0, err
		}
		total += p.amount
	}
	if total != amount {
		return 0, fmt.Errorf("share total %d does not match expense amount %d", total, amount)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return expID, nil
}

// RestoreSharedExpense re-inserts a previously deleted split (used by undo).
// It preserves legacy splits without a transaction and friend-paid splits.
func (s *Store) RestoreSharedExpense(e model.SharedExpense) (int64, error) {
	if e.Amount <= 0 {
		return 0, errInvalid("amount must be greater than zero")
	}
	if _, err := time.Parse("2006-01-02", e.Date); err != nil {
		return 0, errInvalid("a valid date is required")
	}
	if len(e.Shares) < 2 {
		return 0, errInvalid("split needs at least two participants")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var txArg any
	if e.TransactionID > 0 {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM transactions WHERE id = ?`, e.TransactionID).Scan(&exists); err != nil {
			return 0, err
		}
		if exists == 0 {
			return 0, fmt.Errorf("transaction #%d no longer exists", e.TransactionID)
		}
		txArg = e.TransactionID
	}
	var payerArg any
	if e.PayerName != "" && !strings.EqualFold(e.PayerName, model.MeName) {
		pid, _, err := ensurePersonQ(tx, e.PayerName)
		if err != nil {
			return 0, err
		}
		payerArg = pid
	}
	res, err := tx.Exec(`INSERT INTO shared_expenses(description, date, amount, payer_id, notes, transaction_id)
		VALUES(?, ?, ?, ?, ?, ?)`,
		e.Description, e.Date, e.Amount, payerArg, strings.TrimSpace(e.Notes), txArg)
	if err != nil {
		return 0, err
	}
	expID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, sh := range e.Shares {
		var personArg any
		if !strings.EqualFold(sh.Name, model.MeName) {
			pid, _, err := ensurePersonQ(tx, sh.Name)
			if err != nil {
				return 0, err
			}
			personArg = pid
		}
		if _, err := tx.Exec(`INSERT INTO shared_shares(expense_id, person_id, amount) VALUES(?, ?, ?)`,
			expID, personArg, sh.Amount); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return expID, nil
}

const sharedExpenseColumns = `
	e.id, COALESCE(e.transaction_id, 0), e.description, e.date, e.amount, e.payer_id,
	CASE WHEN e.payer_id IS NULL THEN 'Me' ELSE p.name END,
	e.notes
	FROM shared_expenses e
	LEFT JOIN people p ON p.id = e.payer_id`

func scanSharedExpense(scan func(...any) error) (model.SharedExpense, error) {
	var e model.SharedExpense
	var payerID sql.NullInt64
	if err := scan(&e.ID, &e.TransactionID, &e.Description, &e.Date, &e.Amount, &payerID, &e.PayerName, &e.Notes); err != nil {
		return e, err
	}
	if payerID.Valid {
		id := payerID.Int64
		e.PayerID = &id
	}
	return e, nil
}

func (s *Store) sharesForExpense(expenseID int64) ([]model.Share, error) {
	rows, err := s.DB.Query(`
		SELECT s.person_id,
		       CASE WHEN s.person_id IS NULL THEN 'Me' ELSE p.name END,
		       s.amount
		FROM shared_shares s
		LEFT JOIN people p ON p.id = s.person_id
		WHERE s.expense_id = ?
		ORDER BY s.id`, expenseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Share
	for rows.Next() {
		var sh model.Share
		var pid sql.NullInt64
		if err := rows.Scan(&pid, &sh.Name, &sh.Amount); err != nil {
			return nil, err
		}
		if pid.Valid {
			id := pid.Int64
			sh.PersonID = &id
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// SharedExpenses lists shared expenses newest first with their shares.
func (s *Store) SharedExpenses() ([]model.SharedExpense, error) {
	rows, err := s.DB.Query(`SELECT ` + sharedExpenseColumns + ` ORDER BY e.date DESC, e.id DESC`)
	if err != nil {
		return nil, err
	}
	var out []model.SharedExpense
	for rows.Next() {
		e, err := scanSharedExpense(rows.Scan)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(out) == 0 {
		return nil, nil
	}
	index := make(map[int64]int, len(out))
	for i := range out {
		index[out[i].ID] = i
	}
	srows, err := s.DB.Query(`
		SELECT s.expense_id, s.person_id,
		       CASE WHEN s.person_id IS NULL THEN 'Me' ELSE p.name END,
		       s.amount
		FROM shared_shares s
		LEFT JOIN people p ON p.id = s.person_id
		ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var expID int64
		var sh model.Share
		var pid sql.NullInt64
		if err := srows.Scan(&expID, &pid, &sh.Name, &sh.Amount); err != nil {
			return nil, err
		}
		if pid.Valid {
			id := pid.Int64
			sh.PersonID = &id
		}
		if i, ok := index[expID]; ok {
			out[i].Shares = append(out[i].Shares, sh)
		}
	}
	return out, srows.Err()
}

// SharedExpenseByID returns one shared expense with its shares.
func (s *Store) SharedExpenseByID(id int64) (*model.SharedExpense, error) {
	row := s.DB.QueryRow(`SELECT `+sharedExpenseColumns+` WHERE e.id = ?`, id)
	e, err := scanSharedExpense(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e.Shares, err = s.sharesForExpense(id)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// SharedExpenseByTransactionID returns the split attached to a transaction,
// or ErrNotFound when the transaction is not split with friends.
func (s *Store) SharedExpenseByTransactionID(txID int64) (*model.SharedExpense, error) {
	row := s.DB.QueryRow(`SELECT `+sharedExpenseColumns+` WHERE e.transaction_id = ?`, txID)
	e, err := scanSharedExpense(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e.Shares, err = s.sharesForExpense(e.ID)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// EligibleSplitTransactions lists outgoing transactions that can still be
// split with friends: not transfers, in the display currency and not already
// split. Newest first.
func (s *Store) EligibleSplitTransactions() ([]model.Transaction, error) {
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`SELECT `+transactionColumns+`
		WHERE t.direction = 'out'
		  AND COALESCE(t.transfer_group, '') = ''
		  AND COALESCE(NULLIF(a.currency, ''), ?) = ?
		  AND NOT EXISTS (SELECT 1 FROM shared_expenses se WHERE se.transaction_id = t.id)
		ORDER BY t.date DESC, t.id DESC`, display, display)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Transaction
	for rows.Next() {
		t, err := scanTransaction(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteSharedExpense removes a shared expense and all of its shares.
func (s *Store) DeleteSharedExpense(id int64) error {
	res, err := s.DB.Exec(`DELETE FROM shared_expenses WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- loans, borrowings and repayments ----------

// ValidLedgerKinds are the supported person-ledger entry kinds.
var ValidLedgerKinds = []string{model.LedgerLend, model.LedgerBorrow, model.LedgerRepayIn, model.LedgerRepayOut}

// ValidLedgerKind reports whether k is a supported ledger kind.
func ValidLedgerKind(k string) bool {
	for _, v := range ValidLedgerKinds {
		if v == k {
			return true
		}
	}
	return false
}

// AddLedgerEntry records a loan, borrowing or repayment with one friend. The
// friend's name is saved automatically if it is new.
func (s *Store) AddLedgerEntry(in model.NewLedgerEntry) (int64, error) {
	if !ValidLedgerKind(in.Kind) {
		return 0, fmt.Errorf("kind must be one of %v", ValidLedgerKinds)
	}
	if in.Amount <= 0 {
		return 0, errInvalid("amount must be greater than zero")
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		return 0, errInvalid("a valid date is required")
	}
	if strings.TrimSpace(in.Person) == "" {
		return 0, errInvalid("person is required")
	}
	if _, err := normalizePersonName(in.Person); err != nil {
		return 0, fmt.Errorf("person: %w", err)
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	pid, _, err := ensurePersonQ(tx, in.Person)
	if err != nil {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount, description)
		VALUES(?, ?, ?, ?, ?)`, pid, in.Date, in.Kind, in.Amount, strings.TrimSpace(in.Description))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

const ledgerColumns = `
	l.id, l.person_id, p.name, l.date, l.kind, l.amount, l.description, COALESCE(l.transaction_id, 0)
	FROM person_ledger l
	JOIN people p ON p.id = l.person_id`

func scanLedgerEntry(scan func(...any) error) (model.LedgerEntry, error) {
	var e model.LedgerEntry
	err := scan(&e.ID, &e.PersonID, &e.PersonName, &e.Date, &e.Kind, &e.Amount, &e.Description, &e.TransactionID)
	return e, err
}

// LedgerEntries lists all loans, borrowings and repayments newest first.
func (s *Store) LedgerEntries() ([]model.LedgerEntry, error) {
	return s.ledgerQuery(`SELECT ` + ledgerColumns + ` ORDER BY l.date DESC, l.id DESC`)
}

// LedgerEntriesForPerson lists one person's entries newest first.
func (s *Store) LedgerEntriesForPerson(personID int64) ([]model.LedgerEntry, error) {
	return s.ledgerQuery(`SELECT `+ledgerColumns+` WHERE l.person_id = ? ORDER BY l.date DESC, l.id DESC`, personID)
}

func (s *Store) ledgerQuery(query string, args ...any) ([]model.LedgerEntry, error) {
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.LedgerEntry
	for rows.Next() {
		e, err := scanLedgerEntry(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LedgerEntryByID returns one ledger entry.
func (s *Store) LedgerEntryByID(id int64) (*model.LedgerEntry, error) {
	row := s.DB.QueryRow(`SELECT `+ledgerColumns+` WHERE l.id = ?`, id)
	e, err := scanLedgerEntry(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// DeleteLedgerEntry removes a loan, borrowing or repayment entry. When the
// entry is a settlement linked to an account transaction, that transaction is
// removed too.
func (s *Store) DeleteLedgerEntry(id int64) error {
	var txID sql.NullInt64
	err := s.DB.QueryRow(`SELECT transaction_id FROM person_ledger WHERE id = ?`, id).Scan(&txID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.WithTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM person_ledger WHERE id = ?`, id); err != nil {
			return err
		}
		if txID.Valid {
			if _, err := tx.Exec(`DELETE FROM transactions WHERE id = ?`, txID.Int64); err != nil {
				return err
			}
		}
		return nil
	})
}

// Settle records a payment between the user and a saved friend in the default
// account. When direction is empty it is chosen from the current balance:
// "in" (they paid you) when they owe you, "out" (you paid them) when you owe
// them. The settlement is also added as an account transaction.
func (s *Store) Settle(person string, amount int64, date, description, direction string) (int64, error) {
	name := s.DefaultAccountName()
	if name == "" {
		return 0, errInvalid("create an account first to record friend settlements")
	}
	acc, err := s.AccountByName(name)
	if err != nil {
		return 0, err
	}
	return s.SettleInAccount(person, amount, date, description, direction, acc.ID)
}

// SettleInAccount is Settle using a specific account for the settlement
// transaction.
func (s *Store) SettleInAccount(person string, amount int64, date, description, direction string, accountID int64) (int64, error) {
	if amount <= 0 {
		return 0, errInvalid("amount must be greater than zero")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return 0, errInvalid("a valid date is required")
	}
	direction = strings.ToLower(strings.TrimSpace(direction))
	if direction != "" && direction != "in" && direction != "out" {
		return 0, errInvalid(`direction must be "in" or "out"`)
	}
	p, err := s.PersonByName(person)
	if errors.Is(err, ErrNotFound) {
		return 0, fmt.Errorf("no friend named %q", strings.TrimSpace(person))
	}
	if err != nil {
		return 0, err
	}
	if direction == "" {
		summary, err := s.FriendBalances()
		if err != nil {
			return 0, err
		}
		var balance int64
		for _, fb := range summary.People {
			if fb.ID == p.ID {
				balance = fb.Balance
				break
			}
		}
		switch {
		case balance > 0:
			direction = "in"
		case balance < 0:
			direction = "out"
		default:
			return 0, fmt.Errorf("no outstanding balance for %s (specify direction in or out)", p.Name)
		}
	}

	var accName, accCurrency string
	err = s.DB.QueryRow(`SELECT name, COALESCE(currency, '') FROM accounts WHERE id = ?`, accountID).
		Scan(&accName, &accCurrency)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("no account with id %d", accountID)
	}
	if err != nil {
		return 0, err
	}
	display := s.DisplayCurrency()
	if accCurrency == "" {
		accCurrency = display
	}
	if accCurrency != display {
		return 0, fmt.Errorf("settlement account %q is in %s; use an account in %s", accName, accCurrency, display)
	}

	kind := model.LedgerRepayIn
	if direction == "out" {
		kind = model.LedgerRepayOut
	}
	ledgerDesc := strings.TrimSpace(description)
	txDesc := ledgerDesc
	if txDesc == "" {
		if kind == model.LedgerRepayIn {
			txDesc = "Settlement from " + p.Name
		} else {
			txDesc = "Settlement to " + p.Name
		}
	}

	var id int64
	err = s.WithTx(func(tx *sql.Tx) error {
		txID, err := insertTransaction(tx, model.NewTransaction{
			AccountID: accountID, Amount: amount, Direction: direction,
			Description: txDesc, Date: date,
		})
		if err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO person_ledger(person_id, date, kind, amount, description, transaction_id)
			VALUES(?, ?, ?, ?, ?, ?)`, p.ID, date, kind, amount, ledgerDesc, txID)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ---------- balances and activity ----------

// FriendBalances computes every saved person's net balance relative to the
// user from all shared expenses and ledger entries.
func (s *Store) FriendBalances() (model.FriendsSummary, error) {
	var summary model.FriendsSummary
	people, err := s.People()
	if err != nil {
		return summary, err
	}
	balances := make(map[int64]int64, len(people))
	for _, p := range people {
		balances[p.ID] = 0
	}

	expenses, err := s.SharedExpenses()
	if err != nil {
		return summary, err
	}
	for _, exp := range expenses {
		if exp.PayerID == nil {
			// I paid: every other participant owes me their share.
			for _, sh := range exp.Shares {
				if sh.PersonID != nil {
					balances[*sh.PersonID] += sh.Amount
				}
			}
			continue
		}
		// A friend paid: if I participated, I owe them my share.
		for _, sh := range exp.Shares {
			if sh.PersonID == nil {
				balances[*exp.PayerID] -= sh.Amount
			}
		}
	}

	entries, err := s.LedgerEntries()
	if err != nil {
		return summary, err
	}
	for _, e := range entries {
		switch e.Kind {
		case model.LedgerLend:
			balances[e.PersonID] += e.Amount
		case model.LedgerBorrow:
			balances[e.PersonID] -= e.Amount
		case model.LedgerRepayIn:
			balances[e.PersonID] -= e.Amount
		case model.LedgerRepayOut:
			balances[e.PersonID] += e.Amount
		}
	}

	summary.People = make([]model.FriendBalance, 0, len(people))
	for _, p := range people {
		fb := model.FriendBalance{Person: p, Balance: balances[p.ID]}
		summary.People = append(summary.People, fb)
		if fb.Balance > 0 {
			summary.Receivable += fb.Balance
		} else if fb.Balance < 0 {
			summary.Payable += -fb.Balance
		}
	}
	return summary, nil
}

// FriendActivity returns one person's splits, loans and repayments sorted
// newest first, with signed amounts showing the change to what they owe you.
func (s *Store) FriendActivity(personID int64) ([]model.FriendActivity, error) {
	if _, err := s.PersonByID(personID); err != nil {
		return nil, err
	}
	var out []model.FriendActivity
	expenses, err := s.SharedExpenses()
	if err != nil {
		return nil, err
	}
	for _, exp := range expenses {
		switch {
		case exp.PayerID == nil:
			for _, sh := range exp.Shares {
				if sh.PersonID != nil && *sh.PersonID == personID {
					out = append(out, model.FriendActivity{
						Date: exp.Date, Kind: "split", Description: exp.Description,
						Amount: sh.Amount, RefID: exp.ID,
					})
				}
			}
		case *exp.PayerID == personID:
			for _, sh := range exp.Shares {
				if sh.PersonID == nil {
					out = append(out, model.FriendActivity{
						Date: exp.Date, Kind: "split", Description: exp.Description,
						Amount: -sh.Amount, RefID: exp.ID,
					})
				}
			}
		}
	}
	entries, err := s.LedgerEntriesForPerson(personID)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		amt := e.Amount
		switch e.Kind {
		case model.LedgerLend, model.LedgerRepayOut:
			amt = e.Amount
		case model.LedgerBorrow, model.LedgerRepayIn:
			amt = -e.Amount
		}
		out = append(out, model.FriendActivity{
			Date: e.Date, Kind: e.Kind, Description: e.Description,
			Amount: amt, RefID: e.ID,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].RefID != out[j].RefID {
			return out[i].RefID > out[j].RefID
		}
		return out[i].Description < out[j].Description
	})
	return out, nil
}
