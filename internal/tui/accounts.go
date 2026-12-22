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
	var b strings.Builder
	var total int64
	for _, a := range m.accounts {
		total += a.Balance
	}
	b.WriteString(styleTitle.Render("Accounts"))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("· %d", len(m.accounts))))
	b.WriteString("  " + styleMuted.Render("total "+money.Format(total, m.sym)))
	b.WriteString("\n\n")

	const kindW, balW = 12, 14
	nameW := w - kindW - balW - 4
	if nameW < 8 {
		nameW = 8
	}
	cols := []tableCol{
		{Title: "NAME", Width: nameW},
		{Title: "TYPE", Width: kindW},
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
		if a.Balance < 0 {
			balStyle = styleBad
		}
		b.WriteString(tableRow([]string{
			a.Name, a.Kind, money.Format(a.Balance, m.sym),
		}, cols, w, i == m.cursor, 2, balStyle) + "\n")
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
		{Label: "Type", Options: []string{"checking", "savings", "cash", "credit"}},
		{Label: "Opening balance", Value: "0"},
	}
	if a != nil {
		specs[0].Value = a.Name
		specs[1].Value = a.Kind
		specs[2].Value = amountString(a.OpeningBalance)
	}
	return specs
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
		if _, err := m.store.AddAccount(name, v[1], opening); err != nil {
			return "", err
		}
		return "Account added", nil
	})
}

func (m *accountsModel) editForm() *formModel {
	a := m.accounts[m.cursor]
	return newForm(fmt.Sprintf("Edit account %q", a.Name), m.specs(&a), func(v []string) (string, error) {
		name := strings.TrimSpace(v[0])
		if name == "" {
			return "", fmt.Errorf("name is required")
		}
		opening, err := money.Parse(v[2])
		if err != nil {
			return "", err
		}
		if err := m.store.UpdateAccount(a.ID, name, v[1], opening); err != nil {
			return "", err
		}
		return "Account updated", nil
	})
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
		if _, err := m.store.AddAccount(a.Name, a.Kind, a.OpeningBalance); err != nil {
			return "", err
		}
		return "Account restored", nil
	}
	return f
}
