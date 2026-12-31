package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type billsModel struct {
	store   *store.Store
	sym     string
	bills   []model.Bill
	cursor  int
	offset  int
	showAll bool
}

func newBills(s *store.Store) billsModel {
	m := billsModel{store: s}
	m.refresh()
	return m
}

func (m *billsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	bills, err := m.store.Bills(m.showAll)
	if err != nil {
		bills = nil
	}
	m.bills = bills
	ensureVisible(&m.cursor, &m.offset, len(m.bills), 1)
}

func (m *billsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.bills)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "n":
		if len(m.store.AccountNames()) == 0 {
			return updateResult{status: "Create an account first", isErr: true}
		}
		return updateResult{form: m.newForm()}
	case "e":
		if len(m.bills) > 0 {
			return updateResult{form: m.editForm()}
		}
	case "p":
		if len(m.bills) > 0 {
			return updateResult{form: m.payForm()}
		}
	case "P":
		return m.postDue()
	case "a":
		m.showAll = !m.showAll
		m.cursor, m.offset = 0, 0
		m.refresh()
		label := "active bills"
		if m.showAll {
			label = "all bills"
		}
		return updateResult{status: "Showing " + label}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.bills), rows)
	return updateResult{}
}

func (m *billsModel) postDue() updateResult {
	today := clock().Format("2006-01-02")
	due, err := m.store.DueBills(today)
	if err != nil {
		return updateResult{status: err.Error(), isErr: true}
	}
	if len(due) == 0 {
		return updateResult{status: "No due bills"}
	}
	var total int64
	for _, b := range due {
		total += b.Amount
	}
	title := fmt.Sprintf("Post %d due item(s) totalling %s today?",
		len(due), money.Format(total, m.sym))
	return updateResult{form: newConfirm(title, func() (string, error) {
		n, err := m.store.PostDueBills(today)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Posted %d recurring transaction(s)", n), nil
	})}
}

func (m *billsModel) columns(w int) []tableCol {
	const dueW, amtW, freqW = 10, 12, 9
	switch {
	case w < 48:
		nameW := w - dueW - amtW - 4
		if nameW < 6 {
			nameW = 6
		}
		return []tableCol{
			{Title: "DUE", Width: dueW},
			{Title: "NAME", Width: nameW},
			{Title: "AMOUNT", Width: amtW, Right: true},
		}
	case w < 66:
		nameW := w - dueW - amtW - freqW - 6
		if nameW < 6 {
			nameW = 6
		}
		return []tableCol{
			{Title: "DUE", Width: dueW},
			{Title: "NAME", Width: nameW},
			{Title: "AMOUNT", Width: amtW, Right: true},
			{Title: "FREQ", Width: freqW},
		}
	}
	const accW = 14
	nameW := w - dueW - amtW - freqW - accW - 8
	if nameW < 8 {
		nameW = 8
	}
	return []tableCol{
		{Title: "DUE", Width: dueW},
		{Title: "NAME", Width: nameW},
		{Title: "AMOUNT", Width: amtW, Right: true},
		{Title: "FREQ", Width: freqW},
		{Title: "ACCOUNT", Width: accW},
	}
}

func (m *billsModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Recurring"))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("· %d", len(m.bills))))
	if len(m.bills) > 0 {
		b.WriteString("  " + styleMuted.Render("next due "+m.bills[0].NextDue))
	}
	b.WriteString("\n\n")

	today := clock().Format("2006-01-02")
	cols := m.columns(w)
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.bills) == 0 {
		b.WriteString("\n" + styleMuted.Render("No recurring items. Press n to add one."))
		return fitLines(b.String(), h)
	}
	warnUntil := clock().AddDate(0, 0, 7).Format("2006-01-02")
	for i := m.offset; i < len(m.bills) && i < m.offset+rows; i++ {
		bill := m.bills[i]
		idx, st := -1, styleMuted
		switch {
		case !bill.Active:
			st = styleMuted
		case bill.Direction == "in":
			st = styleGood
			if bill.NextDue < today {
				idx, st = 0, styleWarn
			}
		case bill.NextDue < today:
			idx, st = 0, styleBad
		case bill.NextDue <= warnUntil:
			idx, st = 0, styleWarn
		}
		cells := []string{
			bill.NextDue, bill.Name, money.Signed(bill.Amount, bill.Direction, m.sym), bill.Frequency, bill.AccountName,
		}
		b.WriteString(tableRow(cells, cols, w, i == m.cursor, idx, st) + "\n")
	}
	if len(m.bills) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.bills)), len(m.bills))))
	}
	return fitLines(b.String(), h)
}

