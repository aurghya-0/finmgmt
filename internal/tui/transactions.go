package tui

import (
	"fmt"
	"os"
	"strings"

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
	tags         []string
	sortBy       string
}

func newTransactions(s *store.Store) transactionsModel {
	m := transactionsModel{store: s, month: clock().Format("2006-01")}
	m.refresh()
	return m
}

func (m *transactionsModel) filter() store.TransactionFilter {
	return store.TransactionFilter{
		Month: m.month, AccountID: m.accountID, CategoryID: m.categoryID,
		Direction: m.direction, Search: m.search, Tags: m.tags, Sort: m.sortBy,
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
	if len(m.tags) > 0 {
		parts = append(parts, "!"+strings.Join(m.tags, ","))
	}
	if m.sortBy != "" {
		parts = append(parts, "sort:"+m.sortBy)
	}
	return strings.Join(parts, "  ")
}

func (m *transactionsModel) update(msg tea.KeyMsg, h int) updateResult {
	rows := h - listChrome
	if m.chips() != "" {
		rows--
	}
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
	case "S":
		if len(m.txs) == 0 {
			return updateResult{status: "No transactions to split", isErr: true}
		}
		tx := m.txs[m.cursor]
		switch {
		case tx.TransferGroup != "":
			return updateResult{status: "Transfers cannot be split among friends", isErr: true}
		case tx.Direction != "out":
			return updateResult{status: "Only outgoing transactions can be split", isErr: true}
		case tx.Currency != "" && tx.Currency != m.store.DisplayCurrency():
			return updateResult{status: fmt.Sprintf("Splitting requires an account in %s", m.store.DisplayCurrency()), isErr: true}
		}
		if se, err := m.store.SharedExpenseByTransactionID(tx.ID); err == nil {
			return updateResult{status: fmt.Sprintf("Transaction #%d is already split (#%d)", tx.ID, se.ID), isErr: true}
		}
		return updateResult{form: newSplitFormForTx(m.store, tx, "")}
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
	case "F":
		return updateResult{form: m.saveFilterForm()}
	case "x":
		m.search, m.accountID, m.accountName = "", 0, ""
		m.categoryID, m.categoryName, m.direction = 0, "", ""
		m.tags = nil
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
			m.month = clock().Format("2006-01")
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
		amtSym := m.sym
		if t.Currency != "" {
			amtSym = money.Symbol(t.Currency)
		}
		amt := money.Signed(t.Amount, t.Direction, amtSym)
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
		{Label: "Amount", Placeholder: "12.50 (expressions ok: 12+4.50)", Validate: positiveAmount},
		{Label: "Description", Placeholder: "Coffee"},
		{Label: "Account", Options: accounts},
		{Label: "Category", Options: categories},
		{Label: "Date", Value: clock().Format("2006-01-02"), Validate: dateField},
		{Label: "Type", Options: []string{"out", "in"}},
		{Label: "Notes"},
		{Label: "Split", Placeholder: "Groceries:30, Dining:15 (optional; replaces category)"},
		{Label: "Tags", Placeholder: "work, trip (comma separated)"},
	}
	if t != nil {
		specs[0].Value = amountString(t.Amount)
		specs[1].Value = t.Description
		specs[2].Value = t.AccountName
		specs[3].Value = t.CategoryName
		specs[4].Value = t.Date
		specs[5].Value = t.Direction
		specs[6].Value = t.Notes
		specs[8].Value = strings.Join(t.Tags, ", ")
		if len(t.Splits) > 0 {
			specs[3].Value = ""
			specs[7].Value = formatSplitSpec(t.Splits)
		}
	} else {
		specs[2].Value = m.store.DefaultAccountName()
	}
	return specs
}

