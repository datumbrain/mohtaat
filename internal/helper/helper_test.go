package helper

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mohtaat/internal/store"
)

// listen opens a socket in a short temp path: macOS caps Unix socket paths at
// 104 bytes, which t.TempDir() can exceed.
func listen(t *testing.T) (string, *net.UnixListener) {
	dir, err := os.MkdirTemp("/tmp", "mh")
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
	return path, l
}

func TestCollectRoundTrip(t *testing.T) {
	path, l := listen(t)
	var gotHome string
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{UID: 501, Home: "/Users/someone"}, nil },
		Run: func(_ context.Context, home string, _ ...string) (map[string]string, error) {
			gotHome = home
			return map[string]string{"btm": "items"}, nil
		},
	}
	go s.Serve(l)

	priv, err := Collect(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if priv["btm"] != "items" {
		t.Fatalf("priv = %v", priv)
	}
	// The home comes from the authorized peer, not from anything sent.
	if gotHome != "/Users/someone" {
		t.Fatalf("home = %q", gotHome)
	}
}

func TestCollectRefused(t *testing.T) {
	path, l := listen(t)
	ran := false
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{}, errors.New("not an admin") },
		Run: func(context.Context, string, ...string) (map[string]string, error) {
			ran = true
			return nil, nil
		},
	}
	go s.Serve(l)

	if _, err := Collect(context.Background(), path); err == nil {
		t.Fatal("refused caller got an answer")
	}
	if ran {
		t.Fatal("batch ran for a refused caller")
	}
}

func TestCollectNoDaemon(t *testing.T) {
	if _, err := Collect(context.Background(), "/tmp/mohtaat-no-such.sock"); err == nil {
		t.Fatal("expected an error with no daemon")
	}
}

// fakeMonitor records what the server asks of it.
type fakeMonitor struct {
	events  chan Event
	scanned []string
	peer    Peer
}

func (f *fakeMonitor) State(p Peer) map[string]store.CheckState {
	f.peer = p
	return map[string]store.CheckState{"ssh": {ScannedAt: "2026-10-30T10:00:00Z"}}
}

func (f *fakeMonitor) Subscribe(p Peer) (<-chan Event, func()) { return f.events, func() {} }

func (f *fakeMonitor) Scan(p Peer, checks []string) error {
	f.scanned = checks
	return nil
}

func (f *fakeMonitor) Recent() []Live { return []Live{{Seq: 1, Kind: LiveStart, Path: "/tmp/x"}} }

func TestMonitorOps(t *testing.T) {
	path, l := listen(t)
	mon := &fakeMonitor{events: make(chan Event, 4)}
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{UID: 501}, nil },
		Run:       func(context.Context, string, ...string) (map[string]string, error) { return nil, nil },
		Monitor:   mon,
	}
	go s.Serve(l)
	ctx := context.Background()

	states, err := State(ctx, path)
	if err != nil || states["ssh"].ScannedAt == "" || mon.peer.UID != 501 {
		t.Fatalf("state = %v, %v, peer %+v", states, err, mon.peer)
	}
	if err := Scan(ctx, path, []string{"network"}); err != nil || len(mon.scanned) != 1 {
		t.Fatalf("scan = %v, %v", mon.scanned, err)
	}
	if live, err := Recent(ctx, path); err != nil || len(live) != 1 || live[0].Path != "/tmp/x" {
		t.Fatalf("recent = %v, %v", live, err)
	}

	st := store.CheckState{ScannedAt: "now"}
	mon.events <- Event{Type: EventBegin, Reason: ReasonRequest, Checks: []string{"network"}}
	mon.events <- Event{Type: EventCheck, State: &st}
	mon.events <- Event{Type: EventAlert, Alert: &Alert{Source: AlertLive, Items: []AlertItem{{ID: "live|/tmp/x", Check: "live", Title: "x", Severity: "high"}}}}
	mon.events <- Event{Type: EventDone}
	sctx, cancel := context.WithCancel(ctx)
	var got []Event
	err = Subscribe(sctx, path, func(ev Event) {
		got = append(got, ev)
		if ev.Type == EventDone {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("subscribe ended with %v", err)
	}
	if len(got) != 4 || got[0].Reason != ReasonRequest || got[1].State == nil || got[1].State.ScannedAt != "now" || got[2].Alert == nil {
		t.Fatalf("events = %+v", got)
	}
}

func TestMonitorOpsWithoutMonitor(t *testing.T) {
	path, l := listen(t)
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{UID: 501}, nil },
		Run:       func(context.Context, string, ...string) (map[string]string, error) { return nil, nil },
		Access:    func() Access { return Access{FullDiskAccess: true} },
	}
	go s.Serve(l)
	if _, err := State(context.Background(), path); err == nil {
		t.Fatal("state answered with no monitor")
	}
	// Access needs no monitor.
	if a, err := AccessOf(context.Background(), path); err != nil || !a.FullDiskAccess {
		t.Fatalf("access = %+v, %v", a, err)
	}
	// Restart is refused when the daemon has no way to restart.
	if err := Restart(context.Background(), path); err == nil {
		t.Fatal("restart answered without a Restart hook")
	}
}

func TestRestart(t *testing.T) {
	path, l := listen(t)
	restarted := make(chan uint32, 1)
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{UID: 501}, nil },
		Run:       func(context.Context, string, ...string) (map[string]string, error) { return nil, nil },
	}
	s.Restart = func() { restarted <- 501 }
	go s.Serve(l)

	// The caller hears back before the daemon goes.
	if err := Restart(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	select {
	case <-restarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Restart hook never ran")
	}
}

func TestRefusedCallerCannotRestart(t *testing.T) {
	path, l := listen(t)
	ran := false
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{}, errors.New("uid 502 is not an administrator") },
		Run:       func(context.Context, string, ...string) (map[string]string, error) { return nil, nil },
		Restart:   func() { ran = true },
	}
	go s.Serve(l)
	err := Restart(context.Background(), path)
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("refused caller: %v", err)
	}
	if _, err := AccessOf(context.Background(), path); err == nil {
		t.Fatal("refused caller was told what the daemon can read")
	}
	if ran {
		t.Fatal("a refused caller restarted the daemon")
	}
}

func TestInfo(t *testing.T) {
	path, l := listen(t)
	want := Info{Version: "v1.0.6.261101", Path: "/Applications/Mohtaat.app/Contents/MacOS/mohtaatd", Digest: "abc"}
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{UID: 501}, nil },
		Info:      want,
	}
	go s.Serve(l)

	got, err := InfoOf(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("info = %+v", got)
	}
}

func TestDigest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Digest(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("digest = %s", got)
	}
}

// `mohtaatd --status` runs as whoever types it, which Authorize refuses.
func TestInfoForAnyCaller(t *testing.T) {
	path, l := listen(t)
	s := &Server{
		Authorize: func(*net.UnixConn) (Peer, error) { return Peer{}, errors.New("not Mohtaat") },
		Access:    func() Access { return Access{FullDiskAccess: true} },
		Info:      Info{Version: "v1"},
	}
	go s.Serve(l)

	if got, err := InfoOf(context.Background(), path); err != nil || got.Version != "v1" {
		t.Fatalf("info = %+v, %v", got, err)
	}
	if _, err := AccessOf(context.Background(), path); err == nil {
		t.Fatal("a refused caller was told what the daemon can read")
	}
}
