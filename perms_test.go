package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"mohtaat/internal/helper"
)

func TestServiceState(t *testing.T) {
	cases := []struct {
		code  int
		plist bool
		want  string
	}{
		{0, true, serviceNotRegistered},
		{1, true, serviceEnabled},
		{2, true, serviceRequiresApproval},
		// "Not found" is a service never registered when the plist ships in
		// the bundle, and a build without one (wails dev) otherwise.
		{3, true, serviceNotRegistered},
		{3, false, serviceUnavailable},
		// Before macOS 13, and anything new Apple adds.
		{-1, true, serviceUnavailable},
		{9, true, serviceUnavailable},
	}
	for _, c := range cases {
		if got := serviceState(c.code, c.plist); got != c.want {
			t.Errorf("serviceState(%d, %v) = %q, want %q", c.code, c.plist, got, c.want)
		}
	}
}

func TestNotesState(t *testing.T) {
	want := map[int]string{
		-1: notesUnavailable, 0: notesNotAsked, 1: notesDenied, 2: notesAllowed,
		3: notesProvisional, 4: notesProvisional, 7: notesUnavailable,
	}
	for code, w := range want {
		if got := notesState(code); got != w {
			t.Errorf("notesState(%d) = %q, want %q", code, got, w)
		}
	}
}

func TestProblemOf(t *testing.T) {
	cases := map[string]string{
		"not allowed: uid 502 is not an administrator":                 problemNotAdmin,
		"not allowed: code signature does not satisfy the requirement": problemRefused,
		// What the installed helper said to an unsigned caller.
		"not allowed: caller is not Mohtaat signed by this team":          problemRefused,
		"admin helper is not reachable: dial unix: connect: no such file": problemNotRunning,
		"admin helper gave no answer: EOF":                                problemNotRunning,
	}
	for msg, want := range cases {
		if got := problemOf(errors.New(msg)); got != want {
			t.Errorf("problemOf(%q) = %q, want %q", msg, got, want)
		}
	}
}

// serve starts a helper.Server on a short socket path (macOS caps Unix
// socket paths at 104 bytes, which t.TempDir() can exceed).
func serve(t *testing.T, authorize func(*net.UnixConn) (helper.Peer, error), fda bool) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "mhp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &helper.Server{
		Authorize: authorize,
		Run:       func(context.Context, string, ...string) (map[string]string, error) { return nil, nil },
		Access:    func() helper.Access { return helper.Access{FullDiskAccess: fda} },
	}
	go s.Serve(l)
	return path
}

func admin(*net.UnixConn) (helper.Peer, error) { return helper.Peer{UID: 501}, nil }

func TestProbeHelper(t *testing.T) {
	ctx := context.Background()

	t.Run("answers with its grant", func(t *testing.T) {
		for _, fda := range []bool{true, false} {
			p := probeHelper(ctx, serve(t, admin, fda))
			if !p.Running || p.FullDiskAccess == nil || *p.FullDiskAccess != fda || p.Problem != "" {
				t.Fatalf("fda %v: probe = %+v", fda, p)
			}
		}
	})

	t.Run("standard user", func(t *testing.T) {
		path := serve(t, func(*net.UnixConn) (helper.Peer, error) {
			return helper.Peer{}, errors.New("uid 502 is not an administrator")
		}, true)
		p := probeHelper(ctx, path)
		// Refused: not running as far as the app is concerned, and the grant
		// stays unknown rather than reading as "not granted".
		if p.Running || p.FullDiskAccess != nil || p.Problem != problemNotAdmin || p.Error == "" {
			t.Fatalf("probe = %+v", p)
		}
	})

	t.Run("wrong signature", func(t *testing.T) {
		path := serve(t, func(*net.UnixConn) (helper.Peer, error) {
			return helper.Peer{}, errors.New("code signature does not satisfy the requirement")
		}, true)
		if p := probeHelper(ctx, path); p.Running || p.Problem != problemRefused {
			t.Fatalf("probe = %+v", p)
		}
	})

	t.Run("not running", func(t *testing.T) {
		p := probeHelper(ctx, "/tmp/mohtaat-no-such.sock")
		if p.Running || p.FullDiskAccess != nil || p.Problem != problemNotRunning {
			t.Fatalf("probe = %+v", p)
		}
	})
}
