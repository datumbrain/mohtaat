package main

import (
	"context"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mohtaat/internal/helper"
)

// follow keeps the app in step with the background monitor while the admin
// helper is approved: it copies the monitor's state into checks.json, then
// relays every result as it lands. The monitor keeps watching while the app
// is closed, so opening it shows what changed in between.
//
// It runs for the app's lifetime, waiting while the helper is off and
// reconnecting if the daemon restarts.
func (a *App) follow(ctx context.Context) {
	// Whether the daemon was checked against this bundle since the helper was
	// last switched on (helper_sync.go). Once is enough: checking on every
	// reconnect would register again and again a helper that cannot be fixed
	// from here.
	synced := false
	for ctx.Err() == nil {
		if helperStatus() != helperEnabled {
			synced = false
			a.setMonitoring(false)
			sleep(ctx, 5*time.Second)
			continue
		}
		if !synced {
			synced = true
			a.syncHelper(ctx)
			continue
		}
		err := a.followOnce(ctx)
		a.setMonitoring(false)
		a.mu.Lock()
		// A scan the monitor was running for us ends with the connection.
		if a.monitorScan {
			a.monitorScan, a.scanning = false, false
			runtime.EventsEmit(a.ctx, "scan:done", ScanEvent{})
		}
		a.mu.Unlock()
		if err != nil && ctx.Err() == nil {
			sleep(ctx, 5*time.Second)
		}
	}
}

func (a *App) followOnce(ctx context.Context) error {
	states, err := helper.State(ctx, helper.SocketPath)
	if err != nil {
		return err
	}
	for _, st := range states {
		_ = a.checks.Put(st)
	}
	if len(states) > 0 {
		runtime.EventsEmit(a.ctx, "state:changed")
	}
	// The daemon's memory of live activity replaces the app's: after a
	// daemon restart its numbering starts again.
	if recent, err := helper.Recent(ctx, helper.SocketPath); err == nil {
		a.mu.Lock()
		a.live = recent
		a.mu.Unlock()
		runtime.EventsEmit(a.ctx, "live:reset")
	}
	a.setMonitoring(true)

	return helper.Subscribe(ctx, helper.SocketPath, func(ev helper.Event) {
		// Progress is shown for scans someone asked for; the routine polls
		// only update the results.
		request := ev.Reason == helper.ReasonRequest
		switch ev.Type {
		case helper.EventBegin:
			if request {
				runtime.EventsEmit(a.ctx, "scan:begin", ScanEvent{Checks: ev.Checks, Admin: true})
			}
		case helper.EventCheck:
			if ev.State == nil {
				return
			}
			_ = a.checks.Put(*ev.State)
			runtime.EventsEmit(a.ctx, "scan:check", ScanEvent{ID: ev.State.Section.ID, State: ev.State})
		case helper.EventDone:
			if request {
				a.mu.Lock()
				a.monitorScan, a.scanning = false, false
				a.mu.Unlock()
				runtime.EventsEmit(a.ctx, "scan:done", ScanEvent{})
			}
		case helper.EventAlert:
			if ev.Alert != nil {
				a.notifyAlert(*ev.Alert)
			}
		case helper.EventLive:
			if ev.Live != nil && a.addLive(*ev.Live) {
				runtime.EventsEmit(a.ctx, "live:event", ev.Live)
			}
		}
	})
}

// addLive keeps one live event, unless it arrived already with the backlog.
func (a *App) addLive(ev helper.Live) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n := len(a.live); n > 0 && ev.Seq <= a.live[n-1].Seq {
		return false
	}
	a.live = append(a.live, ev)
	if n := len(a.live) - liveKeep; n > 0 {
		a.live = append([]helper.Live{}, a.live[n:]...)
	}
	return true
}

func (a *App) setMonitoring(on bool) {
	a.mu.Lock()
	changed := a.monitoring != on
	a.monitoring = on
	a.mu.Unlock()
	if changed {
		runtime.EventsEmit(a.ctx, "monitor:status", on)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
