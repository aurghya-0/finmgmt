package tui

import (
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type friendsModel struct {
	store   *store.Store
	sym     string
	summary model.FriendsSummary
	cursor  int
	offset  int

	detail     bool
	personID   int64
	personName string
	activity   []model.FriendActivity
	actCursor  int
	actOffset  int
}

func newFriends(s *store.Store) friendsModel {
	m := friendsModel{store: s}
	m.refresh()
	return m
}

func (m *friendsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	summary, err := m.store.FriendBalances()
	if err != nil {
		summary = model.FriendsSummary{}
	}
	m.summary = summary
	ensureVisible(&m.cursor, &m.offset, len(m.summary.People), 1)
	if !m.detail {
		return
	}
	found := false
	for _, fb := range m.summary.People {
		if fb.ID == m.personID {
			found = true
			m.personName = fb.Name
			break
		}
	}
	if !found {
		m.detail = false
		m.personID = 0
		m.personName = ""
		m.activity = nil
		m.actCursor, m.actOffset = 0, 0
		return
	}
	activity, err := m.store.FriendActivity(m.personID)
	if err != nil {
		activity = nil
	}
	m.activity = activity
	ensureVisible(&m.actCursor, &m.actOffset, len(m.activity), 1)
}

func (m *friendsModel) selected() (*model.FriendBalance, bool) {
	if m.cursor < 0 || m.cursor >= len(m.summary.People) {
		return nil, false
	}
	return &m.summary.People[m.cursor], true
}

func (m *friendsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	if m.detail {
		switch msg.String() {
		case "esc":
			m.detail = false
			m.activity = nil
			m.actCursor, m.actOffset = 0, 0
			ensureVisible(&m.cursor, &m.offset, len(m.summary.People), rows)
			return updateResult{status: "Friends"}
		case "j", "down":
			if m.actCursor < len(m.activity)-1 {
				m.actCursor++
			}
		case "k", "up":
			if m.actCursor > 0 {
				m.actCursor--
			}
		case "l":
			return updateResult{form: m.lendForm(model.LedgerLend, m.personName)}
		case "b":
			return updateResult{form: m.lendForm(model.LedgerBorrow, m.personName)}
		case "p":
			if len(m.settlementAccountNames()) == 0 {
				return updateResult{status: fmt.Sprintf("Create an account in %s first", m.store.DisplayCurrency()), isErr: true}
			}
			return updateResult{form: m.settleForm(m.personName)}
		case "s":
			f, err := m.splitForm(m.personName)
			if err != nil {
				return updateResult{status: err.Error(), isErr: true}
			}
			return updateResult{form: f}
		case "x":
			return m.deleteActivity()
		}
		ensureVisible(&m.actCursor, &m.actOffset, len(m.activity), rows)
		return updateResult{}
	}

	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.summary.People)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "enter":
		if fb, ok := m.selected(); ok {
			activity, err := m.store.FriendActivity(fb.ID)
			if err != nil {
				return updateResult{status: err.Error(), isErr: true}
			}
			m.detail = true
			m.personID = fb.ID
			m.personName = fb.Name
			m.activity = activity
			m.actCursor, m.actOffset = 0, 0
			return updateResult{}
		}
	case "n":
		return updateResult{form: m.friendForm()}
	case "s":
		initial := ""
		if fb, ok := m.selected(); ok {
			initial = fb.Name
		}
		f, err := m.splitForm(initial)
		if err != nil {
			return updateResult{status: err.Error(), isErr: true}
		}
		return updateResult{form: f}
	case "l":
		if len(m.summary.People) == 0 {
			return updateResult{status: "Add a friend first (press n)", isErr: true}
		}
		initial := ""
		if fb, ok := m.selected(); ok {
			initial = fb.Name
		}
		return updateResult{form: m.lendForm(model.LedgerLend, initial)}
	case "b":
		if len(m.summary.People) == 0 {
			return updateResult{status: "Add a friend first (press n)", isErr: true}
		}
		initial := ""
		if fb, ok := m.selected(); ok {
			initial = fb.Name
		}
		return updateResult{form: m.lendForm(model.LedgerBorrow, initial)}
	case "p":
		if len(m.summary.People) == 0 {
			return updateResult{status: "Add a friend first (press n)", isErr: true}
		}
		if len(m.settlementAccountNames()) == 0 {
			return updateResult{status: fmt.Sprintf("Create an account in %s first", m.store.DisplayCurrency()), isErr: true}
		}
		initial := ""
		if fb, ok := m.selected(); ok {
			initial = fb.Name
		}
		return updateResult{form: m.settleForm(initial)}
	case "d":
		if fb, ok := m.selected(); ok {
			return updateResult{form: m.deleteFriendForm(*fb)}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.summary.People), rows)
	return updateResult{}
}

