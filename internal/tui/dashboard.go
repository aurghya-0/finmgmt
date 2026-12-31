package tui

import (
	"strings"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type dashboardModel struct {
	store       *store.Store
	sym         string
	balance     int64
	assets      int64
	liabilities int64
	month       model.MonthSummary
	bills       []model.Bill
	recent      []model.Transaction
	accounts    []model.AccountBalance
}

func newDashboard(s *store.Store) dashboardModel {
	m := dashboardModel{store: s}
	m.refresh()
	return m
}

func (m *dashboardModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	m.assets, m.liabilities, _ = m.store.NetWorthTotals()
	m.balance = m.assets - m.liabilities
	now := clock()
	m.month, _ = m.store.MonthSummary(now.Format("2006-01"))
	m.bills, _ = m.store.UpcomingBills(now.Format("2006-01-02"), 30)
	m.recent, _ = m.store.Transactions(store.TransactionFilter{Limit: 8})
	m.accounts, _ = m.store.AccountBalances()
}

func (m *dashboardModel) view(w, h int) string {
	today := clock().Format("2006-01-02")
	warnUntil := clock().AddDate(0, 0, 7).Format("2006-01-02")
	sym := m.sym

	var b strings.Builder
	b.WriteString(renderCards([]cardData{
		{"NET WORTH", money.Format(m.balance, sym), styleTitle},
		{"INCOME · " + shortMonth(m.month.Month), money.Format(m.month.Income, sym), styleGood},
		{"EXPENSES · " + shortMonth(m.month.Month), money.Format(m.month.Expense, sym), styleBad},
		{"NET · " + shortMonth(m.month.Month), signedMoney(m.month.Net(), sym), netStyle(m.month.Net())},
	}, w))
	b.WriteString("\n")
	b.WriteString(renderCards([]cardData{
		{"ASSETS", money.Format(m.assets, sym), styleGood},
		{"LIABILITIES", money.Format(m.liabilities, sym), styleBad},
	}, w))
	b.WriteString("\n\n")

	b.WriteString(styleLabel.Render("Upcoming recurring") + styleMuted.Render("  next 30 days") + "\n")
	nameW := w - 10 - 12 - 4
	if nameW < 8 {
		nameW = 8
	}
	billCols := []tableCol{
		{Title: "DUE", Width: 10},
		{Title: "NAME", Width: nameW},
		{Title: "AMOUNT", Width: 12, Right: true},
	}
	b.WriteString(tableHeader(billCols, w) + "\n")
	if len(m.bills) == 0 {
		b.WriteString(styleMuted.Render("  nothing due") + "\n")
	}
	for i, bill := range m.bills {
		if i >= 4 {
			break
		}
		idx, st := -1, styleMuted
		switch {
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
		b.WriteString(tableRow([]string{
			bill.NextDue, bill.Name, money.Signed(bill.Amount, bill.Direction, sym),
		}, billCols, w, false, idx, st) + "\n")
	}
	b.WriteString("\n")

	b.WriteString(styleLabel.Render("Recent transactions") + "\n")
	descW := w - 10 - 12 - 4
	if descW < 8 {
		descW = 8
	}
	txCols := []tableCol{
		{Title: "DATE", Width: 10},
		{Title: "DESCRIPTION", Width: descW},
		{Title: "AMOUNT", Width: 12, Right: true},
	}
	b.WriteString(tableHeader(txCols, w) + "\n")
	if len(m.recent) == 0 {
		b.WriteString(styleMuted.Render("  none yet") + "\n")
	}
	for i, t := range m.recent {
		if i >= 5 {
			break
		}
		desc := t.Description
		if desc == "" {
			desc = t.CategoryName
		}
		if desc == "" {
			desc = "transaction"
		}
		amtStyle := styleBad
		if t.Direction == "in" {
			amtStyle = styleGood
		}
		rowSym := sym
		if t.Currency != "" {
			rowSym = money.Symbol(t.Currency)
		}
		b.WriteString(tableRow([]string{
			t.Date, desc, money.Signed(t.Amount, t.Direction, rowSym),
		}, txCols, w, false, 2, amtStyle) + "\n")
	}
	b.WriteString("\n")

	b.WriteString(styleLabel.Render("Accounts") + "\n")
	const kindW, balW = 10, 14
	accNameW := w - kindW - balW - 4
	if accNameW < 8 {
		accNameW = 8
	}
	accCols := []tableCol{
		{Title: "NAME", Width: accNameW},
		{Title: "TYPE", Width: kindW},
		{Title: "BALANCE", Width: balW, Right: true},
	}
	b.WriteString(tableHeader(accCols, w) + "\n")
	for _, acc := range m.accounts {
		balStyle := styleGood
		if acc.Balance < 0 {
			balStyle = styleBad
		}
		accSym := sym
		if acc.Currency != "" {
			accSym = money.Symbol(acc.Currency)
		}
		b.WriteString(tableRow([]string{
			acc.Name, acc.Kind, money.Format(acc.Balance, accSym),
		}, accCols, w, false, 2, balStyle) + "\n")
	}
	return fitLines(b.String(), h)
}
