// Package server hosts the finmgmt sync API, read-only web dashboard and
// hosted MCP endpoint.
package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aurghya-0/finmgmt/internal/db"
	"github.com/aurghya-0/finmgmt/internal/mcp"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
	"github.com/aurghya-0/finmgmt/internal/syncer"
)

const (
	maxSnapshotBytes = 256 << 20
	sessionCookie    = "finmgmt_session"
)

// Config configures a Server.
type Config struct {
	DBPath  string
	Token   string
	Version string
	Logger  *log.Logger
}

// Server hosts the web dashboard, sync endpoints and MCP endpoint over one
// SQLite mirror database.
type Server struct {
	cfg      Config
	dbPath   string
	metaPath string
	logger   *log.Logger

	mu   sync.RWMutex
	st   *store.Store
	meta syncapi.Status

	mcp         *mcp.RPC
	handler     http.Handler
	webTemplate webTemplates
}

// ConflictError is returned by snapshot replacement when the upload's base
// revision does not match the server.
type ConflictError struct {
	Status syncapi.Status
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("server has data at revision %d", e.Status.Revision)
}

type invalidSnapshotError struct{ err error }

func (e *invalidSnapshotError) Error() string { return e.err.Error() }

// New opens or creates the server database at cfg.DBPath and prepares routes.
func New(cfg Config) (*Server, error) {
	if strings.TrimSpace(cfg.DBPath) == "" {
		return nil, errors.New("server database path is required")
	}
	path, err := filepath.Abs(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	s := &Server{
		cfg:      cfg,
		dbPath:   path,
		metaPath: path + ".meta.json",
		logger:   logger,
	}
	if data, err := os.ReadFile(s.metaPath); err == nil {
		if err := json.Unmarshal(data, &s.meta); err != nil {
			return nil, fmt.Errorf("read server metadata: %w", err)
		}
		s.meta.ServerTime = ""
		if s.meta.Revision < 0 {
			s.meta.Revision = 0
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read server metadata: %w", err)
	}
	st, err := openStore(path)
	if err != nil {
		return nil, err
	}
	s.st = st
	s.mcp = mcp.NewRPC(s.queryStore, true, cfg.Version)
	s.webTemplate, err = parseWebTemplates()
	if err != nil {
		st.Close()
		return nil, err
	}
	s.handler = s.routes()
	return s, nil
}

func openStore(path string) (*store.Store, error) {
	d, err := db.Open(path)
	if err != nil {
		return nil, err
	}
	st := store.New(d)
	if err := st.Seed(); err != nil {
		d.Close()
		return nil, err
	}
	return st, nil
}

// Close releases the mirror database.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st != nil {
		err := s.st.Close()
		s.st = nil
		return err
	}
	return nil
}

// Handler returns the HTTP handler for the server.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) queryStore(fn func(*store.Store) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.st == nil {
		return errors.New("server database is unavailable")
	}
	return fn(s.st)
}

// Status returns a copy of the mirror status with the current server time.
func (s *Server) Status() syncapi.Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := s.meta
	st.ServerTime = time.Now().UTC().Format(time.RFC3339)
	return st
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /login", s.handleLoginGet)
	mux.HandleFunc("POST /login", s.handleLoginPost)
	mux.HandleFunc("POST /logout", s.handleLogout)

	mux.Handle("GET "+syncapi.PathStatus, s.requireAPIAuth(http.HandlerFunc(s.handleStatus)))
	mux.Handle("POST "+syncapi.PathSync, s.requireAPIAuth(http.HandlerFunc(s.handleSyncUpload)))
	mux.Handle("GET "+syncapi.PathSnapshot, s.requireAPIAuth(http.HandlerFunc(s.handleSnapshot)))

	mux.Handle("/mcp", s.requireAPIAuth(s.mcp.HTTPHandler()))

	mux.Handle("GET /{$}", s.requireWebAuth(http.HandlerFunc(s.handleDashboard)))
	mux.Handle("GET /transactions", s.requireWebAuth(http.HandlerFunc(s.handleTransactions)))
	mux.Handle("GET /friends", s.requireWebAuth(http.HandlerFunc(s.handleFriends)))

	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, syncapi.HealthResponse{Status: "ok", Version: s.cfg.Version})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Status())
}