func friendBalanceLabel(name string, balance int64, sym string) string {
	switch {
	case balance > 0:
		return fmt.Sprintf("%s owes you %s", name, money.Format(balance, sym))
	case balance < 0:
		return fmt.Sprintf("you owe %s %s", name, money.Format(-balance, sym))
	default:
		return fmt.Sprintf("%s is settled up", name)
	}
}

func (m *friendsModel) balanceFor(personID int64) int64 {
	for _, fb := range m.summary.People {
		if fb.ID == personID {
			return fb.Balance
		}
	}
	return 0
}

func (m *friendsModel) view(w, h int) string {
	if m.detail {
		return m.detailView(w, h)
	}
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Friends & splits"))
	if len(m.summary.People) > 0 {
		b.WriteString("  " + styleMuted.Render(fmt.Sprintf("owed to you %s · you owe %s",
			money.Format(m.summary.Receivable, m.sym), money.Format(m.summary.Payable, m.sym))))
	}
	b.WriteString("\n\n")

	const balW, statusW = 12, 8
	nameW := w - balW - statusW - 4
	if nameW < 8 {
		nameW = 8
	}
	cols := []tableCol{
		{Title: "NAME", Width: nameW},
		{Title: "BALANCE", Width: balW, Right: true},
		{Title: "STATUS", Width: statusW},
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.summary.People) == 0 {
		b.WriteString("\n" + styleMuted.Render("No friends yet. Press n to add one, or s to split a transaction with new names."))
		return fitLines(b.String(), h)
	}
	for i := m.offset; i < len(m.summary.People) && i < m.offset+rows; i++ {
		fb := m.summary.People[i]
		bal := signedMoney(fb.Balance, m.sym)
		status := "settled"
		st := styleMuted
		switch {
		case fb.Balance > 0:
			status, st = "owes you", styleGood
		case fb.Balance < 0:
			status, st = "you owe", styleBad
		}
		b.WriteString(tableRow([]string{fb.Name, bal, status}, cols, w, i == m.cursor, 1, st) + "\n")
	}
	if len(m.summary.People) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.summary.People)), len(m.summary.People))))
	}
	return fitLines(b.String(), h)
}

func (m *friendsModel) detailView(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render(m.personName))
	b.WriteString("  " + styleMuted.Render(friendBalanceLabel(m.personName, m.balanceFor(m.personID), m.sym)))
	b.WriteString("  " + styleMuted.Render("· esc back"))
	b.WriteString("\n\n")

	const dateW, typeW, changeW = 10, 10, 12
	descW := w - dateW - typeW - changeW - 6
	if descW < 8 {
		descW = 8
	}
	cols := []tableCol{
		{Title: "DATE", Width: dateW},
		{Title: "TYPE", Width: typeW},
		{Title: "DESCRIPTION", Width: descW},
		{Title: "CHANGE", Width: changeW, Right: true},
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.activity) == 0 {
		b.WriteString("\n" + styleMuted.Render("No activity yet. Press l to lend, b to borrow, p to settle or s to split."))
		return fitLines(b.String(), h)
	}
	for i := m.actOffset; i < len(m.activity) && i < m.actOffset+rows; i++ {
		a := m.activity[i]
		desc := a.Description
		if desc == "" {
			desc = "-"
		}
		st := styleGood
		if a.Amount < 0 {
			st = styleBad
		}
		b.WriteString(tableRow([]string{
			a.Date, model.LedgerKindLabel(a.Kind), desc, signedMoney(a.Amount, m.sym),
		}, cols, w, i == m.actCursor, 3, st) + "\n")
	}
	if len(m.activity) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.actOffset+1, min(m.actOffset+rows, len(m.activity)), len(m.activity))))
	}
	return fitLines(b.String(), h)
}

// ---------- forms ----------

