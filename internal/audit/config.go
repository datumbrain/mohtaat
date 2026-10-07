package audit

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var proxyOn = regexp.MustCompile(`^\s*(HTTP|HTTPS|FTP|SOCKS|RTSP|Gopher|ProxyAutoConfig|ProxyAutoDiscovery)(Enable)\s*:\s*1`)

var networkCfgCheck = Check{
	ID:          "netconfig",
	Title:       "Proxy, DNS & hosts",
	Description: "Traffic redirection: system proxies, DNS servers and the hosts file.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		proxy, _ := e.Run(ctx, "scutil", "--proxy")
		dns, _ := e.Run(ctx, "scutil", "--dns")
		hosts, _ := os.ReadFile("/etc/hosts")
		s.Raw = "# scutil --proxy\n" + proxy + "\n# nameservers\n" + strings.Join(nameservers(dns), "\n") + "\n# /etc/hosts\n" + string(hosts)

		// Proxies
		var active []string
		for _, l := range strings.Split(proxy, "\n") {
			if m := proxyOn.FindStringSubmatch(l); m != nil {
				active = append(active, m[1])
			}
		}
		if len(active) > 0 {
			s.Findings = append(s.Findings, Finding{
				ID: fid("proxy", strings.Join(active, ",")), Severity: Medium,
				Title:  "System proxy is enabled (" + strings.Join(active, ", ") + ")",
				Detail: "! Matching traffic is routed through a proxy that can read or alter it\n~ Expected on corporate networks or with a proxy tool; suspicious otherwise.",
			})
		} else {
			s.Findings = append(s.Findings, Finding{ID: fid("proxy", "none"), Severity: Info, Title: "No system proxy configured"})
		}

		// DNS
		if ns := nameservers(dns); len(ns) > 0 {
			s.Findings = append(s.Findings, Finding{
				ID: fid("dns", strings.Join(ns, ",")), Severity: Info, Title: "DNS servers",
				Detail: "Servers:\n- " + strings.Join(ns, "\n- ") + "\n~ A changed DNS server can redirect sites to look-alikes. Make sure you recognise these.",
			})
		}

		// hosts
		var redirects, blocks []string
		for _, l := range strings.Split(string(hosts), "\n") {
			l = strings.TrimSpace(l)
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			f := strings.Fields(l)
			if len(f) < 2 {
				continue
			}
			ip, names := f[0], f[1:]
			switch {
			case ip == "255.255.255.255" && names[0] == "broadcasthost":
			case (ip == "127.0.0.1" || ip == "::1") && names[0] == "localhost":
			case ip == "0.0.0.0" || ip == "127.0.0.1" || ip == "::1" || ip == "::":
				blocks = append(blocks, l)
			default:
				redirects = append(redirects, l)
			}
		}
		for _, r := range redirects {
			sev, why := Low, "A custom entry, typical for dev or staging servers."
			if popularDomain.MatchString(r) {
				sev, why = High, "This overrides a well-known service, a classic way to send you to a look-alike site."
			}
			s.Findings = append(s.Findings, Finding{
				ID: fid("hosts", r), Severity: sev, Title: "hosts file redirect",
				Detail: "Entry: " + r + "\n" + map[string]string{High: "! ", Low: "~ "}[sev] + why + "\n~ Forces the name to a fixed address, overriding DNS.",
			})
		}
		if len(blocks) > 0 {
			s.Findings = append(s.Findings, Finding{
				ID: fid("hosts", "blocks"), Severity: Info, Title: plural(len(blocks), "blocked host", "blocked hosts") + " in /etc/hosts",
				Detail: "- " + strings.Join(blocks[:min(len(blocks), 30)], "\n- "),
			})
		}
		return s
	},
}

func nameservers(dns string) []string {
	var ns []string
	for _, l := range strings.Split(dns, "\n") {
		if strings.Contains(l, "nameserver[") {
			if _, v, ok := strings.Cut(l, ":"); ok {
				ns = append(ns, strings.TrimSpace(v))
			}
		}
	}
	return uniq(ns)
}

var popularDomain = regexp.MustCompile(`(?i)(apple|icloud|google|gmail|microsoft|live|office|github|paypal|amazon|facebook|instagram|twitter|x|linkedin|dropbox|slack|zoom|adobe|bank|chase|wellsfargo|coinbase|binance)\.(com|net|org|co)\b`)

var sshCheck = Check{
	ID:          "ssh",
	Title:       "SSH access",
	Description: "Keys that are allowed to log in to this Mac over SSH.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		p := filepath.Join(e.Home, ".ssh/authorized_keys")
		b, err := os.ReadFile(p)
		if err != nil {
			return s
		}
		s.Raw = string(b)
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) < 2 || strings.HasPrefix(l, "#") {
				continue
			}
			ktype, comment := f[0], f[len(f)-1]
			if len(f) == 2 || strings.HasPrefix(comment, "AAAA") {
				comment = "(no comment)"
			}
			s.Findings = append(s.Findings, Finding{
				ID: fid("ssh", f[1][:min(len(f[1]), 40)]), Severity: Low, Path: p,
				Title:  ktype + " key: " + comment,
				Detail: "Key type: " + ktype + "\nComment: " + comment + "\n~ Whoever holds the private key can log in as you if Remote Login is on. Remove any key you don't recognise.",
			})
		}
		return s
	},
}

var shellRe = regexp.MustCompile(`curl|wget|base64|eval|osascript|/tmp/`)
var shellBad = regexp.MustCompile(`base64|osascript|/tmp/|(curl|wget)[^|]*\|\s*(ba|z)?sh`)