func (s *Server) handleSyncUpload(w http.ResponseWriter, r *http.Request) {
	base, err := strconv.ParseInt(strings.TrimSpace(r.Header.Get(syncapi.HeaderBaseRevision)), 10, 64)
	if err != nil || base < 0 {
		writeJSONError(w, http.StatusBadRequest, "missing or invalid "+syncapi.HeaderBaseRevision)
		return
	}
	force := false
	switch strings.ToLower(strings.TrimSpace(r.Header.Get(syncapi.HeaderForce))) {
	case "1", "true", "yes":
		force = true
	}
	device := syncer.SanitizeDevice(r.Header.Get(syncapi.HeaderDevice))
	r.Body = http.MaxBytesReader(w, r.Body, maxSnapshotBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "snapshot is too large (max 256 MB)")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "read upload: "+err.Error())
		return
	}
	if len(data) == 0 {
		writeJSONError(w, http.StatusBadRequest, "empty snapshot")
		return
	}
	status, err := s.replaceSnapshot(data, base, device, force)
	if err != nil {
		var conflict *ConflictError
		if errors.As(err, &conflict) {
			writeJSON(w, http.StatusConflict, syncapi.ConflictResponse{
				Status: conflict.Status,
				Error:  fmt.Sprintf("server is at revision %d; client is at %d (pull or push with force)", conflict.Status.Revision, base),
			})
			return
		}
		var invalid *invalidSnapshotError
		if errors.As(err, &invalid) {
			writeJSONError(w, http.StatusBadRequest, invalid.Error())
			return
		}
		s.logger.Printf("sync upload failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not install snapshot")
		return
	}
	status.ServerTime = time.Now().UTC().Format(time.RFC3339)
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	status := s.Status()
	if status.Revision == 0 {
		writeJSONError(w, http.StatusNotFound, "no snapshot has been uploaded yet")
		return
	}
	var data []byte
	if err := s.queryStore(func(st *store.Store) error {
		var err error
		data, err = db.SnapshotBytes(st.DB)
		return err
	}); err != nil {
		s.logger.Printf("snapshot export failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not export snapshot")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set(syncapi.HeaderRevision, strconv.FormatInt(status.Revision, 10))
	w.Header().Set(syncapi.HeaderHash, status.Hash)
	w.Header().Set(syncapi.HeaderUpdatedAt, status.UpdatedAt)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) replaceSnapshot(data []byte, base int64, device string, force bool) (syncapi.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st == nil {
		return syncapi.Status{}, errors.New("server database is unavailable")
	}
	if !force && base != s.meta.Revision {
		return s.meta, &ConflictError{Status: s.meta}
	}

	dir := filepath.Dir(s.dbPath)
	tmp, err := os.CreateTemp(dir, "upload-*.db")
	if err != nil {
		return syncapi.Status{}, err
	}
	tmpPath := tmp.Name()
	defer func() {
		os.Remove(tmpPath)
		os.Remove(tmpPath + "-wal")
		os.Remove(tmpPath + "-shm")
	}()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return syncapi.Status{}, err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return syncapi.Status{}, err
	}
	if err := tmp.Close(); err != nil {
		return syncapi.Status{}, err
	}
	if err := db.VerifyFile(tmpPath); err != nil {
		return syncapi.Status{}, &invalidSnapshotError{fmt.Errorf("invalid snapshot: %w", err)}
	}
	if err := migrateTemp(tmpPath); err != nil {
		return syncapi.Status{}, &invalidSnapshotError{fmt.Errorf("invalid snapshot: %w", err)}
	}

	oldStore := s.st
	if err := oldStore.Close(); err != nil {
		s.st = oldStore
		return syncapi.Status{}, err
	}
	s.st = nil

	backupPath := s.dbPath + ".prev"
	_ = os.Remove(backupPath)
	_ = os.Remove(backupPath + "-wal")
	_ = os.Remove(backupPath + "-shm")
	hadOld := false
	if _, err := os.Stat(s.dbPath); err == nil {
		hadOld = true
		if err := os.Rename(s.dbPath, backupPath); err != nil {
			s.reopenLocked()
			return syncapi.Status{}, err
		}
	}
	_ = os.Remove(s.dbPath + "-wal")
	_ = os.Remove(s.dbPath + "-shm")
	if err := os.Rename(tmpPath, s.dbPath); err != nil {
		if hadOld {
			_ = os.Rename(backupPath, s.dbPath)
		}
		s.reopenLocked()
		return syncapi.Status{}, err
	}
	_ = os.Chmod(s.dbPath, 0o600)
	next, err := openStore(s.dbPath)
	if err != nil {
		_ = os.Remove(s.dbPath)
		_ = os.Remove(s.dbPath + "-wal")
		_ = os.Remove(s.dbPath + "-shm")
		if hadOld {
			_ = os.Rename(backupPath, s.dbPath)
		}
		s.reopenLocked()
		return syncapi.Status{}, err
	}
	s.st = next
	if hadOld {
		_ = os.Remove(backupPath)
	}

	sum := sha256.Sum256(data)
	if strings.TrimSpace(device) == "" {
		device = "unknown"
	}
	s.meta.Revision++
	s.meta.Hash = hex.EncodeToString(sum[:])
	s.meta.Device = syncer.SanitizeDevice(device)
	s.meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	s.meta.ServerTime = ""
	if err := s.saveMetaLocked(); err != nil {
		return s.meta, fmt.Errorf("snapshot installed but saving server metadata failed: %w", err)
	}
	return s.meta, nil
}

func migrateTemp(path string) error {
	d, err := db.Open(path)
	if err != nil {
		return err
	}
	if _, err := d.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		d.Close()
		return err
	}
	return d.Close()
}

func (s *Server) reopenLocked() {
	if s.st != nil {
		return
	}
	if st, err := openStore(s.dbPath); err == nil {
		s.st = st
	} else {
		s.logger.Printf("reopen mirror after failed upload: %v", err)
	}
}

func (s *Server) saveMetaLocked() error {
	meta := s.meta
	meta.ServerTime = ""
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(filepath.Dir(s.metaPath), filepath.Base(s.metaPath)+".tmp-*")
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
	return os.Rename(tmpPath, s.metaPath)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, syncapi.ErrorResponse{Error: msg})
}

// ---------- auth ----------

func (s *Server) authEnabled() bool { return s.cfg.Token != "" }

func (s *Server) tokenMatches(presented string) bool {
	if !s.authEnabled() {
		return true
	}
	presented = strings.TrimSpace(presented)
	if presented == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(presented), []byte(s.cfg.Token)) == 1
}

func (s *Server) authorized(r *http.Request) bool {
	if !s.authEnabled() {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if auth != "" {
		parts := strings.SplitN(auth, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") && s.tokenMatches(parts[1]) {
			return true
		}
		return false
	}
	if c, err := r.Cookie(sessionCookie); err == nil && s.tokenMatches(c.Value) {
		return true
	}
	return false
}

func (s *Server) requireAPIAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="finmgmt"`)
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireWebAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.authorized(r) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			target := "/login?next=" + r.URL.Path
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	})
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func safeNext(next string) string {
	next = strings.TrimSpace(next)
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n") {
		return "/"
	}
	return next
}
