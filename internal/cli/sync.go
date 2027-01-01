package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/aurghya-0/finmgmt/internal/config"
	"github.com/aurghya-0/finmgmt/internal/store"
	"github.com/aurghya-0/finmgmt/internal/syncapi"
	"github.com/aurghya-0/finmgmt/internal/syncer"
)

func cmdSync(args []string) error {
	if len(args) == 0 {
		return syncStatus()
	}
	switch args[0] {
	case "status", "show":
		return syncStatus()
	case "setup", "config":
		return syncSetup(args[1:])
	case "push":
		return syncPushCmd(args[1:])
	case "pull":
		return syncPullCmd(args[1:])
	case "now", "run", "sync":
		return syncNowCmd(args[1:])
	case "clear", "off", "disable":
		return syncClear()
	default:
		return fmt.Errorf("unknown sync subcommand %q (use setup, status, push, pull, now or clear)", args[0])
	}
}

func syncSetup(args []string) error {
	fs := newFS("sync setup")
	rawURL := fs.String("url", "", "server URL, e.g. https://finance.example.com")
	token := fs.String("token", "", "server token (also FINMGMT_SERVER_TOKEN)")
	device := fs.String("device", "", "device name shown on the server")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	set := setFlags(fs)
	if *rawURL == "" {
		return errors.New("sync setup: -url is required (e.g. https://finance.example.com)")
	}
	normalized, err := syncer.NormalizeURL(*rawURL)
	if err != nil {
		return err
	}
	existing, err := syncer.LoadSavedConfig()
	if err != nil {
		return err
	}
	cfg := syncer.Config{URL: normalized, Token: existing.Token, Device: existing.Device}
	if set["token"] {
		cfg.Token = *token
	}
	if set["device"] {
		cfg.Device = *device
	}
	if cfg.Device == "" {
		cfg.Device = syncer.DefaultDevice()
	}
	if err := syncer.SaveConfig(cfg); err != nil {
		return err
	}
	if existing.URL != "" && existing.URL != normalized {
		if err := syncer.SaveState(syncer.State{}); err != nil {
			return err
		}
	}
	fmt.Printf("Configured sync to %s (device %s)\n", cfg.URL, cfg.Device)
	if cfg.Token == "" {
		fmt.Println("  no token set; only use this on a trusted loopback server")
	} else {
		fmt.Println("  token saved in sync.json (owner-only permissions)")
	}
	fmt.Println("Run: finmgmt sync push")
	return nil
}

