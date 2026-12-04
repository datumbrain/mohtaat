// Package helper is the wire between Mohtaat and its privileged helper,
// cmd/mohtaatd: a root daemon registered once with SMAppService. It runs the
// admin checks without a password prompt and, in the background, keeps every
// check's state current for the user at the console.
//
// Each connection carries one JSON request. Most get one JSON response;
// "subscribe" gets a stream of events, one JSON object per line, until either
// side hangs up. The caller sends nothing the daemon acts on beyond the
// operation and, for "scan", which known checks to run: the user and their
// home folder are looked up from the caller's uid, never taken from the
// request.
package helper

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"time"

	"mohtaat/internal/store"
)

// SocketPath is where the daemon listens.
const SocketPath = "/var/run/com.datumbrain.mohtaat.sock"

// Label is the daemon's launchd label, and PlistName the plist shipped in the
// app bundle under Contents/Library/LaunchDaemons.
const (
	Label     = "com.datumbrain.mohtaat.helper"
	PlistName = Label + ".plist"
)

// Operations.
const (
	// OpCollect runs the privileged batch and returns its outputs.
	OpCollect = "collect"
	// OpState returns the caller's current state per check.
	OpState = "state"
	// OpSubscribe streams the caller's events until the connection closes.
	OpSubscribe = "subscribe"
	// OpScan runs the given checks (all when none are given) now.
	OpScan = "scan"
	// OpAccess reports what the daemon itself is allowed to read.
	OpAccess = "access"
	// OpRecent returns the live activity the daemon still remembers.
	OpRecent = "recent"
	// OpRestart makes the daemon exit after answering, for launchd to start
	// it again: macOS applies a new Full Disk Access grant when a program
	// starts.
	OpRestart = "restart"
	// OpInfo says which build of the daemon is running and from where, so
	// the app can tell it is talking to the daemon from its own bundle. It is
	// the one operation any caller may use.
	OpInfo = "info"
)

// Request is the only thing a caller sends.
type Request struct {
	Op     string   `json:"op"`
	Checks []string `json:"checks,omitempty"`
}

// Response answers every operation but subscribe.
type Response struct {
	Priv   map[string]string           `json:"priv,omitempty"`
	Checks map[string]store.CheckState `json:"checks,omitempty"`
	Access *Access                     `json:"access,omitempty"`
	Live   []Live                      `json:"live,omitempty"`
	Info   *Info                       `json:"info,omitempty"`
	Error  string                      `json:"error,omitempty"`
}

// Info is the running daemon's build. Digest is of the binary as it was
// when the daemon started, so it still names the old build after an update
// has replaced the file on disk.
type Info struct {
	Version string `json:"version"`
	Path    string `json:"path"`
	Digest  string `json:"digest"`
}

// Digest is the SHA-256 of the file at path, in hex.
func Digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ErrUnknownRequest is the answer to an operation the daemon does not know,
// which is how a daemon older than the app shows itself.
const ErrUnknownRequest = "unknown request"

// Access is what the daemon can read. Full Disk Access is granted per
// program, so the daemon needs its own grant to read the system privacy
// database, whatever the app was given.
type Access struct {
	FullDiskAccess bool `json:"fullDiskAccess"`
}

// Event types on a subscription.
const (
	EventBegin = "begin" // a scan started; Checks lists what it runs
	EventCheck = "check" // one check finished; State is its new state
	EventDone  = "done"  // the scan finished
	EventPing  = "ping"  // keeps an idle subscription honest
	EventAlert = "alert" // something that may be worth a notification; Alert says what
	EventLive  = "live"  // a process started, exited or connected; Live says which
)

// Scan reasons, so the app can show progress for scans someone asked for
// and stay quiet for the routine ones.
const (
	ReasonPoll    = "poll"
	ReasonRequest = "request"
)

// Event is one line of a subscription.
type Event struct {
	Type   string            `json:"type"`
	Reason string            `json:"reason,omitempty"`
	Checks []string          `json:"checks,omitempty"`
	State  *store.CheckState `json:"state,omitempty"`
	Alert  *Alert            `json:"alert,omitempty"`
	Live   *Live             `json:"live,omitempty"`
	// UID is who the event is for; 0 is everyone subscribed.
	UID uint32 `json:"-"`
}

// Alert sources: the scheduled checks or the process watcher.
const (
	AlertChecks = "checks"
	AlertLive   = "live"
)

// Alert is new medium or high findings, which may be worth a notification.
// The daemon sends them all; the app decides from the user's settings
// (level, sources, reviewed findings) what to show and how to word it.
type Alert struct {
	Source string      `json:"source"`
	Items  []AlertItem `json:"items"`
}

// AlertItem is one new finding in an alert.
type AlertItem struct {
	// ID is the finding's ID, so a finding marked as reviewed in the app can
	// be left out.
	ID string `json:"id"`
	// Check is the check's ID, or "live", so a click opens the right page.
	Check string `json:"check"`
	// Where is the check's title, or "Live activity".
	Where string `json:"where"`
	// Title names the program or setting, without process numbers or the
	// account it runs as.
	Title string `json:"title"`
	// Why is the reason it was flagged, in a sentence; Path is what it is
	// or runs, when there is one.
	Why      string `json:"why,omitempty"`
	Path     string `json:"path,omitempty"`
	Severity string `json:"severity"`
}

