package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	home := "/Users/someone"
	cases := []struct {
		app             string
		dev             bool
		ok, dmg, transl bool
	}{
		{app: "/Applications/Mohtaat.app", ok: true},
		{app: "/Applications/Utilities/Mohtaat.app", ok: true},
		{app: "/Users/someone/Applications/Mohtaat.app", ok: true},
		{app: "/Volumes/Mohtaat/Mohtaat.app", dmg: true},
		{app: "/private/var/folders/x/T/AppTranslocation/ABC/d/Mohtaat.app", transl: true},
		{app: "/Users/someone/Downloads/Mohtaat.app"},
		// Prefixes that only look right.
		{app: "/ApplicationsOld/Mohtaat.app"},
		{app: "/Users/someone/ApplicationsOld/Mohtaat.app"},
		{app: "/Users/other/Applications/Mohtaat.app"},
		// Development builds and code outside a bundle are left alone.
		{app: "/Users/someone/src/mohtaat/build/bin/Mohtaat.app", dev: true, ok: true},
		{app: "", ok: true},
	}
	for _, c := range cases {
		got := classify(c.app, home, c.dev)
		if got.OK != c.ok || got.DiskImage != c.dmg || got.Translocated != c.transl || got.Path != c.app {
			t.Errorf("classify(%q, dev=%v) = %+v", c.app, c.dev, got)
		}
	}
}

// fakeBundle makes a small .app with a file and a symlink in it, like the
// framework links in a real bundle.
func fakeBundle(t *testing.T, dir, marker string) string {
	t.Helper()
	app := filepath.Join(dir, "Mohtaat.app")
	macos := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macos, "Mohtaat"), []byte(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("MacOS/Mohtaat", filepath.Join(app, "Contents", "link")); err != nil {
		t.Fatal(err)
	}
	return app
}

func marker(t *testing.T, app string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(app, "Contents", "MacOS", "Mohtaat"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noLeftovers checks the staging copies are gone from dir.
func noLeftovers(t *testing.T, dir string) {
	t.Helper()
	for _, n := range []string{".Mohtaat.app.new", ".Mohtaat.app.old"} {
		if _, err := os.Lstat(filepath.Join(dir, n)); err == nil {
			t.Errorf("%s left behind in %s", n, dir)
		}
	}
}

// readOnly makes dir unwritable for the test's duration.
func readOnly(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

func TestMoveBundle(t *testing.T) {
	src := fakeBundle(t, t.TempDir(), "new")
	apps := t.TempDir()

	dest, err := moveBundle(src, []string{apps})
	if err != nil {
		t.Fatal(err)
	}
	if dest != filepath.Join(apps, "Mohtaat.app") || marker(t, dest) != "new" {
		t.Fatalf("dest = %s, marker %q", dest, marker(t, dest))
	}
	if l, err := os.Readlink(filepath.Join(dest, "Contents", "link")); err != nil || l != "MacOS/Mohtaat" {
		t.Fatalf("symlink not kept: %q, %v", l, err)
	}
	// The original stays where it was; macOS still runs it until it quits.
	if marker(t, src) != "new" {
		t.Fatal("source changed")
	}
	noLeftovers(t, apps)
}

func TestMoveBundleReplacesOlderCopy(t *testing.T) {
	src := fakeBundle(t, t.TempDir(), "new")
	apps := t.TempDir()
	fakeBundle(t, apps, "old")

	dest, err := moveBundle(src, []string{apps})
	if err != nil {
		t.Fatal(err)
	}
	if marker(t, dest) != "new" {
		t.Fatalf("older copy not replaced: %q", marker(t, dest))
	}
	noLeftovers(t, apps)
}

func TestMoveBundleFallsBackToHomeApplications(t *testing.T) {
	src := fakeBundle(t, t.TempDir(), "new")
	system := t.TempDir()
	readOnly(t, system)
	// ~/Applications may not exist yet.
	user := filepath.Join(t.TempDir(), "Applications")

	dest, err := moveBundle(src, []string{system, user})
	if err != nil {
		t.Fatal(err)
	}
	if dest != filepath.Join(user, "Mohtaat.app") || marker(t, dest) != "new" {
		t.Fatalf("dest = %s", dest)
	}
	if _, err := os.Lstat(filepath.Join(system, "Mohtaat.app")); err == nil {
		t.Fatal("copied into the read-only folder")
	}
}

func TestMoveBundleFailureKeepsOlderCopy(t *testing.T) {
	src := fakeBundle(t, t.TempDir(), "new")
	apps := t.TempDir()
	fakeBundle(t, apps, "old")
	readOnly(t, apps)

	_, err := moveBundle(src, []string{apps})
	if err == nil || !strings.Contains(err.Error(), "Drag it there in Finder") {
		t.Fatalf("err = %v", err)
	}
	// Nothing in Applications was touched.
	if marker(t, filepath.Join(apps, "Mohtaat.app")) != "old" {
		t.Fatal("the older copy was damaged")
	}
	noLeftovers(t, apps)
}