func syncStatus() error {
	cfg, err := syncer.LoadConfig()
	if err != nil {
		return err
	}
	if !cfg.Configured() {
		fmt.Println("Sync is not configured.")
		fmt.Println("Set it up with: finmgmt sync setup -url https://your-vps -token TOKEN")
		return nil
	}
	state, err := syncer.LoadState()
	if err != nil {
		return err
	}
	gen, exists, err := localSyncGeneration()
	if err != nil {
		return err
	}
	fmt.Printf("Server:  %s\n", cfg.URL)
	fmt.Printf("Device:  %s\n", cfg.Device)
	if cfg.Token == "" {
		fmt.Println("Token:   (none)")
	} else {
		fmt.Println("Token:   set")
	}
	switch {
	case state.LastSync.IsZero():
		if exists {
			fmt.Println("Local:   never synced")
		} else {
			fmt.Println("Local:   no database yet")
		}
	case !exists:
		fmt.Printf("Local:   database missing (last synced revision %d at %s)\n", state.Revision, state.LastSync.Local().Format("2006-01-02 15:04"))
	case gen == state.Generation:
		fmt.Printf("Local:   synced (revision %d, %s)\n", state.Revision, state.LastSync.Local().Format("2006-01-02 15:04"))
	default:
		fmt.Printf("Local:   changes pending (revision %d, last synced %s)\n", state.Revision, state.LastSync.Local().Format("2006-01-02 15:04"))
	}
	client, err := syncer.NewClient(cfg)
	if err != nil {
		fmt.Printf("Remote:  invalid client config: %v\n", err)
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	remote, err := client.Status(ctx)
	if err != nil {
		fmt.Printf("Remote:  unreachable (%v)\n", err)
		return err
	}
	if remote.Revision == 0 {
		fmt.Println("Remote:  no snapshot uploaded yet")
	} else {
		fmt.Printf("Remote:  revision %d, updated %s by %s\n", remote.Revision, localDisplayTime(remote.UpdatedAt), remote.Device)
	}
	switch {
	case remote.Revision == state.Revision:
		if state.LastSync.IsZero() || (exists && gen != state.Generation) {
			fmt.Println("Status:  local changes can be pushed with: finmgmt sync push")
		} else {
			fmt.Println("Status:  up to date")
		}
	case remote.Revision > state.Revision:
		fmt.Println("Status:  server has newer data; run: finmgmt sync now")
	default:
		fmt.Println("Status:  local state is ahead of server; run: finmgmt sync push")
	}
	return nil
}

func syncPushCmd(args []string) error {
	fs := newFS("sync push")
	force := fs.Bool("force", false, "overwrite the server even if it is at another revision")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	return syncPush(*force)
}

func syncPush(force bool) error {
	s, err := open()
	if err != nil {
		return err
	}
	defer s.Close()
	mgr, err := syncer.NewManager(s.DB)
	if err != nil {
		return err
	}
	if !mgr.Enabled() {
		return errors.New("sync is not configured (run: finmgmt sync setup -url URL -token TOKEN)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	st, err := mgr.Push(ctx, force)
	if err != nil {
		return err
	}
	fmt.Printf("Synced revision %d to %s\n", st.Revision, st.URL)
	if st.Applied > 0 {
		fmt.Printf("  applied %d change(s) from server\n", st.Applied)
	}
	fmt.Printf("  device %s · generation %d\n", st.Device, mgr.State().Generation)
	return nil
}

func syncPullCmd(args []string) error {
	fs := newFS("sync pull")
	force := fs.Bool("force", false, "replace local changes without prompting")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	cfg, err := syncer.LoadConfig()
	if err != nil {
		return err
	}
	if !cfg.Configured() {
		return errors.New("sync is not configured (run: finmgmt sync setup -url URL -token TOKEN)")
	}
	state, err := syncer.LoadState()
	if err != nil {
		return err
	}
	client, err := syncer.NewClient(cfg)
	if err != nil {
		return err
	}
	if !*force && !state.LastSync.IsZero() {
		gen, exists, err := localSyncGeneration()
		if err != nil {
			return err
		}
		if exists && gen != state.Generation {
			return errors.New("local database has unsynced changes; run finmgmt sync push first or pass -force to replace local data")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	data, remote, err := client.DownloadSnapshot(ctx)
	if err != nil {
		return err
	}
	return applyPulledSnapshot(cfg, data, remote)
}

func applyPulledSnapshot(cfg syncer.Config, data []byte, remote syncapi.Status) error {
	path, err := config.DBPath()
	if err != nil {
		return err
	}
	safety, err := syncer.ApplySnapshot(data)
	if err != nil {
		return err
	}
	gen, err := syncer.LocalGeneration(path)
	if err != nil {
		return fmt.Errorf("snapshot installed but reading sync generation failed: %w", err)
	}
	state := syncer.State{
		Revision: remote.Revision, Hash: remote.Hash,
		LastSync: time.Now().UTC(), Generation: gen,
	}
	if err := syncer.SaveState(state); err != nil {
		return err
	}
	fmt.Printf("Pulled revision %d from %s\n", remote.Revision, cfg.URL)
	if safety != "" {
		fmt.Printf("Previous database saved at %s\n", safety)
	}
	return nil
}

func syncNowCmd(args []string) error {
	fs := newFS("sync now")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	cfg, err := syncer.LoadConfig()
	if err != nil {
		return err
	}
	if !cfg.Configured() {
		return errors.New("sync is not configured (run: finmgmt sync setup -url URL -token TOKEN)")
	}
	state, err := syncer.LoadState()
	if err != nil {
		return err
	}
	client, err := syncer.NewClient(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	remote, err := client.Status(ctx)
	if err != nil {
		return fmt.Errorf("sync now: %w", err)
	}
	gen, exists, err := localSyncGeneration()
	if err != nil {
		return err
	}
	neverSynced := state.LastSync.IsZero()
	dirty := neverSynced || !exists || gen != state.Generation
	switch {
	case remote.Revision == state.Revision:
		if !dirty && remote.Revision > 0 {
			fmt.Printf("Already up to date (revision %d)\n", remote.Revision)
			return nil
		}
		return syncPush(false)
	case remote.Revision > state.Revision:
		if neverSynced && !localHasData() {
			data, remote2, err := client.DownloadSnapshot(ctx)
			if err != nil {
				return err
			}
			return applyPulledSnapshot(cfg, data, remote2)
		}
		if !neverSynced && !dirty {
			data, remote2, err := client.DownloadSnapshot(ctx)
			if err != nil {
				return err
			}
			return applyPulledSnapshot(cfg, data, remote2)
		}
		// Local changes and newer server revision: try applying server MCP
		// operations locally and pushing the merged snapshot. If the server
		// moved via a full snapshot from another device, report a conflict.
		if err := syncPush(false); err != nil {
			var conflict *syncer.ConflictError
			if errors.As(err, &conflict) {
				return fmt.Errorf("sync conflict: server is at revision %d but local data has unsynced changes (revision %d)\n  keep local:  finmgmt sync push -force\n  keep server: finmgmt sync pull -force", remote.Revision, state.Revision)
			}
			return err
		}
		return nil
	default:
		return fmt.Errorf("sync conflict: server is at revision %d, behind local state revision %d\n  overwrite server: finmgmt sync push -force\n  reset local:      finmgmt sync pull -force", remote.Revision, state.Revision)
	}
}

func syncClear() error {
	if err := syncer.ClearConfig(); err != nil {
		return err
	}
	fmt.Println("Cleared local sync settings and state.")
	return nil
}

func localSyncGeneration() (int64, bool, error) {
	path, err := config.DBPath()
	if err != nil {
		return 0, false, err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	} else if err != nil {
		return 0, false, err
	}
	gen, err := syncer.LocalGeneration(path)
	if err != nil {
		return 0, true, err
	}
	return gen, true, nil
}

func localHasData() bool {
	s, err := open()
	if err != nil {
		return true
	}
	defer s.Close()
	txs, err := s.Transactions(store.TransactionFilter{Limit: 1})
	if err != nil || len(txs) > 0 {
		return true
	}
	accounts, err := s.Accounts()
	if err != nil || len(accounts) > 1 {
		return true
	}
	goals, _ := s.Goals()
	people, _ := s.People()
	bills, _ := s.Bills(true)
	budgets, _ := s.Budgets(time.Now().Format("2006-01"))
	return len(goals) > 0 || len(people) > 0 || len(bills) > 0 || len(budgets) > 0
}

func localDisplayTime(rfc string) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil || rfc == "" {
		return rfc
	}
	return t.Local().Format("2006-01-02 15:04")
}