// Live kinds.
const (
	LiveStart   = "start"   // a process started
	LiveExit    = "exit"    // a process exited
	LiveConnect = "connect" // a process opened a connection or a listening port
)

// Live is one thing the process watcher saw happen.
type Live struct {
	// Seq numbers events from one daemon run, so a reconnecting app can tell
	// what it already has.
	Seq  int64  `json:"seq"`
	At   string `json:"at"` // RFC3339 with milliseconds
	Kind string `json:"kind"`
	PID  int    `json:"pid"`
	PPID int    `json:"ppid,omitempty"`
	// Parent is the parent's executable path, when it was still running.
	Parent string `json:"parent,omitempty"`
	User   string `json:"user"`
	Path   string `json:"path"`
	Args   string `json:"args,omitempty"`
	// Signer is who signed the binary, in words: "Apple", a team ID,
	// "ad-hoc", "unsigned", "broken" or "unknown".
	Signer string `json:"signer,omitempty"`
	// Remote is the peer of a connection, or the address a port listens on.
	Remote   string   `json:"remote,omitempty"`
	Listen   bool     `json:"listen,omitempty"`
	Severity string   `json:"severity"`
	Reasons  []string `json:"reasons,omitempty"`
}

// collectTimeout bounds a whole request: the batch runs lsof and sfltool,
// which can take a while on a busy Mac.
const collectTimeout = 2 * time.Minute

// pingEvery is how often an idle subscription hears from the daemon, and
// pingGrace how long the app waits before deciding the daemon is gone.
const (
	pingEvery = 20 * time.Second
	pingGrace = 3 * pingEvery
)

func dial(ctx context.Context, socket string) (net.Conn, error) {
	var d net.Dialer
	dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := d.DialContext(dctx, "unix", socket)
	if err != nil {
		return nil, fmt.Errorf("admin helper is not reachable: %w", err)
	}
	return conn, nil
}

func call(ctx context.Context, socket string, req Request) (*Response, error) {
	conn, err := dial(ctx, socket)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(collectTimeout))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return nil, err
	}
	var res Response
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&res); err != nil {
		return nil, fmt.Errorf("admin helper gave no answer: %w", err)
	}
	if res.Error != "" {
		return nil, errors.New(res.Error)
	}
	return &res, nil
}

// Collect asks the daemon at socket for the privileged batch.
func Collect(ctx context.Context, socket string) (map[string]string, error) {
	res, err := call(ctx, socket, Request{Op: OpCollect})
	if err != nil {
		return nil, err
	}
	return res.Priv, nil
}

// State asks the daemon for the caller's current state per check.
func State(ctx context.Context, socket string) (map[string]store.CheckState, error) {
	res, err := call(ctx, socket, Request{Op: OpState})
	if err != nil {
		return nil, err
	}
	return res.Checks, nil
}

// AccessOf asks the daemon what it can read.
func AccessOf(ctx context.Context, socket string) (Access, error) {
	res, err := call(ctx, socket, Request{Op: OpAccess})
	if err != nil || res.Access == nil {
		return Access{}, err
	}
	return *res.Access, nil
}

// InfoOf asks the daemon which build it is.
func InfoOf(ctx context.Context, socket string) (Info, error) {
	res, err := call(ctx, socket, Request{Op: OpInfo})
	if err != nil {
		return Info{}, err
	}
	if res.Info == nil {
		return Info{}, errors.New("admin helper sent no build info")
	}
	return *res.Info, nil
}

// Restart asks the daemon to exit so launchd starts it again.
func Restart(ctx context.Context, socket string) error {
	_, err := call(ctx, socket, Request{Op: OpRestart})
	return err
}

// Recent asks the daemon for the live activity it still remembers, oldest
// first.
func Recent(ctx context.Context, socket string) ([]Live, error) {
	res, err := call(ctx, socket, Request{Op: OpRecent})
	if err != nil {
		return nil, err
	}
	return res.Live, nil
}

// Scan asks the daemon to run checks now; results arrive on a subscription.
func Scan(ctx context.Context, socket string, checks []string) error {
	_, err := call(ctx, socket, Request{Op: OpScan, Checks: checks})
	return err
}

// Subscribe streams the caller's events to fn until ctx ends or the daemon
// goes away; it always returns an error saying which.
func Subscribe(ctx context.Context, socket string, fn func(Event)) error {
	conn, err := dial(ctx, socket)
	if err != nil {
		return err
	}
	defer conn.Close()
	go func() {
		<-ctx.Done()
		conn.Close()
	}()
	if err := json.NewEncoder(conn).Encode(Request{Op: OpSubscribe}); err != nil {
		return err
	}
	dec := json.NewDecoder(bufio.NewReader(conn))
	for {
		_ = conn.SetReadDeadline(time.Now().Add(pingGrace))
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("lost the admin helper: %w", err)
		}
		// A refusal comes back as a Response, not an Event.
		var res Response
		if json.Unmarshal(raw, &res) == nil && res.Error != "" {
			return errors.New(res.Error)
		}
		var ev Event
		if err := json.Unmarshal(raw, &ev); err != nil {
			return err
		}
		if ev.Type != EventPing {
			fn(ev)
		}
	}
}

