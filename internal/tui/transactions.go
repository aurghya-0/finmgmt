package tui

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/csvio"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

type transactionsModel struct {
	store  *store.Store
	sym    string
	txs    []model.Transaction
	cursor int
	offset int
	month  string // "" means all time

	search       string
	accountID    int64
	accountName  string
	categoryID   int64
	categoryName string
	direction    string
	sortBy       string
}

func newTransactions(s *store.Store) transactionsModel {
	m := transactionsModel{store: s, month: time.Now().Format("2006-01")}
	m.refresh()
	return m
}

func (m *transactionsModel) filter() store.TransactionFilter {
	return store.TransactionFilter{
		Month: m.month, AccountID: m.accountID, CategoryID: m.categoryID,
		Direction: m.direction, Search: m.search, Sort: m.sortBy,
	}
}

func (m *transactionsModel) refresh() {
	m.sym = m.store.CurrencySymbol()
	txs, err := m.store.Transactions(m.filter())
	if err != nil {
		txs = nil
	}
	m.txs = txs
	ensureVisible(&m.cursor, &m.offset, len(m.txs), 1)
}

func (m *transactionsModel) monthLabel() string {
	if m.month == "" {
		return "all time"
	}
	return monthName(m.month)
}

func (m *transactionsModel) chips() string {
	var parts []string
	if m.search != "" {
		parts = append(parts, "search:"+m.search)
	}
	if m.accountName != "" {
		parts = append(parts, "@"+m.accountName)
	}
	if m.categoryName != "" {
		parts = append(parts, "#"+m.categoryName)
	}
	if m.direction != "" {
		parts = append(parts, m.direction)
	}
	if m.sortBy != "" {
		parts = append(parts, "sort:"+m.sortBy)
	}
	return strings.Join(parts, "  ")
}

func (m *transactionsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	if rows < 1 {
		rows = 1
	}
	switch msg.String() {
	case "j", "down":
		if m.cursor < len(m.txs)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		if len(m.txs) > 0 {
			m.cursor = len(m.txs) - 1
		}
	case "n":
		if len(m.store.AccountNames()) == 0 {
			return updateResult{status: "Create an account first", isErr: true}
		}
		return updateResult{form: m.newForm()}
	case "e":
		if len(m.txs) > 0 {
			if m.txs[m.cursor].TransferGroup != "" {
				return updateResult{status: "Transfers are edited by deleting and re-creating them", isErr: true}
			}
			return updateResult{form: m.editForm()}
		}
	case "t":
		if len(m.store.AccountNames()) < 2 {
			return updateResult{status: "Transfers need at least two accounts", isErr: true}
		}
		return updateResult{form: m.transferForm()}
	case "+":
		return updateResult{form: m.quickForm()}
	case "/":
		return updateResult{form: m.searchForm()}
	case "f":
		return updateResult{form: m.filterForm()}
	case "x":
		m.search, m.accountID, m.accountName = "", 0, ""
		m.categoryID, m.categoryName, m.direction = 0, "", ""
		m.sortBy = ""
		m.cursor, m.offset = 0, 0
		m.refresh()
		return updateResult{status: "Filters cleared"}
	case "s":
		order := []string{"", "amount", "account", "category"}
		idx := 0
		for i, o := range order {
			if o == m.sortBy {
				idx = i
				break
			}
		}
		m.sortBy = order[(idx+1)%len(order)]
		m.cursor, m.offset = 0, 0
		m.refresh()
		return updateResult{status: "Sorted by " + displayOr(m.sortBy, "date")}
	case "i":
		if len(m.store.AccountNames()) == 0 {
			return updateResult{status: "Create an account first", isErr: true}
		}
		return updateResult{form: m.importForm()}
	case "d":
		if len(m.txs) > 0 {
			return updateResult{form: m.deleteForm()}
		}
	case "[", "left":
		m.month = shiftMonth(m.month, -1)
		m.cursor, m.offset = 0, 0
		m.refresh()
		return updateResult{status: m.monthLabel()}
	case "]", "right":
		m.month = shiftMonth(m.month, 1)
		m.cursor, m.offset = 0, 0
		m.refresh()
		return updateResult{status: m.monthLabel()}
	case "a":
		if m.month == "" {
			m.month = time.Now().Format("2006-01")
		} else {
			m.month = ""
		}
		m.cursor, m.offset = 0, 0
		m.refresh()
		return updateResult{status: m.monthLabel()}
	}
	ensureVisible(&m.cursor, &m.offset, len(m.txs), rows)
	return updateResult{}
}

