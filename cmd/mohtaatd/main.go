// mohtaatd is Mohtaat's privileged helper. launchd runs it as root once the
// user has approved it in System Settings → Login Items (the app registers it
// with SMAppService; see helper_darwin.go in the app).
//
// It does two things, and changes nothing on the system:
//   - "collect": runs the fixed batch of read-only commands the admin
//     password prompt used to, so scans stop asking for a password.
//   - The background monitor (internal/monitor): reruns the checks on a
//     schedule for the user at the console, keeps their current state even
//     while the app is closed, watches processes start, exit and connect,
//     and streams all of it to the app, which turns new high-risk findings
//     into notifications.
//
// Only Mohtaat itself, signed by the same team as this binary and run by a
// member of the admin group, may call it.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"slices"
	"strconv"
	"syscall"
	"time"

	"mohtaat/internal/audit"
	"mohtaat/internal/helper"
	"mohtaat/internal/monitor"
)

// appIdentifier is the code-signing identifier of Mohtaat.app.
const appIdentifier = "com.datumbrain.mohtaat"

// stateDir holds the monitor's state, one file per watched user. Root-only:
// it lists what runs on the Mac.
const stateDir = "/Library/Application Support/Mohtaat/monitor"

func main() {
	log.SetFlags(0)
	log.SetPrefix("mohtaatd: ")
	if os.Geteuid() != 0 {
		log.Fatal("must run as root (launchd starts it once approved in Login Items)")
	}
	team := selfTeamID()
	if team == "" {
		// Without a team there is nothing to pin callers to, and an ad-hoc
		// signature would let any ad-hoc binary pass.
		log.Fatal("not signed with a Developer ID; refusing to serve")
	}
	requirement := fmt.Sprintf(`anchor apple generic and identifier "%s" and certificate leaf[subject.OU] = "%s"`, appIdentifier, team)

	_ = os.Remove(helper.SocketPath)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: helper.SocketPath, Net: "unix"})
	if err != nil {
		log.Fatal(err)
	}
	// Anyone may connect; who may get an answer is decided per caller below.
	if err := os.Chmod(helper.SocketPath, 0o666); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		log.Fatal(err)
	}

	mon := &monitor.Monitor{
		Dir:     stateDir,
		Console: consoleUser,
		Collect: audit.CollectPrivileged,
		Log:     log.Printf,
	}
	go mon.Run(context.Background())

	// Updating Mohtaat.app replaces this binary, but a running daemon would
	// carry on with the old code until the next reboot. Exit instead, and
	// launchd starts the new one.
	if exe, err := os.Executable(); err == nil {
		go exitOnUpdate(exe, 30*time.Second, func() {
			log.Printf("%s changed; exiting so launchd starts the new one", exe)
			os.Exit(0)
		})
	}

	s := &helper.Server{
		Authorize: func(c *net.UnixConn) (helper.Peer, error) { return authorize(c, requirement) },
		Run:       audit.CollectPrivileged,
		Access:    access,
		Restart:   restart,
		Monitor:   mon,
		Log:       log.Printf,
	}
	log.Printf("serving %s for team %s", helper.SocketPath, team)
	log.Fatal(s.Serve(l))
}

// consoleUser is whoever owns /dev/console: the user at the screen. At the
// login window it is root, and there is nobody to watch.
func consoleUser() (monitor.User, bool) {
	var st syscall.Stat_t
	if err := syscall.Stat("/dev/console", &st); err != nil || st.Uid == 0 {
		return monitor.User{}, false
	}
	u, err := user.LookupId(strconv.FormatUint(uint64(st.Uid), 10))
	if err != nil || u.HomeDir == "" {
		return monitor.User{}, false
	}
	return monitor.User{UID: st.Uid, Name: u.Username, Home: u.HomeDir}, true
}

// exitOnUpdate calls changed once the file at path is replaced, rewritten
// or removed, looking every interval.
func exitOnUpdate(path string, every time.Duration, changed func()) {
	was, err := os.Stat(path)
	if err != nil {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for range t.C {
		now, err := os.Stat(path)
		if err != nil || !os.SameFile(was, now) || !now.ModTime().Equal(was.ModTime()) || now.Size() != was.Size() {
			changed()
			return
		}
	}
}

// restart exits once the answer has gone out; launchd (KeepAlive) starts
// the daemon again. It is how a Full Disk Access grant made while the
// daemon was running takes effect.
func restart() {
	go func() {
		time.Sleep(300 * time.Millisecond)
		log.Printf("exiting to restart")
		os.Exit(0)
	}()
}

// systemTCC is the system privacy database. Root alone cannot read it; the
// daemon needs its own Full Disk Access grant.
const systemTCC = "/Library/Application Support/com.apple.TCC/TCC.db"

// access reports what the daemon can read, so the app's setup guide can say
// whether the daemon's Full Disk Access is in place.
func access() helper.Access {
	f, err := os.Open(systemTCC)
	if err != nil {
		return helper.Access{}
	}
	f.Close()
	return helper.Access{FullDiskAccess: true}
}

// authorize admits a caller that is Mohtaat, signed by our team, and run by
// an admin, and says who they are.
func authorize(c *net.UnixConn, requirement string) (helper.Peer, error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return helper.Peer{}, err
	}
	var uid uint32
	var cerr error
	if err := raw.Control(func(fd uintptr) { uid, cerr = checkPeer(int(fd), requirement) }); err != nil {
		return helper.Peer{}, err
	}
	if cerr != nil {
		return helper.Peer{}, cerr
	}
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return helper.Peer{}, fmt.Errorf("unknown uid %d", uid)
	}
	admin, err := user.LookupGroup("admin")
	if err != nil {
		return helper.Peer{}, err
	}
	groups, err := u.GroupIds()
	if err != nil {
		return helper.Peer{}, err
	}
	if !slices.Contains(groups, admin.Gid) {
		return helper.Peer{}, fmt.Errorf("uid %d is not an administrator", uid)
	}
	return helper.Peer{UID: uid, User: u.Username, Home: u.HomeDir}, nil
}
