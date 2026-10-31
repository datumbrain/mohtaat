package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"mohtaat/internal/helper"
)

// Updates come from the manifest scripts/publish-downloads.sh writes with
// every release: the newest version and, per architecture, the DMG's URL,
// SHA-256 and size. Mohtaat checks it only when the user says so, once at a
// time or on every start (state.UpdateCheck), and never installs anything by
// itself: a newer DMG is downloaded, verified against the manifest and
// opened, and the user drags Mohtaat into Applications as on first install.

// updateFeed is the manifest; updateHost the only host a download may come
// from, whatever the manifest says.
const (
	updateFeed = "https://download.datumbrain.com/mohtaat/latest.json"
	updateHost = "download.datumbrain.com"
)

// What the user chose about checking for updates (state.UpdateCheck).
const (
	updateAsk    = ""       // ask each time Mohtaat starts
	updateAlways = "always" // check on every start without asking
)

// manifest is latest.json.
type manifest struct {
	Version   string                     `json:"version"`
	Released  string                     `json:"released"`
	Downloads map[string]manifestPackage `json:"downloads"`
}

type manifestPackage struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// UpdateInfo is what a check found.
type UpdateInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	// Available is true when Latest is newer than Current. A development
	// build is never behind.
	Available bool   `json:"available"`
	Dev       bool   `json:"dev"`
	Released  string `json:"released"`
	// Size of this Mac's download, in bytes.
	Size int64 `json:"size"`
}

// UpdateProgress is the payload of "update:progress".
type UpdateProgress struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// updater fetches the manifest and downloads from it; tests point it at a
// local server.
type updater struct {
	feed   string
	host   string
	arch   string
	client *http.Client
}

func newUpdater() updater {
	return updater{feed: updateFeed, host: updateHost, arch: goruntime.GOARCH, client: &http.Client{Timeout: 5 * time.Minute}}
}

func (u updater) fetch(ctx context.Context) (manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.feed, nil)
	if err != nil {
		return manifest{}, err
	}
	req.Header.Set("User-Agent", "Mohtaat/"+version)
	res, err := u.client.Do(req)
	if err != nil {
		return manifest{}, errors.New("could not reach the update server")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return manifest{}, fmt.Errorf("the update server answered %s", res.Status)
	}
	var m manifest
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&m); err != nil {
		return manifest{}, errors.New("the update server sent something unreadable")
	}
	if _, ok := parseVersion(m.Version); !ok {
		return manifest{}, fmt.Errorf("the update server named an odd version %q", m.Version)
	}
	return m, nil
}

// check compares the manifest with current.
func (u updater) check(ctx context.Context, current string) (UpdateInfo, manifestPackage, error) {
	m, err := u.fetch(ctx)
	if err != nil {
		return UpdateInfo{}, manifestPackage{}, err
	}
	pkg := m.Downloads[u.arch]
	info := UpdateInfo{Current: current, Latest: m.Version, Released: m.Released, Size: pkg.Size}
	if _, ok := parseVersion(current); !ok {
		info.Dev = true
		return info, pkg, nil
	}
	info.Available = newerVersion(m.Version, current)
	return info, pkg, nil
}

// download fetches pkg into dir, checks its size and SHA-256 against the
// manifest, and returns the file's path. A file already there that matches
// is used as it is. progress is called as bytes arrive.
func (u updater) download(ctx context.Context, pkg manifestPackage, dir string, progress func(done, total int64)) (string, error) {
	link, err := url.Parse(pkg.URL)
	if err != nil || link.Scheme != "https" || link.Host != u.host {
		return "", fmt.Errorf("refusing to download from %q", pkg.URL)
	}
	name := path.Base(link.Path)
	if !strings.HasSuffix(name, ".dmg") || strings.ContainsAny(name, `/\`) || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("refusing to save %q", name)
	}
	want := strings.ToLower(pkg.SHA256)
	if len(want) != 64 || pkg.Size <= 0 {
		return "", errors.New("the update server gave no checksum for this Mac")
	}
	dest := filepath.Join(dir, name)
	if got, err := helper.Digest(dest); err == nil && got == want {
		progress(pkg.Size, pkg.Size)
		return dest, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mohtaat/"+version)
	res, err := u.client.Do(req)
	if err != nil {
		return "", errors.New("the download did not start")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the download server answered %s", res.Status)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*.part")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	h := sha256.New()
	pr := &progressReader{r: io.LimitReader(res.Body, pkg.Size+1), total: pkg.Size, report: progress}
	n, err := io.Copy(io.MultiWriter(tmp, h), pr)
	if err != nil {
		return "", errors.New("the download stopped part way")
	}
	if n != pkg.Size {
		return "", fmt.Errorf("the download is %d bytes, not the %d expected", n, pkg.Size)
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return "", errors.New("the download does not match its checksum, so it was thrown away")
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return "", err
	}
	return dest, nil
}

// progressReader reports at most every 64 KiB, so the frontend is not sent
// an event per read.
type progressReader struct {
	r           io.Reader
	done, total int64
	last        int64
	report      func(done, total int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.done-p.last >= 64<<10 || err == io.EOF {
		p.last = p.done
		p.report(p.done, p.total)
	}
	return n, err
}

// parseVersion reads vMAJOR.MINOR.PATCH.YYMMDD into its four numbers.
func parseVersion(v string) ([4]int, bool) {
	var out [4]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if !strings.HasPrefix(v, "v") || len(parts) != 4 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// newerVersion reports whether a is a later release than b. The date only
// breaks a tie, which a re-cut release of the same version would be.
func newerVersion(a, b string) bool {
	x, okA := parseVersion(a)
	y, okB := parseVersion(b)
	if !okA || !okB {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// UpdateCheck is what the user chose: "" to be asked when Mohtaat starts,
// "always" to check on every start.
func (a *App) UpdateCheck() string { return a.st.updateCheck() }

// SetUpdateCheck saves whether to check for updates on every start.
func (a *App) SetUpdateCheck(always bool) {
	if always {
		a.st.setUpdateCheck(updateAlways)
	} else {
		a.st.setUpdateCheck(updateAsk)
	}
}

// CheckForUpdate asks the update server for the newest version.
func (a *App) CheckForUpdate() (UpdateInfo, error) {
	info, _, err := newUpdater().check(context.Background(), version)
	return info, err
}

// DownloadUpdate downloads the newest DMG for this Mac into Downloads,
// verifies it and opens it, so the user can drag Mohtaat into Applications.
// Progress arrives as "update:progress" events. It returns the DMG's path.
func (a *App) DownloadUpdate() (string, error) {
	u := newUpdater()
	ctx := context.Background()
	info, pkg, err := u.check(ctx, version)
	if err != nil {
		return "", err
	}
	if !info.Available {
		return "", errors.New("Mohtaat is already up to date")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dmg, err := u.download(ctx, pkg, filepath.Join(home, "Downloads"), func(done, total int64) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "update:progress", UpdateProgress{Done: done, Total: total})
		}
	})
	if err != nil {
		return "", err
	}
	if err := exec.Command("open", dmg).Run(); err != nil {
		return dmg, fmt.Errorf("downloaded, but could not open it: %w", err)
	}
	return dmg, nil
}
