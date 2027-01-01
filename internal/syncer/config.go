// Package syncer implements snapshot sync between a local finmgmt database
// and a remote finmgmt server.
package syncer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/config"
)

const (
	settingsFile = "sync.json"
	stateFile    = "sync-state.json"
)

// Config holds the remote server connection saved by `finmgmt sync setup`.
type Config struct {
	URL    string `json:"url"`
	Token  string `json:"token,omitempty"`
	Device string `json:"device,omitempty"`
}

// State records the last successful sync with the server. It lives in a local
// file so it never travels inside the database snapshot.
type State struct {
	Revision   int64     `json:"revision"`
	Generation int64     `json:"generation"`
	Hash       string    `json:"hash,omitempty"`
	LastSync   time.Time `json:"last_sync,omitempty"`
}

// Configured reports whether a server URL is set.
func (c Config) Configured() bool { return strings.TrimSpace(c.URL) != "" }

// NormalizeURL cleans and validates a server URL. Plain HTTP is only allowed
// for loopback hosts.
func NormalizeURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", errors.New("server URL is required")
	}
	u = strings.TrimRight(u, "/")
	parsed, err := urlParse(u)
	if err != nil {
		return "", fmt.Errorf("invalid server URL %q: %w", raw, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("invalid server URL %q: use http:// or https://", raw)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("invalid server URL %q: host is required", raw)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("invalid server URL %q: query and fragment are not supported", raw)
	}
	if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return "", fmt.Errorf("server URL %q must use https (plain http is only allowed on localhost)", raw)
	}
	return u, nil
}

// LoadSavedConfig reads sync.json without applying environment overrides.
func LoadSavedConfig() (Config, error) {
	var cfg Config
	dir, err := config.DataDir()
	if err != nil {
		return cfg, err
	}
	if data, err := os.ReadFile(filepath.Join(dir, settingsFile)); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("read sync settings: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return cfg, fmt.Errorf("read sync settings: %w", err)
	}
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	return cfg, nil
}

// LoadConfig reads sync.json and applies FINMGMT_SERVER_URL,
// FINMGMT_SERVER_TOKEN and FINMGMT_DEVICE overrides.
func LoadConfig() (Config, error) {
	cfg, err := LoadSavedConfig()
	if err != nil {
		return cfg, err
	}
	if v := strings.TrimSpace(os.Getenv("FINMGMT_SERVER_URL")); v != "" {
		cfg.URL = v
	}
	if v := strings.TrimSpace(os.Getenv("FINMGMT_SERVER_TOKEN")); v != "" {
		cfg.Token = v
	}
	if v := strings.TrimSpace(os.Getenv("FINMGMT_DEVICE")); v != "" {
		cfg.Device = v
	}
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	if strings.TrimSpace(cfg.Device) == "" {
		cfg.Device = DefaultDevice()
	}
	return cfg, nil
}

// SaveConfig writes sync.json with owner-only permissions.
func SaveConfig(cfg Config) error {
	dir, err := config.DataDir()
	if err != nil {
		return err
	}
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	cfg.Device = strings.TrimSpace(cfg.Device)
	if cfg.Device == "" {
		cfg.Device = DefaultDevice()
	}
	return writeJSONAtomic(filepath.Join(dir, settingsFile), cfg)
}

// LoadState reads sync-state.json, returning a zero state when absent.
func LoadState() (State, error) {
	var st State
	dir, err := config.DataDir()
	if err != nil {
		return st, err
	}
	data, err := os.ReadFile(filepath.Join(dir, stateFile))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("read sync state: %w", err)
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("read sync state: %w", err)
	}
	return st, nil
}

// SaveState writes sync-state.json with owner-only permissions.
func SaveState(st State) error {
	dir, err := config.DataDir()
	if err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(dir, stateFile), st)
}

// ClearConfig removes local sync settings and state.
func ClearConfig() error {
	dir, err := config.DataDir()
	if err != nil {
		return err
	}
	var firstErr error
	for _, name := range []string{settingsFile, stateFile} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// DefaultDevice returns the hostname or a random device label.
func DefaultDevice() string {
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return SanitizeDevice(h)
	}
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "device-" + hex.EncodeToString(b[:])
	}
	return "finmgmt-device"
}

// SanitizeDevice trims control characters and caps the length of a device
// label so it cannot break headers or clutter the web UI.
func SanitizeDevice(name string) string {
	clean := make([]rune, 0, 32)
	for _, r := range strings.TrimSpace(name) {
		if r < 0x20 || r >= 0x7f {
			continue
		}
		clean = append(clean, r)
		if len(clean) == 64 {
			break
		}
	}
	out := strings.TrimSpace(string(clean))
	if out == "" {
		return "unknown"
	}
	return out
}

func writeJSONAtomic(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