func (m *transactionsModel) columns(w int) []tableCol {
	const dateW, amtW = 10, 12
	switch {
	case w < 52:
		descW := w - dateW - amtW - 4
		if descW < 6 {
			descW = 6
		}
		return []tableCol{
			{Title: "DATE", Width: dateW},
			{Title: "DESCRIPTION", Width: descW},
			{Title: "AMOUNT", Width: amtW, Right: true},
		}
	case w < 68:
		const catW = 10
		descW := w - dateW - catW - amtW - 6
		if descW < 6 {
			descW = 6
		}
		return []tableCol{
			{Title: "DATE", Width: dateW},
			{Title: "CATEGORY", Width: catW},
			{Title: "DESCRIPTION", Width: descW},
			{Title: "AMOUNT", Width: amtW, Right: true},
		}
	}
	avail := w - dateW - amtW - 8 // four 2-space gaps
	accW := avail / 3
	catW := avail / 3
	return []tableCol{
		{Title: "DATE", Width: dateW},
		{Title: "ACCOUNT", Width: accW},
		{Title: "CATEGORY", Width: catW},
		{Title: "DESCRIPTION", Width: avail - accW - catW},
		{Title: "AMOUNT", Width: amtW, Right: true},
	}
}

func (m *transactionsModel) view(w, h int) string {
	rows := h - listChrome
	if m.chips() != "" {
		rows--
	}
	if rows < 1 {
		rows = 1
	}
	var b strings.Builder
	b.WriteString(styleTitle.Render("Transactions"))
	b.WriteString("  " + styleMuted.Render(m.monthLabel()))
	b.WriteString("  " + styleMuted.Render(fmt.Sprintf("· %d records", len(m.txs))))
	if chips := m.chips(); chips != "" {
		b.WriteString("\n" + styleMuted.Render(chips))
	}
	b.WriteString("\n\n")

	cols := m.columns(w)
	b.WriteString(tableHeader(cols, w) + "\n")
	b.WriteString(tableSep(w) + "\n")

	if len(m.txs) == 0 {
		b.WriteString("\n" + styleMuted.Render("No transactions match.") + "\n")
		b.WriteString(styleMuted.Render("Press n to add one, / to search, x to clear filters."))
		return fitLines(b.String(), h)
	}
	for i := m.offset; i < len(m.txs) && i < m.offset+rows; i++ {
		t := m.txs[i]
		desc := t.Description
		if desc == "" {
			desc = "-"
		}
		cat := t.CategoryName
		if t.TransferGroup != "" {
			cat = "Transfer"
		} else if cat == "" {
			cat = "-"
		}
		amtStyle := styleBad
		if t.Direction == "in" {
			amtStyle = styleGood
		}
		amt := money.Signed(t.Amount, t.Direction, m.sym)
		var cells []string
		switch len(cols) {
		case 3:
			cells = []string{t.Date, desc, amt}
		case 4:
			cells = []string{t.Date, cat, desc, amt}
		default:
			cells = []string{t.Date, t.AccountName, cat, desc, amt}
		}
		b.WriteString(tableRow(cells, cols, w, i == m.cursor, len(cols)-1, amtStyle) + "\n")
	}
	if len(m.txs) > rows {
		b.WriteString(styleMuted.Render(fmt.Sprintf("%d–%d of %d",
			m.offset+1, min(m.offset+rows, len(m.txs)), len(m.txs))))
	}
	return fitLines(b.String(), h)
}

// ---------- forms ----------

func (m *transactionsModel) txSpecs(t *model.Transaction) []fieldSpec {
	accounts := m.store.AccountNames()
	categories := append([]string{optionNone}, m.store.CategoryNames()...)
	specs := []fieldSpec{
		{Label: "Amount", Placeholder: "12.50 (expressions ok: 12+4.50)"},
		{Label: "Description", Placeholder: "Coffee"},
		{Label: "Account", Options: accounts},
		{Label: "Category", Options: categories},
		{Label: "Date", Value: time.Now().Format("2006-01-02")},
		{Label: "Type", Options: []string{"out", "in"}},
		{Label: "Notes"},
	}
	if t != nil {
		specs[0].Value = amountString(t.Amount)
		specs[1].Value = t.Description
		specs[2].Value = t.AccountName
		specs[3].Value = t.CategoryName
		specs[4].Value = t.Date
		specs[5].Value = t.Direction
		specs[6].Value = t.Notes
	} else {
		specs[2].Value = m.store.DefaultAccountName()
	}
	return specs
}

