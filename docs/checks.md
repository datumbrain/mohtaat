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

- **Admin helper (recommended).** `mohtaatd`, shipped inside the app, is registered once with macOS (`SMAppService`) and approved in System Settings → Login Items. It answers only Mohtaat signed by the same team and run by an administrator. Scans then never ask for a password. Set it up from the setup guide or the check list; remove it the same way or in Login Items. Needs macOS 13 or later and the installed app (not `wails dev`).
- **Password, once.** Without the helper, admin checks show *needs admin* (or *partial*) instead of prompting. A check's page, or the banner on the overview, can run them once behind the normal macOS password dialog.

Reading the privacy database may additionally need **Full Disk Access** for Mohtaat (and possibly for `mohtaatd`). The setup guide checks it live.

## Background monitor

With the helper approved, it also watches in the background, for the user at the screen, even while the app is closed:

- Network connections, unsigned binaries and processes in odd places every minute; every other check every five minutes. It runs the same read-only checks as a manual scan, as root, and keeps only the privileged outputs those checks need.
- Results are kept in `/Library/Application Support/Mohtaat/monitor/<uid>.json` (root-only) and copied into the app's `checks.json` when the app opens, then streamed to it live.
- A finding that was not there the scan before may raise one notification (at most one per scan). The first scan is the baseline and notifies about nothing. The daemon sends every new medium and high finding to the app, which notifies according to the user's settings on the Notifications step: high only (the default), high and medium, or off; background checks and live activity each on or off; and findings marked "I know this one" left out (on by default). Nothing is shown while the app is not running (see [distribution.md](distribution.md)).
- Signatures are cached by path, size and modification time, so `codesign` only runs again on binaries that changed.
- Polling can miss a process that starts and exits within a minute. Endpoint Security, a later phase, closes that gap.

## Reviewing findings

*I know this one* (marking a finding as reviewed) hides a finding you have checked (stored in `~/Library/Application Support/Mohtaat/state.json`, by finding ID, so it survives rescans). Each check keeps only its latest result in `checks.json`, plus what it flagged before its results last changed; findings that were not flagged then get a **new** badge (a rescan that finds the same things keeps the badge). *Export* writes the current state as a Markdown report.

## Limits

A clean result is not proof of a clean Mac. This is a triage tool built on the same signals an analyst would eyeball first; it does not scan file contents or match malware signatures.
