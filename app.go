package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mohtaat/internal/audit"
	"mohtaat/internal/helper"
	"mohtaat/internal/store"
)

// version is the GitHub release tag (vMAJOR.MINOR.PATCH.YYMMDD), stamped at
// build time by scripts/release.sh via -ldflags; "dev" for unstamped builds.
var version = "dev"

// App is bound to the frontend; its exported methods become JS functions.
type App struct {
	ctx    context.Context
	st     *state
	checks *store.Store

	mu       sync.Mutex
	scanning bool
	// monitoring is whether the app is following the background monitor
	// (follow.go); monitorScan whether the scan running is the monitor's.
	monitoring  bool
	monitorScan bool
}

func NewApp() *App { return &App{st: openState(), checks: openChecks()} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	go a.follow(ctx)
}

// SectionInfo lists the checks so the UI can draw its check list before results arrive.
type SectionInfo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	NeedsAdmin  bool   `json:"needsAdmin"`
}

// Sections returns every check in display order.
func (a *App) Sections() []SectionInfo {
	var out []SectionInfo
	for _, c := range audit.All() {
		out = append(out, SectionInfo{c.ID, c.Title, c.Description, c.NeedsAdmin})
	}
	return out
}

// Current is how this Mac stands as far as Mohtaat knows: every check's
// latest result, the permissions it has, and what the user has decided.
type Current struct {
	Checks         map[string]CheckState `json:"checks"`
	Helper         string                `json:"helper"`
	FullDiskAccess bool                  `json:"fullDiskAccess"`
	Scanning       bool                  `json:"scanning"`
	Monitoring     bool                  `json:"monitoring"`
	Ignored        []string              `json:"ignored"`
	Host           string                `json:"host"`
	OS             string                `json:"os"`
	Version        string                `json:"version"`
	Onboarded      bool                  `json:"onboarded"`
}

func (a *App) Current() Current {
	host, _ := os.Hostname()
	a.mu.Lock()
	scanning, monitoring := a.scanning, a.monitoring
	a.mu.Unlock()
	return Current{
		Checks:         a.checks.Snapshot(),
		Helper:         helperStatus(),
		FullDiskAccess: a.HasFullDiskAccess(),
		Scanning:       scanning,
		Monitoring:     monitoring,
		Ignored:        a.st.ignored(),
		Host:           host,
		OS:             macVersion(),
		Version:        version,
		Onboarded:      a.st.onboarded(),
	}
}

// Permissions is the part of Current the setup guide polls.
type Permissions struct {
	Helper         string `json:"helper"`
	FullDiskAccess bool   `json:"fullDiskAccess"`
}

func (a *App) Permissions() Permissions {
	return Permissions{Helper: helperStatus(), FullDiskAccess: a.HasFullDiskAccess()}
}

func macVersion() string {
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// StartScan runs the listed checks (all of them when none are listed) in the
// background. With the helper approved, the background monitor runs them as
// root and its results arrive through follow.go. Without it admin checks are
// skipped or partial, unless password is set, in which case macOS asks for
// an administrator password for this one scan.
//
// Progress arrives as events: "scan:begin", "scan:check" (one per finished
// check, carrying its new state), "scan:warning", "scan:done".
func (a *App) StartScan(checks []string, password bool) error {
	picked := audit.Pick(checks)
	if len(picked) == 0 {
		return errors.New("choose at least one check")
	}
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return errors.New("a scan is already running")
	}
	a.scanning = true
	monitoring := a.monitoring
	a.monitorScan = monitoring
	a.mu.Unlock()

	if monitoring {
		ids := make([]string, len(picked))
		for i, c := range picked {
			ids[i] = c.ID
		}
		if err := helper.Scan(context.Background(), helper.SocketPath, ids); err != nil {
			a.mu.Lock()
			a.scanning, a.monitorScan = false, false
			a.mu.Unlock()
			return err
		}
		return nil
	}
	go a.runScan(picked, password)
	return nil
}

