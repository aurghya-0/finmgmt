package server

import (
	"bytes"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/pdfreport"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
)

type webTemplates struct {
	dashboard    *template.Template
	transactions *template.Template
	reports      *template.Template
	friends      *template.Template
	login        *template.Template
}

func parseWebTemplates() (webTemplates, error) {
	var t webTemplates
	pages := []struct {
		dst  **template.Template
		name string
		body string
	}{
		{&t.dashboard, "dashboard", dashboardPage},
		{&t.transactions, "transactions", transactionsPage},
		{&t.reports, "reports", reportsPage},
		{&t.friends, "friends", friendsPage},
		{&t.login, "login", loginPage},
	}
	for _, p := range pages {
		parsed, err := template.New(p.name).Parse(layoutTemplate + p.body)
		if err != nil {
			return t, fmt.Errorf("parse %s template: %w", p.name, err)
		}
		*p.dst = parsed
	}
	return t, nil
}

type baseData struct {
	Page         string
	Title        string
	AuthEnabled  bool
	Theme        string
	NextPath     string
	Meta         syncapi.Status
	MetaUpdated  string
	MetaRevision string
	Currency     string
	Symbol       string
}

type accountRow struct {
	Name     string
	Kind     string
	Currency string
	Balance  string
	Excluded bool
}

type transactionRow struct {
	Date        string
	Description string
	Account     string
	Category    string
	Tags        []string
	Amount      string
	Inbound     bool
}

type budgetRow struct {
	Category  string
	Period    string
	Spent     string
	Available string
	Remaining string
	Width     int
	Over      bool
	Rollover  bool
}

type goalRow struct {
	Name      string
	Saved     string
	Target    string
	Remaining string
	Due       string
	Width     int
}

type billRow struct {
	Due      string
	Name     string
	Account  string
	Amount   string
	Overdue  bool
	Inbound  bool
	Category string
}

type categoryRow struct {
	Name  string
	Total string
	Width int
	Share string
}

type partnerRow struct {
	Name    string
	Balance string
	Status  string
	Owed    bool
	Settled bool
}

type dashboardData struct {
	baseData
	Month            string
	MonthLabel       string
	MonthError       string
	PrevMonth        string
	NextMonth        string
	NetWorth         string
	Assets           string
	Liabilities      string
	Income           string
	Expenses         string
	Net              string
	NetClass         string
	SavingsRate      int
	HasIncome        bool
	NetWorthChange   string
	NetWorthClass    string
	HasComposition   bool
	AssetPct         int
	LiabilityPct     int
	NetWorthChart    template.HTML
	NetWorthRange    string
	CashFlowChart    template.HTML
	HasCashFlow      bool
	CashFlowNet      string
	CashFlowClass    string
	CashFlowIncome   string
	CashFlowExpenses string
	Accounts         []accountRow
	Spending         []categoryRow
	Budgets          []budgetRow
	Goals            []goalRow
	Bills            []billRow
	Recent           []transactionRow
	Receivable       string
	Payable          string
	FriendsNet       string
	HasFriends       bool
}

type transactionsData struct {
	baseData
	Transactions []transactionRow
	Accounts     []filterAccount
	Query        string
	Month        string
	Direction    string
	SelectedAcct string
	FilterError  string
	ShowingNote  string
}

type filterAccount struct {
	ID       string
	Name     string
	Selected bool
}

type reportMonthRow struct {
	Month    string
	Label    string
	Income   string
	Expenses string
	Net      string
	NetClass string
	Savings  string
}

type reportsData struct {
	baseData
	Year        string
	PrevYear    string
	NextYear    string
	Error       string
	Income      string
	Expenses    string
	Net         string
	NetClass    string
	SavingsRate int
	HasIncome   bool
	NetWorth    string
	Assets      string
	Liabilities string
	Months      []reportMonthRow
	Spending    []categoryRow
	IncomeCats  []categoryRow
}

type friendsData struct {
	baseData
	People     []partnerRow
	Receivable string
	Payable    string
	Net        string
	NetClass   string
}

type loginData struct {
	Page        string
	Title       string
	Error       string
	Next        string
	AuthEnabled bool
	Theme       string
	Meta        syncapi.Status
}

const themeCookie = "finmgmt_theme"

