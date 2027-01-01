package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/server"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncer"
)

func startTestServer(t *testing.T, token string) (*server.Server, string) {
	t.Helper()
	srv, err := server.New(server.Config{
		DBPath: filepath.Join(t.TempDir(), "mirror.db"), Token: token, Version: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		srv.Close()
	})
	return srv, ts.URL
}

func TestSyncCommands(t *testing.T) {
	initCLI(t)
	srv, baseURL := startTestServer(t, "tok")

	// Unconfigured status is informational.
	out, err := run(t, "sync", "status")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Sync is not configured", "finmgmt sync setup")

	// Setup validates URLs.
	_, err = run(t, "sync", "setup", "-url", "http://example.com")
	wantErr(t, err, "must use https")
	out, err = run(t, "sync", "setup", "-url", baseURL, "-token", "tok", "-device", "laptop")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Configured sync to", baseURL, "device laptop")

	// Empty local database pushes rev 1.
	out, err = run(t, "sync", "push")
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	wantContains(t, out, "Synced revision 1", baseURL, "device laptop")
	if st := srv.Status(); st.Revision != 1 || st.Device != "laptop" {
		t.Errorf("server status after push = %+v", st)
	}

	// Status reports local and remote state.
	out, err = run(t, "sync", "status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	wantContains(t, out, "Server:", baseURL, "synced (revision 1", "Remote:", "up to date")

	// Nothing changed: now is a no-op.
	out, err = run(t, "sync", "now")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Already up to date (revision 1)")

	// A new transaction pushes automatically via sync now.
	if _, err := run(t, "add", "-amount", "12.50", "-desc", "Coffee", "-account", "Cash", "-category", "Dining"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "sync", "now")
	if err != nil {
		t.Fatalf("sync now after add: %v", err)
	}
	wantContains(t, out, "Synced revision 2")
	if st := srv.Status(); st.Revision != 2 {
		t.Errorf("server revision = %d, want 2", st.Revision)
	}

	// Local changes block a normal pull.
	if _, err := run(t, "add", "-amount", "5", "-desc", "Local only", "-account", "Cash"); err != nil {
		t.Fatal(err)
	}
	_, err = run(t, "sync", "pull")
	wantErr(t, err, "unsynced changes")

	// Another device force-pushes a different snapshot: revision 3.
	otherPath := filepath.Join(t.TempDir(), "other.db")
	od, err := db.Open(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	os := store.New(od)
	if err := os.Seed(); err != nil {
		t.Fatal(err)
	}
	acc, _ := os.AccountByName("Cash")
	if _, err := os.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 999, Direction: "out", Description: "Remote Only", Date: "2027-03-15",
	}); err != nil {
		t.Fatal(err)
	}
	snap, err := db.SnapshotBytes(od)
	if err != nil {
		t.Fatal(err)
	}
	od.Close()
	client, err := syncer.NewClient(syncer.Config{URL: baseURL, Token: "tok", Device: "phone"})
	if err != nil {
		t.Fatal(err)
	}
	st, err := client.PushUpload(context.Background(), snap, 0, true)
	if err != nil {
		t.Fatalf("force push from other device: %v", err)
	}
	if st.Revision != 3 {
		t.Fatalf("other device revision = %d, want 3", st.Revision)
	}

	// With both local changes and a newer server, sync now reports a conflict.
	_, err = run(t, "sync", "now")
	wantErr(t, err, "sync conflict")

	// Forced pull replaces local data and saves the old database.
	out, err = run(t, "sync", "pull", "-force")
	if err != nil {
		t.Fatalf("pull -force: %v", err)
	}
	wantContains(t, out, "Pulled revision 3", "Previous database saved at")
	out, err = run(t, "list", "-search", "Remote Only", "-limit", "0")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Remote Only")
	out, err = run(t, "list", "-search", "Local only", "-limit", "0")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "Local only") {
		t.Error("forced pull should have replaced local-only data")
	}

	// State was updated by pull, so a subsequent sync now is up to date.
	out, err = run(t, "sync", "now")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Already up to date (revision 3)")

	// Clear removes settings and state.
	out, err = run(t, "sync", "clear")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Cleared local sync settings")
	out, err = run(t, "sync", "status")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Sync is not configured")
}

func TestServeValidationAndHelp(t *testing.T) {
	t.Setenv("FINMGMT_SERVER_TOKEN", "")
	_, err := run(t, "serve", "-addr", "0.0.0.0:9999")
	wantErr(t, err, "token")
	_, err = run(t, "serve", "-addr", "not-an-address")
	wantErr(t, err, "invalid -addr")

	out, err := run(t, "help")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "finmgmt sync", "finmgmt serve")
	out, err = run(t, "completion", "bash")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "sync", "serve")
	if strings.Contains(out, " mcp ") {
		t.Error("local mcp command should not be listed")
	}
	_, err = run(t, "mcp")
	wantErr(t, err, "unknown command")
}

func TestSyncNowMergesServerMCPChanges(t *testing.T) {
	initCLI(t)
	srv, baseURL := startTestServer(t, "tok")
	if _, err := run(t, "sync", "setup", "-url", baseURL, "-token", "tok", "-device", "laptop"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "add", "-amount", "10", "-desc", "Local initial", "-account", "Cash"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "sync", "push"); err != nil {
		t.Fatal(err)
	}

	// MCP adds a transaction on the server.
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"add_transaction","arguments":{"account":"Cash","amount":"25.00","description":"MCP remote","category":"Dining","date":"2027-03-20"}}}`
	req, err := http.NewRequest(http.MethodPost, baseURL+"/mcp", strings.NewReader(body))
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
	if st := srv.Status(); st.Revision != 2 {
		t.Fatalf("server revision after MCP write = %d, want 2", st.Revision)
	}

	// Add an offline local entry, then run sync now: both entries must survive.
	if _, err := run(t, "add", "-amount", "4.50", "-desc", "Local offline", "-account", "Cash"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "sync", "now")
	if err != nil {
		t.Fatalf("sync now merge: %v", err)
	}
	wantContains(t, out, "Synced revision 3", "applied 1 change(s) from server")
	if st := srv.Status(); st.Revision != 3 {
		t.Errorf("server revision after merge = %d, want 3", st.Revision)
	}
	out, err = run(t, "list", "-search", "MCP remote", "-limit", "0")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "MCP remote")
	out, err = run(t, "list", "-search", "Local offline", "-limit", "0")
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, out, "Local offline")
}
