package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/server"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
	"github.com/aurghya-0/finmgmt/internal/syncer"
)

const testToken = "secret-token"

func newLocalStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "local.db")
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	s := store.New(d)
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	return s, path
}

func addTx(t *testing.T, s *store.Store, desc, date string, amount int64, dir string) {
	t.Helper()
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := s.CategoryByName("Dining")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, CategoryID: &cat.ID, Amount: amount, Direction: dir,
		Description: desc, Date: date,
	}); err != nil {
		t.Fatal(err)
	}
}

func testServer(t *testing.T, token string) (*server.Server, *httptest.Server) {
	t.Helper()
	srv, err := server.New(server.Config{
		DBPath:  filepath.Join(t.TempDir(), "mirror.db"),
		Token:   token,
		Version: "test-version",
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		srv.Close()
	})
	return srv, ts
}

func pushLocal(t *testing.T, s *store.Store, baseURL string, baseRevision int64, force bool) syncapi.Status {
	t.Helper()
	data, err := db.SnapshotBytes(s.DB)
	if err != nil {
		t.Fatal(err)
	}
	client, err := syncer.NewClient(syncer.Config{URL: baseURL, Token: testToken, Device: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	st, err := client.PushUpload(context.Background(), data, baseRevision, force)
	if err != nil {
		t.Fatalf("PushUpload: %v", err)
	}
	return st
}

func doReq(t *testing.T, method, u string, body []byte, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, u, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func authHeader() map[string]string {
	return map[string]string{"Authorization": "Bearer " + testToken}
}

func TestServerAuthDashboardAndWebPages(t *testing.T) {
	srv, ts := testServer(t, testToken)
	// Before any upload, the dashboard still renders with a helpful empty state.
	emptyResp := doReq(t, http.MethodGet, ts.URL+"/", nil, authHeader())
	if emptyResp.StatusCode != http.StatusOK {
		t.Fatalf("empty dashboard = %d", emptyResp.StatusCode)
	}
	if emptyBody := html.UnescapeString(readBody(t, emptyResp)); !strings.Contains(emptyBody, "No snapshot has been synced yet") {
		t.Errorf("empty dashboard missing onboarding note")
	}
	s, _ := newLocalStore(t)
	addTx(t, s, "Morning Coffee", "2027-03-15", 450, "out")
	addTx(t, s, "Side hustle", "2027-03-16", 20000, "in")
	if st := pushLocal(t, s, ts.URL, 0, false); st.Revision != 1 {
		t.Fatalf("push revision = %d, want 1", st.Revision)
	}
	if st := srv.Status(); st.Revision != 1 || st.Device != "laptop" || st.Hash == "" {
		t.Errorf("server status = %+v", st)
	}

	// Health check is public.
	resp := doReq(t, http.MethodGet, ts.URL+"/healthz", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("healthz = %d", resp.StatusCode)
	}
	if body := readBody(t, resp); !strings.Contains(body, `"status":"ok"`) || !strings.Contains(body, "test-version") {
		t.Errorf("healthz body = %s", body)
	}

	// API and MCP require the bearer token.
	for _, path := range []string{syncapi.PathStatus, "/mcp"} {
		resp = doReq(t, http.MethodGet, ts.URL+path, nil, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without auth = %d, want 401", path, resp.StatusCode)
		}
		resp.Body.Close()
	}
	resp = doReq(t, http.MethodGet, ts.URL+syncapi.PathStatus, nil, map[string]string{"Authorization": "Bearer wrong"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status with wrong token = %d, want 401", resp.StatusCode)
	}
	resp.Body.Close()

	// Web requires login or a bearer token.
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := noRedirect.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/login?next=") {
		t.Errorf("unauthenticated web = %d Location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp.Body.Close()

	resp = doReq(t, http.MethodGet, ts.URL+"/", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard = %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Security-Policy") == "" || resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Error("security headers missing")
	}
	body := html.UnescapeString(readBody(t, resp))
	for _, want := range []string{"Overview", "Morning Coffee", "Side hustle", "Net worth", "Cash"} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	if !strings.Contains(body, "revision 1") || !strings.Contains(body, "laptop") {
		t.Errorf("dashboard missing sync metadata:\n%s", body[:min(len(body), 400)])
	}
	for _, want := range []string{"charts-grid", "<svg", "chart-line", "Cash flow", "Net worth", "composition"} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing chart element %q", want)
		}
	}
	if strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "zgotmplz") {
		t.Error("dashboard contains sanitized template placeholder ZgotmplZ")
	}

	resp = doReq(t, http.MethodGet, ts.URL+"/transactions?q=Coffee&direction=out", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("transactions = %d", resp.StatusCode)
	}
	body = html.UnescapeString(readBody(t, resp))
	if !strings.Contains(body, "Morning Coffee") || strings.Contains(body, "Side hustle") {
		t.Errorf("transactions search/filter failed:\n%s", body)
	}
	// Invalid month filter shows an alert but still renders.
	resp = doReq(t, http.MethodGet, ts.URL+"/transactions?month=bad", nil, authHeader())
	body = html.UnescapeString(readBody(t, resp))
	if !strings.Contains(body, "Invalid month filter") {
		t.Errorf("invalid month warning missing")
	}

	resp = doReq(t, http.MethodGet, ts.URL+"/friends", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("friends = %d", resp.StatusCode)
	}
	if body := html.UnescapeString(readBody(t, resp)); !strings.Contains(body, "Friends & splits") {
		t.Errorf("friends page missing heading")
	}

	// Login flow: wrong token 401, correct token sets cookie and opens dashboard.
	resp = doReq(t, http.MethodGet, ts.URL+"/login", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("login page = %d", resp.StatusCode)
	}
	resp.Body.Close()
	form := url.Values{"token": {"wrong"}, "next": {"/transactions"}}.Encode()
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/login", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body = readBody(t, resp)
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "not valid") {
		t.Errorf("wrong login = %d, body has not valid: %v", resp.StatusCode, strings.Contains(body, "not valid"))
	}
	form = url.Values{"token": {testToken}, "next": {"/transactions"}}.Encode()
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/login", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/transactions" {
		t.Fatalf("login redirect = %d Location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "finmgmt_session" {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatal("session cookie missing or not HttpOnly")
	}
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/transactions", nil)
	req.AddCookie(cookie)
	resp, err = noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("cookie-authenticated transactions = %d", resp.StatusCode)
	}
}

func TestSyncConflictForceInvalidAndSnapshotDownload(t *testing.T) {
	_, ts := testServer(t, testToken)
	s, _ := newLocalStore(t)
	addTx(t, s, "Lunch", "2027-03-10", 1200, "out")
	first := pushLocal(t, s, ts.URL, 0, false)
	if first.Revision != 1 || first.UpdatedAt == "" {
		t.Fatalf("first push = %+v", first)
	}

	// Stale base revision conflicts without force.
	data, err := db.SnapshotBytes(s.DB)
	if err != nil {
		t.Fatal(err)
	}
	client, _ := syncer.NewClient(syncer.Config{URL: ts.URL, Token: testToken, Device: "phone"})
	_, err = client.PushUpload(context.Background(), data, 0, false)
	var conflict *syncer.ConflictError
	if !errors.As(err, &conflict) || conflict.Status.Revision != 1 {
		t.Fatalf("stale push err = %v, want ConflictError rev 1", err)
	}

	// Forced push advances the revision and updates data.
	addTx(t, s, "Dinner", "2027-03-11", 3200, "out")
	data, _ = db.SnapshotBytes(s.DB)
	second, err := client.PushUpload(context.Background(), data, 0, true)
	if err != nil {
		t.Fatalf("force push: %v", err)
	}
	if second.Revision != 2 || second.Device != "phone" {
		t.Errorf("force push status = %+v", second)
	}

	// Invalid uploads are rejected without breaking the server.
	bad := doReq(t, http.MethodPost, ts.URL+syncapi.PathSync, []byte("not a database"), map[string]string{
		"Authorization":            "Bearer " + testToken,
		syncapi.HeaderBaseRevision: "2",
		syncapi.HeaderDevice:       "bad",
	})
	if bad.StatusCode != http.StatusBadRequest {
		body := readBody(t, bad)
		t.Errorf("invalid upload = %d (%s), want 400", bad.StatusCode, body)
	} else {
		bad.Body.Close()
	}
	// Missing headers rejected.
	missing := doReq(t, http.MethodPost, ts.URL+syncapi.PathSync, data, authHeader())
	if missing.StatusCode != http.StatusBadRequest {
		t.Errorf("missing base revision = %d, want 400", missing.StatusCode)
	}
	missing.Body.Close()

	// Download snapshot and verify it is a healthy finmgmt database with Dinner.
	resp := doReq(t, http.MethodGet, ts.URL+syncapi.PathSnapshot, nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("snapshot download = %d", resp.StatusCode)
	}
	if resp.Header.Get(syncapi.HeaderRevision) != "2" {
		t.Errorf("snapshot header revision = %q", resp.Header.Get(syncapi.HeaderRevision))
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	snapPath := filepath.Join(t.TempDir(), "pulled.db")
	if err := os.WriteFile(snapPath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := db.VerifyFile(snapPath); err != nil {
		t.Fatalf("pulled snapshot invalid: %v", err)
	}
	d, err := db.Open(snapPath)
	if err != nil {
		t.Fatal(err)
	}
	txs, err := store.New(d).Transactions(store.TransactionFilter{Search: "Dinner"})
	d.Close()
	if err != nil || len(txs) != 1 {
		t.Errorf("pulled snapshot search Dinner = %v, err=%v", txs, err)
	}

	// Server still serves dashboard after rejected uploads.
	resp = doReq(t, http.MethodGet, ts.URL+"/", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Errorf("dashboard after bad upload = %d", resp.StatusCode)
	}
	bodyHTML := html.UnescapeString(readBody(t, resp))
	if !strings.Contains(bodyHTML, "Dinner") {
		t.Errorf("dashboard did not update after force push")
	}
}

func TestServerNoAuthLoopbackAndHostedMCP(t *testing.T) {
	srv, ts := testServer(t, "")
	s, _ := newLocalStore(t)
	addTx(t, s, "Groceries run", "2027-03-12", 2500, "out")
	if st := pushLocal(t, s, ts.URL, 0, false); st.Revision != 1 {
		t.Fatalf("push failed: %+v", st)
	}

	// Without a token, web and status are open.
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("open dashboard = %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "Groceries run") {
		t.Error("dashboard missing transaction")
	}
	resp, err = http.Get(ts.URL + syncapi.PathStatus)
	if err != nil {
		t.Fatal(err)
	}
	var st syncapi.Status
	_ = json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if st.Revision != 1 {
		t.Errorf("open status revision = %d", st.Revision)
	}

	// MCP initialize and tools/list over HTTP; hosted MCP supports reads and writes.
	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	resp = doReq(t, http.MethodPost, ts.URL+"/mcp", []byte(initReq), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mcp initialize = %d", resp.StatusCode)
	}
	body = readBody(t, resp)
	if !strings.Contains(body, `"protocolVersion":"2025-06-18"`) || !strings.Contains(body, `"tools"`) {
		t.Errorf("initialize response = %s", body)
	}
	listReq := `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`
	resp = doReq(t, http.MethodPost, ts.URL+"/mcp", []byte(listReq), map[string]string{"Content-Type": "application/json"})
	body = readBody(t, resp)
	for _, name := range []string{"get_overview", "list_transactions", "add_transaction", "edit_transaction", "delete_transaction"} {
		if !strings.Contains(body, `"`+name+`"`) {
			t.Errorf("tools/list missing %s: %s", name, body)
		}
	}
	callReq := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_transactions","arguments":{"search":"Groceries"}}}`
	resp = doReq(t, http.MethodPost, ts.URL+"/mcp", []byte(callReq), map[string]string{"Content-Type": "application/json"})
	body = readBody(t, resp)
	if !strings.Contains(body, "Groceries run") || strings.Contains(body, `"isError":true`) {
		t.Errorf("tools/call response = %s", body)
	}
	// MCP writes update the server mirror and bump the server revision.
	addReq := `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"add_transaction","arguments":{"account":"Cash","amount":"9.99","description":"MCP Coffee","date":"2027-03-15"}}}`
	resp = doReq(t, http.MethodPost, ts.URL+"/mcp", []byte(addReq), map[string]string{"Content-Type": "application/json"})
	body = readBody(t, resp)
	if !strings.Contains(body, "MCP Coffee") || !strings.Contains(body, "uuid") || strings.Contains(body, `"isError":true`) {
		t.Errorf("MCP add_transaction response = %s", body)
	}
	if st := srv.Status(); st.Revision != 2 {
		t.Errorf("server revision after MCP add = %d, want 2", st.Revision)
	}
	resp = doReq(t, http.MethodGet, ts.URL+"/", nil, authHeader())
	if body := html.UnescapeString(readBody(t, resp)); !strings.Contains(body, "MCP Coffee") {
		t.Error("dashboard does not show MCP-added transaction")
	}
	// GET /mcp is not supported for SSE.
	resp = doReq(t, http.MethodGet, ts.URL+"/mcp", nil, nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp = %d, want 405", resp.StatusCode)
	}
	resp.Body.Close()
}

func mcpTool(t *testing.T, baseURL, token, name string, args map[string]any) map[string]any {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + token}
	if token == "" {
		delete(headers, "Authorization")
	}
	resp := doReq(t, http.MethodPost, baseURL+"/mcp", body, headers)
	raw := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("MCP %s HTTP %d: %s", name, resp.StatusCode, raw)
	}
	var rpc struct {
		Error  any `json:"error"`
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &rpc); err != nil {
		t.Fatalf("decode MCP response: %v (%s)", err, raw)
	}
	if rpc.Error != nil {
		t.Fatalf("MCP %s JSON-RPC error: %v", name, rpc.Error)
	}
	if len(rpc.Result.Content) == 0 {
		t.Fatalf("MCP %s empty result: %s", name, raw)
	}
	if rpc.Result.IsError {
		t.Fatalf("MCP %s tool error: %s", name, rpc.Result.Content[0].Text)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &out); err != nil {
		t.Fatalf("decode MCP %s content: %v (%s)", name, err, rpc.Result.Content[0].Text)
	}
	return out
}

func TestTwoWayMCPSync(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	srv, ts := testServer(t, testToken)
	local, _ := newLocalStore(t)
	if err := syncer.SaveConfig(syncer.Config{URL: ts.URL, Token: testToken, Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := syncer.NewManager(local.DB)
	if err != nil {
		t.Fatal(err)
	}
	addTx(t, local, "Initial", "2027-03-01", 1000, "out")
	ctx := context.Background()
	st, err := mgr.Push(ctx, false)
	if err != nil {
		t.Fatalf("initial push: %v", err)
	}
	if st.Revision != 1 || srv.Status().Revision != 1 {
		t.Fatalf("initial revisions: client %d server %d", st.Revision, srv.Status().Revision)
	}

	// MCP adds a transaction on the server while the local DB has an unsynced
	// offline entry. Manager.Push must apply the server op locally, keep the
	// local entry, and push the merged snapshot.
	added := mcpTool(t, ts.URL, testToken, "add_transaction", map[string]any{
		"account": "Cash", "amount": "25.00", "description": "MCP lunch",
		"category": "Dining", "date": "2027-03-20",
	})
	tx := added["transaction"].(map[string]any)
	remoteUUID := tx["uuid"].(string)
	if remoteUUID == "" {
		t.Fatal("MCP add_transaction did not return a uuid")
	}
	if srv.Status().Revision != 2 {
		t.Fatalf("server revision after MCP add = %d, want 2", srv.Status().Revision)
	}
	addTx(t, local, "Offline coffee", "2027-03-21", 450, "out")
	st, err = mgr.Push(ctx, false)
	if err != nil {
		t.Fatalf("two-way push after MCP add: %v", err)
	}
	if st.Applied != 1 || st.Revision != 3 || srv.Status().Revision != 3 {
		t.Errorf("after merge: status=%+v serverRev=%d", st, srv.Status().Revision)
	}
	mcpTx, err := local.TransactionByUUID(remoteUUID)
	if err != nil {
		t.Fatalf("local missing MCP transaction: %v", err)
	}
	if mcpTx.Description != "MCP lunch" || mcpTx.Amount != 2500 {
		t.Errorf("local MCP transaction = %+v", mcpTx)
	}
	if txs, _ := local.Transactions(store.TransactionFilter{Search: "Offline coffee"}); len(txs) != 1 {
		t.Errorf("local offline entry lost during merge: %v", txs)
	}
	if txs := snapshotTxBySearch(t, ts.URL, testToken, "Offline coffee"); len(txs) != 1 {
		t.Errorf("server snapshot missing local offline entry")
	}
	if txs := snapshotTxBySearch(t, ts.URL, testToken, "MCP lunch"); len(txs) != 1 {
		t.Errorf("server snapshot missing MCP entry")
	}
	// MCP reads preserve the same stable UUID.
	list := mcpTool(t, ts.URL, testToken, "list_transactions", map[string]any{"search": "MCP lunch"})
	listTx := list["transactions"].([]any)[0].(map[string]any)
	if listTx["uuid"] != remoteUUID {
		t.Errorf("MCP list uuid = %v, want %s", listTx["uuid"], remoteUUID)
	}

	// MCP edit applies locally and pushes back.
	mcpTool(t, ts.URL, testToken, "edit_transaction", map[string]any{
		"uuid": remoteUUID, "amount": "30.00", "description": "MCP dinner",
	})
	st, err = mgr.Push(ctx, false)
	if err != nil {
		t.Fatalf("two-way push after MCP edit: %v", err)
	}
	if st.Applied != 1 {
		t.Errorf("edit applied = %d, want 1", st.Applied)
	}
	mcpTx, _ = local.TransactionByUUID(remoteUUID)
	if mcpTx == nil || mcpTx.Description != "MCP dinner" || mcpTx.Amount != 3000 {
		t.Errorf("local after MCP edit = %+v", mcpTx)
	}

	// MCP goals: add and contribute, then sync back.
	addedGoal := mcpTool(t, ts.URL, testToken, "add_goal", map[string]any{
		"name": "MCP goal", "target": "500", "saved": "50", "due_date": "2027-06-01",
	})
	goalUUID := addedGoal["goal"].(map[string]any)["uuid"].(string)
	if _, err := mgr.Push(ctx, false); err != nil {
		t.Fatalf("push after MCP goal add: %v", err)
	}
	g, err := local.GoalByUUID(goalUUID)
	if err != nil || g.Name != "MCP goal" || g.Target != 50000 || g.Saved != 5000 {
		t.Errorf("local goal after MCP add = %+v err=%v", g, err)
	}
	mcpTool(t, ts.URL, testToken, "contribute_goal", map[string]any{"uuid": goalUUID, "amount": "25"})
	st, err = mgr.Push(ctx, false)
	if err != nil {
		t.Fatalf("push after MCP goal contribute: %v", err)
	}
	if st.Applied != 1 {
		t.Errorf("goal contribute applied = %d, want 1", st.Applied)
	}
	g, err = local.GoalByUUID(goalUUID)
	if err != nil || g.Saved != 7500 {
		t.Errorf("local goal after MCP contribute = %+v err=%v", g, err)
	}

	// MCP delete removes the local transaction on next sync.
	mcpTool(t, ts.URL, testToken, "delete_transaction", map[string]any{"uuid": remoteUUID})
	st, err = mgr.Push(ctx, false)
	if err != nil {
		t.Fatalf("push after MCP delete: %v", err)
	}
	if st.Applied != 1 {
		t.Errorf("delete applied = %d, want 1", st.Applied)
	}
	if _, err := local.TransactionByUUID(remoteUUID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("local transaction after MCP delete: err=%v", err)
	}

	// After the final push the server should have a full snapshot with no
	// pending operation log for this client.
	client, _ := syncer.NewClient(syncer.Config{URL: ts.URL, Token: testToken, Device: "laptop"})
	changes, err := client.Changes(ctx, mgr.State().Revision)
	if err != nil {
		t.Fatalf("Changes after final push: %v", err)
	}
	if changes.Reset || len(changes.Ops) != 0 || changes.Revision != mgr.State().Revision {
		t.Errorf("changes after final push = %+v (state rev %d)", changes, mgr.State().Revision)
	}
}

func snapshotTxBySearch(t *testing.T, baseURL, token, search string) []model.Transaction {
	t.Helper()
	client, err := syncer.NewClient(syncer.Config{URL: baseURL, Token: token, Device: "verify"})
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := client.DownloadSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "snap.db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	txs, err := store.New(d).Transactions(store.TransactionFilter{Search: search, Limit: 0})
	if err != nil {
		t.Fatal(err)
	}
	return txs
}

func TestServerOpsPersistAcrossRestartAndApply(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	dbPath := filepath.Join(t.TempDir(), "mirror.db")
	srv1, err := server.New(server.Config{DBPath: dbPath, Token: testToken, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	ts1 := httptest.NewServer(srv1.Handler())
	added := mcpTool(t, ts1.URL, testToken, "add_transaction", map[string]any{
		"account": "Cash", "amount": "5.00", "description": "Persisted MCP",
		"date": "2027-03-15",
	})
	remoteUUID := added["transaction"].(map[string]any)["uuid"].(string)
	if srv1.Status().Revision != 1 || srv1.Status().SnapshotRevision != 0 {
		t.Fatalf("srv1 status = %+v", srv1.Status())
	}
	ts1.Close()
	if err := srv1.Close(); err != nil {
		t.Fatal(err)
	}

	srv2, err := server.New(server.Config{DBPath: dbPath, Token: testToken, Version: "test"})
	if err != nil {
		t.Fatalf("reopen server: %v", err)
	}
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	if st := srv2.Status(); st.Revision != 1 || st.SnapshotRevision != 0 {
		t.Fatalf("srv2 status after restart = %+v", st)
	}
	client, err := syncer.NewClient(syncer.Config{URL: ts2.URL, Token: testToken, Device: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	changes, err := client.Changes(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if changes.Reset || changes.Revision != 1 || len(changes.Ops) != 1 || changes.Ops[0].Kind != syncapi.OpAddTransaction {
		t.Fatalf("changes after restart = %+v", changes)
	}

	// A fresh local client applies the persisted op and completes the loop.
	local, _ := newLocalStore(t)
	if err := syncer.SaveConfig(syncer.Config{URL: ts2.URL, Token: testToken, Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := syncer.NewManager(local.DB)
	if err != nil {
		t.Fatal(err)
	}
	st, err := mgr.Push(context.Background(), false)
	if err != nil {
		t.Fatalf("manager push after restart: %v", err)
	}
	if st.Applied != 1 || st.Revision != 2 {
		t.Errorf("push status = %+v, want Applied=1 Revision=2", st)
	}
	tx, err := local.TransactionByUUID(remoteUUID)
	if err != nil || tx.Description != "Persisted MCP" {
		t.Errorf("local applied tx = %+v err=%v", tx, err)
	}
	if srv2.Status().SnapshotRevision != 2 || srv2.Status().Revision != 2 {
		t.Errorf("server after client sync = %+v", srv2.Status())
	}
}

func TestThemeSwitchCookie(t *testing.T) {
	_, ts := testServer(t, "")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	resp, err := client.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body := html.UnescapeString(readBody(t, resp))
	if !strings.Contains(body, `<html lang="en" data-theme="auto">`) {
		t.Errorf("default theme should be auto")
	}
	for _, want := range []string{"theme-switch", `name="theme" value="light"`, `name="theme" value="dark"`, `aria-pressed="true">Auto<`} {
		if !strings.Contains(body, want) {
			t.Errorf("theme switch missing %q", want)
		}
	}

	// An explicit cookie selects the theme server-side.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/", nil)
	req.AddCookie(&http.Cookie{Name: "finmgmt_theme", Value: "light"})
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if body := readBody(t, resp); !strings.Contains(body, `<html lang="en" data-theme="light">`) {
		t.Error("light cookie did not set data-theme=light")
	}

	// POST /theme stores the choice and redirects back safely.
	form := url.Values{"theme": {"dark"}, "next": {"/transactions?month=2027-01"}}.Encode()
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/theme", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/transactions?month=2027-01" {
		t.Errorf("theme POST = %d Location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	var theme *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "finmgmt_theme" {
			theme = c
		}
	}
	if theme == nil || theme.Value != "dark" || !theme.HttpOnly || theme.Path != "/" || theme.MaxAge <= 0 {
		t.Errorf("theme cookie = %+v", theme)
	}

	// Unsafe next is normalized to "/" and invalid themes are rejected.
	form = url.Values{"theme": {"light"}, "next": {"//evil.example"}}.Encode()
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/theme", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.Header.Get("Location") != "/" {
		t.Errorf("unsafe next redirect = %q, want /", resp.Header.Get("Location"))
	}
	form = url.Values{"theme": {"neon"}}.Encode()
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/theme", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid theme status = %d, want 400", resp.StatusCode)
	}
}

func TestDashboardRecentLimitAndMonthSelection(t *testing.T) {
	_, ts := testServer(t, testToken)
	s, _ := newLocalStore(t)
	for i := 1; i <= 7; i++ {
		addTx(t, s, fmt.Sprintf("Recent %d", i), fmt.Sprintf("2027-%02d-01", i), int64(i)*100, "out")
	}
	addTx(t, s, "March salary", "2027-03-05", 200000, "in")
	if st := pushLocal(t, s, ts.URL, 0, false); st.Revision != 1 {
		t.Fatalf("push failed: %+v", st)
	}

	resp := doReq(t, http.MethodGet, ts.URL+"/?month=2027-03", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard month = %d", resp.StatusCode)
	}
	body := html.UnescapeString(readBody(t, resp))
	for _, want := range []string{
		`<input type="month" name="month" value="2027-03"`,
		`href="/?month=2027-02"`,
		`href="/?month=2027-04"`,
		"March 2027", "$2,000.00", "$3.00",
		"Recent 7", "Recent 6", "Recent 5", "Recent 4", "March salary",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	// Recent transactions are limited to the newest five.
	for _, unwanted := range []string{"Recent 1", "Recent 2", "Recent 3"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("dashboard should not show %q after limit 5", unwanted)
		}
	}

	resp = doReq(t, http.MethodGet, ts.URL+"/?month=bad", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("invalid month dashboard = %d", resp.StatusCode)
	}
	body = html.UnescapeString(readBody(t, resp))
	if !strings.Contains(body, "Invalid month") {
		t.Error("invalid month alert missing")
	}
}

func TestDashboardInsightsAndCharts(t *testing.T) {
	_, ts := testServer(t, testToken)
	s, _ := newLocalStore(t)
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	savingsID, err := s.AddAccount("Savings", "savings", 0)
	if err != nil {
		t.Fatal(err)
	}
	cat := func(name string) int64 {
		c, err := s.CategoryByName(name)
		if err != nil {
			t.Fatalf("category %s: %v", name, err)
		}
		return c.ID
	}
	add := func(catName string, amount int64, dir, desc, date string) {
		id := cat(catName)
		if _, err := s.AddTransaction(model.NewTransaction{
			AccountID: acc.ID, CategoryID: &id, Amount: amount, Direction: dir,
			Description: desc, Date: date,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// February baseline.
	add("Salary", 3000_00, "in", "Feb salary", "2027-02-01")
	add("Housing", 1000_00, "out", "Feb rent", "2027-02-02")
	// March: income $3,200, spending $1,570 (plus a $500 transfer to ignore).
	add("Salary", 3200_00, "in", "Mar salary", "2027-03-01")
	add("Housing", 1200_00, "out", "Mar rent", "2027-03-02")
	add("Dining", 300_00, "out", "Dinner", "2027-03-05")
	add("Transport", 50_00, "out", "Taxi", "2027-03-05")
	add("Dining", 20_00, "out", "Lunch", "2027-03-10")
	if _, err := s.AddTransfer(acc.ID, savingsID, 500_00, "2027-03-15", "Monthly savings"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBudget(cat("Dining"), 400_00); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddGoal("Trip", 1000_00, 250_00, "", ""); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	utilCat := cat("Utilities")
	if _, err := s.AddBill(model.NewBill{
		Name: "Internet", AccountID: acc.ID, CategoryID: &utilCat,
		Amount: 59_99, Frequency: "monthly", NextDue: now.AddDate(0, 0, 2).Format("2006-01-02"),
	}); err != nil {
		t.Fatal(err)
	}
	if st := pushLocal(t, s, ts.URL, 0, false); st.Revision != 1 {
		t.Fatalf("push failed: %+v", st)
	}

	resp := doReq(t, http.MethodGet, ts.URL+"/?month=2027-03", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard = %d", resp.StatusCode)
	}
	body := html.UnescapeString(readBody(t, resp))
	for _, want := range []string{
		// KPI cards, deltas and sparklines.
		`class="cards kpi"`, "Savings rate", "50%", "gauge",
		"+$200.00 vs Feb", "+$570.00 vs Feb", "spark-line spark-in", "spark-line spark-out",
		// Daily spending heatmap.
		"Daily spending", "heat-grid", "heat-cell heat-4", "heat-cell heat-2", "heat-cell heat-1",
		"heat-cell heat-quiet", `title="Mar 2 · $1,200.00"`, `title="Mar 5 · $350.00"`,
		"Peak day", "Mar 2 · $1,200.00", "$523.33", "No-spend days", ">28<",
		// Category donut.
		"Spending by category", "donut-svg", "donut-track", "donut-seg seg-1",
		"<title>Housing: $1,200.00 (76%)</title>", "Top category", "Housing · 76%",
		"donut-center", "$1,570.00",
		// Budgets, goals and bills detail.
		"80%", "close to limit", `class="warn"`,
		"25%", "Left $750.00",
		"in 2d",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	if strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "<script") {
		t.Error("dashboard contains unsafe output")
	}
}

func TestReportsPageAndPDFDownloads(t *testing.T) {
	_, ts := testServer(t, testToken)
	s, _ := newLocalStore(t)
	addTx(t, s, "Salary Jan", "2027-01-01", 320000, "in")
	addTx(t, s, "Rent Jan", "2027-01-02", 120000, "out")
	addTx(t, s, "Coffee Feb", "2027-02-03", 450, "out")
	addTx(t, s, "Old expense", "2026-12-31", 5000, "out")
	if st := pushLocal(t, s, ts.URL, 0, false); st.Revision != 1 {
		t.Fatalf("push failed: %+v", st)
	}

	resp := doReq(t, http.MethodGet, ts.URL+"/reports?year=2027", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reports page = %d", resp.StatusCode)
	}
	body := html.UnescapeString(readBody(t, resp))
	for _, want := range []string{
		"Yearly reports", "Monthly breakdown", "January", "February",
		"Download 2027 PDF", "/reports/yearly.pdf?year=2027",
		"/reports/monthly.pdf?month=2027-01",
		"/?month=2027-01",
		"Spending by category", "Income by category",
		"$3,200.00", "$1,204.50", "+$1,995.50",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("reports page missing %q", want)
		}
	}
	if strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "zgotmplz") {
		t.Error("reports page contains sanitized template placeholder")
	}

	resp = doReq(t, http.MethodGet, ts.URL+"/reports?year=bad", nil, authHeader())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("invalid year page = %d", resp.StatusCode)
	}
	if body := html.UnescapeString(readBody(t, resp)); !strings.Contains(body, "Invalid year") {
		t.Error("invalid year alert missing")
	}

	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	unauth, err := noRedirect.Get(ts.URL + "/reports")
	if err != nil {
		t.Fatal(err)
	}
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusSeeOther || !strings.HasPrefix(unauth.Header.Get("Location"), "/login?next=") {
		t.Errorf("unauthenticated reports = %d Location=%q", unauth.StatusCode, unauth.Header.Get("Location"))
	}

	for _, tc := range []struct {
		path     string
		filename string
	}{
		{"/reports/monthly.pdf?month=2027-01", "finmgmt-2027-01.pdf"},
		{"/reports/yearly.pdf?year=2027", "finmgmt-2027.pdf"},
	} {
		resp = doReq(t, http.MethodGet, ts.URL+tc.path, nil, authHeader())
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			t.Fatalf("%s = %d: %s", tc.path, resp.StatusCode, body)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "application/pdf" {
			t.Errorf("%s content type = %q, want application/pdf", tc.path, ct)
		}
		if cd := resp.Header.Get("Content-Disposition"); cd != `attachment; filename="`+tc.filename+`"` {
			t.Errorf("%s disposition = %q", tc.path, cd)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s cache control = %q", tc.path, cc)
		}
		pdf, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !bytes.HasPrefix(pdf, []byte("%PDF-1.")) || !bytes.Contains(pdf, []byte("%%EOF")) {
			t.Errorf("%s is not a complete PDF", tc.path)
		}
	}

	for _, bad := range []string{"/reports/monthly.pdf?month=bad", "/reports/yearly.pdf?year=bad"} {
		resp = doReq(t, http.MethodGet, ts.URL+bad, nil, authHeader())
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", bad, resp.StatusCode)
		}
	}
}