// ScanEvent is the payload of every scan:* event.
type ScanEvent struct {
	Checks  []string    `json:"checks,omitempty"`
	Admin   bool        `json:"admin"`
	Message string      `json:"message,omitempty"`
	ID      string      `json:"id,omitempty"`
	State   *CheckState `json:"state,omitempty"`
}

func (a *App) runScan(checks []audit.Check, password bool) {
	defer func() {
		a.mu.Lock()
		a.scanning = false
		a.mu.Unlock()
		runtime.EventsEmit(a.ctx, "scan:done", ScanEvent{})
	}()
	home, _ := os.UserHomeDir()
	env := audit.NewEnv(home)
	ctx := context.Background()

	ids := make([]string, len(checks))
	needsAdmin := false
	for i, c := range checks {
		ids[i] = c.ID
		needsAdmin = needsAdmin || c.NeedsAdmin
	}

	if needsAdmin {
		warn := func(msg string) {
			runtime.EventsEmit(a.ctx, "scan:warning", ScanEvent{Message: msg})
		}
		switch {
		case helperStatus() == helperEnabled:
			if priv, err := helper.Collect(ctx, helper.SocketPath); err != nil {
				warn(err.Error() + ". Admin checks ran without admin rights.")
			} else {
				env.UsePrivileged(priv)
			}
		case password:
			if err := env.RunPrivileged(ctx); err != nil {
				warn(err.Error() + ". Admin checks ran without admin rights.")
			} else {
				env.Admin = true
			}
		}
	}
	runtime.EventsEmit(a.ctx, "scan:begin", ScanEvent{Checks: ids, Admin: env.Admin})

	audit.Scan(ctx, env, checks, func(s audit.Section) {
		st, _, _, err := a.checks.Record(s, env.Admin, time.Now())
		if err != nil {
			runtime.EventsEmit(a.ctx, "scan:warning", ScanEvent{Message: "Could not save " + s.Title + ": " + err.Error()})
		}
		runtime.EventsEmit(a.ctx, "scan:check", ScanEvent{ID: s.ID, State: &st})
	})
}

func (a *App) Ignore(id string)   { a.st.setIgnored(id, true) }
func (a *App) Unignore(id string) { a.st.setIgnored(id, false) }

// ExportReport asks where to save, then writes a Markdown report of the
// current state of every check.
func (a *App) ExportReport() (string, error) {
	cur := a.checks.Snapshot()
	if len(cur) == 0 {
		return "", errors.New("nothing has been scanned yet")
	}
	now := time.Now()
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save report",
		DefaultFilename: "mohtaat-report-" + now.Format("2006-01-02") + ".md",
	})
	if err != nil || path == "" {
		return "", err
	}
	im := map[string]bool{}
	for _, id := range a.st.ignored() {
		im[id] = true
	}
	var states []CheckState
	for _, c := range audit.All() {
		if st, ok := cur[c.ID]; ok {
			states = append(states, st)
		}
	}
	host, _ := os.Hostname()
	return path, os.WriteFile(path, []byte(buildReport(host, macVersion(), now, states, im)), 0o600)
}

// Reveal shows a file in Finder.
func (a *App) Reveal(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("not an absolute path")
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return exec.Command("open", "-R", path).Run()
}

// OpenFullDiskAccess opens the Privacy pane where the user can grant Mohtaat
// Full Disk Access, which unlocks the privacy-permissions check.
func (a *App) OpenFullDiskAccess() error {
	return exec.Command("open", "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles").Run()
}

// FinishOnboarding remembers that the setup guide has been seen.
func (a *App) FinishOnboarding() { a.st.setOnboarded() }

// HasFullDiskAccess reports whether Mohtaat can read the protected privacy
// database, which only works once Full Disk Access has been granted.
func (a *App) HasFullDiskAccess() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	f, err := os.Open(filepath.Join(home, "Library/Application Support/com.apple.TCC/TCC.db"))
	if err != nil {
		return false
	}
	f.Close()
	return true
}