// splitTagList parses a comma-separated tag field.
func splitTagList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// formatSplitSpec renders split legs back into "Category:Amount, ..." for the
// edit form.
func formatSplitSpec(splits []model.Split) string {
	parts := make([]string, len(splits))
	for i, sp := range splits {
		name := sp.CategoryName
		if name == "" {
			name = "?"
		}
		parts[i] = name + ":" + amountString(sp.Amount)
	}
	return strings.Join(parts, ", ")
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
	var splits []model.Split
	if spec := strings.TrimSpace(v[7]); spec != "" {
		if catID != nil {
			return nt, fmt.Errorf("choose either a category or split legs, not both")
		}
		splits, err = m.store.ParseSplitSpec(spec)
		if err != nil {
			return nt, err
		}
	}
	return model.NewTransaction{
		AccountID: acc.ID, CategoryID: catID, Amount: amount, Direction: dir,
		Description: strings.TrimSpace(v[1]), Date: date, Notes: strings.TrimSpace(v[6]),
		Splits: splits, Tags: splitTagList(v[8]),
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
	old := model.NewTransaction{
		AccountID: t.AccountID, CategoryID: t.CategoryID, Amount: t.Amount,
		Direction: t.Direction, Description: t.Description, Date: t.Date, Notes: t.Notes,
		Splits: t.Splits, Tags: t.Tags,
	}
	f := newForm(fmt.Sprintf("Edit transaction #%d", t.ID), m.txSpecs(&t), func(v []string) (string, error) {
		nt, err := m.parseTx(v)
		if err != nil {
			return "", err
		}
		if err := m.store.UpdateTransaction(t.ID, nt); err != nil {
			return "", err
		}
		return "Transaction updated", nil
	})
	f.undo = func() (string, error) {
		if err := m.store.UpdateTransaction(t.ID, old); err != nil {
			return "", err
		}
		return "Transaction restored", nil
	}
	return f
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
		{Label: "Amount", Placeholder: "500", Validate: positiveAmount},
		{Label: "Date", Value: clock().Format("2006-01-02"), Validate: dateField},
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
	tagOpts := append([]string{optionAny}, m.store.TagNames()...)
	savedOpts := []string{optionNone}
	if saved, err := m.store.SavedFilters(); err == nil {
		for _, sf := range saved {
			savedOpts = append(savedOpts, sf.Name)
		}
	}
	tagValue := ""
	if len(m.tags) == 1 {
		tagValue = m.tags[0]
	}
	f := newForm("Filter transactions", []fieldSpec{
		{Label: "Account", Options: accounts, Value: m.accountName},
		{Label: "Category", Options: categories, Value: m.categoryName},
		{Label: "Direction", Options: []string{optionAny, "in", "out"}, Value: m.direction},
		{Label: "Tag", Options: tagOpts, Value: tagValue},
		{Label: "Saved filter", Options: savedOpts, Value: ""},
	}, nil)
	f.onApp = func(a *App) (string, error) {
		t := &a.transactions
		if savedName := strings.TrimSpace(f.fields[4].value()); savedName != "" {
			sf, err := a.store.SavedFilterByName(savedName)
			if err != nil {
				return "", err
			}
			tf, err := a.store.ResolveFilter(sf.Spec)
			if err != nil {
				return "", err
			}
			t.month = sf.Spec.Month
			t.search = sf.Spec.Search
			t.accountID, t.accountName = tf.AccountID, sf.Spec.Account
			t.categoryID, t.categoryName = tf.CategoryID, sf.Spec.Category
			t.direction = tf.Direction
			t.tags = append([]string(nil), tf.Tags...)
			t.sortBy = sf.Spec.Sort
			t.cursor, t.offset = 0, 0
			t.refresh()
			return "Filter applied: " + sf.Name, nil
		}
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
		t.tags = nil
		if name := f.fields[3].value(); name != "" {
			t.tags = []string{name}
		}
		t.cursor, t.offset = 0, 0
		t.refresh()
		return "Filter updated", nil
	}
	return f
}

// saveFilterForm saves the current transaction filters under a name.
func (m *transactionsModel) saveFilterForm() *formModel {
	return newForm("Save current filter", []fieldSpec{
		{Label: "Name", Placeholder: "e.g. Coffee in January"},
	}, func(v []string) (string, error) {
		name := strings.TrimSpace(v[0])
		if name == "" {
			return "", fmt.Errorf("name is required")
		}
		spec := store.FilterSpec{
			Month: m.month, Account: m.accountName, Category: m.categoryName,
			Direction: m.direction, Search: m.search,
			Tags: append([]string(nil), m.tags...), Sort: m.sortBy,
		}
		if spec.IsEmpty() {
			return "", fmt.Errorf("no active filter to save")
		}
		if _, err := m.store.SaveFilter(name, spec); err != nil {
			return "", err
		}
		return fmt.Sprintf("Filter saved as %q", name), nil
	})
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
		var tags, desc []string
		for _, p := range parts[1:] {
			switch {
			case strings.HasPrefix(p, "@"):
				accName = p[1:]
			case strings.HasPrefix(p, "#"):
				catName = p[1:]
			case strings.HasPrefix(p, "!"):
				if tag := strings.TrimSpace(p[1:]); tag != "" {
					tags = append(tags, tag)
				}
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
			Description: strings.Join(desc, " "), Date: clock().Format("2006-01-02"),
			Tags: tags,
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
	sharedSplit, _ := m.store.SharedExpenseByTransactionID(t.ID)
	title := fmt.Sprintf("Delete transaction #%d · %s · %s?",
		t.ID, t.Date, money.Signed(t.Amount, t.Direction, m.sym))
	if t.TransferGroup != "" {
		title += " Both sides of the transfer will be removed."
	}
	if sharedSplit != nil {
		title += " Its friend split will also be removed."
	}
	f := newConfirm(title, func() (string, error) {
		if err := m.store.DeleteTransaction(t.ID); err != nil {
			return "", err
		}
		return "Transaction deleted", nil
	})
	if t.TransferGroup == "" {
		f.undo = func() (string, error) {
			newID, err := m.store.AddTransaction(model.NewTransaction{
				AccountID: t.AccountID, CategoryID: t.CategoryID, BillID: t.BillID,
				Amount: t.Amount, Direction: t.Direction, Description: t.Description,
				Date: t.Date, Notes: t.Notes, Splits: t.Splits, Tags: t.Tags,
			})
			if err != nil {
				return "", err
			}
			if sharedSplit != nil {
				restored := *sharedSplit
				restored.TransactionID = newID
				if _, err := m.store.RestoreSharedExpense(restored); err != nil {
					return "", err
				}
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
