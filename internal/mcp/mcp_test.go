package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s := store.New(d)
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	return s
}

func testRPC(t *testing.T, s *store.Store) *RPC {
	t.Helper()
	return NewRPC(func(fn func(*store.Store) error) error { return fn(s) }, "test")
}

func rpcCall(t *testing.T, rpc *RPC, method string, params any) map[string]any {
	t.Helper()
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method}
	if params != nil {
		req["params"] = params
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp, has := rpc.Handle(context.Background(), raw)
	if !has {
		t.Fatal("expected a response")
	}
	var out map[string]any
	if err := json.Unmarshal(resp, &out); err != nil {
		t.Fatalf("decode response %s: %v", resp, err)
	}
	return out
}

func toolJSON(t *testing.T, rpc *RPC, name string, args map[string]any) (map[string]any, bool) {
	t.Helper()
	resp := rpcCall(t, rpc, "tools/call", map[string]any{"name": name, "arguments": args})
	if errObj, ok := resp["error"]; ok {
		t.Fatalf("%s returned JSON-RPC error: %v", name, errObj)
	}
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("%s missing result: %v", name, resp)
	}
	isErr, _ := result["isError"].(bool)
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("%s result has no content: %v", name, result)
	}
	item := content[0].(map[string]any)
	text, _ := item["text"].(string)
	if isErr {
		return map[string]any{"error_text": text}, true
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatalf("%s content is not JSON: %q", name, text)
	}
	return parsed, false
}

func TestInitializeAndToolsList(t *testing.T) {
	s := testStore(t)
	rpc := testRPC(t, s)
	init := rpcCall(t, rpc, "initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "tester", "version": "1"},
	})
	result := init["result"].(map[string]any)
	if result["protocolVersion"] != "2025-06-18" {
		t.Errorf("protocolVersion = %v", result["protocolVersion"])
	}
	if info := result["serverInfo"].(map[string]any); info["name"] != "finmgmt" || info["version"] != "test" {
		t.Errorf("serverInfo = %v", info)
	}
	if instructions, _ := result["instructions"].(string); !strings.Contains(instructions, "Read-only") {
		t.Errorf("instructions should state read-only: %q", instructions)
	}
	// Unsupported requested protocol falls back to the latest version.
	init = rpcCall(t, rpc, "initialize", map[string]any{"protocolVersion": "1999-01-01"})
	if got := init["result"].(map[string]any)["protocolVersion"]; got != ProtocolVersion {
		t.Errorf("fallback protocolVersion = %v", got)
	}

	list := rpcCall(t, rpc, "tools/list", nil)
	tools := list["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, raw := range tools {
		def := raw.(map[string]any)
		name := def["name"].(string)
		names[name] = true
		if def["description"] == "" || def["inputSchema"] == nil {
			t.Errorf("incomplete tool def: %v", def)
		}
	}
	for _, want := range []string{
		"get_overview", "list_accounts", "list_transactions", "get_transaction",
		"list_categories", "get_report", "list_budgets", "list_goals", "list_bills", "get_friends",
	} {
		if !names[want] {
			t.Errorf("tools/list missing %q", want)
		}
	}
	for _, forbidden := range []string{
		"add_transaction", "edit_transaction", "delete_transaction", "add_goal", "contribute_goal",
	} {
		if names[forbidden] {
			t.Errorf("hosted MCP registry must be read-only, found %q", forbidden)
		}
	}

	// Unknown method and unknown tool report JSON-RPC errors.
	resp := rpcCall(t, rpc, "bogus/method", nil)
	if errObj, ok := resp["error"].(map[string]any); !ok || int(errObj["code"].(float64)) != -32601 {
		t.Errorf("unknown method response = %v", resp)
	}
	resp = rpcCall(t, rpc, "tools/call", map[string]any{"name": "add_transaction", "arguments": map[string]any{}})
	if errObj, ok := resp["error"].(map[string]any); !ok || int(errObj["code"].(float64)) != -32602 {
		t.Errorf("write tool call response = %v", resp)
	}
	// Notifications get no response and invalid JSON gets a parse error.
	if _, has := rpc.Handle(context.Background(), []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); has {
		t.Error("notification should not produce a response")
	}
	bad, has := rpc.Handle(context.Background(), []byte(`{nope`))
	if !has || !strings.Contains(string(bad), "-32700") {
		t.Errorf("parse error response = %s has=%v", bad, has)
	}
}

