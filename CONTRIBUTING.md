# Contributing

Thanks for helping. Mohtaat is a small, read-only macOS audit tool, and the aim is
to keep it that way: it changes nothing, sends nothing anywhere and has no telemetry.

## Before you start

For anything beyond a small fix, open an issue first so we can agree on the
approach. A new check, a wording change or a false-positive fix is welcome without
one.

## Setup

Requires Go, Node and the [Wails CLI](https://wails.io).

```bash
make dev         # run the app with live reload
make check       # gofmt, vet and tests, as CI runs them
make audit-cli   # run the engine in the terminal, no GUI
```

Run `make check` before opening a pull request.

## Adding a check

Each check is one `Check` in [internal/audit](internal/audit) returning findings and
raw output. Rules:

- Run only fixed, read-only commands. Never modify the system.
- Give every finding a stable ID, so reviewing and "new" marks work across scans.
- Title a finding with the concern in plain words, not a process ID or username.
  Someone seeing it in a notification should know what to do next.
- Rate severity honestly. High is "looks like malware", medium is "a technique
  malware uses but legitimate apps do too", low is a minor note.
- Add tests and describe the check in [docs/checks.md](docs/checks.md).

## Pull requests

- Keep each pull request to one change.
- Commit messages: `<type>: <summary>` with a short body saying why.
- UI changes: include a screenshot.

## License

By submitting a contribution you agree that:

- it is released under the project's MIT license, and
- you also grant the maintainer (Fahad Siddiqui, on behalf of Datum Brain) a
  perpetual, worldwide, royalty-free right to use, modify and relicense your
  contribution under other terms, including commercial ones, in this project
  or in related products.

You keep the copyright in what you wrote, and you confirm you have the right to
contribute it. If you are not comfortable with this, please open an issue instead
of a pull request.
