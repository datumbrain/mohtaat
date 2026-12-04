// Package monitor is the background half of the helper daemon: it reruns
// the checks on a schedule for the user at the console, keeps their current
// state on disk, watches processes start, exit and connect (live.go), and
// streams all of it to the app, with an alert for medium and high findings
// that were not there before. The app turns the alerts it is set to show
// into notifications. It changes nothing on the system.
package monitor

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"mohtaat/internal/audit"
	"mohtaat/internal/helper"
	"mohtaat/internal/store"
)

// Tiers: what changes from minute to minute (connections, processes) is
// polled often; what changes when software is installed is polled less.
// Polling misses processes that start and exit between two looks; Endpoint
// Security, a later phase, closes that gap.
var (
	FastChecks = []string{"network", "unsigned", "locations"}
	FastEvery  = time.Minute
	SlowEvery  = 5 * time.Minute
)

// User is the account being watched.
type User struct {
	UID  uint32
	Name string
	Home string
}

// Monitor runs the checks for whoever is at the console.
type Monitor struct {
	// Dir holds one state file per watched user, named by uid.
	Dir string
	// Console reports who is logged in at the screen; ok is false at the
	// login window, when there is nobody to watch.
	Console func() (User, bool)
	// Collect runs the privileged batch for a home folder, narrowed to keys.
	Collect func(ctx context.Context, home string, keys ...string) (map[string]string, error)
	// RunChecks runs checks; audit.Scan unless a test swaps it.
	RunChecks func(ctx context.Context, e *audit.Env, checks []audit.Check, onSection func(audit.Section)) []audit.Section
	// Exec runs the process watcher's commands (ps, lsof, codesign); the
	// real runner unless a test swaps it.
	Exec audit.Runner
	// PathOf is a process's real executable path, "" when it cannot be read;
	// the kernel's answer unless a test swaps it.
	PathOf func(pid int) string
	Log    func(format string, args ...any)

	signs *audit.SignCache
	once  sync.Once

	mu     sync.Mutex
	stores map[uint32]*store.Store
	subs   map[chan helper.Event]uint32

	// One scan at a time; a request that arrives during a poll waits for it.
	scanMu sync.Mutex

	live liveState
}

func (m *Monitor) init() {
	m.once.Do(func() {
		m.signs = audit.NewSignCache()
		if m.RunChecks == nil {
			m.RunChecks = audit.Scan
		}
		if m.Exec == nil {
			m.Exec = audit.NewEnv("").Run
		}
		if m.PathOf == nil {
			m.PathOf = pidPath
		}
	})
}

func (m *Monitor) logf(format string, args ...any) {
	if m.Log != nil {
		m.Log(format, args...)
	}
}

func (m *Monitor) storeFor(uid uint32) *store.Store {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stores == nil {
		m.stores = map[uint32]*store.Store{}
	}
	s, ok := m.stores[uid]
	if !ok {
		s = store.Open(filepath.Join(m.Dir, strconv.FormatUint(uint64(uid), 10)+".json"))
		m.stores[uid] = s
	}
	return s
}

// Run polls until ctx ends: everything at once to start, then each tier on
// its own schedule. The process watcher runs alongside.
func (m *Monitor) Run(ctx context.Context) {
	m.init()
	go m.watch(ctx)
	m.poll(ctx, audit.All())
	fast := time.NewTicker(FastEvery)
	slow := time.NewTicker(SlowEvery)
	defer fast.Stop()
	defer slow.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-slow.C:
			m.poll(ctx, audit.All())
		case <-fast.C:
			m.poll(ctx, audit.Pick(FastChecks))
		}
	}
}

func (m *Monitor) poll(ctx context.Context, checks []audit.Check) {
	u, ok := m.Console()
	if !ok {
		return
	}
	m.run(ctx, u, checks, helper.ReasonPoll)
}

