package monitor

import (
	"context"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mohtaat/internal/audit"
	"mohtaat/internal/helper"
)

// The process watcher compares process lists a few seconds apart and
// streams what changed: a process started (with what is unusual about it),
// exited, or opened a connection or a listening port. It sees every user's
// processes, not only the console user's, and keeps the latest events so an
// app that connects late still has some history.
//
// It polls, so a process that starts and exits between two looks is never
// seen. Endpoint Security, a later phase, closes that gap without changing
// the events.
var (
	// LiveEvery and ConnEvery are said out loud on the Live page
	// (frontend/src/lib/audit.ts); a test keeps the two in step.
	LiveEvery = time.Second
	// lsof is the heavy part, so connections are looked at less often.
	ConnEvery = 10 * time.Second
	// LiveKeep is how many events the daemon remembers.
	LiveKeep = 1000
)

type proc struct {
	pid, ppid int
	user      string
	// comm is what ps printed, used to tell a reused pid; path is the real
	// executable when it could be read, comm otherwise.
	comm, path string
}

// mark is what was found about a process when it started, kept so its
// connections can say the same.
type mark struct {
	signer   string
	severity string
	reasons  []string
}

type liveState struct {
	mu     sync.Mutex
	seq    int64
	recent []helper.Live

	// Touched only by the watcher's goroutine.
	procs   map[int]proc // the last look; nil before the first
	marks   map[int]mark
	conns   map[string]bool // nil before the first look
	alerted map[string]bool // paths already alerted about
}

// Recent returns the remembered events, oldest first.
func (m *Monitor) Recent() []helper.Live {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	return append([]helper.Live(nil), m.live.recent...)
}

