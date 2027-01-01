package tui

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/server"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncer"
)

func TestSyncBadgeLocalOnlyAndUnconfiguredControls(t *testing.T) {
	a := testApp(t)
	if out := a.View(); !strings.Contains(out, "local only") {
		t.Errorf("bottom bar should show local only:\n%s", out)
	}
	if cmd := a.Init(); cmd != nil {
		t.Error("Init should not start sync loop when sync is not configured")
	}
	// ctrl+s without sync configured reports an error status.
	m, _ := a.Update(key("ctrl+s"))
	a = m.(App)
	if !a.isErr || !strings.Contains(a.status, "sync not configured") {
		t.Errorf("unconfigured ctrl+s status = %q isErr=%v", a.status, a.isErr)
	}
	// Palette Sync now also reports the configuration hint in the form.
	a = send(t, a, "ctrl+k", "sync", "enter")
	if a.form == nil || !strings.Contains(a.form.err, "sync not configured") {
		t.Fatalf("palette sync should keep form open with hint, form=%v", a.form)
	}
}

func TestSyncLifecycleInBottomBar(t *testing.T) {
	syncDir := t.TempDir()
	t.Setenv("FINMGMT_DIR", syncDir)
	t.Setenv("FINMGMT_SERVER_URL", "")
	t.Setenv("FINMGMT_SERVER_TOKEN", "")
	t.Setenv("FINMGMT_DEVICE", "")

	srv, err := server.New(server.Config{
		DBPath: filepath.Join(t.TempDir(), "mirror.db"), Token: "tok", Version: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	a := testApp(t)
	if err := syncer.SaveConfig(syncer.Config{URL: ts.URL, Token: "tok", Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := syncer.NewManager(a.store.DB)
	if err != nil {
		t.Fatal(err)
	}
	a = New(a.store, WithSync(mgr))
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a = m.(App)
	if cmd := a.Init(); cmd == nil {
		t.Error("Init should start the sync loop when sync is configured")
	}
	if out := a.View(); !strings.Contains(out, "unsynced") {
		t.Errorf("new configured DB should show unsynced:\n%s", out)
	}

	// Manual sync via ctrl+s.
	acc, err := a.store.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 450, Direction: "out", Description: "Coffee", Date: "2027-03-15",
	}); err != nil {
		t.Fatal(err)
	}
	m, cmd := a.Update(key("ctrl+s"))
	a = m.(App)
	if cmd == nil || !a.syncInFlight {
		t.Fatalf("ctrl+s did not start sync (cmd=%v inFlight=%v)", cmd != nil, a.syncInFlight)
	}
	if out := a.View(); !strings.Contains(out, "syncing") {
		t.Errorf("view should show syncing while push is in flight:\n%s", out)
	}
	msg := cmd()
	if _, ok := msg.(syncDoneMsg); !ok {
		t.Fatalf("sync cmd returned %T, want syncDoneMsg", msg)
	}
	m, _ = a.Update(msg)
	a = m.(App)
	if a.syncInFlight || a.syncConflict {
		t.Errorf("sync flags after success: inFlight=%v conflict=%v", a.syncInFlight, a.syncConflict)
	}
	if a.syncStatus.State != "synced" || a.syncStatus.Revision != 1 {
		t.Errorf("sync status = %+v", a.syncStatus)
	}
	if a.status != "Synced revision 1" || a.isErr {
		t.Errorf("status = %q isErr=%v", a.status, a.isErr)
	}
	out := a.View()
	if !strings.Contains(out, "synced") || !strings.Contains(out, "Synced revision 1") {
		t.Errorf("view after sync missing badge/status:\n%s", out)
	}
	if st := srv.Status(); st.Revision != 1 || st.Device != "laptop" {
		t.Errorf("server status = %+v", st)
	}

	// A local write makes the manager dirty; the tick starts an automatic push.
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 1200, Direction: "out", Description: "Lunch", Date: "2027-03-16",
	}); err != nil {
		t.Fatal(err)
	}
	dirty, err := mgr.Dirty()
	if err != nil || !dirty {
		t.Fatalf("Dirty after local write = %v (err=%v), want true", dirty, err)
	}
	m, tickCmd := a.Update(syncTickMsg{})
	a = m.(App)
	if tickCmd == nil || !a.syncInFlight {
		t.Fatalf("tick should start automatic sync (cmd=%v inFlight=%v)", tickCmd != nil, a.syncInFlight)
	}
	// The returned batch holds the push command followed by the next tick.
	// Execute only the push command.
	batch, ok := tickCmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("tick returned %T, want tea.BatchMsg", tickCmd())
	}
	msg = batch[0]()
	if _, ok := msg.(syncDoneMsg); !ok {
		t.Fatalf("batch[0] returned %T, want syncDoneMsg", msg)
	}
	m, _ = a.Update(msg)
	a = m.(App)
	if a.syncStatus.State != "synced" || a.syncStatus.Revision != 2 {
		t.Errorf("sync status after auto push = %+v", a.syncStatus)
	}
	if st := srv.Status(); st.Revision != 2 {
		t.Errorf("server revision after auto push = %d, want 2", st.Revision)
	}

	// Another device force-pushes revision 3 while local has unsynced changes.
	otherPath := filepath.Join(t.TempDir(), "other.db")
	od, err := db.Open(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	os := store.New(od)
	if err := os.Seed(); err != nil {
		t.Fatal(err)
	}
	oacc, _ := os.AccountByName("Cash")
	if _, err := os.AddTransaction(model.NewTransaction{
		AccountID: oacc.ID, Amount: 999, Direction: "out", Description: "Remote", Date: "2027-03-17",
	}); err != nil {
		t.Fatal(err)
	}
	snap, err := db.SnapshotBytes(od)
	if err != nil {
		t.Fatal(err)
	}
	od.Close()
	client, err := syncer.NewClient(syncer.Config{URL: ts.URL, Token: "tok", Device: "phone"})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := client.PushUpload(context.Background(), snap, 0, true); err != nil || st.Revision != 3 {
		t.Fatalf("other device push = %+v err=%v", st, err)
	}
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 300, Direction: "out", Description: "Local", Date: "2027-03-18",
	}); err != nil {
		t.Fatal(err)
	}
	m, cmd = a.Update(key("ctrl+s"))
	a = m.(App)
	msg = cmd()
	m, _ = a.Update(msg)
	a = m.(App)
	if !a.syncConflict || !a.isErr || !strings.Contains(a.status, "Sync failed") {
		t.Errorf("conflict handling: conflict=%v status=%q isErr=%v", a.syncConflict, a.status, a.isErr)
	}
	if out := a.View(); !strings.Contains(out, "sync conflict") {
		t.Errorf("view should show conflict badge:\n%s", out)
	}
	// While in conflict, ticks schedule only the timer and do not retry automatically.
	m, tickCmd = a.Update(syncTickMsg{})
	a = m.(App)
	if tickCmd == nil || a.syncInFlight {
		t.Errorf("tick during conflict: cmd=%v inFlight=%v", tickCmd != nil, a.syncInFlight)
	}
}