var shellCheck = Check{
	ID:          "shell",
	Title:       "Shell startup files",
	Description: "Lines in your shell profiles that fetch, decode or evaluate things.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		var raw []string
		for _, n := range []string{".zshrc", ".zprofile", ".zshenv", ".bash_profile", ".bashrc", ".profile"} {
			p := filepath.Join(e.Home, n)
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			for i, l := range strings.Split(string(b), "\n") {
				t := strings.TrimSpace(l)
				if t == "" || strings.HasPrefix(t, "#") || !shellRe.MatchString(t) {
					continue
				}
				raw = append(raw, n+":"+strconv.Itoa(i+1)+":"+t)
				sev := Low
				switch {
				case shellBad.MatchString(t):
					sev = Medium
				case strings.Contains(t, "eval") && (strings.Contains(t, "brew") || strings.Contains(t, "shellenv") || strings.Contains(t, "init") || strings.Contains(t, "ssh-agent") || strings.Contains(t, "completion")):
					sev = Info
				}
				s.Findings = append(s.Findings, Finding{
					ID: fid("shell", n, t), Severity: sev, Path: p,
					Title: "~/" + n + ":" + strconv.Itoa(i+1), Detail: "Line: " + t,
				})
			}
		}
		s.Raw = strings.Join(raw, "\n")
		return s
	},
}

var tccNames = map[string]string{
	"kTCCServiceAccessibility":        "Accessibility",
	"kTCCServiceScreenCapture":        "Screen Recording",
	"kTCCServiceListenEvent":          "Input Monitoring",
	"kTCCServicePostEvent":            "Synthetic input",
	"kTCCServiceSystemPolicyAllFiles": "Full Disk Access",
}

var tccCheck = Check{
	ID:          "privacy",
	Title:       "Privacy permissions",
	Description: "Apps granted Accessibility, Screen Recording, Input Monitoring or Full Disk Access.",
	NeedsAdmin:  true,
	Run: func(ctx context.Context, e *Env) Section {
		sys, okS := e.Priv["tcc-system"]
		usr, okU := e.Priv["tcc-user"]
		if !okS && !okU {
			// Try the user database unprivileged; it needs Full Disk Access.
			out, err := e.Run(ctx, "sqlite3", filepath.Join(e.Home, "Library/Application Support/com.apple.TCC/TCC.db"), tccQuery)
			if err != nil {
				return Section{Skipped: "Needs admin rights (and Full Disk Access for Mohtaat) to read the privacy database."}
			}
			usr, okU = out, true
		}
		s := Section{Raw: "# system\n" + sys + "\n# user\n" + usr, Partial: !okS}
		seen := map[string]bool{}
		for scope, out := range map[string]string{"system": sys, "user": usr} {
			if strings.Contains(out, "unable to open") || strings.Contains(out, "authorization denied") || strings.Contains(out, "not authorized") {
				s.Error = "The privacy database could not be read. Grant Mohtaat Full Disk Access and scan again."
				continue
			}
			for _, l := range strings.Split(out, "\n") {
				svc, client, ok := strings.Cut(strings.TrimSpace(l), "|")
				if !ok || !strings.HasPrefix(svc, "kTCC") {
					continue
				}
				name := tccNames[svc]
				if name == "" || seen[svc+client] || strings.HasPrefix(client, "com.apple.") {
					continue
				}
				seen[svc+client] = true
				sev := Low
				d := "Permission: " + name + "\nScope: " + scope
				if strings.HasPrefix(client, "/") {
					if SuspiciousLocation(client) {
						sev = High
						d += "\n! Binary lives in a temp, shared or hidden folder"
					}
				}
				s.Findings = append(s.Findings, Finding{
					ID: fid("privacy", svc, client), Severity: sev, Path: existingPath(client),
					Title: client + " — " + name, Detail: d + "\n~ Lets an app watch or control other apps. Revoke it for anything you don't use.",
				})
			}
		}
		return s
	},
}

var settingsCheck = Check{
	ID:          "settings",
	Title:       "Security settings",
	Description: "SIP, Gatekeeper, FileVault and the application firewall.",
	Run: func(ctx context.Context, e *Env) Section {
		var s Section
		type probe struct {
			id, title, bad, badSev, fix string
			cmd                         []string
		}
		probes := []probe{
			{"sip", "System Integrity Protection", "disabled", High, "Re-enable from Recovery with `csrutil enable`.", []string{"csrutil", "status"}},
			{"gatekeeper", "Gatekeeper", "disabled", High, "Re-enable with `sudo spctl --global-enable`.", []string{"spctl", "--status"}},
			{"filevault", "FileVault disk encryption", "Off", Medium, "Turn on in System Settings > Privacy & Security.", []string{"fdesetup", "status"}},
			{"firewall", "Application firewall", "disabled", Low, "Turn on in System Settings > Network > Firewall.", []string{"/usr/libexec/ApplicationFirewall/socketfilterfw", "--getglobalstate"}},
		}
		var raw []string
		for _, p := range probes {
			out, _ := e.Run(ctx, p.cmd[0], p.cmd[1:]...)
			out = strings.TrimSpace(out)
			raw = append(raw, "# "+strings.Join(p.cmd, " ")+"\n"+out)
			f := Finding{ID: fid("settings", p.id), Title: p.title, Severity: Info, Detail: out}
			if strings.Contains(out, p.bad) {
				f.Severity = p.badSev
				f.Detail = "! " + out + "\n~ " + p.fix
				f.Title = p.title + " is off"
			}
			s.Findings = append(s.Findings, f)
		}
		s.Raw = strings.Join(raw, "\n\n")
		return s
	},
}
