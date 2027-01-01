package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestServerNoAuthLoopbackAndHostedMCPReadOnly(t *testing.T) {
	_, ts := testServer(t, "")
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

	// MCP initialize and tools/list over HTTP; hosted mode is read-only.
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
	if !strings.Contains(body, `"get_overview"`) || !strings.Contains(body, `"list_transactions"`) {
		t.Errorf("tools/list missing read tools: %s", body)
	}
	if strings.Contains(body, `"add_transaction"`) || strings.Contains(body, `"delete_transaction"`) {
		t.Errorf("hosted MCP should be read-only, got: %s", body)
	}
	callReq := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_transactions","arguments":{"search":"Groceries"}}}`
	resp = doReq(t, http.MethodPost, ts.URL+"/mcp", []byte(callReq), map[string]string{"Content-Type": "application/json"})
	body = readBody(t, resp)
	if !strings.Contains(body, "Groceries run") || strings.Contains(body, `"isError":true`) {
		t.Errorf("tools/call response = %s", body)
	}
	// GET /mcp is not supported for SSE.
	resp = doReq(t, http.MethodGet, ts.URL+"/mcp", nil, nil)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp = %d, want 405", resp.StatusCode)
	}
	resp.Body.Close()
}
