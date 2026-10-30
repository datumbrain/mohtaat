//go:build darwin

package main

import (
	"os"
	"syscall"
	"testing"
)

func TestCheckPeer(t *testing.T) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fds[0])
	defer syscall.Close(fds[1])

	// The peer is this test binary, which any requirement can describe.
	uid, err := checkPeer(fds[0], "always")
	if err != nil {
		t.Fatal(err)
	}
	if int(uid) != os.Geteuid() {
		t.Fatalf("uid = %d, want %d", uid, os.Geteuid())
	}
	// It is not Mohtaat, so the real requirement turns it away.
	if _, err := checkPeer(fds[0], `anchor apple generic and identifier "com.datumbrain.mohtaat" and certificate leaf[subject.OU] = "TEAM"`); err == nil {
		t.Fatal("an unsigned caller passed the Mohtaat requirement")
	}
	if _, err := checkPeer(fds[0], "not a requirement ("); err == nil {
		t.Fatal("an invalid requirement passed")
	}
}

func TestSelfTeamIDUnsigned(t *testing.T) {
	// Test binaries are ad-hoc signed by the linker: no team to pin callers to.
	if team := selfTeamID(); team != "" {
		t.Fatalf("team = %q", team)
	}
}
