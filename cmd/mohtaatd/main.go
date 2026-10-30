// mohtaatd is Mohtaat's privileged helper. launchd runs it as root once the
// user has approved it in System Settings → Login Items (the app registers it
// with SMAppService; see helper_darwin.go in the app).
//
// It does two things, and changes nothing on the system:
//   - "collect": runs the fixed batch of read-only commands the admin
//     password prompt used to, so scans stop asking for a password.
//   - The background monitor (internal/monitor): reruns the checks on a
//     schedule for the user at the console, keeps their current state even
//     while the app is closed, streams results to the app, and notifies
//     about new high-risk findings.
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
	"os/exec"
	"os/user"
	"slices"
	"strconv"
	"syscall"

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
		Notify:  notify,
		Log:     log.Printf,
	}
	go mon.Run(context.Background())

	s := &helper.Server{
		Authorize: func(c *net.UnixConn) (helper.Peer, error) { return authorize(c, requirement) },
		Run:       audit.CollectPrivileged,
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

// notify shows a notification in the user's session. The title and body
// come from findings (process names, paths), so they are passed to the
// script as arguments, never spliced into it.
func notify(u monitor.User, title, body string) {
	cmd := exec.Command("/bin/launchctl", "asuser", strconv.FormatUint(uint64(u.UID), 10),
		"/usr/bin/sudo", "-u", u.Name,
		"/usr/bin/osascript",
		"-e", "on run argv",
		"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
		"-e", "end run",
		title, body)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("notification failed: %v: %s", err, out)
	}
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
