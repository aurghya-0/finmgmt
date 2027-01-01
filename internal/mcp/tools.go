package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/money"
	"github.com/aurghya-0/finmgmt/internal/store"
)

// flexString accepts either a JSON string or a JSON number.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*f = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&num); err != nil {
		return errors.New("expected a string or number")
	}
	*f = flexString(num.String())
	return nil
}

// flexInt64 accepts a JSON integer or a numeric string.
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(b []byte) error {
	var s flexString
	if err := s.UnmarshalJSON(b); err != nil {
		return err
	}
	text := strings.TrimSpace(string(s))
	if text == "" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return fmt.Errorf("expected an integer, got %q", text)
	}
	*f = flexInt64(n)
	return nil
}

// flexStrings accepts a comma-separated string or an array of strings.
type flexStrings []string

func (f *flexStrings) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*f = nil
		return nil
	}
	if b[0] == '[' {
		var arr []string
		if err := json.Unmarshal(b, &arr); err != nil {
			return errors.New("expected an array of strings")
		}
		*f = arr
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("expected a string or array of strings")
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	*f = out
	return nil
}

func decodeArgs(raw json.RawMessage, v any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

func major(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	s := fmt.Sprintf("%d.%02d", cents/100, cents%100)
	if neg {
		return "-" + s
	}
	return s
}

func percent(part, whole int64) float64 {
	if whole <= 0 {
		return 0
	}
	return math.Round(float64(part)/float64(whole)*1000) / 10
}

func today() string { return time.Now().Format("2006-01-02") }

func currentMonth() string { return time.Now().Format("2006-01") }

func normalizeMonth(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return currentMonth(), nil
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.Format("2006-01"), nil
		}
	}
	if len(s) >= 7 {
		if t, err := time.Parse("2006-01", s[:7]); err == nil {
			return t.Format("2006-01"), nil
		}
	}
	return "", fmt.Errorf("invalid month %q (use YYYY-MM)", raw)
}

func normalizeDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return today(), nil
	}
	s = s[:min(len(s), 10)]
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", fmt.Errorf("invalid date %q (use YYYY-MM-DD)", raw)
	}
	return t.Format("2006-01-02"), nil
}

func monthEnd(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

func resolveAccount(s *store.Store, ref string) (*model.Account, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errors.New("account is required")
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		accounts, err := s.Accounts()
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			if a.ID == id {
				return &a, nil
			}
		}
		return nil, fmt.Errorf("no account with id %d", id)
	}
	acc, err := s.AccountByName(ref)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no account named %q", ref)
	}
	return acc, err
}

func resolveCategory(s *store.Store, ref string) (*model.Category, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errors.New("category is required")
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		cats, err := s.Categories()
		if err != nil {
			return nil, err
		}
		for _, c := range cats {
			if c.ID == id {
				return &c, nil
			}
		}
		return nil, fmt.Errorf("no category with id %d", id)
	}
	cat, err := s.CategoryByName(ref)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no category named %q", ref)
	}
	return cat, err
}