type flakySyncServer struct {
	srv     *http.Server
	ln      net.Listener
	handler http.Handler
	offline atomic.Bool
	url     string
}

func newFlakySyncServer(t *testing.T, handler http.Handler) *flakySyncServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fs := &flakySyncServer{ln: ln, handler: handler, url: "http://" + ln.Addr().String()}
	fs.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fs.offline.Load() {
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		fs.handler.ServeHTTP(w, r)
	})}
	go func() { _ = fs.srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = fs.srv.Close()
		_ = ln.Close()
	})
	return fs
}

func syncDoneFromCmd(t *testing.T, cmd tea.Cmd) syncDoneMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a sync command, got nil")
	}
	msg := cmd()
	if done, ok := msg.(syncDoneMsg); ok {
		return done
	}
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("sync command returned %T, want syncDoneMsg or tea.BatchMsg", msg)
	}
	ch := make(chan tea.Msg, len(batch)+1)
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		go func(c tea.Cmd) { ch <- c() }(sub)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m := <-ch:
			if done, ok := m.(syncDoneMsg); ok {
				return done
			}
		case <-deadline:
			t.Fatal("timed out waiting for syncDoneMsg")
		}
	}
}

func addTxThroughForm(t *testing.T, a *App, amount, desc string) tea.Cmd {
	t.Helper()
	*a = send(t, *a, "2", "n")
	keys := []string{amount, "tab", desc, "tab", "tab", "right", "tab", "tab", "tab", "tab"}
	for _, k := range keys {
		m, _ := a.Update(key(k))
		*a = m.(App)
	}
	m, cmd := a.Update(key("enter"))
	*a = m.(App)
	if a.form != nil {
		t.Fatalf("transaction form did not close: %q", a.form.err)
	}
	if a.isErr {
		t.Fatalf("transaction form failed: %s", a.status)
	}
	return cmd
}

