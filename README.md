<p align="center"><img src="build/appicon.png" width="96" alt="Mohtaat"></p>

# Mohtaat

A read-only security audit for macOS. Built with [Wails](https://wails.io) (Go + web frontend).

It looks for the usual signs of compromise: odd network connections, unsigned or oddly-placed programs, persistence (launch agents, login items, cron, profiles), traffic redirection (proxy, DNS, hosts), SSH keys, shell-startup tricks, powerful privacy grants and disabled core protections. Results are graded, grouped by check, and can be marked reviewed or exported as a Markdown report.

- Changes nothing, sends none of your data anywhere, no telemetry. The only network request is the update check, and only once you allow it.
- Admin checks are opt-in and use a single standard macOS password prompt.
- Highlights what is **new** since your previous scan.
- Can keep running in the menu bar and start at login, notifying you about new findings and programs starting. Closing the window (⌘W) only hides it; ⌘Q quits.

<p align="center"><img src="docs/images/overview.svg" width="800" alt="Mohtaat overview screen with example findings"></p>

> *Mohtaat* (محتاط) means "cautious" in Urdu.

See [docs/checks.md](docs/checks.md) for exactly what each check runs and flags. Planned work: [the current-state redesign](docs/redesign-current-state.md) and [the background monitor](docs/daemon-monitor.md).

## Development

```bash
make dev         # wails dev
make test        # Go tests (builds the frontend first)
make check       # gofmt, vet and tests, as CI runs them
make audit-cli   # run the engine in the terminal, no GUI
make build       # .app for this Mac's architecture in build/bin
make package     # notarised zips for both architectures in out/
make release     # tag, signed + notarised DMGs, GitHub + download.datumbrain.com
scripts/make-icon.py   # redraw the app icon, .icns and web icons
scripts/make-overview-svg.py   # redraw the overview picture above
```

Requires Go, Node and the Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`).

The audit engine lives in [internal/audit](internal/audit); each check is a `Check` returning findings and raw output, so adding one is a single function.

## Limits

A clean result is not proof of a clean Mac. Mohtaat is triage, not antivirus: it doesn't scan file contents or match signatures.
