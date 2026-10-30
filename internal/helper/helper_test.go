package helper

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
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
		Run: func(_ context.Context, home string) (map[string]string, error) {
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
		Run: func(context.Context, string) (map[string]string, error) {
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
