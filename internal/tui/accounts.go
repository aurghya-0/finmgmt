package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type accountsModel struct {
	store    *store.Store
	sym      string
	accounts []model.AccountBalance
	cursor   int
	offset   int
}

func newAccounts(s *store.Store) accountsModel {
	m := accountsModel{store: s}
	m.refresh()
	return m
}

func (m *accountsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	accounts, err := m.store.AccountBalances()
	if err != nil {
		accounts = nil
	}
	m.accounts = accounts
	ensureVisible(&m.cursor, &m.offset, len(m.accounts), 1)
}

func (m *accountsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.accounts)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "n":
		return updateResult{form: m.newForm()}
	case "e":
		if len(m.accounts) > 0 {
			return updateResult{form: m.editForm()}
		}
	case "d":
		if len(m.accounts) > 0 {
			return updateResult{form: m.deleteForm()}
		}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.accounts), rows)
	return updateResult{}
}

func (m *accountsModel) view(w, h int) string {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	assets, liabilities, _ := m.store.NetWorthTotals()
	var b strings.Builder
	b.WriteString(styleTitle.Render("Accounts"))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("· %d", len(m.accounts))))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("assets %s · liabilities %s · net %s",
		money.Format(assets, m.sym), money.Format(liabilities, m.sym),
		money.Format(assets-liabilities, m.sym))))
	b.WriteString("\n\n")

	const kindW, curW, balW = 16, 4, 14
	nameW := w - kindW - curW - balW - 6
	if nameW < 8 {
		nameW = 8
	}
	cols := []tableCol{
		{Title: "NAME", Width: nameW},
		{Title: "TYPE", Width: kindW},
		{Title: "CUR", Width: curW},
		{Title: "BALANCE", Width: balW, Right: true},
	}
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")
	if len(m.accounts) == 0 {
		b.WriteString("\n" + styleMuted.Render("No accounts. Press n to add one."))
		return fitLines(b.String(), h)
	}
	for i := m.offset; i < len(m.accounts) && i < m.offset+rows; i++ {
		a := m.accounts[i]
		balStyle := styleGood
		if a.IsLiability() {
			if a.Balance > 0 {
				balStyle = styleBad
			}
		} else if a.Balance < 0 {
			balStyle = styleBad
		}
		kind := a.Kind
		if !a.IncludeInNetWorth {
			kind += " (excl)"
		}
		sym := m.sym
		if a.Currency != "" {
			sym = money.Symbol(a.Currency)
		}
		b.WriteString(tableRow([]string{
			a.Name, kind, a.Currency, money.Format(a.Balance, sym),
		}, cols, w, i == m.cursor, 3, balStyle) + "\n")
	}
	if len(m.accounts) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.accounts)), len(m.accounts))))
	}
	return fitLines(b.String(), h)
}

func (m *accountsModel) specs(a *model.AccountBalance) []fieldSpec {
	specs := []fieldSpec{
		{Label: "Name", Placeholder: "Checking"},
		{Label: "Type", Options: store.ValidAccountKinds},
		{Label: "Opening balance", Value: "0", Validate: anyAmount},
		{Label: "Include in net worth", Options: []string{"yes", "no"}, Value: "yes"},
		{Label: "Currency", Options: money.Codes(), Value: m.store.DisplayCurrency()},
	}
	if a != nil {
		specs[0].Value = a.Name
		specs[1].Value = a.Kind
		specs[2].Value = amountString(a.OpeningBalance)
		if !a.IncludeInNetWorth {
			specs[3].Value = "no"
		}
		specs[4].Value = a.Currency
	}
	return specs
}

func includeFromValue(s string) bool {
	return !strings.EqualFold(strings.TrimSpace(s), "no")
}

func (m *accountsModel) newForm() *formModel {
	return newForm("New account", m.specs(nil), func(v []string) (string, error) {
		name := strings.TrimSpace(v[0])
		if name == "" {
			return "", fmt.Errorf("name is required")
		}
		opening, err := money.Parse(v[2])
		if err != nil {
			return "", err
		}
		if _, err := m.store.AddAccountFull(name, v[1], opening, includeFromValue(v[3]), v[4]); err != nil {
			return "", err
		}
		return "Account added", nil
	})
}

func (m *accountsModel) editForm() *formModel {
	a := m.accounts[m.cursor]
	f := newForm(fmt.Sprintf("Edit account %q", a.Name), m.specs(&a), func(v []string) (string, error) {
		name := strings.TrimSpace(v[0])
		if name == "" {
			return "", fmt.Errorf("name is required")
		}
		opening, err := money.Parse(v[2])
		if err != nil {
			return "", err
		}
		if err := m.store.UpdateAccountFull(a.ID, name, v[1], opening, includeFromValue(v[3]), v[4]); err != nil {
			return "", err
		}
		return "Account updated", nil
	})
	f.undo = func() (string, error) {
		if err := m.store.UpdateAccountFull(a.ID, a.Name, a.Kind, a.OpeningBalance, a.IncludeInNetWorth, a.Currency); err != nil {
			return "", err
		}
		return "Account restored", nil
	}
	return f
}

func (m *accountsModel) deleteForm() *formModel {
	a := m.accounts[m.cursor]
	title := fmt.Sprintf("Delete account %q (%s)? Its transactions must be gone first.",
		a.Name, money.Format(a.Balance, m.sym))
	f := newConfirm(title, func() (string, error) {
		if err := m.store.DeleteAccount(a.ID); err != nil {
			return "", err
		}
		return "Account deleted", nil
	})
	f.undo = func() (string, error) {
		if _, err := m.store.AddAccountFull(a.Name, a.Kind, a.OpeningBalance, a.IncludeInNetWorth, a.Currency); err != nil {
			return "", err
		}
		return "Account restored", nil
	}
	return f
}
