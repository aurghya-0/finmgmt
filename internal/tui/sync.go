package tui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/aurghya-0/finmgmt/internal/syncer"
)

const (
	syncPollInterval = 5 * time.Second
	syncRetryInitial = 5 * time.Second
	syncRetryMax     = 60 * time.Second
)

type syncTickMsg struct{}

type syncDoneMsg struct {
	status syncer.Status
	err    error
	manual bool
}

type syncProbeMsg struct {
	pending bool
	err     error
}

func (a App) startSyncLoop() tea.Cmd {
	if a.syncMgr == nil || !a.syncMgr.Enabled() {
		return nil
	}
	return func() tea.Msg { return syncTickMsg{} }
}

func (a *App) triggerSync(manual bool) error {
	if a.syncMgr == nil || !a.syncMgr.Enabled() {
		return errors.New("sync not configured — run: finmgmt sync setup -url URL -token TOKEN")
	}
	if a.syncInFlight {
		return errors.New("sync already in progress")
	}
	a.syncInFlight = true
	a.syncConflict = false
	a.syncStatus.Configured = true
	a.syncStatus.State = "syncing"
	a.syncStatus.Detail = ""
	a.syncErr = ""
	mgr := a.syncMgr
	a.pendingCmd = func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		st, err := mgr.Push(ctx, false)
		return syncDoneMsg{status: st, err: err, manual: manual}
	}
	return nil
}

// autoSyncCmd starts an immediate push when local data changed and the client
// is online. It is called after mutations (forms, deletes, undo, actions) so
// each saved entry reaches the server right away. Offline failures are queued
// and retried by the background tick with backoff.
func (a *App) autoSyncCmd() tea.Cmd {
	if a.syncMgr == nil || !a.syncMgr.Enabled() || a.syncInFlight || a.syncConflict {
		return nil
	}
	if a.syncRetryable && clock().Before(a.syncRetryAfter) {
		return nil
	}
	if a.syncErr != "" && !a.syncRetryable && !a.syncOffline {
		return nil
	}
	dirty, err := a.syncMgr.Dirty()
	if err != nil || !dirty {
		return nil
	}
	if err := a.triggerSync(false); err != nil {
		return nil
	}
	cmd := a.pendingCmd
	a.pendingCmd = nil
	return cmd
}

func (a App) handleSyncTick() (tea.Model, tea.Cmd) {
	if a.syncMgr == nil || !a.syncMgr.Enabled() {
		return a, nil
	}
	var cmds []tea.Cmd
	skip := a.syncInFlight || a.syncConflict
	if a.syncRetryable && clock().Before(a.syncRetryAfter) {
		skip = true
	}
	if a.syncErr != "" && !a.syncRetryable && !a.syncOffline {
		skip = true
	}
	if !skip {
		dirty, err := a.syncMgr.Dirty()
		if err != nil {
			a.syncErr = err.Error()
			a.syncStatus.Configured = true
			a.syncStatus.State = "error"
			a.syncStatus.Detail = err.Error()
		} else if dirty {
			_ = a.triggerSync(false)
			if a.pendingCmd != nil {
				cmds = append(cmds, a.pendingCmd)
				a.pendingCmd = nil
			}
		} else if !a.syncProbing {
			a.syncProbing = true
			mgr := a.syncMgr
			cmds = append(cmds, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				pending, err := mgr.HasPendingRemote(ctx)
				return syncProbeMsg{pending: pending, err: err}
			})
		}
	}
	cmds = append(cmds, tea.Tick(syncPollInterval, func(time.Time) tea.Msg { return syncTickMsg{} }))
	return a, tea.Batch(cmds...)
}

func (a App) handleSyncProbe(msg syncProbeMsg) (tea.Model, tea.Cmd) {
	a.syncProbing = false
	if msg.err != nil {
		// A clean client with no pending writes should not flash an error badge
		// just because the server is briefly unreachable; the next tick will
		// probe again.
		return a, nil
	}
	if !msg.pending || a.syncInFlight || a.syncConflict {
		return a, nil
	}
	if err := a.triggerSync(false); err != nil {
		return a, nil
	}
	cmd := a.pendingCmd
	a.pendingCmd = nil
	return a, cmd
}

func (a App) handleSyncDone(msg syncDoneMsg) (tea.Model, tea.Cmd) {
	a.syncInFlight = false
	a.syncStatus = msg.status
	if msg.err != nil {
		a.syncErr = msg.err.Error()
		var conflict *syncer.ConflictError
		switch {
		case errors.As(msg.err, &conflict):
			a.syncConflict = true
			a.syncOffline = false
			a.syncRetryable = false
		case syncer.IsOffline(msg.err):
			a.syncConflict = false
			a.syncOffline = true
			a.syncRetryable = true
			advanceSyncBackoff(&a)
		case syncer.IsRetryable(msg.err):
			a.syncConflict = false
			a.syncOffline = false
			a.syncRetryable = true
			advanceSyncBackoff(&a)
		default:
			a.syncConflict = false
			a.syncOffline = false
			a.syncRetryable = false
		}
		if msg.manual {
			return a, a.setStatus("Sync failed: "+msg.err.Error(), true)
		}
		return a, nil
	}
	a.syncErr = ""
	a.syncConflict = false
	a.syncOffline = false
	a.syncRetryable = false
	a.syncBackoff = 0
	a.syncRetryAfter = time.Time{}
	if msg.status.Applied > 0 {
		a.refreshAll()
	}
	if msg.manual {
		text := fmt.Sprintf("Synced revision %d", msg.status.Revision)
		if msg.status.Applied > 0 {
			text += fmt.Sprintf(" · applied %d server change(s)", msg.status.Applied)
		}
		return a, a.setStatus(text, false)
	}
	return a, nil
}

func (a App) syncBadge() string {
	if a.syncMgr == nil || (!a.syncStatus.Configured && a.syncStatus.State == "local") {
		return styleMuted.Render("○ local only")
	}
	if a.syncInFlight || a.syncStatus.State == "syncing" {
		return styleWarn.Render("⟳ syncing…")
	}
	if a.syncConflict || a.syncStatus.State == "conflict" {
		return styleErr.Render("✗ sync conflict")
	}
	if a.syncOffline {
		if a.syncStatus.State == "dirty" || a.syncStatus.State == "error" {
			return styleWarn.Render("○ offline · queued")
		}
		return styleWarn.Render("○ offline")
	}
	if a.syncStatus.State == "error" || a.syncErr != "" {
		return styleErr.Render("✗ sync error")
	}
	if a.syncStatus.State == "synced" {
		when := ""
		if !a.syncStatus.LastSync.IsZero() {
			when = " " + a.syncStatus.LastSync.Local().Format("15:04")
		}
		return styleGood.Render("● synced" + when)
	}
	if a.syncStatus.Configured {
		return styleWarn.Render("● unsynced")
	}
	return styleMuted.Render("○ local only")
}

func advanceSyncBackoff(a *App) {
	if a.syncBackoff == 0 {
		a.syncBackoff = syncRetryInitial
	} else {
		a.syncBackoff *= 2
		if a.syncBackoff > syncRetryMax {
			a.syncBackoff = syncRetryMax
		}
	}
	a.syncRetryAfter = clock().Add(a.syncBackoff)
}
