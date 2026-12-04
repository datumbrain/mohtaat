package audit

import (
	"context"
	"os"
	"regexp"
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

// liveArgs matches command lines that fetch and run code or open a shell to
// another machine. It is stricter than evilArgs: the process watcher sees
// every command any app runs, and "sh -c" alone is everyday.
var liveArgs = regexp.MustCompile(`(curl|wget)[^|;]*\|\s*(ba|z)?sh|base64 +(-d|-D|--decode)|/dev/tcp/|\bnc(at)? +(-[a-z]*e|.*-e +/bin/)|python[0-9.]* +-c .*(socket|pty\.spawn)`)

// scriptRun matches an interpreter running a script from a temp or shared
// folder: a script started that way shows up as the interpreter, not as the
// script. Per-user temp folders (/var/folders) are left out; build tools run
// from there all day.
var scriptRun = regexp.MustCompile(`^\S*(sh|bash|zsh|python[0-9.]*|perl|ruby|node|osascript)\s+(-\S+\s+)*(/tmp/|/private/tmp/|/var/tmp/|/private/var/tmp/|/Users/Shared/)`)

// AssessProcess says what is unusual about a process that just started,
// from its signature, where it runs from and its command line. It returns
// the severity (Info when nothing is) and the reasons, in plain words.
func AssessProcess(si SignInfo, path, args string) (string, []string) {
	sev := Info
	var why []string
	bump := func(s, reason string) {
		if rank(s) > rank(sev) {
			sev = s
		}
		why = append(why, reason)
	}
	unsigned := false
	switch {
	case si.Unknown:
	case si.Signed && !si.Valid:
		bump(High, "Signature is broken: the binary was changed after signing")
	case !si.Signed:
		unsigned = true
		bump(Medium, "Not signed")
	}
	if SuspiciousLocation(path) {
		switch {
		case unsigned:
			bump(High, "Runs from a temp, shared or hidden folder")
		case si.Adhoc:
			// Apple Silicon runs no native code without a signature, so
			// malware signs itself ad hoc. So do developer tools, though.
			bump(Medium, "Signed ad hoc, with no developer behind it, and runs from a temp, shared or hidden folder")
		default:
			bump(Low, "Runs from a temp, shared or hidden folder")
		}
	}
	if scriptRun.MatchString(args) {
		bump(Medium, "Runs a script from a temp or shared folder")
	}
	if strings.HasPrefix(path, "/") && !exists(path) {
		bump(Medium, "Its file was deleted after it started")
	}
	if liveArgs.MatchString(args) {
		bump(High, "Command line downloads and runs code, or opens a remote shell")
	}
	return sev, why
}

// ArgsFlagged reports whether a command line alone is unusual, so two runs
// of the same interpreter with different scripts count as different things.
func ArgsFlagged(args string) bool { return scriptRun.MatchString(args) || liveArgs.MatchString(args) }

// Signer names who signed a binary, in a word or two.
func Signer(si SignInfo) string {
	switch {
	case si.Unknown:
		return "unknown"
	case si.Signed && !si.Valid:
		return "broken"
	case !si.Signed:
		return "unsigned"
	case si.Apple:
		return "Apple"
	case si.TeamID != "":
		return si.TeamID
	case si.Adhoc:
		return "ad-hoc"
	}
	return "signed"
}

// Conn is one connection or listening port from lsof.
type Conn = conn

// Connections parses `lsof -nP +c 0 -i` into its established connections
// and listening ports.
func Connections(out string) []Conn { return parseLsof(out) }
