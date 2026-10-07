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
	last     []audit.Section
	lastAt   time.Time
	lastAdm  bool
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

// StartScan runs all checks in the background. Progress arrives as events:
// "scan:section" (one per finished check), "scan:warning" and "scan:done".
func (a *App) StartScan(admin bool) error {
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return errors.New("a scan is already running")
	}
	a.scanning = true
	a.mu.Unlock()

	go a.runScan(admin)
	return nil
}

func (a *App) runScan(admin bool) {
	defer func() {
		a.mu.Lock()
		a.scanning = false
		a.mu.Unlock()
	}()
	home, _ := os.UserHomeDir()
	env := audit.NewEnv(home)
	ctx := context.Background()

	if admin {
		if err := env.RunPrivileged(ctx); err != nil {
			runtime.EventsEmit(a.ctx, "scan:warning", err.Error()+". Continuing without admin rights.")
		} else {
			env.Admin = true
		}
	}
	runtime.EventsEmit(a.ctx, "scan:begin", env.Admin)

	secs := audit.Scan(ctx, env, func(s audit.Section) { runtime.EventsEmit(a.ctx, "scan:section", s) })

	var ids []string
	for _, s := range secs {
		for _, f := range s.Findings {
			if f.Severity != audit.Info {
				ids = append(ids, f.ID)
			}
		}
	}
	at := time.Now()
	a.mu.Lock()
	a.last, a.lastAt, a.lastAdm = secs, at, env.Admin
	a.mu.Unlock()
	// Emit before recording so the UI can still diff against the previous scan.
	runtime.EventsEmit(a.ctx, "scan:done", at.Unix())
	a.st.recordScan(ids, at.Unix())
}

func (a *App) Ignore(id string)   { a.st.setIgnored(id, true) }
func (a *App) Unignore(id string) { a.st.setIgnored(id, false) }

// ExportReport asks where to save, then writes a Markdown report of the last scan.
func (a *App) ExportReport() (string, error) {
	a.mu.Lock()
	secs, at, adm := a.last, a.lastAt, a.lastAdm
	a.mu.Unlock()
	if secs == nil {
		return "", errors.New("run a scan first")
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
