package audit

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
)

var launchCheck = Check{
	ID:          "launch",
	Title:       "Launch agents & daemons",
	Description: "LaunchAgents and LaunchDaemons that start automatically, and what they run.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		var raw []string
		for _, dir := range []string{
			filepath.Join(e.Home, "Library/LaunchAgents"),
			"/Library/LaunchAgents",
			"/Library/LaunchDaemons",
		} {
			files, _ := filepath.Glob(filepath.Join(dir, "*.plist"))
			for _, f := range files {
				out, err := e.Run(ctx, "plutil", "-convert", "json", "-o", "-", f)
				if err != nil {
					s.Findings = append(s.Findings, Finding{
						ID: fid("launch", f), Severity: Low, Path: f,
						Title: base(f), Detail: "! Could not parse this property list",
					})
					continue
				}
				var pl struct {
					Label     string          `json:"Label"`
					Program   string          `json:"Program"`
					Args      []string        `json:"ProgramArguments"`
					RunAtLoad bool            `json:"RunAtLoad"`
					KeepAlive json.RawMessage `json:"KeepAlive"`
				}
				_ = json.Unmarshal([]byte(out), &pl)
				prog := pl.Program
				if prog == "" && len(pl.Args) > 0 {
					prog = pl.Args[0]
				}
				raw = append(raw, f+" -> "+prog)
				s.Findings = append(s.Findings, assessLaunchItem(ctx, e, f, pl.Label, prog, pl.Args, pl.RunAtLoad))
			}
		}
		s.Raw = strings.Join(raw, "\n")
		return s
	},
}

var evilArgs = regexp.MustCompile(`curl|wget|base64|osascript|python[0-9.]* +-c|bash +-c|sh +-c|nc +-|/tmp/|\| *(ba)?sh`)

func assessLaunchItem(ctx context.Context, e *Env, plist, label, prog string, args []string, runAtLoad bool) Finding {
	f := Finding{ID: fid("launch", plist), Severity: Info, Title: base(plist), Path: plist}
	d := []string{"Program: " + prog}
	if a := trimFirst(args); len(a) > 0 {
		d = append(d, "Arguments: "+strings.Join(a, " "))
	}
	if runAtLoad {
		d = append(d, "Starts: at load")
	}
	switch {
	case prog == "":
		f.Severity = Low
		d = append(d, "! No program is defined")
	case SuspiciousLocation(prog):
		f.Severity = High
		d = append(d, "! Program lives in a temp, shared or hidden folder")
	case !exists(prog):
		f.Severity = Low
		d = append(d, "! Program no longer exists", "~ Probably left over from removed software.")
	default:
		si := e.Sign(ctx, prog)
		switch {
		case si.Unknown:
			d = append(d, "Signature: could not be read without admin rights")
		case !si.Valid && !strings.HasPrefix(prog, "/bin/") && !strings.HasPrefix(prog, "/usr/bin/"):
			f.Severity = Medium
			d = append(d, "! Program is unsigned or fails signature check")
		case si.Apple:
			d = append(d, "Signature: Apple")
		default:
			d = append(d, "Signature: signed"+teamNote(si))
		}
	}
	if evilArgs.MatchString(strings.Join(args, " ")) {
		f.Severity = maxSev(f.Severity, Medium)
		d = append(d, "! Arguments invoke a shell, downloader or scripting interpreter", "~ Check what they do.")
	}
	f.Detail = strings.Join(d, "\n")
	if label != "" {
		f.Title = label
	}
	return f
}

func trimFirst(a []string) []string {
	if len(a) > 1 {
		return a[1:]
	}
	return nil
}

type btmItem struct {
	Name, Developer, Exec, URL, Disposition, Type string
}

var btmHeader = regexp.MustCompile(`^\s*#\d+:`)

// parseBTM reads `sfltool dumpbtm` output into items.
func parseBTM(out string) []btmItem {
	var items []btmItem
	var cur *btmItem
	for _, l := range strings.Split(out, "\n") {
		if btmHeader.MatchString(l) {
			items = append(items, btmItem{})
			cur = &items[len(items)-1]
			continue
		}
		if cur == nil {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "Name":
			cur.Name = v
		case "Developer Name":
			cur.Developer = v
		case "Executable Path":
			cur.Exec = v
		case "URL":
			cur.URL = v
		case "Disposition":
			cur.Disposition = v
		case "Type":
			cur.Type = v
		}
	}
	return items
}