// Peer is a verified caller.
type Peer struct {
	UID  uint32
	User string
	Home string
}

// Monitor is what the daemon watches with; nil serves collect only.
type Monitor interface {
	State(p Peer) map[string]store.CheckState
	Subscribe(p Peer) (events <-chan Event, cancel func())
	Scan(p Peer, checks []string) error
	Recent() []Live
}

// Server answers requests on a listener. Authorize decides who may call and
// says who they are; Run collects the batch for a home folder; Access says
// what the daemon can read; Info which build it is; Restart, called once the
// answer is sent, makes the daemon exit.
type Server struct {
	Authorize func(conn *net.UnixConn) (Peer, error)
	Run       func(ctx context.Context, home string, keys ...string) (map[string]string, error)
	Access    func() Access
	Info      Info
	Restart   func()
	Monitor   Monitor
	Log       func(format string, args ...any)

	// One batch at a time: a second caller waits rather than starting another
	// lsof alongside it.
	mu sync.Mutex
}

// Serve accepts connections until the listener closes.
func (s *Server) Serve(l *net.UnixListener) error {
	for {
		conn, err := l.AcceptUnix()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go s.handle(conn)
	}
}

func (s *Server) logf(format string, args ...any) {
	if s.Log != nil {
		s.Log(format, args...)
	}
}

func (s *Server) handle(conn *net.UnixConn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(collectTimeout))
	enc := json.NewEncoder(conn)
	reply := func(r Response) { _ = enc.Encode(r) }

	// A request is a few bytes; anything longer is not one.
	var req Request
	if err := json.NewDecoder(bufio.NewReader(&limited{conn, 4096})).Decode(&req); err != nil {
		reply(Response{Error: "bad request"})
		return
	}
	// Which build is running is no secret, and anyone may ask:
	// `mohtaatd --status` does, from a terminal.
	if req.Op == OpInfo {
		info := s.Info
		reply(Response{Info: &info})
		return
	}

	peer, err := s.Authorize(conn)
	if err != nil {
		s.logf("refused a caller: %v", err)
		reply(Response{Error: "not allowed: " + err.Error()})
		return
	}

	// None of these needs the monitor.
	switch req.Op {
	case OpAccess:
		var a Access
		if s.Access != nil {
			a = s.Access()
		}
		reply(Response{Access: &a})
		return
	case OpRestart:
		if s.Restart == nil {
			reply(Response{Error: "restart is not supported"})
			return
		}
		s.logf("restart asked for by uid %d", peer.UID)
		reply(Response{})
		s.Restart()
		return
	}
	if req.Op != OpCollect && s.Monitor == nil {
		reply(Response{Error: ErrUnknownRequest})
		return
	}
	switch req.Op {
	case OpCollect:
		s.mu.Lock()
		defer s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), collectTimeout)
		defer cancel()
		priv, err := s.Run(ctx, peer.Home)
		if err != nil {
			s.logf("collect for uid %d failed: %v", peer.UID, err)
			reply(Response{Error: err.Error()})
			return
		}
		s.logf("collect for uid %d", peer.UID)
		reply(Response{Priv: priv})
	case OpState:
		reply(Response{Checks: s.Monitor.State(peer)})
	case OpScan:
		if err := s.Monitor.Scan(peer, req.Checks); err != nil {
			reply(Response{Error: err.Error()})
			return
		}
		reply(Response{})
	case OpRecent:
		reply(Response{Live: s.Monitor.Recent()})
	case OpSubscribe:
		s.stream(conn, enc, peer)
	default:
		reply(Response{Error: ErrUnknownRequest})
	}
}

// stream writes the peer's events until it hangs up, with a ping whenever
// things are quiet so either side notices the other is gone.
func (s *Server) stream(conn *net.UnixConn, enc *json.Encoder, peer Peer) {
	events, cancel := s.Monitor.Subscribe(peer)
	defer cancel()
	// The client only reads; a read returning means it hung up.
	_ = conn.SetDeadline(time.Time{})
	gone := make(chan struct{})
	go func() {
		buf := make([]byte, 1)
		_, _ = conn.Read(buf)
		close(gone)
	}()
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	write := func(ev Event) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return enc.Encode(ev) == nil
	}
	for {
		select {
		case <-gone:
			return
		case ev, ok := <-events:
			if !ok || !write(ev) {
				return
			}
		case <-ping.C:
			if !write(Event{Type: EventPing}) {
				return
			}
		}
	}
}

// limited reads at most n bytes in total.
type limited struct {
	c *net.UnixConn
	n int
}

func (l *limited) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, errors.New("request too long")
	}
	if len(p) > l.n {
		p = p[:l.n]
	}
	n, err := l.c.Read(p)
	l.n -= n
	return n, err
}
