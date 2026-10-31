package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"mohtaat/internal/helper"
)

const (
	thisBin   = "/Applications/Mohtaat.app/Contents/MacOS/mohtaatd"
	newBuild  = "new"
	oldBuild  = "old"
	thisPlist = "plist-2"
)

func TestJudgeHelper(t *testing.T) {
	cases := []struct {
		name string
		info helper.Info
		err  error
		want helperVerdict
	}{
		{"same build", helper.Info{Path: thisBin, Digest: newBuild}, nil, helperCurrent},
		{"old build still running", helper.Info{Path: thisBin, Digest: oldBuild}, nil, helperOld},
		{"too old to know info", helper.Info{}, errors.New("unknown request"), helperOld},
		{"another copy", helper.Info{Path: "/Users/x/Applications/Mohtaat.app/Contents/MacOS/mohtaatd", Digest: newBuild}, nil, helperElsewhere},
		{"not answering", helper.Info{}, errors.New("admin helper is not reachable"), helperUnknown},
	}
	for _, c := range cases {
		if got := judgeHelper(c.info, c.err, thisBin, newBuild); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// Outside a bundle there is nothing to compare with.
	if got := judgeHelper(helper.Info{Digest: oldBuild}, nil, "", ""); got != helperUnknown {
		t.Errorf("no bundle: got %v", got)
	}
}

// fakeDaemon is launchd and the daemon as helperSync sees them.
type fakeDaemon struct {
	running    helper.Info
	err        error
	onRestart  helper.Info // what launchd starts after a restart
	onRegister helper.Info // what launchd starts after registering again
	restarts   int
	registers  int
	saved      string
}

func (f *fakeDaemon) sync() helperSync {
	return helperSync{
		bin:    thisBin,
		digest: newBuild,
		plist:  thisPlist,
		info:   func(context.Context) (helper.Info, error) { return f.running, f.err },
		restart: func(context.Context) error {
			f.restarts++
			f.running, f.err = f.onRestart, nil
			return nil
		},
		reregister: func() error {
			f.registers++
			f.running, f.err = f.onRegister, nil
			return nil
		},
		savedPlist: func() string { return f.saved },
		savePlist:  func(d string) { f.saved = d },
		wait:       20 * time.Millisecond,
	}
}

var (
	current = helper.Info{Path: thisBin, Digest: newBuild}
	old     = helper.Info{Path: thisBin, Digest: oldBuild}
	other   = helper.Info{Path: "/Users/x/Applications/Mohtaat.app/Contents/MacOS/mohtaatd", Digest: oldBuild}
)

func TestHelperSync(t *testing.T) {
	t.Run("current daemon is left alone", func(t *testing.T) {
		f := &fakeDaemon{running: current, saved: thisPlist}
		if f.sync().run(context.Background()) || f.restarts+f.registers != 0 {
			t.Fatalf("stale or touched: restarts %d registers %d", f.restarts, f.registers)
		}
	})
	t.Run("old build is restarted", func(t *testing.T) {
		f := &fakeDaemon{running: old, onRestart: current, saved: thisPlist}
		if f.sync().run(context.Background()) || f.restarts != 1 || f.registers != 0 {
			t.Fatalf("restarts %d registers %d", f.restarts, f.registers)
		}
	})
	t.Run("a daemon from before info is restarted", func(t *testing.T) {
		f := &fakeDaemon{err: errors.New(helper.ErrUnknownRequest), onRestart: current, saved: thisPlist}
		if f.sync().run(context.Background()) || f.restarts != 1 {
			t.Fatalf("restarts %d", f.restarts)
		}
	})
	t.Run("old build that comes back old is registered again", func(t *testing.T) {
		f := &fakeDaemon{running: old, onRestart: old, onRegister: current, saved: thisPlist}
		if f.sync().run(context.Background()) || f.registers != 1 {
			t.Fatalf("registers %d", f.registers)
		}
	})
	t.Run("another copy is registered again without a restart", func(t *testing.T) {
		f := &fakeDaemon{running: other, onRegister: current, saved: thisPlist}
		if f.sync().run(context.Background()) || f.restarts != 0 || f.registers != 1 {
			t.Fatalf("restarts %d registers %d", f.restarts, f.registers)
		}
	})
	t.Run("a changed plist is registered again", func(t *testing.T) {
		f := &fakeDaemon{running: current, onRegister: current, saved: "plist-1"}
		if f.sync().run(context.Background()) || f.registers != 1 || f.saved != thisPlist {
			t.Fatalf("registers %d saved %q", f.registers, f.saved)
		}
	})
	t.Run("an unknown plist is recorded, not re-registered", func(t *testing.T) {
		f := &fakeDaemon{running: current}
		if f.sync().run(context.Background()) || f.registers != 0 || f.saved != thisPlist {
			t.Fatalf("registers %d saved %q", f.registers, f.saved)
		}
	})
	t.Run("still another copy after everything is stale", func(t *testing.T) {
		f := &fakeDaemon{running: other, onRegister: other, saved: thisPlist}
		if !f.sync().run(context.Background()) {
			t.Fatal("not reported stale")
		}
	})
	t.Run("waiting for approval after registering is not stale", func(t *testing.T) {
		f := &fakeDaemon{running: other, saved: thisPlist}
		s := f.sync()
		s.reregister = func() error {
			f.registers++
			f.err = errors.New("admin helper is not reachable")
			return nil
		}
		if s.run(context.Background()) {
			t.Fatal("a helper waiting for approval reported stale")
		}
	})
	t.Run("outside a bundle nothing happens", func(t *testing.T) {
		f := &fakeDaemon{running: old}
		s := f.sync()
		s.bin = ""
		if s.run(context.Background()) || f.restarts+f.registers != 0 || f.saved != "" {
			t.Fatal("acted outside a bundle")
		}
	})
}
