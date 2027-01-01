package syncer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
)

// Status is the local sync state shown in the TUI bottom bar.
type Status struct {
	Configured bool
	State      string // local, synced, dirty, syncing, error, conflict
	Detail     string
	LastSync   time.Time
	Revision   int64
	URL        string
	Device     string
}

// Manager coordinates pushes of the local database to the remote server.
type Manager struct {
	db        *sql.DB
	cfg       Config
	client    *Client
	clientErr error

	mu    sync.Mutex
	state State
}

// NewManager loads sync settings and state for an open database.
func NewManager(database *sql.DB) (*Manager, error) {
	cfg, err := LoadConfig()
	if err != nil {
		return nil, err
	}
	st, err := LoadState()
	if err != nil {
		return nil, err
	}
	m := &Manager{db: database, cfg: cfg, state: st}
	if cfg.Configured() {
		m.client, m.clientErr = NewClient(cfg)
	}
	return m, nil
}

// Enabled reports whether a server URL is configured.
func (m *Manager) Enabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg.Configured()
}

// Config returns a copy of the current settings.
func (m *Manager) Config() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

// State returns a copy of the last synced state.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Status returns the current local sync status.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked()
}

func (m *Manager) statusLocked() Status {
	st := Status{
		Configured: m.cfg.Configured(),
		LastSync:   m.state.LastSync,
		Revision:   m.state.Revision,
		URL:        m.cfg.URL,
		Device:     m.cfg.Device,
	}
	if !st.Configured {
		st.State = "local"
		return st
	}
	if m.clientErr != nil {
		st.State = "error"
		st.Detail = m.clientErr.Error()
		return st
	}
	dirty, err := m.dirtyLocked()
	if err != nil {
		st.State = "error"
		st.Detail = err.Error()
		return st
	}
	if dirty {
		st.State = "dirty"
	} else {
		st.State = "synced"
	}
	return st
}

// Dirty reports whether local data changed since the last successful sync.
func (m *Manager) Dirty() (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dirtyLocked()
}

func (m *Manager) dirtyLocked() (bool, error) {
	if !m.cfg.Configured() {
		return false, nil
	}
	if m.state.LastSync.IsZero() {
		return true, nil
	}
	gen, err := m.generation()
	if err != nil {
		return false, err
	}
	return gen != m.state.Generation, nil
}

func (m *Manager) generation() (int64, error) {
	var gen int64
	if err := m.db.QueryRow(`SELECT value FROM sync_meta WHERE key = 'generation'`).Scan(&gen); err != nil {
		return 0, fmt.Errorf("read sync generation: %w", err)
	}
	return gen, nil
}

// Push snapshots the local database and uploads it to the configured server.
func (m *Manager) Push(ctx context.Context, force bool) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.cfg.Configured() {
		return m.statusLocked(), errors.New("sync is not configured (run: finmgmt sync setup -url URL -token TOKEN)")
	}
	if m.clientErr != nil {
		return m.statusLocked(), m.clientErr
	}
	gen, err := m.generation()
	if err != nil {
		return m.statusLocked(), err
	}
	data, err := db.SnapshotBytes(m.db)
	if err != nil {
		return m.statusLocked(), err
	}
	remote, err := m.client.PushUpload(ctx, data, m.state.Revision, force)
	if err != nil {
		st := m.statusLocked()
		var conflict *ConflictError
		if errors.As(err, &conflict) {
			st.State = "conflict"
			st.Detail = err.Error()
		} else {
			st.State = "error"
			st.Detail = err.Error()
		}
		return st, err
	}
	m.state.Revision = remote.Revision
	m.state.Hash = remote.Hash
	m.state.Generation = gen
	m.state.LastSync = time.Now().UTC()
	if err := SaveState(m.state); err != nil {
		return m.statusLocked(), fmt.Errorf("sync succeeded but saving local state failed: %w", err)
	}
	return m.statusLocked(), nil
}

// RemoteStatus queries the configured server's current revision.
func (m *Manager) RemoteStatus(ctx context.Context) (syncapi.Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.cfg.Configured() {
		return syncapi.Status{}, errors.New("sync is not configured")
	}
	if m.clientErr != nil {
		return syncapi.Status{}, m.clientErr
	}
	return m.client.Status(ctx)
}
