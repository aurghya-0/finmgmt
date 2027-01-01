package cli

import (
	"context"
	"errors"
	"os"

	"github.com/aurghya-0/finmgmt/internal/mcp"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/version"
)

func cmdMCP(args []string) error {
	fs := newFS("mcp")
	readOnly := fs.Bool("read-only", false, "expose only read tools")
	rest, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return errors.New("mcp: unexpected arguments")
	}
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	query := func(fn func(*store.Store) error) error { return fn(s) }
	rpc := mcp.NewRPC(query, *readOnly, version.String())
	return rpc.Serve(context.Background(), os.Stdin, os.Stdout)
}