func (m *friendsModel) friendForm() *formModel {
	specs := []fieldSpec{
		{Label: "Name", Placeholder: "Alice"},
	}
	var createdID int64
	f := newForm("New friend", specs, func(v []string) (string, error) {
		id, err := m.store.AddPerson(v[0])
		if err != nil {
			return "", err
		}
		createdID = id
		return "Friend added", nil
	})
	f.undo = func() (string, error) {
		if createdID == 0 {
			return "Friend added", nil
		}
		if err := m.store.DeletePerson(createdID); err != nil {
			return "", err
		}
		return "Friend removed", nil
	}
	return f
}

func (m *friendsModel) deleteFriendForm(fb model.FriendBalance) *formModel {
	f := newConfirm(fmt.Sprintf("Delete friend %s? Their splits and loans must be gone first.", fb.Name),
		func() (string, error) {
			if err := m.store.DeletePerson(fb.ID); err != nil {
				return "", err
			}
			return "Friend deleted", nil
		})
	f.undo = func() (string, error) {
		if _, err := m.store.AddPerson(fb.Name); err != nil {
			return "", err
		}
		return "Friend restored", nil
	}
	return f
}

func transactionSplitLabel(tx model.Transaction, sym string) string {
	desc := strings.TrimSpace(tx.Description)
	if desc == "" {
		desc = "(no description)"
	}
	return fmt.Sprintf("#%d  %s  %s  %s", tx.ID, tx.Date, truncate(desc, 26), money.Format(tx.Amount, sym))
}

// newSplitFormForTx builds the split form for one specific outgoing
// transaction. Amount, date and description always come from that entry.
func newSplitFormForTx(s *store.Store, tx model.Transaction, initialFriend string) *formModel {
	people := s.PersonNames()
	sym := s.CurrencySymbol()
	desc := strings.TrimSpace(tx.Description)
	if desc == "" {
		desc = fmt.Sprintf("transaction #%d", tx.ID)
	}
	title := fmt.Sprintf("Split #%d · %s · %s", tx.ID, truncate(desc, 22), money.Format(tx.Amount, sym))
	specs := []fieldSpec{
		{Label: "Friends sharing (space toggles)", Options: people, Multi: true, Value: initialFriend},
		{Label: "Add names or custom shares", Placeholder: "Carol, Dave — or Alice=12,Bob=12,Me=12"},
		{Label: "Include me (even split)", Options: []string{"yes", "no"}, Value: "yes"},
		{Label: "Notes"},
	}
	var createdID int64
	f := newForm(title, specs, func(v []string) (string, error) {
		selected := splitFieldList(v[0])
		extra := strings.TrimSpace(v[1])
		in := model.NewSharedExpense{TransactionID: tx.ID, Notes: strings.TrimSpace(v[3])}
		if strings.Contains(extra, "=") {
			if len(selected) > 0 {
				return "", errors.New("use either selected friends or custom Name=amount shares, not both")
			}
			shares, err := store.ParseShareSpec(extra)
			if err != nil {
				return "", err
			}
			in.Shares = shares
		} else {
			with := append(selected, splitFieldList(extra)...)
			if len(with) == 0 {
				return "", errors.New("select friends or type names to split with")
			}
			in.With = with
			in.IncludeMe = !strings.EqualFold(strings.TrimSpace(v[2]), "no")
		}
		id, err := s.AddSharedExpense(in)
		if err != nil {
			return "", err
		}
		createdID = id
		return "Split added", nil
	})
	f.undo = func() (string, error) {
		if createdID == 0 {
			return "Split added", nil
		}
		if err := s.DeleteSharedExpense(createdID); err != nil {
			return "", err
		}
		return "Split removed", nil
	}
	return f
}

