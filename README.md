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

## What Mohtaat is not

- **Not antivirus.** It doesn't scan file contents, match signatures or look files up online.
- **Not a cleaner.** It never removes, quarantines or changes anything; you decide what to do about a finding.
- **Not real-time protection.** The background monitor polls every few seconds, so something that starts and exits between two looks is missed.
- **Not a firewall.** It shows connections and open ports; it blocks none.
- **Not a verdict.** A flag is a question about something unusual, and many legitimate tools trigger one.

## Install

Download the DMG for your Mac (Apple Silicon or Intel) from [Releases](https://github.com/datumbrain/mohtaat/releases), open it and drag Mohtaat to Applications. It is signed and notarised, and needs macOS 12 or later (the optional admin helper and menu bar mode need 13). A first-run guide walks through the permissions; [docs/distribution.md](docs/distribution.md) explains each.

See [docs/checks.md](docs/checks.md) for exactly what each check runs and flags.

## Development

```bash
make dev         # wails dev
make test        # Go tests (builds the frontend first)
make check       # gofmt, vet and tests, as CI runs them
make audit-cli   # run the engine in the terminal, no GUI
make build       # .app for this Mac's architecture in build/bin
```

Requires Go, Node and the Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`).

The audit engine lives in [internal/audit](internal/audit); each check is a `Check` returning findings and raw output, so adding one is a single function. See [CONTRIBUTING.md](CONTRIBUTING.md); report vulnerabilities as described in [SECURITY.md](SECURITY.md).

## Limits

A clean result is not proof of a clean Mac. Mohtaat is a quick triage of the places malware usually hides.

## License

Code: [MIT](LICENSE). The Datum Brain and Mohtaat names, logos and icon are not
covered by it; see [TRADEMARKS.md](TRADEMARKS.md) before publishing a fork.
