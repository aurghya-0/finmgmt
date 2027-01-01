package cli

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/server"
	"github.com/aurghya-0/finmgmt/internal/version"
)

func cmdServe(args []string) error {
	fs := newFS("serve")
	addr := fs.String("addr", "127.0.0.1:8787", "listen address")
	dbPath := fs.String("db", "", "mirror database path (default: <data dir>/server.db)")
	token := fs.String("token", os.Getenv("FINMGMT_SERVER_TOKEN"), "shared auth token (or FINMGMT_SERVER_TOKEN)")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	if *dbPath == "" {
		dir, err := config.DataDir()
		if err != nil {
			return err
		}
		*dbPath = filepath.Join(dir, "server.db")
	}
	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		return fmt.Errorf("invalid -addr %q: %w", *addr, err)
	}
	if strings.TrimSpace(*token) == "" && !isLoopbackListenHost(host) {
		return errors.New("set -token or FINMGMT_SERVER_TOKEN when listening on a non-loopback address")
	}
	srv, err := server.New(server.Config{
		DBPath:  *dbPath,
		Token:   *token,
		Version: version.String(),
		Logger:  log.New(os.Stderr, "finmgmt: ", log.LstdFlags),
	})
	if err != nil {
		return err
	}
	defer srv.Close()

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, termSignal())
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	if strings.TrimSpace(*token) == "" {
		log.Printf("no token configured; server is bound to loopback only (%s)", ln.Addr())
	}
	log.Printf("serving web dashboard, sync API and MCP at http://%s (db %s)", ln.Addr(), *dbPath)
	err = httpSrv.Serve(ln)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func isLoopbackListenHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
