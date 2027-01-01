package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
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
	return NewRPC(func(fn func(*store.Store) error) error { return fn(s) }, "test", nil)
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
	if instructions, _ := result["instructions"].(string); !strings.Contains(instructions, "sync back") {
		t.Errorf("instructions should mention syncing writes back: %q", instructions)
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
		"add_transaction", "edit_transaction", "delete_transaction", "add_goal", "contribute_goal",
	} {
		if !names[want] {
			t.Errorf("tools/list missing %q", want)
		}
	}

	// Unknown method and unknown tool report JSON-RPC errors.
	resp := rpcCall(t, rpc, "bogus/method", nil)
	if errObj, ok := resp["error"].(map[string]any); !ok || int(errObj["code"].(float64)) != -32601 {
		t.Errorf("unknown method response = %v", resp)
	}
	resp = rpcCall(t, rpc, "tools/call", map[string]any{"name": "no_such_tool", "arguments": map[string]any{}})
	if errObj, ok := resp["error"].(map[string]any); !ok || int(errObj["code"].(float64)) != -32602 {
		t.Errorf("unknown tool response = %v", resp)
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

type recordedOp struct {
	kind    string
	payload any
}

func TestWriteToolsRecordServerOps(t *testing.T) {
	s := testStore(t)
	var recorded []recordedOp
	rpc := NewRPC(func(fn func(*store.Store) error) error { return fn(s) }, "test", func(kind string, payload any) error {
		recorded = append(recorded, recordedOp{kind: kind, payload: payload})
		return nil
	})
	last := func() recordedOp {
		t.Helper()
		if len(recorded) == 0 {
			t.Fatal("no recorded server op")
		}
		return recorded[len(recorded)-1]
	}

	// Add transaction.
	res, isErr := toolJSON(t, rpc, "add_transaction", map[string]any{
		"account": "Cash", "amount": "12.50", "description": "Coffee",
		"category": "Dining", "date": "2027-03-15", "tags": "work, trip",
	})
	if isErr {
		t.Fatalf("add_transaction error: %v", res)
	}
	tx := res["transaction"].(map[string]any)
	uuid := tx["uuid"].(string)
	if uuid == "" || tx["amount"] != "12.50" || tx["direction"] != "out" {
		t.Fatalf("added transaction = %v", tx)
	}
	op := last()
	if op.kind != syncapi.OpAddTransaction {
		t.Errorf("recorded kind = %q", op.kind)
	}
	addOp, ok := op.payload.(syncapi.AddTransactionOp)
	if !ok || addOp.UUID != uuid || addOp.Account != "Cash" || addOp.Category != "Dining" || addOp.Amount != 1250 || addOp.Direction != "out" {
		t.Errorf("add op payload = %#v", op.payload)
	}
	if len(addOp.Tags) != 2 {
		t.Errorf("add op tags = %v", addOp.Tags)
	}

	// Edit transaction by UUID (stable) including clearing category/tags.
	res, isErr = toolJSON(t, rpc, "edit_transaction", map[string]any{
		"uuid": uuid, "amount": "15.00", "description": "Tea", "category": "", "tags": []string{},
	})
	if isErr {
		t.Fatalf("edit_transaction error: %v", res)
	}
	etx := res["transaction"].(map[string]any)
	if etx["amount"] != "15.00" || etx["description"] != "Tea" || etx["category"] != "" || len(etx["tags"].([]any)) != 0 {
		t.Errorf("edited transaction = %v", etx)
	}
	op = last()
	if op.kind != syncapi.OpEditTransaction {
		t.Errorf("edit recorded kind = %q", op.kind)
	}
	editOp, ok := op.payload.(syncapi.EditTransactionOp)
	if !ok || editOp.UUID != uuid || editOp.Amount == nil || *editOp.Amount != 1500 || editOp.Description == nil || *editOp.Description != "Tea" {
		t.Errorf("edit op payload = %#v", op.payload)
	}
	if editOp.Category == nil || *editOp.Category != "" {
		t.Errorf("edit op category = %v", editOp.Category)
	}
	if editOp.Tags == nil || len(*editOp.Tags) != 0 {
		t.Errorf("edit op tags = %v", editOp.Tags)
	}

	// Edit with no fields or missing target is a tool error.
	res, isErr = toolJSON(t, rpc, "edit_transaction", map[string]any{"uuid": uuid})
	if !isErr || !strings.Contains(res["error_text"].(string), "at least one field") {
		t.Errorf("empty edit = %v", res)
	}
	res, isErr = toolJSON(t, rpc, "edit_transaction", map[string]any{"description": "x"})
	if !isErr || !strings.Contains(res["error_text"].(string), "uuid or id") {
		t.Errorf("missing target edit = %v", res)
	}

	// get_transaction works by UUID and by ID.
	got, isErr := toolJSON(t, rpc, "get_transaction", map[string]any{"uuid": uuid})
	if isErr || got["transaction"].(map[string]any)["uuid"] != uuid {
		t.Errorf("get by uuid = %v", got)
	}
	got, isErr = toolJSON(t, rpc, "get_transaction", map[string]any{"id": tx["id"]})
	if isErr || got["transaction"].(map[string]any)["uuid"] != uuid {
		t.Errorf("get by id = %v", got)
	}

	// Goals: add and contribute via UUID.
	res, isErr = toolJSON(t, rpc, "add_goal", map[string]any{
		"name": "Trip", "target": "2000", "saved": "100", "due_date": "2027-06-01",
	})
	if isErr {
		t.Fatalf("add_goal error: %v", res)
	}
	goal := res["goal"].(map[string]any)
	goalUUID := goal["uuid"].(string)
	if goalUUID == "" || goal["target"] != "2000.00" || goal["saved"] != "100.00" {
		t.Fatalf("goal = %v", goal)
	}
	op = last()
	if addGoalOp, ok := op.payload.(syncapi.AddGoalOp); !ok || op.kind != syncapi.OpAddGoal || addGoalOp.UUID != goalUUID || addGoalOp.Target != 200000 || addGoalOp.Saved != 10000 {
		t.Errorf("add goal op = %#v", op)
	}
	res, isErr = toolJSON(t, rpc, "contribute_goal", map[string]any{"uuid": goalUUID, "amount": "50"})
	if isErr {
		t.Fatalf("contribute_goal error: %v", res)
	}
	if res["goal"].(map[string]any)["saved"] != "150.00" {
		t.Errorf("contributed goal = %v", res)
	}
	op = last()
	if contOp, ok := op.payload.(syncapi.ContributeGoalOp); !ok || op.kind != syncapi.OpContributeGoal || contOp.UUID != goalUUID || contOp.Amount != 5000 {
		t.Errorf("contribute goal op = %#v", op)
	}
	res, isErr = toolJSON(t, rpc, "contribute_goal", map[string]any{"uuid": goalUUID, "amount": "-25"})
	if isErr || res["goal"].(map[string]any)["saved"] != "125.00" {
		t.Errorf("withdraw goal = %v", res)
	}

	// Delete transaction by UUID.
	res, isErr = toolJSON(t, rpc, "delete_transaction", map[string]any{"uuid": uuid})
	if isErr || res["deleted"] != true {
		t.Errorf("delete_transaction = %v", res)
	}
	op = last()
	if delOp, ok := op.payload.(syncapi.DeleteTransactionOp); !ok || op.kind != syncapi.OpDeleteTransaction || delOp.UUID != uuid {
		t.Errorf("delete op = %#v", op)
	}
	res, isErr = toolJSON(t, rpc, "get_transaction", map[string]any{"uuid": uuid})
	if !isErr || !strings.Contains(res["error_text"].(string), "no transaction with uuid") {
		t.Errorf("deleted lookup = %v", res)
	}
}

func TestWriteToolRecorderFailureRollsBackAdds(t *testing.T) {
	s := testStore(t)
	rpc := NewRPC(func(fn func(*store.Store) error) error { return fn(s) }, "test", func(string, any) error {
		return errors.New("disk full")
	})
	res, isErr := toolJSON(t, rpc, "add_transaction", map[string]any{"account": "Cash", "amount": "10", "description": "Fail"})
	if !isErr || !strings.Contains(res["error_text"].(string), "disk full") {
		t.Errorf("recorder failure response = %v", res)
	}
	txs, err := s.Transactions(store.TransactionFilter{Search: "Fail"})
	if err != nil || len(txs) != 0 {
		t.Errorf("failed add should not leave a transaction: %v err=%v", txs, err)
	}
	res, isErr = toolJSON(t, rpc, "add_goal", map[string]any{"name": "FailGoal", "target": "100"})
	if !isErr {
		t.Errorf("recorder failure goal should fail: %v", res)
	}
	goals, err := s.Goals()
	if err != nil || len(goals) != 0 {
		t.Errorf("failed add_goal should not leave a goal: %v err=%v", goals, err)
	}
}