func (m *transactionsModel) parseTx(v []string) (model.NewTransaction, error) {
	var nt model.NewTransaction
	amount, err := money.Parse(v[0])
	if err != nil {
		return nt, err
	}
	if amount <= 0 {
		return nt, fmt.Errorf("amount must be greater than zero")
	}
	acc, err := m.store.AccountByName(strings.TrimSpace(v[2]))
	if err != nil {
		return nt, fmt.Errorf("unknown account %q", v[2])
	}
	var catID *int64
	if name := strings.TrimSpace(v[3]); name != "" {
		c, err := m.store.CategoryByName(name)
		if err != nil {
			return nt, fmt.Errorf("unknown category %q", name)
		}
		catID = &c.ID
	}
	date, err := normalizeDate(v[4])
	if err != nil {
		return nt, err
	}
	dir := "out"
	if strings.EqualFold(strings.TrimSpace(v[5]), "in") {
		dir = "in"
	}
	return model.NewTransaction{
		AccountID: acc.ID, CategoryID: catID, Amount: amount, Direction: dir,
		Description: strings.TrimSpace(v[1]), Date: date, Notes: strings.TrimSpace(v[6]),
	}, nil
}

func (m *transactionsModel) newForm() *formModel {
	return newForm("New transaction", m.txSpecs(nil), func(v []string) (string, error) {
		nt, err := m.parseTx(v)
		if err != nil {
			return "", err
		}
		if _, err := m.store.AddTransaction(nt); err != nil {
			return "", err
		}
		return "Transaction added", nil
	})
}

func (m *transactionsModel) editForm() *formModel {
	t := m.txs[m.cursor]
	return newForm(fmt.Sprintf("Edit transaction #%d", t.ID), m.txSpecs(&t), func(v []string) (string, error) {
		nt, err := m.parseTx(v)
		if err != nil {
			return "", err
		}
		if err := m.store.UpdateTransaction(t.ID, nt); err != nil {
			return "", err
		}
		return "Transaction updated", nil
	})
}

func (m *transactionsModel) transferForm() *formModel {
	accounts := m.store.AccountNames()
	from := m.store.DefaultAccountName()
	to := ""
	for _, name := range accounts {
		if name != from {
			to = name
			break
		}
	}
	specs := []fieldSpec{
		{Label: "From account", Options: accounts, Value: from},
		{Label: "To account", Options: accounts, Value: to},
		{Label: "Amount", Placeholder: "500"},
		{Label: "Date", Value: time.Now().Format("2006-01-02")},
		{Label: "Notes"},
	}
	return newForm("Transfer between accounts", specs, func(v []string) (string, error) {
		amount, err := money.Parse(v[2])
		if err != nil {
			return "", err
		}
		date, err := normalizeDate(v[3])
		if err != nil {
			return "", err
		}
		fromAcc, err := m.store.AccountByName(strings.TrimSpace(v[0]))
		if err != nil {
			return "", fmt.Errorf("unknown account %q", v[0])
		}
		toAcc, err := m.store.AccountByName(strings.TrimSpace(v[1]))
		if err != nil {
			return "", fmt.Errorf("unknown account %q", v[1])
		}
		if _, err := m.store.AddTransfer(fromAcc.ID, toAcc.ID, amount, date, strings.TrimSpace(v[4])); err != nil {
			return "", err
		}
		return "Transfer recorded", nil
	})
}

func (m *transactionsModel) searchForm() *formModel {
	f := newForm("Search transactions", []fieldSpec{
		{Label: "Text", Value: m.search, Placeholder: "coffee (empty clears)"},
	}, nil)
	f.onApp = func(a *App) (string, error) {
		a.transactions.search = strings.TrimSpace(f.fields[0].value())
		a.transactions.cursor, a.transactions.offset = 0, 0
		a.transactions.refresh()
		return "Search: " + displayOr(a.transactions.search, "cleared"), nil
	}
	return f
}

func (m *transactionsModel) filterForm() *formModel {
	accounts := append([]string{optionAny}, m.store.AccountNames()...)
	categories := append([]string{optionAny}, m.store.CategoryNames()...)
	f := newForm("Filter transactions", []fieldSpec{
		{Label: "Account", Options: accounts, Value: m.accountName},
		{Label: "Category", Options: categories, Value: m.categoryName},
		{Label: "Direction", Options: []string{optionAny, "in", "out"}, Value: m.direction},
	}, nil)
	f.onApp = func(a *App) (string, error) {
		t := &a.transactions
		t.accountID, t.accountName = 0, ""
		if name := f.fields[0].value(); name != "" {
			acc, err := a.store.AccountByName(name)
			if err != nil {
				return "", err
			}
			t.accountID, t.accountName = acc.ID, acc.Name
		}
		t.categoryID, t.categoryName = 0, ""
		if name := f.fields[1].value(); name != "" {
			cat, err := a.store.CategoryByName(name)
			if err != nil {
				return "", err
			}
			t.categoryID, t.categoryName = cat.ID, cat.Name
		}
		t.direction = f.fields[2].value()
		t.cursor, t.offset = 0, 0
		t.refresh()
		return "Filter updated", nil
	}
	return f
}