func snapshotTx(t *testing.T, baseURL, search string) []model.Transaction {
	t.Helper()
	client, err := syncer.NewClient(syncer.Config{URL: baseURL, Token: "tok", Device: "verify"})
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := client.DownloadSnapshot(context.Background())
	if err != nil {
		t.Fatalf("DownloadSnapshot: %v", err)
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

func TestAutoSyncAfterEntryAndOfflineQueue(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	t.Setenv("FINMGMT_SERVER_URL", "")
	t.Setenv("FINMGMT_SERVER_TOKEN", "")
	t.Setenv("FINMGMT_DEVICE", "")

	srv, err := server.New(server.Config{
		DBPath: filepath.Join(t.TempDir(), "mirror.db"), Token: "tok", Version: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	flaky := newFlakySyncServer(t, srv.Handler())

	a := testApp(t)
	if err := syncer.SaveConfig(syncer.Config{URL: flaky.url, Token: "tok", Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := syncer.NewManager(a.store.DB)
	if err != nil {
		t.Fatal(err)
	}
	a = New(a.store, WithSync(mgr))
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a = m.(App)

	// Initial sync so we start clean.
	m, cmd := a.Update(key("ctrl+s"))
	a = m.(App)
	m, _ = a.Update(syncDoneFromCmd(t, cmd))
	a = m.(App)
	if a.syncStatus.Revision != 1 || srv.Status().Revision != 1 {
		t.Fatalf("initial sync revision = local %d server %d, want 1", a.syncStatus.Revision, srv.Status().Revision)
	}

	// Adding an entry through the TUI starts a push immediately.
	cmd = addTxThroughForm(t, &a, "4.50", "Coffee")
	if !a.syncInFlight {
		t.Fatal("saving a transaction should start syncing immediately")
	}
	done := syncDoneFromCmd(t, cmd)
	if done.err != nil {
		t.Fatalf("auto sync after entry failed: %v", done.err)
	}
	m, _ = a.Update(done)
	a = m.(App)
	if a.syncInFlight || a.syncOffline || a.syncStatus.State != "synced" || a.syncStatus.Revision != 2 {
		t.Errorf("after auto sync: inFlight=%v offline=%v status=%+v", a.syncInFlight, a.syncOffline, a.syncStatus)
	}
	if srv.Status().Revision != 2 {
		t.Errorf("server revision after entry = %d, want 2", srv.Status().Revision)
	}
	if txs := snapshotTx(t, flaky.url, "Coffee"); len(txs) != 1 {
		t.Errorf("Coffee should be in server snapshot, got %d transaction(s)", len(txs))
	}

	// While offline, saving an entry queues it instead of failing the form.
	flaky.offline.Store(true)
	cmd = addTxThroughForm(t, &a, "3.25", "Tea")
	if !a.syncInFlight {
		t.Fatal("online-looking save should attempt a sync")
	}
	done = syncDoneFromCmd(t, cmd)
	if done.err == nil {
		t.Fatal("expected offline sync error")
	}
	m, _ = a.Update(done)
	a = m.(App)
	if !a.syncOffline || a.syncConflict {
		t.Errorf("offline flags: offline=%v conflict=%v", a.syncOffline, a.syncConflict)
	}
	if a.syncStatus.State != "error" {
		t.Errorf("status while offline = %q, want error", a.syncStatus.State)
	}
	if a.syncBackoff != syncRetryInitial || a.syncRetryAfter.IsZero() {
		t.Errorf("offline backoff = %v retryAfter=%v", a.syncBackoff, a.syncRetryAfter)
	}
	out := a.View()
	if !strings.Contains(out, "offline") || !strings.Contains(out, "queued") || !strings.Contains(out, "Transaction added") {
		t.Errorf("view should show offline queued badge and keep status:\n%s", out)
	}
	if srv.Status().Revision != 2 {
		t.Errorf("server revision while offline = %d, want 2", srv.Status().Revision)
	}

	// Another entry while offline is saved locally and queued without hammering the server.
	beforeRetry := a.syncRetryAfter
	cmd = addTxThroughForm(t, &a, "2.00", "Snack")
	_ = cmd
	if a.syncInFlight {
		t.Fatal("offline backoff should suppress an immediate retry for another entry")
	}
	if !a.syncRetryAfter.Equal(beforeRetry) {
		t.Errorf("offline retry deadline changed unexpectedly")
	}
	if out := a.View(); !strings.Contains(out, "queued") {
		t.Errorf("queued badge missing after offline entry:\n%s", out)
	}

	// The tick before backoff expires does not attempt a push.
	m, tickCmd := a.Update(syncTickMsg{})
	a = m.(App)
	if a.syncInFlight {
		t.Fatal("tick should wait for backoff while offline")
	}
	if tickCmd == nil {
		t.Fatal("tick should still schedule the next timer")
	}

	// Back online: the next tick retries and syncs all queued entries.
	flaky.offline.Store(false)
	a.syncRetryAfter = time.Time{}
	m, tickCmd = a.Update(syncTickMsg{})
	a = m.(App)
	if !a.syncInFlight {
		t.Fatal("tick after connectivity returns should start a sync")
	}
	batch, ok := tickCmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("tick command = %T, want tea.BatchMsg", tickCmd)
	}
	done, ok = batch[0]().(syncDoneMsg)
	if !ok {
		t.Fatalf("tick batch[0] returned %T, want syncDoneMsg", batch[0]())
	}
	if done.err != nil {
		t.Fatalf("reconnect sync failed: %v", done.err)
	}
	m, _ = a.Update(done)
	a = m.(App)
	if a.syncOffline || a.syncStatus.State != "synced" || a.syncStatus.Revision != 3 {
		t.Errorf("after reconnect sync: offline=%v status=%+v", a.syncOffline, a.syncStatus)
	}
	if srv.Status().Revision != 3 {
		t.Errorf("server revision after reconnect = %d, want 3", srv.Status().Revision)
	}
	for _, desc := range []string{"Tea", "Snack"} {
		if txs := snapshotTx(t, flaky.url, desc); len(txs) != 1 {
			t.Errorf("queued entry %q missing from server snapshot: %d", desc, len(txs))
		}
	}
	if out := a.View(); !strings.Contains(out, "synced") {
		t.Errorf("view should show synced after reconnect:\n%s", out)
	}
}

func TestTUIAppliesServerMCPChange(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	t.Setenv("FINMGMT_SERVER_URL", "")
	t.Setenv("FINMGMT_SERVER_TOKEN", "")
	t.Setenv("FINMGMT_DEVICE", "")
	srv, err := server.New(server.Config{
		DBPath: filepath.Join(t.TempDir(), "mirror.db"), Token: "tok", Version: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	a := testApp(t)
	if err := syncer.SaveConfig(syncer.Config{URL: ts.URL, Token: "tok", Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := syncer.NewManager(a.store.DB)
	if err != nil {
		t.Fatal(err)
	}
	a = New(a.store, WithSync(mgr))
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a = m.(App)

	// Initial push.
	m, cmd := a.Update(key("ctrl+s"))
	a = m.(App)
	m, _ = a.Update(syncDoneFromCmd(t, cmd))
	a = m.(App)

	// MCP adds a transaction on the hosted server.
	date := time.Now().Format("2006-01-02")
	payload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"add_transaction","arguments":{"account":"Cash","amount":"7.00","description":"From MCP","date":"` + date + `"}}}`
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("MCP write HTTP %d", resp.StatusCode)
	}

	// Next sync applies the server change locally and refreshes the screen.
	m, cmd = a.Update(key("ctrl+s"))
	a = m.(App)
	done := syncDoneFromCmd(t, cmd)
	if done.err != nil {
		t.Fatalf("TUI sync after MCP write: %v", done.err)
	}
	if done.status.Applied != 1 {
		t.Errorf("applied = %d, want 1", done.status.Applied)
	}
	m, _ = a.Update(done)
	a = m.(App)
	if !strings.Contains(a.status, "applied 1 server change") {
		t.Errorf("status = %q, want applied notice", a.status)
	}
	a = send(t, a, "2")
	if out := a.View(); !strings.Contains(out, "From MCP") {
		t.Errorf("transaction screen should refresh with MCP change:\n%s", out)
	}
}

func TestTransientHTTPErrorAutoRetries(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	t.Setenv("FINMGMT_SERVER_URL", "")
	t.Setenv("FINMGMT_SERVER_TOKEN", "")
	t.Setenv("FINMGMT_DEVICE", "")
	srv, err := server.New(server.Config{
		DBPath: filepath.Join(t.TempDir(), "mirror.db"), Token: "tok", Version: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	var fail atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "upgrading", http.StatusNotFound)
			return
		}
		srv.Handler().ServeHTTP(w, r)
	}))
	defer ts.Close()

	a := testApp(t)
	if err := syncer.SaveConfig(syncer.Config{URL: ts.URL, Token: "tok", Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := syncer.NewManager(a.store.DB)
	if err != nil {
		t.Fatal(err)
	}
	a = New(a.store, WithSync(mgr))
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a = m.(App)
	m, cmd := a.Update(key("ctrl+s"))
	a = m.(App)
	m, _ = a.Update(syncDoneFromCmd(t, cmd))
	a = m.(App)
	if a.syncStatus.Revision != 1 {
		t.Fatalf("initial sync revision = %d", a.syncStatus.Revision)
	}

	// Simulate an old/upgrading server returning 404: the TUI shows an error
	// but keeps retrying with backoff instead of requiring manual ctrl+s.
	acc, _ := a.store.AccountByName("Cash")
	if _, err := a.store.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 450, Direction: "out", Description: "Coffee", Date: "2027-03-15",
	}); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	m, cmd = a.Update(key("ctrl+s"))
	a = m.(App)
	done := syncDoneFromCmd(t, cmd)
	if done.err == nil {
		t.Fatal("expected HTTP 404 sync error")
	}
	m, _ = a.Update(done)
	a = m.(App)
	if !a.syncRetryable || a.syncOffline || a.syncConflict {
		t.Errorf("transient flags: retryable=%v offline=%v conflict=%v", a.syncRetryable, a.syncOffline, a.syncConflict)
	}
	if a.syncBackoff != syncRetryInitial || a.syncRetryAfter.IsZero() {
		t.Errorf("retry backoff = %v retryAfter=%v", a.syncBackoff, a.syncRetryAfter)
	}
	if out := a.View(); !strings.Contains(out, "sync error") {
		t.Errorf("view should show sync error badge:\n%s", out)
	}

	// Server comes back; the next tick after backoff retries and succeeds.
	fail.Store(false)
	a.syncRetryAfter = time.Time{}
	m, tickCmd := a.Update(syncTickMsg{})
	a = m.(App)
	if !a.syncInFlight {
		t.Fatal("tick should retry a transient sync error")
	}
	batch, ok := tickCmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("tick command = %T, want tea.BatchMsg", tickCmd)
	}
	done, ok = batch[0]().(syncDoneMsg)
	if !ok {
		t.Fatalf("batch[0] returned %T", batch[0]())
	}
	if done.err != nil {
		t.Fatalf("retry failed: %v", done.err)
	}
	m, _ = a.Update(done)
	a = m.(App)
	if a.syncRetryable || a.syncStatus.State != "synced" || a.syncStatus.Revision != 2 {
		t.Errorf("after retry: retryable=%v status=%+v", a.syncRetryable, a.syncStatus)
	}
}

func TestTUIAutoPullsMCPChangesWhenClean(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	t.Setenv("FINMGMT_SERVER_URL", "")
	t.Setenv("FINMGMT_SERVER_TOKEN", "")
	t.Setenv("FINMGMT_DEVICE", "")
	srv, err := server.New(server.Config{
		DBPath: filepath.Join(t.TempDir(), "mirror.db"), Token: "tok", Version: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	a := testApp(t)
	if err := syncer.SaveConfig(syncer.Config{URL: ts.URL, Token: "tok", Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	mgr, err := syncer.NewManager(a.store.DB)
	if err != nil {
		t.Fatal(err)
	}
	a = New(a.store, WithSync(mgr))
	m, _ := a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a = m.(App)
	m, cmd := a.Update(key("ctrl+s"))
	a = m.(App)
	m, _ = a.Update(syncDoneFromCmd(t, cmd))
	a = m.(App)
	if a.syncStatus.Revision != 1 || srv.Status().Revision != 1 {
		t.Fatalf("initial sync revision = local %d server %d", a.syncStatus.Revision, srv.Status().Revision)
	}

	// MCP changes the server while the desktop app is clean (no local edits).
	date := time.Now().Format("2006-01-02")
	payload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"add_transaction","arguments":{"account":"Cash","amount":"7.00","description":"Live MCP","date":"` + date + `"}}}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer tok")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("MCP write HTTP %d", resp.StatusCode)
	}
	if srv.Status().Revision != 2 {
		t.Fatalf("server revision after MCP write = %d, want 2", srv.Status().Revision)
	}

	// With no local dirty state, the periodic tick must probe the server and
	// pull the MCP change automatically.
	m, cmd = a.Update(syncTickMsg{})
	a = m.(App)
	if !a.syncProbing {
		t.Fatal("clean tick should start a server probe")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("tick command = %T, want tea.BatchMsg", cmd())
	}
	probeMsg := batch[0]()
	pm, ok := probeMsg.(syncProbeMsg)
	if !ok || !pm.pending || pm.err != nil {
		t.Fatalf("probe msg = %#v, want pending", probeMsg)
	}
	m, pushCmd := a.Update(pm)
	a = m.(App)
	if !a.syncInFlight || pushCmd == nil {
		t.Fatal("pending server change should trigger a sync")
	}
	done := syncDoneFromCmd(t, pushCmd)
	if done.err != nil {
		t.Fatalf("auto pull sync failed: %v", done.err)
	}
	if done.status.Applied != 1 {
		t.Errorf("applied = %d, want 1", done.status.Applied)
	}
	m, _ = a.Update(done)
	a = m.(App)
	if a.syncStatus.Revision != 3 || srv.Status().Revision != 3 || a.syncOffline || a.syncConflict {
		t.Errorf("after auto pull: local=%+v server rev=%d", a.syncStatus, srv.Status().Revision)
	}
	a = send(t, a, "2")
	if out := a.View(); !strings.Contains(out, "Live MCP") {
		t.Errorf("TUI did not refresh with pulled MCP change:\n%s", out)
	}

	// A clean probe with no server changes should not push or bump revisions.
	m, cmd = a.Update(syncTickMsg{})
	a = m.(App)
	batch, ok = cmd().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("clean tick command = %T", cmd())
	}
	pm, ok = batch[0]().(syncProbeMsg)
	if !ok || pm.pending || pm.err != nil {
		t.Fatalf("expected clean probe, got %#v", pm)
	}
	m, extra := a.Update(pm)
	a = m.(App)
	if extra != nil || a.syncInFlight {
		t.Error("clean probe should not start a sync")
	}
	if srv.Status().Revision != 3 {
		t.Errorf("clean probe changed server revision to %d", srv.Status().Revision)
	}
}