func cleanTags(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range in {
		for _, part := range strings.Split(raw, ",") {
			tag := strings.TrimSpace(part)
			if tag == "" {
				continue
			}
			key := strings.ToLower(tag)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, tag)
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func accountView(a model.AccountBalance) map[string]any {
	return map[string]any{
		"id":                  a.ID,
		"name":                a.Name,
		"kind":                a.Kind,
		"currency":            a.Currency,
		"balance":             major(a.Balance),
		"include_in_networth": a.IncludeInNetWorth,
		"archived":            a.Archived,
	}
}

func transactionView(t model.Transaction) map[string]any {
	tags := t.Tags
	if tags == nil {
		tags = []string{}
	}
	v := map[string]any{
		"id":          t.ID,
		"uuid":        t.UUID,
		"date":        t.Date,
		"description": t.Description,
		"notes":       t.Notes,
		"account":     t.AccountName,
		"account_id":  t.AccountID,
		"category":    t.CategoryName,
		"amount":      major(t.Amount),
		"direction":   t.Direction,
		"currency":    t.Currency,
		"transfer":    t.TransferGroup != "",
		"tags":        tags,
	}
	if t.CategoryID != nil {
		v["category_id"] = *t.CategoryID
	}
	if t.BillID != nil {
		v["bill_id"] = *t.BillID
	}
	if len(t.Splits) > 0 {
		splits := make([]map[string]any, 0, len(t.Splits))
		for _, sp := range t.Splits {
			splits = append(splits, map[string]any{
				"category": sp.CategoryName, "amount": major(sp.Amount), "note": sp.Note,
			})
		}
		v["category_splits"] = splits
	}
	return v
}

func goalView(g model.Goal) map[string]any {
	return map[string]any{
		"id":           g.ID,
		"uuid":         g.UUID,
		"name":         g.Name,
		"target":       major(g.Target),
		"saved":        major(g.Saved),
		"remaining":    major(g.Remaining()),
		"due_date":     g.DueDate,
		"notes":        g.Notes,
		"progress_pct": percent(g.Saved, g.Target),
	}
}

func budgetView(b model.Budget) map[string]any {
	return map[string]any{
		"category":    b.Category,
		"category_id": b.CategoryID,
		"amount":      major(b.Amount),
		"spent":       major(b.Spent),
		"available":   major(b.Available()),
		"remaining":   major(b.Remaining()),
		"period":      b.Period,
		"rollover":    b.Rollover,
		"carry":       major(b.Carry),
		"start":       b.Start,
		"end":         b.End,
		"usage_pct":   percent(b.Spent, b.Available()),
	}
}

func billView(b model.Bill) map[string]any {
	return map[string]any{
		"id":         b.ID,
		"name":       b.Name,
		"account":    b.AccountName,
		"account_id": b.AccountID,
		"category":   b.CategoryName,
		"amount":     major(b.Amount),
		"direction":  b.Direction,
		"frequency":  b.Frequency,
		"next_due":   b.NextDue,
		"active":     b.Active,
		"notes":      b.Notes,
		"overdue":    b.Active && b.NextDue < today(),
	}
}

func (r *Registry) registerReadTools() {
	r.add(ToolDef{
		Name:        "get_overview",
		Description: "Financial snapshot: net worth, assets, liabilities, monthly income/expenses, accounts, budgets, goals, friend balances and upcoming bills.",
		InputSchema: objectSchema(map[string]any{
			"month": stringProp("Month to summarize (YYYY-MM). Defaults to the current month."),
		}),
	}, toolOverview)

	r.add(ToolDef{
		Name:        "list_accounts",
		Description: "List all accounts with balances, account kinds, currencies and net-worth totals in the display currency.",
		InputSchema: objectSchema(map[string]any{}),
	}, toolListAccounts)

	r.add(ToolDef{
		Name:        "list_transactions",
		Description: "Search and list transactions. Filter by month, date range, account, category, direction, text or tags; returns newest first.",
		InputSchema: objectSchema(map[string]any{
			"month":     stringProp("Month filter (YYYY-MM)."),
			"from":      stringProp("First date inclusive (YYYY-MM-DD)."),
			"to":        stringProp("Last date inclusive (YYYY-MM-DD)."),
			"account":   stringProp("Account name or ID."),
			"category":  stringProp("Category name or ID."),
			"direction": map[string]any{"type": "string", "enum": []string{"in", "out"}, "description": "Filter to income or expenses."},
			"search":    stringProp("Text to match in description, notes, account or category. Supports tag:name."),
			"tag":       stringListProp("Tag name or array of tags (all required)."),
			"sort":      map[string]any{"type": "string", "enum": []string{"date", "amount", "account", "category"}, "description": "Sort order (default date)."},
			"limit":     integerProp("Maximum rows to return (1-500, default 50)."),
		}),
	}, toolListTransactions)

	r.add(ToolDef{
		Name:        "get_transaction",
		Description: "Fetch one transaction by ID, including category split legs and tags.",
		InputSchema: objectSchema(map[string]any{
			"uuid": stringProp("Stable transaction UUID (preferred; survives sync)."),
			"id":   integerProp("Server transaction ID."),
		}),
	}, toolGetTransaction)

	r.add(ToolDef{
		Name:        "list_categories",
		Description: "List income and expense categories with their IDs.",
		InputSchema: objectSchema(map[string]any{}),
	}, toolListCategories)

	r.add(ToolDef{
		Name:        "get_report",
		Description: "Monthly report with summary, category breakdowns, net worth at month end and a multi-month trend.",
		InputSchema: objectSchema(map[string]any{
			"month":        stringProp("Month to report (YYYY-MM). Defaults to the current month."),
			"trend_months": integerProp("Number of months in the trend (1-36, default 6)."),
		}),
	}, toolGetReport)

	r.add(ToolDef{
		Name:        "list_budgets",
		Description: "List budgets with spending, remaining amounts, rollover carry and period windows for a month.",
		InputSchema: objectSchema(map[string]any{
			"month": stringProp("Month to evaluate (YYYY-MM). Defaults to the current month."),
		}),
	}, toolListBudgets)

	r.add(ToolDef{
		Name:        "list_goals",
		Description: "List savings goals with saved and remaining amounts and progress.",
		InputSchema: objectSchema(map[string]any{}),
	}, toolListGoals)

	r.add(ToolDef{
		Name:        "list_bills",
		Description: "List upcoming recurring bills and income, or all recurring items when all is true.",
		InputSchema: objectSchema(map[string]any{
			"days": integerProp("Look-ahead window in days when all is false (default 30)."),
			"all":  boolProp("Include inactive and far-future recurring items."),
		}),
	}, toolListBills)

	r.add(ToolDef{
		Name:        "get_friends",
		Description: "List friend balances (who owes you / whom you owe) and optionally one friend's activity history.",
		InputSchema: objectSchema(map[string]any{
			"name": stringProp("Friend name to include activity for."),
		}),
	}, toolGetFriends)
}

func toolOverview(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Month string `json:"month"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	month, err := normalizeMonth(args.Month)
	if err != nil {
		return nil, err
	}
	display := s.DisplayCurrency()
	assets, liabilities, err := s.NetWorthTotals()
	if err != nil {
		return nil, err
	}
	summary, err := s.MonthSummary(month)
	if err != nil {
		return nil, err
	}
	balances, err := s.AccountBalances()
	if err != nil {
		return nil, err
	}
	accounts := make([]map[string]any, 0, len(balances))
	for _, a := range balances {
		accounts = append(accounts, accountView(a))
	}
	budgets, err := s.Budgets(month)
	if err != nil {
		return nil, err
	}
	budgetViews := make([]map[string]any, 0, len(budgets))
	for _, b := range budgets {
		budgetViews = append(budgetViews, budgetView(b))
	}
	goals, err := s.Goals()
	if err != nil {
		return nil, err
	}
	goalViews := make([]map[string]any, 0, len(goals))
	for _, g := range goals {
		goalViews = append(goalViews, goalView(g))
	}
	friends, err := s.FriendBalances()
	if err != nil {
		return nil, err
	}
	friendView := friendsView(friends)
	bills, err := s.UpcomingBills(today(), 30)
	if err != nil {
		return nil, err
	}
	billViews := make([]map[string]any, 0, len(bills))
	for _, b := range bills {
		billViews = append(billViews, billView(b))
	}
	spending, err := s.CategoryBreakdown(month, "out")
	if err != nil {
		return nil, err
	}
	top := make([]map[string]any, 0, min(len(spending), 5))
	for i, c := range spending {
		if i >= 5 {
			break
		}
		top = append(top, map[string]any{
			"category": c.Category, "total": major(c.Total),
			"share_of_expenses_pct": percent(c.Total, summary.Expense),
		})
	}
	rate := 0.0
	if summary.Income > 0 {
		rate = percent(summary.Net(), summary.Income)
	}
	return map[string]any{
		"currency":         display,
		"symbol":           money.Symbol(display),
		"month":            month,
		"net_worth":        major(assets - liabilities),
		"assets":           major(assets),
		"liabilities":      major(liabilities),
		"income":           major(summary.Income),
		"expenses":         major(summary.Expense),
		"net":              major(summary.Net()),
		"savings_rate_pct": rate,
		"accounts":         accounts,
		"budgets":          budgetViews,
		"goals":            goalViews,
		"friends":          friendView,
		"upcoming_bills":   billViews,
		"top_expenses":     top,
	}, nil
}

func toolListAccounts(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	display := s.DisplayCurrency()
	assets, liabilities, err := s.NetWorthTotals()
	if err != nil {
		return nil, err
	}
	balances, err := s.AccountBalances()
	if err != nil {
		return nil, err
	}
	accounts := make([]map[string]any, 0, len(balances))
	for _, a := range balances {
		accounts = append(accounts, accountView(a))
	}
	return map[string]any{
		"currency":    display,
		"symbol":      money.Symbol(display),
		"net_worth":   major(assets - liabilities),
		"assets":      major(assets),
		"liabilities": major(liabilities),
		"accounts":    accounts,
	}, nil
}

func toolListTransactions(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Month     string      `json:"month"`
		From      string      `json:"from"`
		To        string      `json:"to"`
		Account   flexString  `json:"account"`
		Category  flexString  `json:"category"`
		Direction string      `json:"direction"`
		Search    string      `json:"search"`
		Tag       flexStrings `json:"tag"`
		Sort      string      `json:"sort"`
		Limit     flexInt64   `json:"limit"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	limit := int(args.Limit)
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 500 {
		return nil, errors.New("limit must be between 1 and 500")
	}
	filter := store.TransactionFilter{
		Search: strings.TrimSpace(args.Search),
		Tags:   cleanTags(args.Tag),
		Sort:   strings.TrimSpace(args.Sort),
		Limit:  limit,
	}
	if filter.Tags == nil {
		filter.Tags = []string{}
	}
	if filter.Sort == "" {
		filter.Sort = "date"
	}
	switch filter.Sort {
	case "date", "amount", "account", "category":
	default:
		return nil, fmt.Errorf("unknown sort %q (use date, amount, account or category)", filter.Sort)
	}
	if args.Month != "" {
		m, err := normalizeMonth(args.Month)
		if err != nil {
			return nil, err
		}
		filter.Month = m
	}
	if args.From != "" {
		d, err := normalizeDate(args.From)
		if err != nil {
			return nil, fmt.Errorf("from: %w", err)
		}
		filter.StartDate = d
	}
	if args.To != "" {
		d, err := normalizeDate(args.To)
		if err != nil {
			return nil, fmt.Errorf("to: %w", err)
		}
		filter.EndDate = d
	}
	if args.Account != "" {
		acc, err := resolveAccount(s, string(args.Account))
		if err != nil {
			return nil, err
		}
		filter.AccountID = acc.ID
	}
	if args.Category != "" {
		cat, err := resolveCategory(s, string(args.Category))
		if err != nil {
			return nil, err
		}
		filter.CategoryID = cat.ID
	}
	if args.Direction != "" {
		if args.Direction != "in" && args.Direction != "out" {
			return nil, errors.New(`direction must be "in" or "out"`)
		}
		filter.Direction = args.Direction
	}
	txs, err := s.Transactions(filter)
	if err != nil {
		return nil, err
	}
	views := make([]map[string]any, 0, len(txs))
	for _, t := range txs {
		views = append(views, transactionView(t))
	}
	return map[string]any{
		"currency":     s.DisplayCurrency(),
		"transactions": views,
		"count":        len(views),
		"limit":        limit,
	}, nil
}

func toolGetTransaction(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		ID   flexInt64 `json:"id"`
		UUID string    `json:"uuid"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	tx, err := lookupTransaction(s, args.UUID, args.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"transaction": transactionView(*tx)}, nil
}

func lookupTransaction(s *store.Store, uuid string, id flexInt64) (*model.Transaction, error) {
	if strings.TrimSpace(uuid) != "" {
		tx, err := s.TransactionByUUID(uuid)
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("no transaction with uuid %q", uuid)
		}
		return tx, err
	}
	if id > 0 {
		tx, err := s.TransactionByID(int64(id))
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("no transaction with id %d", id)
		}
		return tx, err
	}
	return nil, errors.New("uuid or id is required")
}

func lookupGoal(s *store.Store, uuid string, id flexInt64) (*model.Goal, error) {
	if strings.TrimSpace(uuid) != "" {
		g, err := s.GoalByUUID(uuid)
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("no goal with uuid %q", uuid)
		}
		return g, err
	}
	if id > 0 {
		g, err := s.GoalByID(int64(id))
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("no goal with id %d", id)
		}
		return g, err
	}
	return nil, errors.New("uuid or id is required")
}

func toolListCategories(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	cats, err := s.Categories()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(cats))
	for _, c := range cats {
		out = append(out, map[string]any{"id": c.ID, "name": c.Name, "kind": c.Kind})
	}
	return map[string]any{"categories": out}, nil
}

func toolGetReport(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Month       string    `json:"month"`
		TrendMonths flexInt64 `json:"trend_months"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	month, err := normalizeMonth(args.Month)
	if err != nil {
		return nil, err
	}
	trend := int(args.TrendMonths)
	if trend == 0 {
		trend = 6
	}
	if trend < 1 || trend > 36 {
		return nil, errors.New("trend_months must be between 1 and 36")
	}
	summary, err := s.MonthSummary(month)
	if err != nil {
		return nil, err
	}
	expenses, err := s.CategoryBreakdown(month, "out")
	if err != nil {
		return nil, err
	}
	income, err := s.CategoryBreakdown(month, "in")
	if err != nil {
		return nil, err
	}
	end := monthEnd(month)
	assets, liabilities, err := s.NetWorthTotalsAt(end)
	if err != nil {
		return nil, err
	}
	months, err := s.MonthlyTotals(trend, month)
	if err != nil {
		return nil, err
	}
	points, err := s.NetWorthHistory(month, trend)
	if err != nil {
		return nil, err
	}
	worth := map[string]int64{}
	for _, p := range points {
		worth[p.Month] = p.Worth
	}
	trendOut := make([]map[string]any, 0, len(months))
	for _, m := range months {
		trendOut = append(trendOut, map[string]any{
			"month": m.Month, "income": major(m.Income), "expenses": major(m.Expense),
			"net": major(m.Net()), "net_worth": major(worth[m.Month]),
		})
	}
	breakdown := func(items []model.CategoryTotal) []map[string]any {
		out := make([]map[string]any, 0, len(items))
		for _, c := range items {
			out = append(out, map[string]any{"category": c.Category, "total": major(c.Total)})
		}
		return out
	}
	rate := 0.0
	if summary.Income > 0 {
		rate = percent(summary.Net(), summary.Income)
	}
	return map[string]any{
		"currency":             s.DisplayCurrency(),
		"month":                month,
		"income":               major(summary.Income),
		"expenses":             major(summary.Expense),
		"net":                  major(summary.Net()),
		"savings_rate_pct":     rate,
		"net_worth":            major(assets - liabilities),
		"assets":               major(assets),
		"liabilities":          major(liabilities),
		"expenses_by_category": breakdown(expenses),
		"income_by_category":   breakdown(income),
		"trend":                trendOut,
	}, nil
}

func toolListBudgets(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Month string `json:"month"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	month, err := normalizeMonth(args.Month)
	if err != nil {
		return nil, err
	}
	budgets, err := s.Budgets(month)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(budgets))
	for _, b := range budgets {
		out = append(out, budgetView(b))
	}
	return map[string]any{"currency": s.DisplayCurrency(), "month": month, "budgets": out}, nil
}

func toolListGoals(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct{}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	goals, err := s.Goals()
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(goals))
	for _, g := range goals {
		out = append(out, goalView(g))
	}
	return map[string]any{"currency": s.DisplayCurrency(), "goals": out}, nil
}

func toolListBills(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Days flexInt64 `json:"days"`
		All  bool      `json:"all"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	days := int(args.Days)
	if days == 0 {
		days = 30
	}
	if days < 0 || days > 3650 {
		return nil, errors.New("days must be between 0 and 3650")
	}
	var bills []model.Bill
	var err error
	if args.All {
		bills, err = s.Bills(true)
	} else {
		bills, err = s.UpcomingBills(today(), days)
	}
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(bills))
	for _, b := range bills {
		out = append(out, billView(b))
	}
	return map[string]any{"currency": s.DisplayCurrency(), "bills": out}, nil
}

func friendsView(sum model.FriendsSummary) map[string]any {
	people := make([]map[string]any, 0, len(sum.People))
	for _, p := range sum.People {
		status := "settled"
		switch {
		case p.Balance > 0:
			status = "owes you"
		case p.Balance < 0:
			status = "you owe"
		}
		people = append(people, map[string]any{
			"id": p.ID, "name": p.Name, "balance": major(p.Balance), "status": status,
		})
	}
	return map[string]any{
		"owed_to_you": major(sum.Receivable),
		"you_owe":     major(sum.Payable),
		"net":         major(sum.Net()),
		"people":      people,
	}
}

func toolGetFriends(s *store.Store, raw json.RawMessage) (any, error) {
	var args struct {
		Name string `json:"name"`
	}
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	summary, err := s.FriendBalances()
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"currency": s.DisplayCurrency(),
		"summary":  friendsView(summary),
	}
	if name := strings.TrimSpace(args.Name); name != "" {
		p, err := s.PersonByName(name)
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("no friend named %q", name)
		}
		if err != nil {
			return nil, err
		}
		activity, err := s.FriendActivity(p.ID)
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(activity))
		for _, a := range activity {
			items = append(items, map[string]any{
				"date": a.Date, "kind": a.Kind, "label": model.LedgerKindLabel(a.Kind),
				"description": a.Description, "change": major(a.Amount), "ref_id": a.RefID,
			})
		}
		var balance int64
		for _, fb := range summary.People {
			if fb.ID == p.ID {
				balance = fb.Balance
				break
			}
		}
		result["friend"] = map[string]any{
			"id": p.ID, "name": p.Name, "balance": major(balance), "activity": items,
		}
	}
	return result, nil
}
