// mohtaatd is Mohtaat's privileged helper. launchd runs it as root once the
// user has approved it in System Settings → Login Items (the app registers it
// with SMAppService; see helper_darwin.go in the app). It serves one request,
// "collect", which runs the same fixed batch the admin password prompt used
// to, so admin checks stop asking for a password on every scan.
//
// Only Mohtaat itself, signed by the same team as this binary and run by a
// member of the admin group, may call it.
package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"slices"
	"strconv"

	"mohtaat/internal/audit"
	"mohtaat/internal/helper"
)

// appIdentifier is the code-signing identifier of Mohtaat.app.
const appIdentifier = "com.datumbrain.mohtaat"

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

	s := &helper.Server{
		Authorize: func(c *net.UnixConn) (helper.Peer, error) { return authorize(c, requirement) },
		Run:       audit.CollectPrivileged,
		Log:       log.Printf,
	}
	log.Printf("serving %s for team %s", helper.SocketPath, team)
	log.Fatal(s.Serve(l))
}

// authorize admits a caller that is Mohtaat, signed by our team, and run by
// an admin, and returns that user's home folder.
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
	return helper.Peer{UID: uid, Home: u.HomeDir}, nil
}