func (m *Monitor) watch(ctx context.Context) {
	tick := time.NewTicker(LiveEvery)
	defer tick.Stop()
	var conns time.Time
	for {
		m.watchProcs(ctx)
		if time.Since(conns) >= ConnEvery {
			m.watchConns(ctx)
			conns = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (m *Monitor) emit(ev helper.Live) {
	l := &m.live
	l.mu.Lock()
	l.seq++
	ev.Seq = l.seq
	ev.At = time.Now().Format("2006-01-02T15:04:05.000Z07:00")
	l.recent = append(l.recent, ev)
	if n := len(l.recent) - LiveKeep; n > 0 {
		l.recent = append([]helper.Live(nil), l.recent[n:]...)
	}
	l.mu.Unlock()
	m.publish(helper.Event{Type: helper.EventLive, Live: &ev})
}

// parseProcs reads `ps -axo pid=,ppid=,user=,comm=`. The path may contain
// spaces, so it is everything after the user column.
func parseProcs(out string) map[int]proc {
	ps := map[int]proc{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		ppid, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		rest := strings.TrimSpace(line)
		for i := 0; i < 3; i++ {
			rest = strings.TrimSpace(rest[len(f[i]):])
		}
		ps[pid] = proc{pid: pid, ppid: ppid, user: f[2], comm: rest, path: rest}
	}
	return ps
}

func (m *Monitor) watchProcs(ctx context.Context) {
	m.init()
	out, err := m.Exec(ctx, "ps", "-axo", "pid=,ppid=,user=,comm=")
	if err != nil {
		m.logf("process list failed: %v", err)
		return
	}
	cur := parseProcs(out)
	l := &m.live
	for pid, p := range cur {
		if o, ok := l.procs[pid]; ok && o.comm == p.comm {
			p.path = o.path
		} else if m.PathOf != nil {
			if exe := m.PathOf(pid); exe != "" {
				p.path = exe
			}
		}
		cur[pid] = p
	}
	if l.procs == nil {
		// The first look is the baseline: what already runs is the checks'
		// business, not news.
		l.procs, l.marks, l.alerted = cur, map[int]mark{}, map[string]bool{}
		return
	}
	prev := l.procs
	l.procs = cur
	self := os.Getpid()

	var exited, started []proc
	for pid, p := range prev {
		if n, ok := cur[pid]; !ok || n.comm != p.comm {
			exited = append(exited, p)
		}
	}
	for pid, p := range cur {
		// ps, lsof and codesign are the watcher's own.
		if o, ok := prev[pid]; (!ok || o.comm != p.comm) && p.ppid != self {
			started = append(started, p)
		}
	}
	byPID := func(ps []proc) {
		sort.Slice(ps, func(i, j int) bool { return ps[i].pid < ps[j].pid })
	}
	byPID(exited)
	byPID(started)

	for _, p := range exited {
		mk, seen := l.marks[p.pid]
		delete(l.marks, p.pid)
		if p.ppid == self {
			continue
		}
		ev := helper.Live{Kind: helper.LiveExit, PID: p.pid, PPID: p.ppid, User: p.user, Path: p.path, Severity: audit.Info}
		if seen {
			ev.Signer, ev.Severity = mk.signer, mk.severity
		}
		m.emit(ev)
	}
	if len(started) == 0 {
		return
	}

	args := m.argsOf(ctx, started)
	env := audit.NewEnv("/")
	env.Run = m.Exec
	env.Signs = m.signs
	marks := make([]mark, len(started))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, p := range started {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, p proc) {
			defer wg.Done()
			defer func() { <-sem }()
			si := signOf(ctx, env, p.path)
			sev, why := audit.AssessProcess(si, p.path, args[p.pid])
			marks[i] = mark{signer: audit.Signer(si), severity: sev, reasons: why}
		}(i, p)
	}
	wg.Wait()

	for i, p := range started {
		mk := marks[i]
		l.marks[p.pid] = mk
		parent := cur[p.ppid].path
		if parent == "" {
			parent = prev[p.ppid].path
		}
		m.emit(helper.Live{
			Kind: helper.LiveStart, PID: p.pid, PPID: p.ppid, Parent: parent, User: p.user,
			Path: p.path, Args: args[p.pid], Signer: mk.signer, Severity: mk.severity, Reasons: mk.reasons,
		})
		// Medium and high starts, once per program; the app decides which
		// to show. An interpreter is told apart by its script, or the first
		// odd script would silence every later one.
		key := p.path
		if a := args[p.pid]; audit.ArgsFlagged(a) {
			key += "|" + a
		}
		if audit.AtLeast(mk.severity, audit.Medium) && !l.alerted[key] {
			l.alerted[key] = true
			m.alert(0, helper.Alert{Source: helper.AlertLive, Items: []helper.AlertItem{{
				ID: "live|" + key, Check: "live", Where: "Live activity",
				Title: baseName(p.path), Why: mk.reasons[0], Path: p.path, Severity: mk.severity,
			}}})
		}
	}
}

// signOf reads a binary's signature, taking the folders System Integrity
// Protection seals as Apple's without running codesign on each.
func signOf(ctx context.Context, env *audit.Env, path string) audit.SignInfo {
	if !strings.HasPrefix(path, "/") {
		return audit.SignInfo{Unknown: true}
	}
	for _, p := range []string{"/System/", "/usr/bin/", "/usr/sbin/", "/usr/libexec/", "/usr/lib/", "/bin/", "/sbin/"} {
		if strings.HasPrefix(path, p) {
			return audit.SignInfo{Signed: true, Valid: true, Apple: true}
		}
	}
	return env.Sign(ctx, path)
}

// argsOf reads the command lines of the given processes in one ps call.
// Processes that already exited are simply missing.
func (m *Monitor) argsOf(ctx context.Context, ps []proc) map[int]string {
	pids := make([]string, len(ps))
	for i, p := range ps {
		pids[i] = strconv.Itoa(p.pid)
	}
	out, _ := m.Exec(ctx, "ps", "-ww", "-o", "pid=,args=", "-p", strings.Join(pids, ","))
	args := map[int]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		head, rest, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		if pid, err := strconv.Atoi(head); err == nil {
			args[pid] = strings.TrimSpace(rest)
		}
	}
	return args
}

func (m *Monitor) watchConns(ctx context.Context) {
	out, err := m.Exec(ctx, "lsof", "-nP", "+c", "0", "-i")
	if err != nil && out == "" {
		m.logf("connection list failed: %v", err)
		return
	}
	l := &m.live
	cur := map[string]bool{}
	type found struct {
		key string
		c   audit.Conn
		r   string
	}
	var fresh []found
	for _, c := range audit.Connections(out) {
		remote, listen := c.Name, c.State == "LISTEN"
		if !listen {
			_, remote, _ = strings.Cut(c.Name, "->")
		}
		if loopback(remote) {
			continue
		}
		key := c.PID + "|" + c.State + "|" + remote
		if cur[key] {
			continue
		}
		cur[key] = true
		if l.conns != nil && !l.conns[key] {
			fresh = append(fresh, found{key, c, remote})
		}
	}
	l.conns = cur
	sort.Slice(fresh, func(i, j int) bool { return fresh[i].key < fresh[j].key })
	for _, f := range fresh {
		pid, _ := strconv.Atoi(f.c.PID)
		p := l.procs[pid]
		path := p.path
		if path == "" {
			path = f.c.Cmd
		}
		ev := helper.Live{
			Kind: helper.LiveConnect, PID: pid, PPID: p.ppid, User: f.c.User, Path: path,
			Remote: f.r, Listen: f.c.State == "LISTEN", Severity: audit.Info,
		}
		if mk, ok := l.marks[pid]; ok {
			ev.Signer, ev.Severity, ev.Reasons = mk.signer, mk.severity, mk.reasons
		}
		m.emit(ev)
	}
}

func loopback(addr string) bool {
	a := strings.TrimPrefix(addr, "[")
	return strings.HasPrefix(a, "127.") || strings.HasPrefix(a, "::1]") || strings.HasPrefix(a, "localhost")
}

func baseName(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 && i < len(p)-1 {
		return p[i+1:]
	}
	return p
}
