package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Location is where the running Mohtaat.app is. The helper and the launch
// agent are registered from the bundle they ship in, so a copy run straight
// from the disk image, or from a translocated quarantine copy, would leave
// them pointing at a path that disappears.
type Location struct {
	Path string `json:"path"`
	// OK is true in /Applications or ~/Applications, and in development.
	OK bool `json:"ok"`
	// DiskImage is true when running from a mounted volume (the DMG).
	DiskImage bool `json:"diskImage"`
	// Translocated is true when macOS runs a quarantined copy from a random
	// read-only path, which is what happens to an app opened in Downloads.
	Translocated bool `json:"translocated"`
}

// bundlePath is the .app the running binary is in, or "" outside a bundle.
func bundlePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(app, ".app") {
		return ""
	}
	return app
}

func whereAmI() Location {
	app := bundlePath()
	loc := Location{
		Path:         app,
		DiskImage:    strings.HasPrefix(app, "/Volumes/"),
		Translocated: strings.Contains(app, "/AppTranslocation/"),
	}
	home, _ := os.UserHomeDir()
	loc.OK = version == "dev" || app == "" ||
		strings.HasPrefix(app, "/Applications/") ||
		(home != "" && strings.HasPrefix(app, filepath.Join(home, "Applications")+"/"))
	return loc
}

// InstallLocation reports where Mohtaat is running from.
func (a *App) InstallLocation() Location { return whereAmI() }

// MoveToApplications copies Mohtaat into /Applications, replacing an older
// copy there, then quits and opens the copy.
func (a *App) MoveToApplications() error {
	loc := whereAmI()
	if loc.Path == "" {
		return errors.New("not running from an app bundle")
	}
	if loc.OK {
		return nil
	}
	dest := filepath.Join("/Applications", filepath.Base(loc.Path))
	tmp := filepath.Join("/Applications", "."+filepath.Base(loc.Path)+".new")
	_ = os.RemoveAll(tmp)
	// ditto keeps the bundle's signature, symlinks and extended attributes.
	if out, err := exec.Command("ditto", loc.Path, tmp).CombinedOutput(); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("could not copy Mohtaat into Applications (%s). Drag it there in Finder instead", strings.TrimSpace(string(out)))
	}
	if err := os.RemoveAll(dest); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("could not replace the copy in Applications: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	// Only one Mohtaat runs at a time, so the copy opens once this one has
	// gone.
	script := `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; open "$0"`
	if err := exec.Command("/bin/sh", "-c", script, dest, strconv.Itoa(os.Getpid())).Start(); err != nil {
		return err
	}
	runtime.Quit(a.ctx)
	return nil
}
