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
	"encoding/json"
	"errors"
	"fmt"
	"net"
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
	Error  string                      `json:"error,omitempty"`
}

// Event types on a subscription.
const (
	EventBegin = "begin" // a scan started; Checks lists what it runs
	EventCheck = "check" // one check finished; State is its new state
	EventDone  = "done"  // the scan finished
	EventPing  = "ping"  // keeps an idle subscription honest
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
	UID    uint32            `json:"-"`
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
}

// Server answers requests on a listener. Authorize decides who may call and
// says who they are; Run collects the batch for a home folder.
type Server struct {
	Authorize func(conn *net.UnixConn) (Peer, error)
	Run       func(ctx context.Context, home string, keys ...string) (map[string]string, error)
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

	peer, err := s.Authorize(conn)
	if err != nil {
		s.logf("refused a caller: %v", err)
		reply(Response{Error: "not allowed: " + err.Error()})
		return
	}
	// A request is a few bytes; anything longer is not one.
	var req Request
	if err := json.NewDecoder(bufio.NewReader(&limited{conn, 4096})).Decode(&req); err != nil {
		reply(Response{Error: "bad request"})
		return
	}

	if req.Op != OpCollect && s.Monitor == nil {
		reply(Response{Error: "unknown request"})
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
	case OpSubscribe:
		s.stream(conn, enc, peer)
	default:
		reply(Response{Error: "unknown request"})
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