func (m *friendsModel) splitForm(initialFriend string) (*formModel, error) {
	txns, err := m.store.EligibleSplitTransactions()
	if err != nil {
		return nil, err
	}
	if len(txns) == 0 {
		return nil, errors.New("no outgoing transactions to split — add one on Transactions first")
	}
	if len(txns) > 50 {
		txns = txns[:50]
	}
	sym := m.store.CurrencySymbol()
	labels := make([]string, len(txns))
	byLabel := make(map[string]model.Transaction, len(txns))
	for i, tx := range txns {
		lbl := transactionSplitLabel(tx, sym)
		labels[i] = lbl
		byLabel[lbl] = tx
	}
	people := m.store.PersonNames()
	specs := []fieldSpec{
		{Label: "Transaction", Options: labels, Value: labels[0]},
		{Label: "Friends sharing (space toggles)", Options: people, Multi: true, Value: initialFriend},
		{Label: "Add names or custom shares", Placeholder: "Carol, Dave — or Alice=12,Bob=12,Me=12"},
		{Label: "Include me (even split)", Options: []string{"yes", "no"}, Value: "yes"},
		{Label: "Notes"},
	}
	var createdID int64
	f := newForm("Split a transaction", specs, func(v []string) (string, error) {
		tx, ok := byLabel[v[0]]
		if !ok {
			return "", errors.New("choose a transaction to split")
		}
		selected := splitFieldList(v[1])
		extra := strings.TrimSpace(v[2])
		in := model.NewSharedExpense{TransactionID: tx.ID, Notes: strings.TrimSpace(v[4])}
		if strings.Contains(extra, "=") {
			if len(selected) > 0 {
				return "", errors.New("use either selected friends or custom Name=amount shares, not both")
			}
			shares, err := store.ParseShareSpec(extra)
			if err != nil {
				return "", err
			}
			in.Shares = shares
		} else {
			with := append(selected, splitFieldList(extra)...)
			if len(with) == 0 {
				return "", errors.New("select friends or type names to split with")
			}
			in.With = with
			in.IncludeMe = !strings.EqualFold(strings.TrimSpace(v[3]), "no")
		}
		id, err := m.store.AddSharedExpense(in)
		if err != nil {
			return "", err
		}
		createdID = id
		return "Split added", nil
	})
	f.undo = func() (string, error) {
		if createdID == 0 {
			return "Split added", nil
		}
		if err := m.store.DeleteSharedExpense(createdID); err != nil {
			return "", err
		}
		return "Split removed", nil
	}
	return f, nil
}

func (m *friendsModel) lendForm(kind, personName string) *formModel {
	people := m.store.PersonNames()
	if len(people) == 0 {
		return nil
	}
	value := personName
	if value == "" {
		value = people[0]
	}
	title, done := "Lend money", "Loan recorded"
	if kind == model.LedgerBorrow {
		title, done = "Borrow money", "Borrowing recorded"
	}
	specs := []fieldSpec{
		{Label: "Friend", Options: people, Value: value},
		{Label: "Amount", Placeholder: "50", Validate: positiveAmount},
		{Label: "Date", Value: clock().Format("2006-01-02"), Validate: dateField},
		{Label: "Description", Placeholder: "Concert ticket"},
	}
	var entryID int64
	f := newForm(title, specs, func(v []string) (string, error) {
		amount, err := money.Parse(strings.TrimSpace(v[1]))
		if err != nil {
			return "", err
		}
		when, err := normalizeDate(v[2])
		if err != nil {
			return "", err
		}
		id, err := m.store.AddLedgerEntry(model.NewLedgerEntry{
			Person: v[0], Kind: kind, Amount: amount, Date: when, Description: strings.TrimSpace(v[3]),
		})
		if err != nil {
			return "", err
		}
		entryID = id
		return done, nil
	})
	f.undo = func() (string, error) {
		if entryID == 0 {
			return done, nil
		}
		if err := m.store.DeleteLedgerEntry(entryID); err != nil {
			return "", err
		}
		return "Entry removed", nil
	}
	return f
}

func (m *friendsModel) settlementAccountNames() []string {
	all, err := m.store.Accounts()
	if err != nil {
		return nil
	}
	display := m.store.DisplayCurrency()
	names := make([]string, 0, len(all))
	for _, a := range all {
		if a.Currency == "" || a.Currency == display {
			names = append(names, a.Name)
		}
	}
	return names
}

