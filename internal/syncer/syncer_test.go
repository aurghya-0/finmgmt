package syncer

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/model"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
)

func TestNormalizeURL(t *testing.T) {
	ok := []string{
		"https://finance.example.com/",
		"https://finance.example.com/base/",
		"http://127.0.0.1:8787",
		"http://localhost:8787/",
		"http://[::1]:8787",
	}
	for _, raw := range ok {
		got, err := NormalizeURL(raw)
		if err != nil {
			t.Errorf("NormalizeURL(%q) error: %v", raw, err)
			continue
		}
		if strings.HasSuffix(got, "/") {
			t.Errorf("NormalizeURL(%q) = %q, want no trailing slash", raw, got)
		}
	}
	bad := []string{
		"",
		"ftp://example.com",
		"http://finance.example.com",
		"https://",
		"https://example.com/?x=1",
		"https://example.com/#frag",
		"not a url",
	}
	for _, raw := range bad {
		if _, err := NormalizeURL(raw); err == nil {
			t.Errorf("NormalizeURL(%q) should fail", raw)
		}
	}
}

func TestConfigAndStateRoundTrip(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	t.Setenv("FINMGMT_SERVER_URL", "")
	t.Setenv("FINMGMT_SERVER_TOKEN", "")
	t.Setenv("FINMGMT_DEVICE", "")
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Configured() {
		t.Fatal("fresh config should not be configured")
	}
	if cfg.Device == "" {
		t.Error("default device should not be empty")
	}
	if err := SaveConfig(Config{URL: "http://127.0.0.1:8787/", Token: "tok", Device: "laptop"}); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "http://127.0.0.1:8787" || cfg.Token != "tok" || cfg.Device != "laptop" {
		t.Errorf("loaded config = %+v", cfg)
	}
	t.Setenv("FINMGMT_SERVER_GARBAGE", "x")
	t.Setenv("FINMGMT_SERVER_TOKEN", "envtok")
	cfg, _ = LoadConfig()
	if cfg.Token != "envtok" {
		t.Errorf("env token should override, got %q", cfg.Token)
	}
	state := State{Revision: 3, Generation: 12, Hash: "abc", LastSync: time.Now().UTC().Truncate(time.Second)}
	if err := SaveState(state); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != 3 || got.Generation != 12 || got.Hash != "abc" || !got.LastSync.Equal(state.LastSync) {
		t.Errorf("loaded state = %+v, want %+v", got, state)
	}
	if err := ClearConfig(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("FINMGMT_DIR"), settingsFile)); !os.IsNotExist(err) {
		t.Errorf("settings file still exists: %v", err)
	}
	got, _ = LoadState()
	if got.Revision != 0 {
		t.Errorf("state after clear = %+v", got)
	}
}

func TestApplySnapshotRollsBackToEarlierGeneration(t *testing.T) {
	t.Setenv("FINMGMT_DIR", t.TempDir())
	path, err := config.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s := store.New(d)
	if err := s.Seed(); err != nil {
		t.Fatal(err)
	}
	acc, err := s.AccountByName("Cash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 500, Direction: "out", Description: "First", Date: "2027-03-01",
	}); err != nil {
		t.Fatal(err)
	}
	data, err := db.SnapshotBytes(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	gen1, err := LocalGeneration(path)
	if err != nil {
		t.Fatal(err)
	}

	d, err = db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s = store.New(d)
	if _, err := s.AddTransaction(model.NewTransaction{
		AccountID: acc.ID, Amount: 900, Direction: "out", Description: "Second", Date: "2027-03-02",
	}); err != nil {
		t.Fatal(err)
	}
	d.Close()
	gen2, err := LocalGeneration(path)
	if err != nil {
		t.Fatal(err)
	}
	if gen2 <= gen1 {
		t.Fatalf("generation did not advance: %d -> %d", gen1, gen2)
	}

	safety, err := ApplySnapshot(data)
	if err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}
	if safety == "" {
		t.Error("expected a safety backup of the previous database")
	}
	if _, err := os.Stat(safety); err != nil {
		t.Errorf("safety backup missing: %v", err)
	}
	gen3, err := LocalGeneration(path)
	if err != nil {
		t.Fatal(err)
	}
	if gen3 != gen1 {
		t.Errorf("generation after restore = %d, want %d", gen3, gen1)
	}
	d, err = db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	txs, err := store.New(d).Transactions(store.TransactionFilter{})
	d.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(txs) != 1 || txs[0].Description != "First" {
		t.Errorf("transactions after restore = %+v", txs)
	}
	if _, err := ApplySnapshot([]byte("junk")); err == nil {
		t.Error("ApplySnapshot accepted junk")
	}
}

func TestSanitizeDevice(t *testing.T) {
	if got := SanitizeDevice("  my\nlaptop\t\x00 "); got != "mylaptop" {
		t.Errorf("SanitizeDevice = %q", got)
	}
	if got := SanitizeDevice("   "); got != "unknown" {
		t.Errorf("blank device = %q, want unknown", got)
	}
	if got := SanitizeDevice(strings.Repeat("a", 100)); len(got) != 64 {
		t.Errorf("device length = %d, want 64", len(got))
	}
}

func TestIsRetryable(t *testing.T) {
	if IsRetryable(nil) {
		t.Error("nil is not retryable")
	}
	if !IsRetryable(&HTTPError{Code: http.StatusNotFound}) || !IsRetryable(&HTTPError{Code: http.StatusServiceUnavailable}) || !IsRetryable(&HTTPError{Code: http.StatusTooManyRequests}) {
		t.Error("404/429/503 should be retryable")
	}
	if IsRetryable(&HTTPError{Code: http.StatusUnauthorized}) || IsRetryable(&HTTPError{Code: http.StatusBadRequest}) {
		t.Error("400/401 should not auto-retry")
	}
	if IsRetryable(&ConflictError{Status: syncapi.Status{Revision: 2}}) {
		t.Error("conflict should not auto-retry")
	}
	if !IsRetryable(&url.Error{Op: "Get", URL: "https://x", Err: errors.New("connection refused")}) {
		t.Error("network errors should be retryable")
	}
}

func TestIsOffline(t *testing.T) {
	if IsOffline(nil) {
		t.Error("nil error is not offline")
	}
	if IsOffline(&HTTPError{Code: 500, Message: "boom"}) {
		t.Error("HTTP error should not be classified as offline")
	}
	if IsOffline(&ConflictError{Status: syncapi.Status{Revision: 2}}) {
		t.Error("conflict should not be classified as offline")
	}
	if !IsOffline(&url.Error{Op: "Post", URL: "https://x", Err: errors.New("dial tcp: connection refused")}) {
		t.Error("url.Error should be offline")
	}
	if !IsOffline(fmt.Errorf("sync: %w", context.DeadlineExceeded)) {
		t.Error("context deadline should be offline")
	}
	// A closed local server produces a real transport error.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := ts.URL
	ts.Close()
	client, err := NewClient(Config{URL: url, Device: "test"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Status(context.Background())
	if !IsOffline(err) {
		t.Errorf("closed server error %v should be offline", err)
	}
}