// run scans checks for u, records each result, streams it, and raises one
// alert with the new medium and high findings.
func (m *Monitor) run(ctx context.Context, u User, checks []audit.Check, reason string) {
	m.init()
	m.scanMu.Lock()
	defer m.scanMu.Unlock()

	ids := make([]string, len(checks))
	for i, c := range checks {
		ids[i] = c.ID
	}
	m.publish(helper.Event{Type: helper.EventBegin, Reason: reason, Checks: ids, UID: u.UID})
	defer m.publish(helper.Event{Type: helper.EventDone, Reason: reason, UID: u.UID})

	env := audit.NewEnv(u.Home)
	env.User = u.Name
	env.Signs = m.signs
	if keys := audit.PrivKeysFor(checks); len(keys) > 0 {
		// On failure the checks run as if without admin rights: they come
		// back skipped or partial, and a skipped one keeps its last result.
		if priv, err := m.Collect(ctx, u.Home, keys...); err != nil {
			m.logf("privileged batch failed: %v", err)
		} else {
			env.UsePrivileged(priv)
		}
	} else {
		// Root sees everything the checks look at without the batch.
		env.Admin = true
	}

	st := m.storeFor(u.UID)
	now := time.Now()
	var items []helper.AlertItem
	m.RunChecks(ctx, env, checks, func(s audit.Section) {
		next, old, had, err := st.Record(s, env.Admin, now)
		if err != nil {
			m.logf("saving %s: %v", s.ID, err)
		}
		m.publish(helper.Event{Type: helper.EventCheck, Reason: reason, State: &next, UID: u.UID})
		// A first look is the baseline, not news.
		if had {
			for _, f := range store.NewlyFlagged(old.Section, next.Section, audit.Medium) {
				items = append(items, alertItem(s, f))
			}
		}
	})

	// One alert per scan at most, however much turned up.
	if len(items) > 0 {
		m.alert(u.UID, helper.Alert{Source: helper.AlertChecks, Items: items})
	}
}

// processTitle is "name (pid 123, user)", the form process findings take.
var processTitle = regexp.MustCompile(`^(.+?) \(pid \d+(?:, [^)]*)?\)$`)

// alertItem is what a notification says about a finding: its name without the
// process number and account, and the first warning in its detail as the why.
func alertItem(s audit.Section, f audit.Finding) helper.AlertItem {
	title := f.Title
	if m := processTitle.FindStringSubmatch(title); m != nil {
		title = m[1]
	}
	why := ""
	for _, l := range strings.Split(f.Detail, "\n") {
		if w, ok := strings.CutPrefix(l, "! "); ok {
			why = w
			break
		}
	}
	return helper.AlertItem{ID: f.ID, Check: s.ID, Where: s.Title, Title: title, Why: why, Path: f.Path, Severity: f.Severity}
}

// alert asks the app to notify the user. Nothing is shown while the app is
// not running; the findings still carry their "new" mark when it opens.
func (m *Monitor) alert(uid uint32, a helper.Alert) {
	m.publish(helper.Event{Type: helper.EventAlert, Alert: &a, UID: uid})
}

// State returns the peer's current state per check.
func (m *Monitor) State(p helper.Peer) map[string]store.CheckState {
	return m.storeFor(p.UID).Snapshot()
}

// Scan runs the given checks now for the peer, in the background; results
// arrive on their subscription. Only the user at the console is watched, so
// only they can ask.
func (m *Monitor) Scan(p helper.Peer, ids []string) error {
	u, ok := m.Console()
	if !ok || u.UID != p.UID {
		return errors.New("only the user at the screen can be scanned")
	}
	checks := audit.Pick(ids)
	if len(checks) == 0 {
		return fmt.Errorf("no known checks in %v", ids)
	}
	go m.run(context.Background(), u, checks, helper.ReasonRequest)
	return nil
}

// Subscribe returns the peer's events until cancel is called. A subscriber
// too slow to keep up loses events rather than holding up the scan.
func (m *Monitor) Subscribe(p helper.Peer) (<-chan helper.Event, func()) {
	// Room for a burst of process starts on top of a scan's results.
	ch := make(chan helper.Event, 256)
	m.mu.Lock()
	if m.subs == nil {
		m.subs = map[chan helper.Event]uint32{}
	}
	m.subs[ch] = p.UID
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		delete(m.subs, ch)
		m.mu.Unlock()
	}
}

func (m *Monitor) publish(ev helper.Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for ch, uid := range m.subs {
		if ev.UID != 0 && uid != ev.UID {
			continue
		}
		select {
		case ch <- ev:
		default:
		}
	}
}