func (m *transactionsModel) quickForm() *formModel {
	specs := []fieldSpec{
		{Label: "Entry", Placeholder: "12.50 coffee @Cash #Dining"},
	}
	return newForm("Quick add", specs, func(v []string) (string, error) {
		parts := strings.Fields(v[0])
		if len(parts) == 0 {
			return "", fmt.Errorf("type something like: 12.50 coffee @Cash #Dining")
		}
		amount, err := money.Parse(parts[0])
		if err != nil {
			return "", err
		}
		var accName, catName string
		var desc []string
		for _, p := range parts[1:] {
			switch {
			case strings.HasPrefix(p, "@"):
				accName = p[1:]
			case strings.HasPrefix(p, "#"):
				catName = p[1:]
			default:
				desc = append(desc, p)
			}
		}
		if accName == "" {
			accName = m.store.DefaultAccountName()
		}
		acc, err := m.store.AccountByName(accName)
		if err != nil {
			return "", fmt.Errorf("unknown account %q", accName)
		}
		var catID *int64
		if catName != "" {
			c, err := m.store.CategoryByName(catName)
			if err != nil {
				return "", fmt.Errorf("unknown category %q", catName)
			}
			catID = &c.ID
		}
		if _, err := m.store.AddTransaction(model.NewTransaction{
			AccountID: acc.ID, CategoryID: catID, Amount: amount, Direction: "out",
			Description: strings.Join(desc, " "), Date: time.Now().Format("2006-01-02"),
		}); err != nil {
			return "", err
		}
		return "Transaction added", nil
	})
}

func (m *transactionsModel) importForm() *formModel {
	specs := []fieldSpec{
		{Label: "CSV file", Placeholder: `C:\path\statement.csv`},
		{Label: "Account", Options: m.store.AccountNames(), Value: m.store.DefaultAccountName()},
		{Label: "Sign", Options: []string{"auto", "out", "in"}},
		{Label: "Invert direction", Options: []string{"no", "yes"}},
		{Label: "Dry run", Options: []string{"no", "yes"}},
	}
	return newForm("Import CSV statement", specs, func(v []string) (string, error) {
		path := strings.TrimSpace(v[0])
		if path == "" {
			return "", fmt.Errorf("file path is required")
		}
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer file.Close()
		acc, err := m.store.AccountByName(strings.TrimSpace(v[1]))
		if err != nil {
			return "", fmt.Errorf("unknown account %q", v[1])
		}
		res, err := csvio.Import(m.store, *acc, file, csvio.ImportOptions{
			AccountID: acc.ID, Sign: v[2], Invert: v[3] == "yes", DryRun: v[4] == "yes",
		})
		if err != nil {
			return "", err
		}
		msg := fmt.Sprintf("%d imported · %d duplicates · %d failed", res.Imported, res.Skipped, res.Failed)
		if len(res.Errors) > 0 {
			msg += " · " + res.Errors[0]
		}
		return msg, nil
	})
}

func (m *transactionsModel) deleteForm() *formModel {
	t := m.txs[m.cursor]
	title := fmt.Sprintf("Delete transaction #%d · %s · %s?",
		t.ID, t.Date, money.Signed(t.Amount, t.Direction, m.sym))
	if t.TransferGroup != "" {
		title += " Both sides of the transfer will be removed."
	}
	f := newConfirm(title, func() (string, error) {
		if err := m.store.DeleteTransaction(t.ID); err != nil {
			return "", err
		}
		return "Transaction deleted", nil
	})
	if t.TransferGroup == "" {
		f.undo = func() (string, error) {
			if _, err := m.store.AddTransaction(model.NewTransaction{
				AccountID: t.AccountID, CategoryID: t.CategoryID, BillID: t.BillID,
				Amount: t.Amount, Direction: t.Direction, Description: t.Description,
				Date: t.Date, Notes: t.Notes,
			}); err != nil {
				return "", err
			}
			return "Transaction restored", nil
		}
	}
	return f
}

func displayOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
