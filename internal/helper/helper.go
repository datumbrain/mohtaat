// Package helper is the wire between Mohtaat and its privileged helper,
// cmd/mohtaatd: a root daemon registered once with SMAppService so admin
// checks no longer ask for a password on every scan.
//
// The protocol is one JSON request and one JSON response per connection over
// a Unix socket. There is a single operation, "collect", which runs the fixed
// privileged batch from internal/audit. The caller sends nothing the daemon
// acts on: the home folder is looked up from the caller's uid, never taken
// from the request.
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
)

// SocketPath is where the daemon listens.
const SocketPath = "/var/run/com.datumbrain.mohtaat.sock"

// Label is the daemon's launchd label, and PlistName the plist shipped in the
// app bundle under Contents/Library/LaunchDaemons.
const (
	Label     = "com.datumbrain.mohtaat.helper"
	PlistName = Label + ".plist"
)

// OpCollect runs the privileged batch.
const OpCollect = "collect"

// Request is the only thing a caller sends.
type Request struct {
	Op string `json:"op"`
}

// Response carries the batch's outputs by key, or why there are none.
type Response struct {
	Priv  map[string]string `json:"priv,omitempty"`
	Error string            `json:"error,omitempty"`
}

// collectTimeout bounds a whole collect: the batch runs lsof and sfltool,
// which can take a while on a busy Mac.
const collectTimeout = 2 * time.Minute

// Collect asks the daemon at socket for the privileged batch.
func Collect(ctx context.Context, socket string) (map[string]string, error) {
	var d net.Dialer
	dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := d.DialContext(dctx, "unix", socket)
	if err != nil {
		return nil, fmt.Errorf("admin helper is not reachable: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(collectTimeout))
	if err := json.NewEncoder(conn).Encode(Request{Op: OpCollect}); err != nil {
		return nil, err
	}
	var res Response
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&res); err != nil {
		return nil, fmt.Errorf("admin helper gave no answer: %w", err)
	}
	if res.Error != "" {
		return nil, errors.New(res.Error)
	}
	return res.Priv, nil
}

// Peer is a verified caller.
type Peer struct {
	UID  uint32
	Home string
}

// Server answers requests on a listener. Authorize decides who may call and
// returns the caller's home folder; Run collects the batch for that home.
type Server struct {
	Authorize func(conn *net.UnixConn) (Peer, error)
	Run       func(ctx context.Context, home string) (map[string]string, error)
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
	reply := func(r Response) { _ = json.NewEncoder(conn).Encode(r) }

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
	if req.Op != OpCollect {
		reply(Response{Error: "unknown request"})
		return
	}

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
