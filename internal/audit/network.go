package audit

import (
	"context"
	"sort"
	"strconv"
	"strings"
)

type conn struct {
	Cmd, PID, User, Name, State string
}

// parseLsof extracts ESTABLISHED / LISTEN rows from `lsof -nP -i`.
func parseLsof(out string) []conn {
	var cs []conn
	for _, l := range strings.Split(out, "\n") {
		if !strings.Contains(l, "(ESTABLISHED)") && !strings.Contains(l, "(LISTEN)") {
			continue
		}
		f := strings.Fields(l)
		if len(f) < 10 {
			continue
		}
		state := strings.Trim(f[len(f)-1], "()")
		cs = append(cs, conn{Cmd: strings.ReplaceAll(f[0], `\x20`, " "), PID: f[1], User: f[2], Name: f[len(f)-2], State: state})
	}
	return cs
}

func isLoopback(addr string) bool {
	return strings.HasPrefix(addr, "127.") || strings.HasPrefix(addr, "[::1]") || strings.HasPrefix(addr, "localhost")
}

func isPrivateAddr(a string) bool {
	a = strings.TrimPrefix(a, "[")
	return strings.HasPrefix(a, "10.") || strings.HasPrefix(a, "192.168.") || strings.HasPrefix(a, "169.254.") ||
		strings.HasPrefix(a, "fe80:") || strings.HasPrefix(a, "fd") ||
		func() bool {
			for i := 16; i < 32; i++ {
				if strings.HasPrefix(a, "172."+strconv.Itoa(i)+".") {
					return true
				}
			}
			return false
		}()
}

var networkCheck = Check{
	ID:          "network",
	Title:       "Network connections",
	Description: "Established connections and listening ports, grouped by process.",
	NeedsAdmin:  true,
	Run: func(ctx context.Context, e *Env) Section {
		s := Section{}
		var out string
		if p, ok := e.Priv["lsof"]; ok {
			out = p
		} else {
			out, _ = e.Run(ctx, "lsof", "-nP", "+c", "0", "-i")
			s.Partial = true // only this user's processes
		}
		s.Raw = clip(out, 60000)

		paths := map[string]string{}
		for _, p := range e.Procs(ctx) {
			paths[p.PID] = p.Comm
		}

		type group struct {
			conn
			listen, remote []string
			public         bool
		}
		groups := map[string]*group{}
		var order []string
		for _, c := range parseLsof(out) {
			k := c.PID
			g := groups[k]
			if g == nil {
				g = &group{conn: c}
				groups[k] = g
				order = append(order, k)
			}
			if c.State == "LISTEN" {
				g.listen = append(g.listen, c.Name)
				if !isLoopback(c.Name) {
					g.public = true
				}
			} else {
				g.remote = append(g.remote, c.Name)
			}
		}
		sort.Slice(order, func(i, j int) bool { return groups[order[i]].Cmd < groups[order[j]].Cmd })

		for _, k := range order {
			g := groups[k]
			path := paths[g.PID]
			sev := Info
			var d []string
			if len(g.listen) > 0 {
				d = append(d, "Listening on:")
				for _, l := range uniq(g.listen) {
					d = append(d, "- "+l)
				}
				if g.public {
					sev = Low
					d = append(d, "! Accepts connections from other machines on the network")
				}
			}
			if len(g.remote) > 0 {
				ext := 0
				for _, r := range g.remote {
					if i := strings.Index(r, "->"); i >= 0 && !isLoopback(r[i+2:]) && !isPrivateAddr(r[i+2:]) {
						ext++
					}
				}
				d = append(d, "Connections: "+strconv.Itoa(len(g.remote))+" total, "+strconv.Itoa(ext)+" to the internet")
				for _, r := range uniq(g.remote) {
					d = append(d, "- "+r)
				}
			}
			if path != "" && SuspiciousLocation(path) {
				sev = High
				d = append([]string{"! Runs from a temp, shared or hidden folder", "Path: " + path}, d...)
			} else if path != "" && exists(path) {
				if si := e.Sign(ctx, path); !si.Valid && !si.Unknown && len(g.remote) > 0 {
					sev = maxSev(sev, Medium)
					d = append([]string{"! Binary is unsigned or fails signature check", "Path: " + path}, d...)
				}
			}
			s.Findings = append(s.Findings, Finding{
				ID: fid("network", g.Cmd, g.User), Severity: sev,
				Title:  g.Cmd + " (pid " + g.PID + ", " + g.User + ")",
				Detail: strings.Join(d, "\n"), Path: existingPath(path),
			})
		}
		return s
	},
}

func existingPath(p string) string {
	if p != "" && strings.HasPrefix(p, "/") && exists(p) {
		return p
	}
	return ""
}

func maxSev(a, b string) string {
	if rank(b) > rank(a) {
		return b
	}
	return a
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