func (m *friendsModel) settleForm(personName string) *formModel {
	people := m.store.PersonNames()
	if len(people) == 0 {
		return nil
	}
	accounts := m.settlementAccountNames()
	if len(accounts) == 0 {
		return nil
	}
	value := personName
	if value == "" {
		value = people[0]
	}
	var balance int64
	for _, fb := range m.summary.People {
		if strings.EqualFold(fb.Name, value) {
			value = fb.Name
			balance = fb.Balance
			break
		}
	}
	defaultAmount := ""
	if balance != 0 {
		defaultAmount = amountString(abs64(balance))
	}
	accountDefault := m.store.DefaultAccountName()
	if accountDefault == "" {
		accountDefault = accounts[0]
	}
	specs := []fieldSpec{
		{Label: "Friend", Options: people, Value: value},
		{Label: "Amount", Value: defaultAmount, Placeholder: "20", Validate: positiveAmount},
		{Label: "Direction", Options: []string{"auto", "they paid me", "I paid them"}, Value: "auto"},
		{Label: "Account", Options: accounts, Value: accountDefault},
		{Label: "Date", Value: clock().Format("2006-01-02"), Validate: dateField},
		{Label: "Description", Placeholder: "Settled up"},
	}
	var entryID int64
	f := newForm("Settle up", specs, func(v []string) (string, error) {
		amount, err := money.Parse(strings.TrimSpace(v[1]))
		if err != nil {
			return "", err
		}
		dir := ""
		switch v[2] {
		case "they paid me":
			dir = "in"
		case "I paid them":
			dir = "out"
		}
		when, err := normalizeDate(v[4])
		if err != nil {
			return "", err
		}
		acc, err := m.store.AccountByName(strings.TrimSpace(v[3]))
		if err != nil {
			return "", fmt.Errorf("unknown account %q", v[3])
		}
		id, err := m.store.SettleInAccount(v[0], amount, when, strings.TrimSpace(v[5]), dir, acc.ID)
		if err != nil {
			return "", err
		}
		entryID = id
		return "Payment recorded", nil
	})
	f.undo = func() (string, error) {
		if entryID == 0 {
			return "Payment recorded", nil
		}
		if err := m.store.DeleteLedgerEntry(entryID); err != nil {
			return "", err
		}
		return "Payment removed", nil
	}
	return f
}

func (m *friendsModel) deleteActivity() updateResult {
	if len(m.activity) == 0 {
		return updateResult{}
	}
	a := m.activity[m.actCursor]
	if a.Kind == "split" {
		exp, err := m.store.SharedExpenseByID(a.RefID)
		if err != nil {
			return updateResult{status: err.Error(), isErr: true}
		}
		old := *exp
		f := newConfirm(fmt.Sprintf("Delete split %q (%s)? This removes it for everyone.",
			old.Description, money.Format(old.Amount, m.sym)), func() (string, error) {
			if err := m.store.DeleteSharedExpense(old.ID); err != nil {
				return "", err
			}
			return "Split deleted", nil
		})
		f.undo = func() (string, error) {
			restored := old
			restored.PayerID = nil
			if restored.PayerName != "" && strings.EqualFold(restored.PayerName, model.MeName) {
				restored.PayerName = model.MeName
			}
			if _, err := m.store.RestoreSharedExpense(restored); err != nil {
				return "", err
			}
			return "Split restored", nil
		}
		return updateResult{form: f}
	}
	entry, err := m.store.LedgerEntryByID(a.RefID)
	if err != nil {
		return updateResult{status: err.Error(), isErr: true}
	}
	var linkedTx *model.Transaction
	if entry.TransactionID != 0 {
		if tx, err := m.store.TransactionByID(entry.TransactionID); err == nil {
			linkedTx = tx
		}
	}
	title := fmt.Sprintf("Delete %s entry for %s (%s)?",
		model.LedgerKindLabel(entry.Kind), entry.PersonName, money.Format(entry.Amount, m.sym))
	if entry.TransactionID != 0 {
		title = fmt.Sprintf("Delete %s entry for %s (%s) and its account transaction?",
			model.LedgerKindLabel(entry.Kind), entry.PersonName, money.Format(entry.Amount, m.sym))
	}
	f := newConfirm(title, func() (string, error) {
		if err := m.store.DeleteLedgerEntry(entry.ID); err != nil {
			return "", err
		}
		return "Entry deleted", nil
	})
	f.undo = func() (string, error) {
		if linkedTx != nil {
			dir := "in"
			if entry.Kind == model.LedgerRepayOut {
				dir = "out"
			}
			if _, err := m.store.SettleInAccount(entry.PersonName, entry.Amount, entry.Date, entry.Description, dir, linkedTx.AccountID); err != nil {
				return "", err
			}
			return "Entry restored", nil
		}
		if _, err := m.store.AddLedgerEntry(model.NewLedgerEntry{
			Person: entry.PersonName, Kind: entry.Kind, Amount: entry.Amount,
			Date: entry.Date, Description: entry.Description,
		}); err != nil {
			return "", err
		}
		return "Entry restored", nil
	}
	return updateResult{form: f}
}
