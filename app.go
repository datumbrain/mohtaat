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

// bundleID is Mohtaat.app's bundle and code-signing identifier.
const bundleID = "com.datumbrain.mohtaat"

// liveKeep is how much live activity the app holds for the Live page.
const liveKeep = 1000

// theApp is the one App, for calls that arrive from Objective-C.
var theApp *App

// App is bound to the frontend; its exported methods become JS functions.
type App struct {
	ctx    context.Context
	st     *state
	checks *store.Store
	// hidden is true when the launch agent started Mohtaat at login.
	hidden bool

	mu       sync.Mutex
	scanning bool
	// monitoring is whether the app is following the background monitor
	// (follow.go); monitorScan whether the scan running is the monitor's.
	monitoring  bool
	monitorScan bool

	// What the process watcher reported, oldest first (follow.go).
	live []helper.Live
	// A check a clicked notification asked for before the page could take it.
	pendingOpen string
	// helperStale is true when the running daemon is still not the one in
	// this bundle after a restart and registering again (helper_sync.go).
	helperStale bool
}

func NewApp(hidden bool) *App {
	return &App{st: openState(), checks: openChecks(), hidden: hidden}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	keep := a.st.keepRunning()
	installBackground(keep, a.hidden && keep)
	if a.hidden && !keep {
		// Started at login by an agent that outlived the setting.
		showWindow()
	}
	if keep {
		// Re-register in case Mohtaat moved since; a no-op otherwise.
		_ = applyKeepRunning(true)
	}
	go a.follow(ctx)
}

// secondLaunch handles Mohtaat being opened again while it runs: the launch
// agent's start is ignored, anything else brings the window back.
func (a *App) secondLaunch(args []string) {
	if !launchedHidden(args) {
		showWindow()
	}
}

// openFromNotification shows the window on the page a clicked notification
// is about.
func (a *App) openFromNotification(check string) {
	showWindow()
	a.mu.Lock()
	a.pendingOpen = check
	a.mu.Unlock()
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "open:check", check)
	}
}

// TakePendingOpen returns, once, the page a clicked notification asked for.
func (a *App) TakePendingOpen() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.pendingOpen
	a.pendingOpen = ""
	return p
}

// SetKeepRunning turns running in the background on or off.
func (a *App) SetKeepRunning(on bool) error {
	a.st.setKeepRunning(on)
	return applyKeepRunning(on)
}

// LiveEvents returns the live activity the app holds, oldest first.
func (a *App) LiveEvents() []helper.Live {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]helper.Live{}, a.live...)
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
	Checks               map[string]CheckState `json:"checks"`
	Helper               string                `json:"helper"`
	HelperRunning        bool                  `json:"helperRunning"`
	HelperProblem        string                `json:"helperProblem"`
	FullDiskAccess       bool                  `json:"fullDiskAccess"`
	HelperFullDiskAccess *bool                 `json:"helperFullDiskAccess"`
	Notifications        string                `json:"notifications"`
	Scanning             bool                  `json:"scanning"`
	Monitoring           bool                  `json:"monitoring"`
	KeepRunning          bool                  `json:"keepRunning"`
	Ignored              []string              `json:"ignored"`
	Host                 string                `json:"host"`
	OS                   string                `json:"os"`
	Version              string                `json:"version"`
	Onboarded            bool                  `json:"onboarded"`
}

func (a *App) Current() Current {
	host, _ := os.Hostname()
	a.mu.Lock()
	scanning, monitoring := a.scanning, a.monitoring
	a.mu.Unlock()
	p := a.Permissions()
	return Current{
		Checks:               a.checks.Snapshot(),
		Helper:               p.Helper,
		HelperRunning:        p.HelperRunning,
		HelperProblem:        p.HelperProblem,
		FullDiskAccess:       p.FullDiskAccess,
		HelperFullDiskAccess: p.HelperFullDiskAccess,
		Notifications:        p.Notifications,
		Scanning:             scanning,
		Monitoring:           monitoring,
		KeepRunning:          a.st.keepRunning(),
		Ignored:              a.st.ignored(),
		Host:                 host,
		OS:                   macVersion(),
		Version:              version,
		Onboarded:            a.st.onboarded(),
	}
}

// Permissions is what the setup guide polls.
type Permissions struct {
	Helper string `json:"helper"`
	// HelperRunning is whether an approved helper answers. When it does not,
	// HelperProblem says why (problemNotRunning, problemNotAdmin,
	// problemRefused) and HelperError has the error itself.
	HelperRunning  bool   `json:"helperRunning"`
	HelperProblem  string `json:"helperProblem"`
	HelperError    string `json:"helperError"`
	FullDiskAccess bool   `json:"fullDiskAccess"`
	// HelperFullDiskAccess is the daemon's own grant; null while the helper
	// does not answer.
	HelperFullDiskAccess *bool  `json:"helperFullDiskAccess"`
	Notifications        string `json:"notifications"`
	KeepRunning          bool   `json:"keepRunning"`
	// LoginItem is the login agent that starts Mohtaat at login.
	LoginItem string   `json:"loginItem"`
	Location  Location `json:"location"`
}

func (a *App) Permissions() Permissions {
	p := Permissions{
		Helper:         helperStatus(),
		FullDiskAccess: a.HasFullDiskAccess(),
		Notifications:  notificationStatus(),
		KeepRunning:    a.st.keepRunning(),
		LoginItem:      loginItemStatus(),
		Location:       whereAmI(),
	}
	if p.Helper == helperEnabled {
		probe := probeHelper(context.Background(), helper.SocketPath)
		p.HelperRunning, p.HelperFullDiskAccess = probe.Running, probe.FullDiskAccess
		p.HelperProblem, p.HelperError = probe.Problem, probe.Error
		a.mu.Lock()
		if probe.Running && a.helperStale {
			p.HelperProblem = problemOutdated
		}
		a.mu.Unlock()
	}
	return p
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
	return openURL("x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles")
}

// RevealApp shows Mohtaat.app in Finder, to drag into the Full Disk Access
// list: macOS lists an app there only once it has been added by hand.
func (a *App) RevealApp() error {
	app := bundlePath()
	if app == "" {
		return errors.New("not running from an app bundle")
	}
	return a.Reveal(app)
}

// RevealHelper shows the helper's binary in Finder, to drag into the Full
// Disk Access list: the daemon needs its own grant, and the list's + button
// cannot reach inside an app bundle easily.
func (a *App) RevealHelper() error {
	app := bundlePath()
	if app == "" {
		return errors.New("the helper ships inside the built app")
	}
	return a.Reveal(filepath.Join(app, "Contents", "MacOS", "mohtaatd"))
}

func openURL(u string) error { return exec.Command("open", u).Run() }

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
