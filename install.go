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
	home, _ := os.UserHomeDir()
	return classify(bundlePath(), home, version == "dev")
}

// classify says whether a bundle at app is somewhere it can stay. Anything
// outside a bundle (go run, tests) and development builds count as fine.
func classify(app, home string, dev bool) Location {
	loc := Location{
		Path:         app,
		DiskImage:    strings.HasPrefix(app, "/Volumes/"),
		Translocated: strings.Contains(app, "/AppTranslocation/"),
	}
	loc.OK = dev || app == "" ||
		strings.HasPrefix(app, "/Applications/") ||
		(home != "" && strings.HasPrefix(app, filepath.Join(home, "Applications")+"/"))
	return loc
}

// InstallLocation reports where Mohtaat is running from.
func (a *App) InstallLocation() Location { return whereAmI() }

// MoveToApplications copies Mohtaat into /Applications (or ~/Applications
// when /Applications is not writable, as for a standard user), replacing an
// older copy there, then quits and opens the copy.
func (a *App) MoveToApplications() error {
	loc := whereAmI()
	if loc.Path == "" {
		return errors.New("not running from an app bundle")
	}
	if loc.OK {
		return nil
	}
	dirs := []string{"/Applications"}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	dest, err := moveBundle(loc.Path, dirs)
	if err != nil {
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

// moveBundle copies the bundle at src into the first of dirs it can write
// to and returns where it went. An older copy already there is replaced only
// once the new one is complete, so a failure part way leaves it as it was.
func moveBundle(src string, dirs []string) (string, error) {
	name := filepath.Base(src)
	var errs []string
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			errs = append(errs, err.Error())
			continue
		}
		dest := filepath.Join(dir, name)
		tmp := filepath.Join(dir, "."+name+".new")
		old := filepath.Join(dir, "."+name+".old")
		_ = os.RemoveAll(tmp)
		// ditto keeps the bundle's signature, symlinks and extended
		// attributes.
		if out, err := exec.Command("ditto", src, tmp).CombinedOutput(); err != nil {
			_ = os.RemoveAll(tmp)
			errs = append(errs, dir+": "+strings.TrimSpace(string(out)))
			continue
		}
		_ = os.RemoveAll(old)
		hadOld := false
		if _, err := os.Lstat(dest); err == nil {
			if err := os.Rename(dest, old); err != nil {
				_ = os.RemoveAll(tmp)
				errs = append(errs, dir+": could not move the older copy aside: "+err.Error())
				continue
			}
			hadOld = true
		}
		if err := os.Rename(tmp, dest); err != nil {
			if hadOld {
				_ = os.Rename(old, dest)
			}
			_ = os.RemoveAll(tmp)
			errs = append(errs, dir+": "+err.Error())
			continue
		}
		_ = os.RemoveAll(old)
		return dest, nil
	}
	return "", fmt.Errorf("could not copy Mohtaat into Applications (%s). Drag it there in Finder instead", strings.Join(errs, "; "))
}