func (m *billsModel) specs(bill *model.Bill) []fieldSpec {
	specs := []fieldSpec{
		{Label: "Name", Placeholder: "Rent"},
		{Label: "Amount", Placeholder: "1200", Validate: positiveAmount},
		{Label: "Direction", Options: []string{"out", "in"}},
		{Label: "Next due", Value: clock().Format("2006-01-02"), Validate: dateField},
		{Label: "Frequency", Options: store.ValidFrequencies},
		{Label: "Account", Options: m.store.AccountNames()},
		{Label: "Category", Options: append([]string{optionNone}, m.store.CategoryNames()...)},
		{Label: "Notes"},
	}
	if bill != nil {
		specs[0].Value = bill.Name
		specs[1].Value = amountString(bill.Amount)
		specs[2].Value = bill.Direction
		specs[3].Value = bill.NextDue
		specs[4].Value = bill.Frequency
		specs[5].Value = bill.AccountName
		specs[6].Value = bill.CategoryName
		specs[7].Value = bill.Notes
	} else {
		specs[2].Value = "out"
		specs[5].Value = m.store.DefaultAccountName()
	}
	return specs
}

func (m *billsModel) parseBill(v []string) (model.NewBill, error) {
	var nb model.NewBill
	name := strings.TrimSpace(v[0])
	if name == "" {
		return nb, fmt.Errorf("name is required")
	}
	amount, err := money.Parse(v[1])
	if err != nil {
		return nb, err
	}
	if amount <= 0 {
		return nb, fmt.Errorf("amount must be greater than zero")
	}
	direction := strings.ToLower(strings.TrimSpace(v[2]))
	if direction != "in" && direction != "out" {
		return nb, fmt.Errorf(`direction must be "in" or "out"`)
	}
	due, err := normalizeDate(v[3])
	if err != nil {
		return nb, err
	}
	freq := strings.ToLower(strings.TrimSpace(v[4]))
	if !store.ValidFrequency(freq) {
		return nb, fmt.Errorf("frequency must be one of %v", store.ValidFrequencies)
	}
	acc, err := m.store.AccountByName(strings.TrimSpace(v[5]))
	if err != nil {
		return nb, fmt.Errorf("unknown account %q", v[5])
	}
	var catID *int64
	if cat := strings.TrimSpace(v[6]); cat != "" {
		c, err := m.store.CategoryByName(cat)
		if err != nil {
			return nb, fmt.Errorf("unknown category %q", cat)
		}
		catID = &c.ID
	}
	return model.NewBill{
		Name: name, AccountID: acc.ID, CategoryID: catID, Amount: amount,
		Direction: direction, Frequency: freq, NextDue: due, Notes: strings.TrimSpace(v[7]),
	}, nil
}

func (m *billsModel) newForm() *formModel {
	return newForm("New recurring item", m.specs(nil), func(v []string) (string, error) {
		nb, err := m.parseBill(v)
		if err != nil {
			return "", err
		}
		if _, err := m.store.AddBill(nb); err != nil {
			return "", err
		}
		return "Bill added", nil
	})
}

func (m *billsModel) editForm() *formModel {
	bill := m.bills[m.cursor]
	old := model.NewBill{
		Name: bill.Name, AccountID: bill.AccountID, CategoryID: bill.CategoryID,
		Amount: bill.Amount, Direction: bill.Direction, Frequency: bill.Frequency,
		NextDue: bill.NextDue, Notes: bill.Notes,
	}
	f := newForm(fmt.Sprintf("Edit bill · %s", bill.Name), m.specs(&bill), func(v []string) (string, error) {
		nb, err := m.parseBill(v)
		if err != nil {
			return "", err
		}
		if err := m.store.UpdateBill(bill.ID, nb); err != nil {
			return "", err
		}
		return "Bill updated", nil
	})
	f.undo = func() (string, error) {
		if err := m.store.UpdateBill(bill.ID, old); err != nil {
			return "", err
		}
		return "Bill restored", nil
	}
	return f
}

func (m *billsModel) payForm() *formModel {
	bill := m.bills[m.cursor]
	today := clock().Format("2006-01-02")
	title := fmt.Sprintf("Pay %s · %s on %s?", bill.Name, money.Format(bill.Amount, m.sym), today)
	done := "Bill paid and expense recorded"
	if bill.Direction == "in" {
		title = fmt.Sprintf("Record income %s · %s on %s?", bill.Name, money.Format(bill.Amount, m.sym), today)
		done = "Recurring income recorded"
	}
	return newConfirm(title, func() (string, error) {
		if _, err := m.store.PayBill(bill.ID, today); err != nil {
			return "", err
		}
		return done, nil
	})
}
