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
)

// version is the GitHub release tag (vMAJOR.MINOR.PATCH.YYMMDD), stamped at
// build time by scripts/release.sh via -ldflags; "dev" for unstamped builds.
var version = "dev"

// App is bound to the frontend; its exported methods become JS functions.
type App struct {
	ctx context.Context
	st  *state

	mu       sync.Mutex
	scanning bool
}

func NewApp() *App { return &App{st: openState()} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// SectionInfo lists the checks so the UI can draw its sidebar before results arrive.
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

// AppState is what the UI needs at launch and after each scan.
type AppState struct {
	Ignored   []string `json:"ignored"`
	Previous  []string `json:"previous"`
	LastScan  int64    `json:"lastScan"`
	Host      string   `json:"host"`
	OS        string   `json:"os"`
	Version   string   `json:"version"`
	Onboarded bool     `json:"onboarded"`
}

func (a *App) State() AppState {
	ig, pv, last := a.st.snapshot()
	host, _ := os.Hostname()
	return AppState{ig, pv, last, host, macVersion(), version, a.st.onboarded()}
}

func macVersion() string {
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// StartScan runs the listed checks (all of them when none are listed) in the
// background and returns the new audit's ID. Progress arrives as events, each
// carrying that ID: "scan:section" (one per finished check), "scan:warning",
// "scan:done" (with its history entry) and "scan:failed".
func (a *App) StartScan(admin bool, checks []string) (string, error) {
	picked := audit.Pick(checks)
	if len(picked) == 0 {
		return "", errors.New("choose at least one check")
	}
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return "", errors.New("an audit is already running")
	}
	a.scanning = true
	a.mu.Unlock()

	id := newAuditID(time.Now())
	go a.runScan(id, admin, picked)
	return id, nil
}

// ScanEvent is the payload of every scan:* event.
type ScanEvent struct {
	ID      string         `json:"id"`
	Section *audit.Section `json:"section,omitempty"`
	Admin   bool           `json:"admin"`
	Message string         `json:"message,omitempty"`
	Record  *AuditRecord   `json:"record,omitempty"`
}

func (a *App) runScan(id string, admin bool, checks []audit.Check) {
	defer func() {
		a.mu.Lock()
		a.scanning = false
		a.mu.Unlock()
	}()
	started := time.Now()
	home, _ := os.UserHomeDir()
	env := audit.NewEnv(home)
	ctx := context.Background()

	if admin {
		if err := env.RunPrivileged(ctx); err != nil {
			runtime.EventsEmit(a.ctx, "scan:warning", ScanEvent{ID: id, Message: err.Error() + ". Continuing without admin rights."})
		} else {
			env.Admin = true
		}
	}
	runtime.EventsEmit(a.ctx, "scan:begin", ScanEvent{ID: id, Admin: env.Admin})

	secs := audit.Scan(ctx, env, checks, func(s audit.Section) {
		runtime.EventsEmit(a.ctx, "scan:section", ScanEvent{ID: id, Section: &s})
	})

	// "New" means not flagged in the audit before this one.
	var previous []string
	if hist, _ := loadHistory(); len(hist) > 0 {
		if prev, _ := loadResult(hist[0].ID); prev != nil {
			previous = flaggedIDs(prev.Sections)
		}
	}
	res := &AuditResult{ID: id, StartedAt: started.Format(time.RFC3339), Admin: env.Admin, Sections: secs, Previous: previous}
	rec, err := recordAudit(res)
	if err != nil {
		runtime.EventsEmit(a.ctx, "scan:failed", ScanEvent{ID: id, Message: "Could not save this audit: " + err.Error()})
		return
	}
	a.st.recordScan(flaggedIDs(secs), started.Unix())
	runtime.EventsEmit(a.ctx, "scan:done", ScanEvent{ID: id, Admin: env.Admin, Record: &rec})
}

// ListAudits returns past audits, newest first.
func (a *App) ListAudits() ([]AuditRecord, error) { return loadHistory() }

// GetAudit returns a past audit's full report, or nil if it is no longer kept.
func (a *App) GetAudit(id string) (*AuditResult, error) { return loadResult(id) }

func (a *App) Ignore(id string)   { a.st.setIgnored(id, true) }
func (a *App) Unignore(id string) { a.st.setIgnored(id, false) }

// ExportReport asks where to save, then writes a Markdown report of the given audit.
func (a *App) ExportReport(id string) (string, error) {
	res, err := loadResult(id)
	if err != nil {
		return "", err
	}
	if res == nil {
		return "", errors.New("this audit is no longer kept")
	}
	secs, adm := res.Sections, res.Admin
	at, err := time.Parse(time.RFC3339, res.StartedAt)
	if err != nil {
		at = time.Now()
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Save audit report",
		DefaultFilename: "mohtaat-report-" + at.Format("2006-01-02") + ".md",
	})
	if err != nil || path == "" {
		return "", err
	}
	ig, _, _ := a.st.snapshot()
	im := map[string]bool{}
	for _, id := range ig {
		im[id] = true
	}
	host, _ := os.Hostname()
	return path, os.WriteFile(path, []byte(buildReport(host, macVersion(), at, adm, secs, im)), 0o600)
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

// FinishOnboarding remembers that the welcome guide has been seen.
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
