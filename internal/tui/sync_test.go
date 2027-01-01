package tui

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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
