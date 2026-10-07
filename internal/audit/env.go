package audit

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const cmdTimeout = 45 * time.Second

// Runner executes a command and returns combined stdout+stderr. Swappable in tests.
type Runner func(ctx context.Context, name string, args ...string) (string, error)

func execRunner(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	var buf bytes.Buffer
	c := exec.CommandContext(ctx, name, args...)
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	return buf.String(), err
}

// Env carries shared state for a scan.
type Env struct {
	Home  string
	Admin bool              // user granted admin rights for this scan
	Priv  map[string]string // outputs of the privileged batch, by key
	Run   Runner

	mu    sync.Mutex
	signs map[string]SignInfo
	procs []Proc
	pOnce sync.Once
}

// NewEnv builds an Env using the real command runner.
func NewEnv(home string) *Env {
	return &Env{Home: home, Run: execRunner, Priv: map[string]string{}, signs: map[string]SignInfo{}}
}

// Proc is a running process.
type Proc struct {
	PID  string
	User string
	Comm string // executable path
}

// Procs lists running processes once per scan.
func (e *Env) Procs(ctx context.Context) []Proc {
	e.pOnce.Do(func() {
		out, _ := e.Run(ctx, "ps", "-axo", "pid=,user=,comm=")
		e.procs = parsePS(out)
	})
	return e.procs
}

func parsePS(out string) []Proc {
	var ps []Proc
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		// comm may contain spaces: take everything after the user column.
		idx := strings.Index(line, f[1])
		comm := strings.TrimSpace(line[idx+len(f[1]):])
		ps = append(ps, Proc{PID: f[0], User: f[1], Comm: comm})
	}
	return ps
}

// SignInfo describes a code signature.
type SignInfo struct {
	Signed    bool
	Valid     bool
	Unknown   bool // could not be read (e.g. root-only file)
	Adhoc     bool
	Apple     bool
	Authority string
	TeamID    string
}

var teamRe = regexp.MustCompile(`TeamIdentifier=(\S+)`)

// Sign inspects a binary's signature (cached for the scan).
func (e *Env) Sign(ctx context.Context, path string) SignInfo {
	e.mu.Lock()
	if s, ok := e.signs[path]; ok {
		e.mu.Unlock()
		return s
	}
	e.mu.Unlock()

	var s SignInfo
	vout, err := e.Run(ctx, "codesign", "-v", path)
	switch {
	case err == nil:
		s.Valid, s.Signed = true, true
	case strings.Contains(vout, "Permission denied"):
		s.Unknown = true
	case strings.Contains(vout, "resource envelope is obsolete"):
		// Apple's own deprecation notice for old-style signatures, not tampering.
		s.Valid, s.Signed = true, true
	}
	out, _ := e.Run(ctx, "codesign", "-dvv", path)
	if !strings.Contains(out, "not signed at all") && strings.Contains(out, "Identifier=") {
		s.Signed = true
	}
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "Authority=") && s.Authority == "":
			s.Authority = strings.TrimPrefix(l, "Authority=")
		case strings.HasPrefix(l, "Signature=adhoc"):
			s.Adhoc = true
		}
	}
	if m := teamRe.FindStringSubmatch(out); m != nil && m[1] != "not" {
		s.TeamID = m[1]
	}
	s.Apple = s.Authority == "Software Signing" || strings.HasPrefix(s.Authority, "Apple") ||
		(s.Signed && s.TeamID == "" && !s.Adhoc && strings.HasPrefix(path, "/System/"))

	e.mu.Lock()
	e.signs[path] = s
	e.mu.Unlock()
	return s
}

var suspiciousLoc = regexp.MustCompile(`^(/tmp/|/private/tmp/|/var/tmp/|/private/var/tmp/|/private/var/folders/|/var/folders/|/Users/Shared/)|/\.[^/]+/`)

// SuspiciousLocation reports whether a path is in a temp, shared or hidden folder.
func SuspiciousLocation(p string) bool {
	return suspiciousLoc.MatchString(p)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func fid(parts ...string) string { return strings.Join(parts, "|") }

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "\n… (truncated)"
	}
	return s
}