var btmCheck = Check{
	ID:          "btm",
	Title:       "Login & background items",
	Description: "Items registered with macOS to run at login or in the background.",
	NeedsAdmin:  true,
	Run: func(ctx context.Context, e *Env) Section {
		out, ok := e.Priv["btm"]
		if !ok {
			return Section{Skipped: "Needs admin rights to read the background-items database."}
		}
		var s Section
		s.Raw = clip(out, 60000)
		seen := map[string]bool{}
		for _, it := range parseBTM(out) {
			name := it.Name
			if name == "" {
				name = base(it.Exec)
			}
			if name == "" || seen[name+it.Exec] {
				continue
			}
			seen[name+it.Exec] = true
			if !strings.Contains(it.Disposition, "enabled") && it.Disposition != "" {
				continue
			}
			if strings.Contains(strings.ToLower(it.Developer), "apple") {
				continue
			}
			f := Finding{ID: fid("btm", name, it.Exec), Severity: Info, Title: name}
			d := []string{}
			if it.Developer != "" {
				d = append(d, "Developer: "+it.Developer)
			} else {
				f.Severity = Low
				d = append(d, "! No developer name is recorded")
			}
			if it.Type != "" {
				d = append(d, "Type: "+it.Type)
			}
			if it.Exec != "" {
				d = append(d, "Executable: "+it.Exec)
				f.Path = existingPath(it.Exec)
				if SuspiciousLocation(it.Exec) {
					f.Severity = High
				}
			} else if it.URL != "" {
				d = append(d, "URL: "+it.URL)
			}
			f.Detail = strings.Join(d, "\n")
			s.Findings = append(s.Findings, f)
		}
		return s
	},
}

var cronCheck = Check{
	ID:          "cron",
	Title:       "Cron jobs",
	Description: "Scheduled jobs for you and for root.",
	NeedsAdmin:  true,
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		add := func(who, out string) {
			for _, l := range strings.Split(out, "\n") {
				l = strings.TrimSpace(l)
				if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "crontab:") {
					continue
				}
				sev := Medium // cron is rarely used on modern macOS
				if SuspiciousLocation(l) || evilArgs.MatchString(l) {
					sev = High
				}
				s.Findings = append(s.Findings, Finding{
					ID: fid("cron", who, l), Severity: sev, Title: who + " cron job", Detail: "Command: " + l,
				})
			}
		}
		// Run as root (the monitor), plain "crontab -l" would list root's
		// table twice; name the user it scans for instead.
		var user string
		if e.User != "" {
			user, _ = e.Run(ctx, "crontab", "-u", e.User, "-l")
		} else {
			user, _ = e.Run(ctx, "crontab", "-l")
		}
		add("User", user)
		s.Raw = "# user\n" + user
		if root, ok := e.Priv["crontab"]; ok {
			add("Root", root)
			s.Raw += "\n# root\n" + root
		} else {
			s.Partial = true
		}
		return s
	},
}

var profilesCheck = Check{
	ID:          "profiles",
	Title:       "Configuration profiles",
	Description: "MDM and configuration profiles can silently change proxies, certificates and security settings.",
	NeedsAdmin:  true,
	Run: func(ctx context.Context, e *Env) Section {
		out, ok := e.Priv["profiles"]
		if !ok {
			return Section{Skipped: "Needs admin rights to list installed profiles."}
		}
		s := Section{Raw: out}
		if strings.Contains(out, "no configuration profiles") || strings.TrimSpace(out) == "" {
			return s
		}
		for _, l := range strings.Split(out, "\n") {
			l = strings.TrimSpace(l)
			if strings.Contains(l, "profileIdentifier") || strings.Contains(l, "attribute:") {
				s.Findings = append(s.Findings, Finding{
					ID: fid("profiles", l), Severity: Medium, Title: "Installed profile",
					Detail: "Profile: " + l + "\n~ If you don't recognise this and your Mac isn't managed by an employer or school, remove it in System Settings.",
				})
			}
		}
		return s
	},
}

var extensionsCheck = Check{
	ID:          "extensions",
	Title:       "System & kernel extensions",
	Description: "System extensions and non-Apple kernel extensions that run with deep system access.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		sx, _ := e.Run(ctx, "systemextensionsctl", "list")
		kx, _ := e.Run(ctx, "kmutil", "showloaded", "--list-only")
		s.Raw = "# systemextensionsctl list\n" + sx + "\n# kmutil showloaded\n" + kx

		for _, l := range strings.Split(sx, "\n") {
			if !strings.Contains(l, "[activated") {
				continue
			}
			c := strings.Split(l, "\t")
			var cols []string
			for _, x := range c {
				if x = strings.TrimSpace(x); x != "" {
					cols = append(cols, x)
				}
			}
			if len(cols) < 4 {
				continue
			}
			team, bundle := cols[len(cols)-4], cols[len(cols)-3]
			name := cols[len(cols)-2]
			sev := Low
			if strings.HasPrefix(bundle, "com.apple.") {
				sev = Info
			}
			s.Findings = append(s.Findings, Finding{
				ID: fid("sysext", bundle), Severity: sev, Title: name,
				Detail: "Bundle: " + bundle + "\nTeam: " + team + "\nState: " + cols[len(cols)-1] +
					"\n~ Security tools and VPNs use these legitimately.",
			})
		}
		for _, l := range strings.Split(kx, "\n") {
			if l = strings.TrimSpace(l); l == "" || strings.Contains(l, "com.apple") || strings.HasPrefix(l, "Index") || strings.HasPrefix(l, "No ") {
				continue
			}
			s.Findings = append(s.Findings, Finding{
				ID: fid("kext", l), Severity: Medium, Title: "Non-Apple kernel extension",
				Detail: "Extension: " + l + "\n~ Kernel extensions are deprecated; anything loaded here deserves a look.",
			})
		}
		return s
	},
}
