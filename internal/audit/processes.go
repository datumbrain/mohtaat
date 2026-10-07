package audit

import (
	"context"
	"os"
	"sort"
	"strings"
	"sync"
)

var unsignedCheck = Check{
	ID:          "unsigned",
	Title:       "Unsigned binaries",
	Description: "Running executables that are unsigned or fail code-signature verification.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		seen := map[string]bool{}
		var paths []string
		for _, p := range e.Procs(ctx) {
			if strings.HasPrefix(p.Comm, "/") && !seen[p.Comm] && exists(p.Comm) {
				seen[p.Comm] = true
				paths = append(paths, p.Comm)
			}
		}
		sort.Strings(paths)

		type res struct {
			path string
			si   SignInfo
		}
		out := make([]res, len(paths))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for i, p := range paths {
			wg.Add(1)
			sem <- struct{}{}
			go func(i int, p string) {
				defer wg.Done()
				defer func() { <-sem }()
				out[i] = res{p, e.Sign(ctx, p)}
			}(i, p)
		}
		wg.Wait()

		var raw []string
		self, _ := os.Executable()
		for _, r := range out {
			if r.si.Valid || r.si.Unknown || r.path == self {
				continue
			}
			raw = append(raw, r.path)
			f := Finding{ID: fid("unsigned", r.path), Path: r.path}
			if r.si.Signed {
				f.Severity, f.Title = High, "Signature is broken: "+base(r.path)
				f.Detail = "! Signature no longer verifies\n~ The binary was modified after signing.\nPath: " + r.path
			} else {
				f.Severity, f.Title = Medium, "Unsigned: "+base(r.path)
				f.Detail = "! No code signature\nPath: " + r.path
			}
			if SuspiciousLocation(r.path) {
				f.Severity = High
				f.Detail += "\n! Also runs from a temp, shared or hidden folder"
			}
			s.Findings = append(s.Findings, f)
		}
		s.Raw = strings.Join(raw, "\n")
		return s
	},
}

var locationCheck = Check{
	ID:          "locations",
	Title:       "Processes in odd places",
	Description: "Processes running from temp, shared or hidden folders.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		var raw []string
		for _, p := range e.Procs(ctx) {
			if !SuspiciousLocation(p.Comm) {
				continue
			}
			raw = append(raw, p.PID+" "+p.User+" "+p.Comm)
			sev := Medium
			detail := "Path: " + p.Comm + "\nUser: " + p.User
			if exists(p.Comm) {
				if si := e.Sign(ctx, p.Comm); si.Unknown {
					detail += "\nSignature: could not be read without admin rights"
				} else if !si.Valid {
					sev = High
					detail += "\n! Binary is unsigned or fails signature check"
				} else if si.Apple || si.TeamID != "" {
					sev = Low
					detail += "\nSignature: signed" + teamNote(si) + "\n~ Likely a normal app helper or translocated app."
				}
			}
			s.Findings = append(s.Findings, Finding{
				ID: fid("locations", p.Comm), Severity: sev,
				Title:  base(p.Comm) + " (pid " + p.PID + ")",
				Detail: detail, Path: existingPath(p.Comm),
			})
		}
		s.Raw = strings.Join(raw, "\n")
		return s
	},
}

func teamNote(si SignInfo) string {
	switch {
	case si.Apple:
		return " by Apple"
	case si.TeamID != "":
		return " (team " + si.TeamID + ")"
	}
	return ""
}

func base(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 && i < len(p)-1 {
		return p[i+1:]
	}
	return p
}
