package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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

func testRPC(t *testing.T, s *store.Store, readOnly bool) *RPC {
	t.Helper()
	return NewRPC(func(fn func(*store.Store) error) error { return fn(s) }, readOnly, "test")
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
	rpc := testRPC(t, s, false)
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
		names[def["name"].(string)] = true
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
	readOnly := testRPC(t, s, true)
	list = rpcCall(t, readOnly, "tools/list", nil)
	for _, raw := range list["result"].(map[string]any)["tools"].([]any) {
		name := raw.(map[string]any)["name"].(string)
		if name == "add_transaction" || name == "edit_transaction" || name == "delete_transaction" || name == "add_goal" || name == "contribute_goal" {
			t.Errorf("read-only registry exposes write tool %q", name)
		}
	}

	// Unknown method and unknown tool report JSON-RPC errors.
	resp := rpcCall(t, rpc, "bogus/method", nil)
	if errObj, ok := resp["error"].(map[string]any); !ok || int(errObj["code"].(float64)) != -32601 {
		t.Errorf("unknown method response = %v", resp)
	}
	resp = rpcCall(t, rpc, "tools/call", map[string]any{"name": "nope", "arguments": map[string]any{}})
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

func TestReadAndWriteTools(t *testing.T) {
	s := testStore(t)
	rpc := testRPC(t, s, false)

	// Add a transaction through MCP (string amount, comma-separated tags).
	out, isErr := toolJSON(t, rpc, "add_transaction", map[string]any{
		"account": "Cash", "amount": "12.50", "description": "Coffee",
		"category": "Dining", "date": "2027-03-15", "tags": "work, trip",
	})
	if isErr {
		t.Fatalf("add_transaction error: %v", out)
	}
	tx := out["transaction"].(map[string]any)
	id := int64(tx["id"].(float64))
	if tx["amount"] != "12.50" || tx["direction"] != "out" || tx["category"] != "Dining" || tx["currency"] != "USD" {
		t.Errorf("added tx = %v", tx)
	}
	if tags := tx["tags"].([]any); len(tags) != 2 || tags[0] != "trip" || tags[1] != "work" {
		t.Errorf("tags = %v", tx["tags"])
	}

	// Numeric amount works too.
	out, isErr = toolJSON(t, rpc, "add_transaction", map[string]any{
		"account": "Cash", "amount": 100, "description": "Gift", "direction": "in", "date": "2027-03-16",
	})
	if isErr {
		t.Fatalf("numeric amount failed: %v", out)
	}
	if out["transaction"].(map[string]any)["amount"] != "100.00" {
		t.Errorf("numeric amount tx = %v", out)
	}

	// Invalid additions surface as tool errors (isError true), not protocol errors.
	out, isErr = toolJSON(t, rpc, "add_transaction", map[string]any{"account": "Nope", "amount": "10"})
	if !isErr || !strings.Contains(out["error_text"].(string), "no account named") {
		t.Errorf("bad account result = %v isErr=%v", out, isErr)
	}
	out, isErr = toolJSON(t, rpc, "add_transaction", map[string]any{"account": "Cash", "amount": "0"})
	if !isErr {
		t.Errorf("zero amount should be an error: %v", out)
	}

	// Overview and accounts.
	overview, isErr := toolJSON(t, rpc, "get_overview", map[string]any{"month": "2027-03"})
	if isErr {
		t.Fatalf("overview error: %v", overview)
	}
	if overview["currency"] != "USD" || overview["income"] != "100.00" || overview["expenses"] != "12.50" || overview["net"] != "87.50" {
		t.Errorf("overview = %v", overview)
	}
	accounts, isErr := toolJSON(t, rpc, "list_accounts", nil)
	if isErr {
		t.Fatalf("list_accounts error: %v", accounts)
	}
	accs := accounts["accounts"].([]any)
	if len(accs) != 1 || accs[0].(map[string]any)["balance"] != "87.50" {
		t.Errorf("accounts = %v", accounts)
	}

	// List/tag/search filters and get_transaction.
	list, isErr := toolJSON(t, rpc, "list_transactions", map[string]any{"month": "2027-03", "tag": "work", "limit": 10})
	if isErr {
		t.Fatalf("list_transactions error: %v", list)
	}
	if int(list["count"].(float64)) != 1 {
		t.Errorf("tag filter count = %v", list["count"])
	}
	list, _ = toolJSON(t, rpc, "list_transactions", map[string]any{"search": "Gift", "direction": "in"})
	if int(list["count"].(float64)) != 1 {
		t.Errorf("search count = %v", list["count"])
	}
	got, isErr := toolJSON(t, rpc, "get_transaction", map[string]any{"id": id})
	if isErr || got["transaction"].(map[string]any)["description"] != "Coffee" {
		t.Errorf("get_transaction = %v", got)
	}

	// Edit transaction.
	edited, isErr := toolJSON(t, rpc, "edit_transaction", map[string]any{
		"id": id, "amount": "15.75", "description": "Tea", "tags": []string{"drinks"},
	})
	if isErr {
		t.Fatalf("edit_transaction error: %v", edited)
	}
	etx := edited["transaction"].(map[string]any)
	if etx["amount"] != "15.75" || etx["description"] != "Tea" || len(etx["tags"].([]any)) != 1 {
		t.Errorf("edited tx = %v", etx)
	}
	edited, isErr = toolJSON(t, rpc, "edit_transaction", map[string]any{"id": id, "category": ""})
	if isErr || edited["transaction"].(map[string]any)["category"] != "" {
		t.Errorf("clear category = %v", edited)
	}

	// Reports, categories, budgets, bills.
	report, isErr := toolJSON(t, rpc, "get_report", map[string]any{"month": "2027-03", "trend_months": 3})
	if isErr || report["expenses"] != "15.75" || len(report["trend"].([]any)) != 3 {
		t.Errorf("report = %v isErr=%v", report, isErr)
	}
	cats, isErr := toolJSON(t, rpc, "list_categories", nil)
	if isErr || len(cats["categories"].([]any)) == 0 {
		t.Errorf("categories = %v", cats)
	}
	budgets, isErr := toolJSON(t, rpc, "list_budgets", map[string]any{"month": "2027-03"})
	if isErr {
		t.Errorf("budgets error: %v", budgets)
	}
	bills, isErr := toolJSON(t, rpc, "list_bills", map[string]any{"days": 30})
	if isErr {
		t.Errorf("bills error: %v", bills)
	}

	// Goals.
	added, isErr := toolJSON(t, rpc, "add_goal", map[string]any{"name": "Trip", "target": "2000", "saved": "100", "due_date": "2027-06-01"})
	if isErr {
		t.Fatalf("add_goal error: %v", added)
	}
	goal := added["goal"].(map[string]any)
	goals, _ := toolJSON(t, rpc, "list_goals", nil)
	if len(goals["goals"].([]any)) != 1 {
		t.Errorf("goals = %v", goals)
	}
	contrib, isErr := toolJSON(t, rpc, "contribute_goal", map[string]any{"id": goal["id"], "amount": "50"})
	if isErr || contrib["goal"].(map[string]any)["saved"] != "150.00" {
		t.Errorf("contribute_goal = %v", contrib)
	}
	contrib, isErr = toolJSON(t, rpc, "contribute_goal", map[string]any{"id": goal["id"], "amount": "-25"})
	if isErr || contrib["goal"].(map[string]any)["saved"] != "125.00" {
		t.Errorf("withdraw goal = %v", contrib)
	}

	// Friends: add via store then query summary/activity.
	aliceID, err := s.AddPerson("Alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddLedgerEntry(model.NewLedgerEntry{
		Person: "Alice", Kind: model.LedgerLend, Amount: 5000, Date: "2027-03-10", Description: "Concert",
	}); err != nil {
		t.Fatal(err)
	}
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

	// Delete transaction.
	del, isErr := toolJSON(t, rpc, "delete_transaction", map[string]any{"id": id})
	if isErr || del["deleted"] != true {
		t.Errorf("delete_transaction = %v", del)
	}
	missing, isErr := toolJSON(t, rpc, "get_transaction", map[string]any{"id": id})
	if !isErr || !strings.Contains(missing["error_text"].(string), "no transaction with id") {
		t.Errorf("deleted get_transaction = %v", missing)
	}
}

func TestStdioServeAndHTTPHandler(t *testing.T) {
	s := testStore(t)
	rpc := testRPC(t, s, false)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_categories","arguments":{}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := rpc.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdio output lines = %d (%q), want 2", len(lines), out.String())
	}
	for _, line := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Errorf("invalid stdio response %q: %v", line, err)
		}
		if m["jsonrpc"] != "2.0" {
			t.Errorf("stdio response missing jsonrpc: %v", m)
		}
	}

	// HTTP handler accepts POST and rejects GET.
	handler := rpc.HTTPHandler()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"result":{}`) {
		t.Errorf("POST /mcp = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp = %d, want 405", rec.Code)
	}
	// Notification over HTTP returns 202 with empty body.
	req = httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Errorf("notification /mcp = %d body=%q", rec.Code, rec.Body.String())
	}
}
