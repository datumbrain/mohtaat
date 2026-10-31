package main

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"mohtaat/internal/helper"
)

// Installing a new Mohtaat.app replaces mohtaatd inside it, but three things
// can leave the app talking to a daemon that is not the one it shipped with:
//
//   - The old daemon is still running. It notices its file changed within
//     30 seconds and exits (cmd/mohtaatd), but the app may be opened first.
//   - launchd runs the daemon from another copy of Mohtaat (say one in
//     ~/Applications, while the new one went to /Applications), which no
//     update touches.
//   - The launchd plist changed. launchd reads it only at registration, so
//     replacing the bundle does not apply it.
//
// syncHelper checks for each when the app connects to the daemon: it asks the
// daemon which build it is (helper.OpInfo) and compares it with the daemon
// and plist in this bundle. A stale daemon is restarted, a registration from
// elsewhere or with an old plist is made again from this bundle, and if
// neither helps the setup guide says the helper is out of date.

// helperVerdict is how the running daemon compares with this bundle's.
type helperVerdict int

const (
	// Nothing to compare: not in a bundle, or the daemon did not answer.
	helperUnknown helperVerdict = iota
	// The daemon is this bundle's build.
	helperCurrent
	// The daemon runs from this bundle's path but is an older build, or too
	// old to say: a restart starts the new binary.
	helperOld
	// The daemon runs from another copy of Mohtaat: only registering again
	// from this bundle moves launchd over.
	helperElsewhere
)

// judgeHelper compares what the daemon said about itself with this bundle's
// daemon at bin, whose digest is digest.
func judgeHelper(info helper.Info, err error, bin, digest string) helperVerdict {
	if err != nil {
		// Daemons from before OpInfo answer with this; anything else means
		// it is not there to ask, which the setup guide already explains.
		if strings.Contains(err.Error(), helper.ErrUnknownRequest) {
			return helperOld
		}
		return helperUnknown
	}
	if bin == "" || digest == "" {
		return helperUnknown
	}
	if info.Path != "" && filepath.Clean(info.Path) != filepath.Clean(bin) {
		return helperElsewhere
	}
	if info.Digest != digest {
		return helperOld
	}
	return helperCurrent
}

// helperSync is syncHelper's view of the world, so tests can stand in for
// the daemon, launchd and the state file.
type helperSync struct {
	// bin and digest are this bundle's daemon; plist the digest of this
	// bundle's launchd plist. Empty outside a bundle.
	bin, digest, plist string
	info               func(context.Context) (helper.Info, error)
	restart            func(context.Context) error
	reregister         func() error
	savedPlist         func() string
	savePlist          func(string)
	// wait is how long to give launchd to start the daemon again.
	wait time.Duration
}

// run brings the daemon in line with this bundle and says whether it is now
// current. false with nothing done means there was nothing to compare.
func (h helperSync) run(ctx context.Context) (stale bool) {
	if h.bin == "" {
		return false
	}
	// First sight of this plist on a Mac registered before its digest was
	// kept: take it as what launchd has.
	saved := h.savedPlist()
	if saved == "" {
		h.savePlist(h.plist)
		saved = h.plist
	}

	v := h.judge(ctx)
	if v == helperOld {
		_ = h.restart(ctx)
		v = h.await(ctx)
	}
	if v == helperOld || v == helperElsewhere || (h.plist != "" && saved != h.plist) {
		if h.reregister() == nil {
			h.savePlist(h.plist)
		}
		v = h.await(ctx)
	}
	return v == helperOld || v == helperElsewhere
}

func (h helperSync) judge(ctx context.Context) helperVerdict {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	info, err := h.info(ctx)
	return judgeHelper(info, err, h.bin, h.digest)
}

// await asks again until the daemon is current or the wait is over. A
// restarting daemon does not answer for a moment, and a registration that
// needs approval does not run at all, which ends as helperUnknown.
func (h helperSync) await(ctx context.Context) helperVerdict {
	deadline := time.Now().Add(h.wait)
	for {
		v := h.judge(ctx)
		if v == helperCurrent || !time.Now().Before(deadline) || ctx.Err() != nil {
			return v
		}
		sleep(ctx, h.wait/10)
	}
}

// bundleHelper is this bundle's daemon, or "" outside a bundle.
func bundleHelper() string {
	app := bundlePath()
	if app == "" {
		return ""
	}
	return filepath.Join(app, "Contents", "MacOS", "mohtaatd")
}

// bundleHelperPlistDigest is the digest of this bundle's launchd plist, or ""
// outside a bundle.
func bundleHelperPlistDigest() string {
	app := bundlePath()
	if app == "" {
		return ""
	}
	d, _ := helper.Digest(filepath.Join(app, "Contents", "Library", "LaunchDaemons", helper.PlistName))
	return d
}

// syncHelper runs helperSync against the real daemon, launchd and state
// file, and remembers whether the helper is still out of date for the setup
// guide.
func (a *App) syncHelper(ctx context.Context) {
	bin := bundleHelper()
	digest := ""
	if bin != "" {
		digest, _ = helper.Digest(bin)
	}
	stale := helperSync{
		bin:    bin,
		digest: digest,
		plist:  bundleHelperPlistDigest(),
		info: func(ctx context.Context) (helper.Info, error) {
			return helper.InfoOf(ctx, helper.SocketPath)
		},
		restart: func(ctx context.Context) error {
			return helper.Restart(ctx, helper.SocketPath)
		},
		reregister: reregisterHelper,
		savedPlist: a.st.helperPlist,
		savePlist:  a.st.setHelperPlist,
		wait:       10 * time.Second,
	}.run(ctx)
	a.mu.Lock()
	a.helperStale = stale
	a.mu.Unlock()
}
