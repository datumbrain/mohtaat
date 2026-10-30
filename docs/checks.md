# What Mohtaat checks

Every check is read-only and uses fixed commands. Severity is a hint, not a verdict: a **high** finding is something legitimate software rarely does, **medium** is a common malware technique that also has legitimate uses, **low** is worth knowing, **info** is context.

| Check | Source | Admin? | Flags |
| --- | --- | --- | --- |
| Security settings | `csrutil`, `spctl`, `fdesetup`, `socketfilterfw` | no | SIP or Gatekeeper off (high), FileVault off (medium), firewall off (low) |
| Network connections | `lsof -nP +c 0 -i` | for all users | Public listeners (low), connections from binaries in temp/hidden folders (high) or unsigned (medium) |
| Unsigned binaries | `ps` + `codesign -v` | no | Unsigned (medium), broken signature (high) |
| Processes in odd places | `ps` | no | Running from `/tmp`, `/private/var/folders`, `/Users/Shared`, hidden folders |
| Launch agents & daemons | `plutil` on the three LaunchAgents/Daemons folders | no | Missing, unsigned or oddly-placed programs; shell/curl/base64 arguments |
| Login & background items | `sfltool dumpbtm` | yes | Enabled non-Apple items; hidden-folder executables (high) |
| Cron jobs | `crontab -l` | root cron | Any entry (medium), downloaders or temp paths (high) |
| Configuration profiles | `profiles list` | yes | Any installed profile (medium) |
| System & kernel extensions | `systemextensionsctl`, `kmutil` | no | Non-Apple extensions |
| Proxy, DNS & hosts | `scutil`, `/etc/hosts` | no | Enabled proxy (medium), hosts redirects of well-known services (high) |
| SSH access | `~/.ssh/authorized_keys` | no | Every key that can log in |
| Shell startup files | `~/.zshrc` and friends | no | `curl|sh`, base64, osascript, `/tmp` (medium); other fetch/eval lines (low) |
| Privacy permissions | `TCC.db` via `sqlite3` | yes | Accessibility, Screen Recording, Input Monitoring, Full Disk Access grants |

## Admin rights

Five checks see more as administrator. One batch of six read-only commands (`lsof`, `sfltool dumpbtm`, `crontab -l`, `profiles list`, two `sqlite3` SELECTs) runs as root; everything else runs as you.

- **Admin helper (recommended).** `mohtaatd`, shipped inside the app, is registered once with macOS (`SMAppService`) and approved in System Settings → Login Items. It runs that same fixed batch and nothing else, takes no input from the app, and answers only Mohtaat signed by the same team and run by an administrator. Scans then never ask for a password. Set it up from the setup guide or the check list; remove it the same way or in Login Items. Needs macOS 13 or later and the installed app (not `wails dev`).
- **Password, once.** Without the helper, admin checks show *needs admin* (or *partial*) instead of prompting. A check's page, or the banner on the overview, can run them once behind the normal macOS password dialog.

Reading the privacy database may additionally need **Full Disk Access** for Mohtaat (and possibly for `mohtaatd`). The setup guide checks it live.

## Reviewing findings

*Mark as reviewed* hides a finding you have checked (stored in `~/Library/Application Support/Mohtaat/state.json`, by finding ID, so it survives rescans). Each check keeps only its latest result in `checks.json`, plus the flagged IDs of the run before; findings that were not flagged last time get a **new** badge. *Export* writes the current state as a Markdown report.

## Limits

A clean result is not proof of a clean Mac. This is a triage tool built on the same signals an analyst would eyeball first; it does not scan file contents or match malware signatures.