func themeFromRequest(r *http.Request) string {
	if c, err := r.Cookie(themeCookie); err == nil {
		switch c.Value {
		case "auto", "light", "dark":
			return c.Value
		}
	}
	return "auto"
}

func (s *Server) base(r *http.Request, page, title, nextPath string) baseData {
	status := s.Status()
	return baseData{
		Page:         page,
		Title:        title,
		AuthEnabled:  s.authEnabled(),
		Theme:        themeFromRequest(r),
		NextPath:     nextPath,
		Meta:         status,
		MetaUpdated:  formatServerTime(status),
		MetaRevision: formatRevision(status),
	}
}

func formatServerTime(status syncapi.Status) string {
	if status.Revision == 0 || status.UpdatedAt == "" {
		return "awaiting first sync"
	}
	if t, err := time.Parse(time.RFC3339, status.UpdatedAt); err == nil {
		return t.UTC().Format("2006-01-02 15:04 UTC")
	}
	return status.UpdatedAt
}

func formatRevision(status syncapi.Status) string {
	if status.Revision == 0 {
		return "not synced yet"
	}
	dev := status.Device
	if dev == "" {
		dev = "unknown device"
	}
	return fmt.Sprintf("revision %d · %s", status.Revision, dev)
}

func renderPage(w http.ResponseWriter, status int, tmpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func rowForTransaction(date, desc, account, category string, tags []string, amount int64, direction, symbol string) transactionRow {
	amt := money.Format(amount, symbol)
	if direction == "in" {
		amt = "+" + amt
	} else {
		amt = "-" + amt
	}
	return transactionRow{
		Date: date, Description: desc, Account: account, Category: category,
		Tags: tags, Amount: amt, Inbound: direction == "in",
	}
}

func parseMonthValue(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	t, err := time.Parse("2006-01", raw)
	if err != nil {
		return "", fmt.Errorf("invalid month %q (use YYYY-MM)", raw)
	}
	return t.Format("2006-01"), nil
}

func parseYearValue(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) != 4 {
		return "", fmt.Errorf("invalid year %q (use YYYY)", raw)
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1900 || n > 9999 {
		return "", fmt.Errorf("invalid year %q (use YYYY)", raw)
	}
	return raw, nil
}

func monthEndDate(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func monthOnlyLabel(month string) string {
	if t, err := time.Parse("2006-01", month); err == nil {
		return t.Format("January")
	}
	return month
}

func signedMoney(cents int64, sym string) string {
	if cents > 0 {
		return "+" + money.Format(cents, sym)
	}
	return money.Format(cents, sym)
}

func buildCategoryRows(items []model.CategoryTotal, total int64, sym string, limit int) []categoryRow {
	var max int64
	for _, it := range items {
		if it.Total > max {
			max = it.Total
		}
	}
	var rows []categoryRow
	for i, it := range items {
		if limit > 0 && i == limit {
			break
		}
		width := 0
		if max > 0 {
			width = int(float64(it.Total) / float64(max) * 100)
			if width < 2 {
				width = 2
			}
		}
		share := 0
		if total > 0 {
			share = int(float64(it.Total) / float64(total) * 100)
		}
		rows = append(rows, categoryRow{
			Name: it.Category, Total: money.Format(it.Total, sym), Width: width,
			Share: fmt.Sprintf("%d%%", share),
		})
	}
	return rows
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	status := s.Status()
	now := time.Now()
	month := now.Format("2006-01")
	monthErr := ""
	if raw := strings.TrimSpace(r.URL.Query().Get("month")); raw != "" {
		if parsed, err := parseMonthValue(raw); err != nil {
			monthErr = "Invalid month; showing " + now.Format("January 2006") + "."
		} else {
			month = parsed
		}
	}
	monthTime, _ := time.Parse("2006-01", month)
	data := dashboardData{
		baseData:   s.base(r, "dashboard", "Overview", r.URL.RequestURI()),
		Month:      month,
		MonthLabel: monthTime.Format("January 2006"),
		MonthError: monthErr,
		PrevMonth:  monthTime.AddDate(0, -1, 0).Format("2006-01"),
		NextMonth:  monthTime.AddDate(0, 1, 0).Format("2006-01"),
	}
	err := s.queryStore(func(st *store.Store) error {
		display := st.DisplayCurrency()
		sym := money.Symbol(display)
		data.Currency = display
		data.Symbol = sym
		data.Meta = status
		data.MetaUpdated = formatServerTime(status)
		data.MetaRevision = formatRevision(status)

		assets, liabilities, err := st.NetWorthTotalsAt(monthEndDate(month))
		if err != nil {
			return err
		}
		data.Assets = money.Format(assets, sym)
		data.Liabilities = money.Format(liabilities, sym)
		currentWorth := assets - liabilities
		data.NetWorth = money.Format(currentWorth, sym)

		if total := assets + liabilities; total > 0 {
			data.HasComposition = true
			assetPct := int(math.Round(float64(assets) / float64(total) * 100))
			liabilityPct := 100 - assetPct
			if assets > 0 && assetPct == 0 {
				assetPct = 1
				liabilityPct = 99
			}
			if liabilities > 0 && liabilityPct == 0 {
				liabilityPct = 1
				assetPct = 99
			}
			data.AssetPct = assetPct
			data.LiabilityPct = liabilityPct
		}

		worthHistory, err := st.NetWorthHistory(month, 12)
		if err != nil {
			return err
		}
		data.NetWorthChart = renderNetWorthChart(worthHistory, sym, data.MonthLabel)
		data.NetWorthRange = netWorthRangeLabel(12, data.MonthLabel)
		data.NetWorthClass = "muted"
		if len(worthHistory) >= 2 {
			delta := currentWorth - worthHistory[len(worthHistory)-2].Worth
			switch {
			case delta > 0:
				data.NetWorthChange = "+" + money.Format(delta, sym) + " vs last month"
				data.NetWorthClass = "pos"
			case delta < 0:
				data.NetWorthChange = money.Format(delta, sym) + " vs last month"
				data.NetWorthClass = "neg"
			default:
				data.NetWorthChange = "No change vs last month"
			}
		}

		flow, err := st.MonthlyTotals(6, month)
		if err != nil {
			return err
		}
		data.CashFlowChart = renderCashFlowChart(flow, sym)
		var flowIn, flowOut int64
		for _, m := range flow {
			flowIn += m.Income
			flowOut += m.Expense
		}
		if flowIn > 0 || flowOut > 0 {
			data.HasCashFlow = true
			flowNet := flowIn - flowOut
			data.CashFlowNet = money.Format(flowNet, sym)
			data.CashFlowClass = "muted"
			if flowNet > 0 {
				data.CashFlowNet = "+" + data.CashFlowNet
				data.CashFlowClass = "pos"
			} else if flowNet < 0 {
				data.CashFlowClass = "neg"
			}
			data.CashFlowIncome = money.Format(flowIn, sym)
			data.CashFlowExpenses = money.Format(flowOut, sym)
		}

		summary, err := st.MonthSummary(month)
		if err != nil {
			return err
		}
		data.Income = money.Format(summary.Income, sym)
		data.Expenses = money.Format(summary.Expense, sym)
		net := summary.Net()
		data.Net = money.Format(net, sym)
		if net > 0 {
			data.Net = "+" + data.Net
			data.NetClass = "pos"
		} else if net < 0 {
			data.NetClass = "neg"
		}
		if summary.Income > 0 {
			data.HasIncome = true
			data.SavingsRate = int(float64(net) / float64(summary.Income) * 100)
		}

		accounts, err := st.AccountBalances()
		if err != nil {
			return err
		}
		for _, a := range accounts {
			accSym := sym
			if a.Currency != "" {
				accSym = money.Symbol(a.Currency)
			}
			data.Accounts = append(data.Accounts, accountRow{
				Name: a.Name, Kind: a.Kind, Currency: a.Currency,
				Balance: money.Format(a.Balance, accSym), Excluded: !a.IncludeInNetWorth,
			})
		}

		spending, err := st.CategoryBreakdown(month, "out")
		if err != nil {
			return err
		}
		data.Spending = buildCategoryRows(spending, summary.Expense, sym, 6)

		budgets, err := st.Budgets(month)
		if err != nil {
			return err
		}
		for _, b := range budgets {
			width := 0
			if b.Available() > 0 {
				width = int(float64(b.Spent) / float64(b.Available()) * 100)
				if width > 100 {
					width = 100
				}
			}
			data.Budgets = append(data.Budgets, budgetRow{
				Category: b.Category, Period: b.Period,
				Spent: money.Format(b.Spent, sym), Available: money.Format(b.Available(), sym),
				Remaining: money.Format(b.Remaining(), sym), Width: width,
				Over: b.Spent > b.Available(), Rollover: b.Rollover,
			})
		}

		goals, err := st.Goals()
		if err != nil {
			return err
		}
		for _, g := range goals {
			width := 0
			if g.Target > 0 {
				width = int(float64(g.Saved) / float64(g.Target) * 100)
				if width > 100 {
					width = 100
				}
			}
			data.Goals = append(data.Goals, goalRow{
				Name: g.Name, Saved: money.Format(g.Saved, sym), Target: money.Format(g.Target, sym),
				Remaining: money.Format(g.Remaining(), sym), Due: g.DueDate, Width: width,
			})
		}

		bills, err := st.UpcomingBills(now.Format("2006-01-02"), 14)
		if err != nil {
			return err
		}
		for _, b := range bills {
			amount := money.Format(b.Amount, sym)
			if b.Direction == "in" {
				amount = "+" + amount
			} else {
				amount = "-" + amount
			}
			data.Bills = append(data.Bills, billRow{
				Due: b.NextDue, Name: b.Name, Account: b.AccountName, Amount: amount,
				Overdue: b.NextDue < now.Format("2006-01-02"), Inbound: b.Direction == "in",
				Category: b.CategoryName,
			})
		}

		friends, err := st.FriendBalances()
		if err != nil {
			return err
		}
		data.HasFriends = len(friends.People) > 0
		data.Receivable = money.Format(friends.Receivable, sym)
		data.Payable = money.Format(friends.Payable, sym)
		data.FriendsNet = money.Format(friends.Net(), sym)

		recent, err := st.Transactions(store.TransactionFilter{Limit: 5})
		if err != nil {
			return err
		}
		for _, tx := range recent {
			txSym := sym
			if tx.Currency != "" {
				txSym = money.Symbol(tx.Currency)
			}
			desc := tx.Description
			if desc == "" {
				desc = "(no description)"
			}
			data.Recent = append(data.Recent, rowForTransaction(
				tx.Date, desc, tx.AccountName, tx.CategoryName, tx.Tags, tx.Amount, tx.Direction, txSym,
			))
		}
		return nil
	})
	if err != nil {
		s.logger.Printf("web dashboard: %v", err)
		http.Error(w, "could not load dashboard", http.StatusInternalServerError)
		return
	}
	renderPage(w, http.StatusOK, s.webTemplate.dashboard, data)
}

func (s *Server) handleReports(w http.ResponseWriter, r *http.Request) {
	status := s.Status()
	now := time.Now()
	year := now.Format("2006")
	reportErr := ""
	if raw := strings.TrimSpace(r.URL.Query().Get("year")); raw != "" {
		if parsed, err := parseYearValue(raw); err != nil {
			reportErr = "Invalid year; showing " + year + "."
		} else {
			year = parsed
		}
	}
	yearNum, _ := strconv.Atoi(year)
	data := reportsData{
		baseData: s.base(r, "reports", "Yearly reports", r.URL.RequestURI()),
		Year:     year,
		PrevYear: strconv.Itoa(yearNum - 1),
		NextYear: strconv.Itoa(yearNum + 1),
		Error:    reportErr,
	}
	err := s.queryStore(func(st *store.Store) error {
		display := st.DisplayCurrency()
		sym := money.Symbol(display)
		data.Currency = display
		data.Symbol = sym
		data.Meta = status
		data.MetaUpdated = formatServerTime(status)
		data.MetaRevision = formatRevision(status)

		months, err := st.MonthlyTotals(12, year+"-12")
		if err != nil {
			return err
		}
		var total model.MonthSummary
		for _, m := range months {
			total.Income += m.Income
			total.Expense += m.Expense
			net := m.Net()
			row := reportMonthRow{
				Month: m.Month, Label: monthOnlyLabel(m.Month),
				Income: money.Format(m.Income, sym), Expenses: money.Format(m.Expense, sym),
				Net: signedMoney(net, sym), Savings: "-",
			}
			if net > 0 {
				row.NetClass = "pos"
			} else if net < 0 {
				row.NetClass = "neg"
			}
			if m.Income > 0 {
				row.Savings = fmt.Sprintf("%d%%", int(float64(net)/float64(m.Income)*100))
			}
			data.Months = append(data.Months, row)
		}
		data.Income = money.Format(total.Income, sym)
		data.Expenses = money.Format(total.Expense, sym)
		data.HasIncome = total.Income > 0
		net := total.Net()
		data.Net = signedMoney(net, sym)
		if net > 0 {
			data.NetClass = "pos"
		} else if net < 0 {
			data.NetClass = "neg"
		}
		if total.Income > 0 {
			data.SavingsRate = int(float64(net) / float64(total.Income) * 100)
		}

		assets, liabilities, err := st.NetWorthTotalsAt(year + "-12-31")
		if err != nil {
			return err
		}
		data.Assets = money.Format(assets, sym)
		data.Liabilities = money.Format(liabilities, sym)
		data.NetWorth = money.Format(assets-liabilities, sym)

		spending, err := st.CategoryBreakdownYear(year, "out")
		if err != nil {
			return err
		}
		data.Spending = buildCategoryRows(spending, total.Expense, sym, 0)
		income, err := st.CategoryBreakdownYear(year, "in")
		if err != nil {
			return err
		}
		data.IncomeCats = buildCategoryRows(income, total.Income, sym, 0)
		return nil
	})
	if err != nil {
		s.logger.Printf("web reports: %v", err)
		http.Error(w, "could not load reports", http.StatusInternalServerError)
		return
	}
	renderPage(w, http.StatusOK, s.webTemplate.reports, data)
}

func writeReportPDF(w http.ResponseWriter, filename string, data []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleMonthlyReportPDF(w http.ResponseWriter, r *http.Request) {
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	parsed, err := parseMonthValue(month)
	if err != nil {
		http.Error(w, "invalid month (use YYYY-MM)", http.StatusBadRequest)
		return
	}
	var data []byte
	err = s.queryStore(func(st *store.Store) error {
		rep, err := pdfreport.Build(st, parsed, time.Now())
		if err != nil {
			return err
		}
		data, err = pdfreport.Render(rep)
		return err
	})
	if err != nil {
		s.logger.Printf("web monthly report PDF: %v", err)
		http.Error(w, "could not build report", http.StatusInternalServerError)
		return
	}
	writeReportPDF(w, "finmgmt-"+parsed+".pdf", data)
}

func (s *Server) handleYearlyReportPDF(w http.ResponseWriter, r *http.Request) {
	year := strings.TrimSpace(r.URL.Query().Get("year"))
	if year == "" {
		year = time.Now().Format("2006")
	}
	parsed, err := parseYearValue(year)
	if err != nil {
		http.Error(w, "invalid year (use YYYY)", http.StatusBadRequest)
		return
	}
	var data []byte
	err = s.queryStore(func(st *store.Store) error {
		rep, err := pdfreport.BuildYear(st, parsed, time.Now())
		if err != nil {
			return err
		}
		data, err = pdfreport.Render(rep)
		return err
	})
	if err != nil {
		s.logger.Printf("web yearly report PDF: %v", err)
		http.Error(w, "could not build report", http.StatusInternalServerError)
		return
	}
	writeReportPDF(w, "finmgmt-"+parsed+".pdf", data)
}

func (s *Server) handleTransactions(w http.ResponseWriter, r *http.Request) {
	status := s.Status()
	q := r.URL.Query()
	month := strings.TrimSpace(q.Get("month"))
	accountSel := strings.TrimSpace(q.Get("account"))
	direction := strings.TrimSpace(q.Get("direction"))
	search := strings.TrimSpace(q.Get("q"))
	if direction != "in" && direction != "out" {
		direction = ""
	}
	data := transactionsData{
		baseData: s.base(r, "transactions", "Transactions", r.URL.RequestURI()),
		Query:    search, Month: month, Direction: direction, SelectedAcct: accountSel,
	}
	if month != "" {
		if _, err := time.Parse("2006-01", month); err != nil {
			data.FilterError = "Invalid month filter; showing all months."
			month = ""
		}
	}
	err := s.queryStore(func(st *store.Store) error {
		display := st.DisplayCurrency()
		sym := money.Symbol(display)
		data.Currency = display
		data.Symbol = sym
		data.Meta = status
		data.MetaUpdated = formatServerTime(status)
		data.MetaRevision = formatRevision(status)

		accounts, err := st.Accounts()
		if err != nil {
			return err
		}
		var accountID int64
		for _, a := range accounts {
			id := strconv.FormatInt(a.ID, 10)
			selected := accountSel == id
			if selected {
				accountID = a.ID
			}
			data.Accounts = append(data.Accounts, filterAccount{ID: id, Name: a.Name, Selected: selected})
		}
		txs, err := st.Transactions(store.TransactionFilter{
			Month: month, AccountID: accountID, Direction: direction, Search: search,
			Limit: 200, Sort: "date",
		})
		if err != nil {
			return err
		}
		for _, tx := range txs {
			txSym := sym
			if tx.Currency != "" {
				txSym = money.Symbol(tx.Currency)
			}
			desc := tx.Description
			if desc == "" {
				desc = "(no description)"
			}
			category := tx.CategoryName
			if len(tx.Splits) > 0 {
				category = "Split"
			}
			data.Transactions = append(data.Transactions, rowForTransaction(
				tx.Date, desc, tx.AccountName, category, tx.Tags, tx.Amount, tx.Direction, txSym,
			))
		}
		if len(txs) == 200 {
			data.ShowingNote = "Showing the latest 200 matching transactions."
		}
		return nil
	})
	if err != nil {
		s.logger.Printf("web transactions: %v", err)
		http.Error(w, "could not load transactions", http.StatusInternalServerError)
		return
	}
	renderPage(w, http.StatusOK, s.webTemplate.transactions, data)
}

func (s *Server) handleFriends(w http.ResponseWriter, r *http.Request) {
	status := s.Status()
	data := friendsData{baseData: s.base(r, "friends", "Friends & splits", "/friends")}
	err := s.queryStore(func(st *store.Store) error {
		display := st.DisplayCurrency()
		sym := money.Symbol(display)
		data.Currency = display
		data.Symbol = sym
		data.Meta = status
		data.MetaUpdated = formatServerTime(status)
		data.MetaRevision = formatRevision(status)

		summary, err := st.FriendBalances()
		if err != nil {
			return err
		}
		data.Receivable = money.Format(summary.Receivable, sym)
		data.Payable = money.Format(summary.Payable, sym)
		data.Net = money.Format(summary.Net(), sym)
		if summary.Net() > 0 {
			data.NetClass = "pos"
		} else if summary.Net() < 0 {
			data.NetClass = "neg"
		}
		for _, p := range summary.People {
			row := partnerRow{Name: p.Name, Balance: money.Format(p.Balance, sym), Settled: p.Balance == 0}
			switch {
			case p.Balance > 0:
				row.Status = "owes you"
				row.Owed = true
				row.Balance = "+" + row.Balance
			case p.Balance < 0:
				row.Status = "you owe"
				row.Balance = money.Format(-p.Balance, sym)
			default:
				row.Status = "settled up"
				row.Balance = money.Format(0, sym)
			}
			data.People = append(data.People, row)
		}
		return nil
	})
	if err != nil {
		s.logger.Printf("web friends: %v", err)
		http.Error(w, "could not load friends", http.StatusInternalServerError)
		return
	}
	renderPage(w, http.StatusOK, s.webTemplate.friends, data)
}

func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	if !s.authEnabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	renderPage(w, http.StatusOK, s.webTemplate.login, loginData{
		Page: "login", Title: "Sign in", AuthEnabled: true,
		Theme: themeFromRequest(r),
		Next:  safeNext(r.URL.Query().Get("next")),
	})
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if !s.authEnabled() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid login form", http.StatusBadRequest)
		return
	}
	next := safeNext(r.FormValue("next"))
	token := strings.TrimSpace(r.FormValue("token"))
	if !s.tokenMatches(token) {
		renderPage(w, http.StatusUnauthorized, s.webTemplate.login, loginData{
			Page: "login", Title: "Sign in", AuthEnabled: true,
			Theme: themeFromRequest(r),
			Error: "That token is not valid.", Next: next,
		})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: s.cfg.Token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
		MaxAge: 30 * 24 * 60 * 60,
	})
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r), MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// handleTheme stores the Auto/Light/Dark appearance preference and returns
// to the page the switch was submitted from.
func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid theme request", http.StatusBadRequest)
		return
	}
	theme := strings.TrimSpace(r.FormValue("theme"))
	switch theme {
	case "auto", "light", "dark":
	default:
		http.Error(w, "theme must be auto, light or dark", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: themeCookie, Value: theme, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
		MaxAge: 365 * 24 * 60 * 60,
	})
	http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
}