func TestReadTools(t *testing.T) {
	s := testStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	dining, err := s.CategoryByName("Dining")
	if err != nil {
		t.Fatal(err)
	}
	coffeeID, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &dining.ID, Amount: 1575, Direction: "out",
		Description: "Coffee", Date: "2027-03-15", Notes: "with milk", Tags: []string{"work", "trip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	salary, err := s.CategoryByName("Salary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &salary.ID, Amount: 10000, Direction: "in", Description: "Gift", Date: "2027-03-16",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudgetWith(dining.ID, 10000, "monthly", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddGoal("Trip", 200000, 10000, "2027-06-01", ""); err != nil {
		t.Fatal(err)
	}
	due := time.Now().AddDate(0, 0, 5).Format("2006-01-02")
	if _, err := s.AddBill(model.NewBill{
		Name: "Internet", AccountID: acc.ID, CategoryID: &dining.ID, Amount: 5999,
		Frequency: "monthly", NextDue: due,
	}); err != nil {
		t.Fatal(err)
	}
	aliceID, err := s.AddPerson("Alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddLedgerEntry(model.NewLedgerEntry{
		Person: "Alice", Kind: model.LedgerLend, Amount: 5000, Date: "2027-03-10", Description: "Concert",
	}); err != nil {
		t.Fatal(err)
	}
	rpc := testRPC(t, s)

	// Overview.
	overview, isErr := toolJSON(t, rpc, "get_overview", map[string]any{"month": "2027-03"})
	if isErr {
		t.Fatalf("overview error: %v", overview)
	}
	if overview["currency"] != "USD" || overview["symbol"] != "$" {
		t.Errorf("overview currency = %v %v", overview["currency"], overview["symbol"])
	}
	if overview["income"] != "100.00" || overview["expenses"] != "15.75" || overview["net"] != "84.25" {
		t.Errorf("overview summary = income %v expenses %v net %v", overview["income"], overview["expenses"], overview["net"])
	}
	if overview["net_worth"] != "84.25" || overview["assets"] != "84.25" || overview["liabilities"] != "0.00" {
		t.Errorf("overview net worth = net %v assets %v liabilities %v", overview["net_worth"], overview["assets"], overview["liabilities"])
	}
	if rate, _ := overview["savings_rate_pct"].(float64); rate != 84.2 && rate != 84.3 {
		t.Errorf("savings_rate_pct = %v", overview["savings_rate_pct"])
	}
	if types := overview["top_expenses"].([]any); len(types) != 1 || types[0].(map[string]any)["category"] != "Dining" {
		t.Errorf("top_expenses = %v", overview["top_expenses"])
	}
	if bills := overview["upcoming_bills"].([]any); len(bills) != 1 {
		t.Errorf("overview upcoming_bills = %v", bills)
	}
	if friends := overview["friends"].(map[string]any); friends["owed_to_you"] != "50.00" {
		t.Errorf("overview friends = %v", friends)
	}
	out, isErr := toolJSON(t, rpc, "get_overview", map[string]any{"month": "bad"})
	if !isErr || !strings.Contains(out["error_text"].(string), "invalid month") {
		t.Errorf("invalid overview month = %v", out)
	}

	// Accounts.
	accounts, isErr := toolJSON(t, rpc, "list_accounts", nil)
	if isErr {
		t.Fatalf("list_accounts error: %v", accounts)
	}
	accs := accounts["accounts"].([]any)
	if len(accs) != 1 || accs[0].(map[string]any)["balance"] != "84.25" || accs[0].(map[string]any)["name"] != "Cash" {
		t.Errorf("accounts = %v", accounts)
	}

	// Transactions filtering and lookup.
	list, isErr := toolJSON(t, rpc, "list_transactions", map[string]any{"month": "2027-03", "tag": "work", "limit": 10})
	if isErr {
		t.Fatalf("list_transactions error: %v", list)
	}
	if int(list["count"].(float64)) != 1 {
		t.Errorf("tag filter count = %v", list["count"])
	}
	if tx := list["transactions"].([]any)[0].(map[string]any); tx["amount"] != "15.75" || tx["description"] != "Coffee" || tx["category"] != "Dining" {
		t.Errorf("filtered tx = %v", tx)
	}
	tags := list["transactions"].([]any)[0].(map[string]any)["tags"].([]any)
	if len(tags) != 2 || tags[0] != "trip" || tags[1] != "work" {
		t.Errorf("tags = %v", tags)
	}
	list, _ = toolJSON(t, rpc, "list_transactions", map[string]any{"search": "Gift", "direction": "in"})
	if int(list["count"].(float64)) != 1 {
		t.Errorf("search count = %v", list["count"])
	}
	list, _ = toolJSON(t, rpc, "list_transactions", map[string]any{"account": "Cash", "category": "Dining", "from": "2027-03-01", "to": "2027-03-15"})
	if int(list["count"].(float64)) != 1 {
		t.Errorf("account/category/date filter count = %v", list["count"])
	}
	out, isErr = toolJSON(t, rpc, "list_transactions", map[string]any{"direction": "sideways"})
	if !isErr {
		t.Errorf("bad direction should fail: %v", out)
	}
	out, isErr = toolJSON(t, rpc, "list_transactions", map[string]any{"limit": 999})
	if !isErr {
		t.Errorf("large limit should fail: %v", out)
	}
	got, isErr := toolJSON(t, rpc, "get_transaction", map[string]any{"id": coffeeID})
	if isErr || got["transaction"].(map[string]any)["description"] != "Coffee" || got["transaction"].(map[string]any)["notes"] != "with milk" {
		t.Errorf("get_transaction = %v", got)
	}
	missing, isErr := toolJSON(t, rpc, "get_transaction", map[string]any{"id": 99999})
	if !isErr || !strings.Contains(missing["error_text"].(string), "no transaction with id") {
		t.Errorf("missing transaction = %v", missing)
	}

	// Report.
	report, isErr := toolJSON(t, rpc, "get_report", map[string]any{"month": "2027-03", "trend_months": 3})
	if isErr {
		t.Fatalf("report error: %v", report)
	}
	if report["expenses"] != "15.75" || report["income"] != "100.00" || len(report["trend"].([]any)) != 3 {
		t.Errorf("report = %v", report)
	}
	if len(report["expenses_by_category"].([]any)) != 1 || len(report["income_by_category"].([]any)) != 1 {
		t.Errorf("report categories = %v / %v", report["expenses_by_category"], report["income_by_category"])
	}

	// Categories, budgets, goals, bills.
	cats, isErr := toolJSON(t, rpc, "list_categories", nil)
	if isErr || len(cats["categories"].([]any)) == 0 {
		t.Errorf("categories = %v", cats)
	}
	budgets, isErr := toolJSON(t, rpc, "list_budgets", map[string]any{"month": "2027-03"})
	if isErr {
		t.Fatalf("budgets error: %v", budgets)
	}
	if bs := budgets["budgets"].([]any); len(bs) != 1 {
		t.Errorf("budgets = %v", budgets)
	} else {
		b := bs[0].(map[string]any)
		if b["category"] != "Dining" || b["spent"] != "15.75" || b["remaining"] != "84.25" || b["usage_pct"] != 15.8 {
			t.Errorf("budget = %v", b)
		}
	}
	goals, isErr := toolJSON(t, rpc, "list_goals", nil)
	if isErr {
		t.Fatalf("goals error: %v", goals)
	}
	if gs := goals["goals"].([]any); len(gs) != 1 {
		t.Errorf("goals = %v", goals)
	} else {
		g := gs[0].(map[string]any)
		if g["name"] != "Trip" || g["target"] != "2000.00" || g["saved"] != "100.00" || g["remaining"] != "1900.00" {
			t.Errorf("goal = %v", g)
		}
	}
	bills, isErr := toolJSON(t, rpc, "list_bills", map[string]any{"days": 30})
	if isErr {
		t.Fatalf("bills error: %v", bills)
	}
	if bs := bills["bills"].([]any); len(bs) != 1 || bs[0].(map[string]any)["name"] != "Internet" {
		t.Errorf("bills = %v", bills)
	}
	allBills, _ := toolJSON(t, rpc, "list_bills", map[string]any{"all": true})
	if len(allBills["bills"].([]any)) != 1 {
		t.Errorf("all bills = %v", allBills)
	}

	// Friends summary and one person's activity.
	friends, isErr := toolJSON(t, rpc, "get_friends", map[string]any{"name": "Alice"})
	if isErr {
		t.Fatalf("get_friends error: %v", friends)
	}
	if friends["summary"].(map[string]any)["owed_to_you"] != "50.00" {
		t.Errorf("friends summary = %v", friends["summary"])
	}
	friend := friends["friend"].(map[string]any)
	if int64(friend["id"].(float64)) != aliceID || friend["balance"] != "50.00" {
		t.Errorf("friend detail = %v", friend)
	}
	activity := friend["activity"].([]any)
	if len(activity) != 1 || activity[0].(map[string]any)["label"] != "lent" {
		t.Errorf("activity = %v", activity)
	}
	noFriend, isErr := toolJSON(t, rpc, "get_friends", map[string]any{"name": "Nobody"})
	if !isErr || !strings.Contains(noFriend["error_text"].(string), "no friend named") {
		t.Errorf("missing friend = %v", noFriend)
	}
}

func TestHTTPHandler(t *testing.T) {
	s := testStore(t)
	rpc := testRPC(t, s)
	handler := rpc.HTTPHandler()

	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"protocolVersion":"2025-06-18"`) {
		t.Errorf("POST initialize = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("content type = %q", rec.Header().Get("Content-Type"))
	}
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"ping"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"result":{}`) {
		t.Errorf("POST ping = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp = %d, want 405", rec.Code)
	}
	// Notification returns 202 with an empty body.
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Errorf("notification /mcp = %d body=%q", rec.Code, rec.Body.String())
	}
}
