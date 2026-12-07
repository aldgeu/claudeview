# claudeview

Claude ... View: see all (agent) sessions currently running and click through to them in VSCode or Claude Desktop.

claudeview is a command-line tool that shows the active and recent Claude sessions on your machine
in a terminal dashboard, so you keep an overview of what is running where.

> **Status: early.** The dashboard works for Claude Code sessions. Double-clicking a session that
> runs in VS Code (or pressing `o`) brings its VS Code window to the front and switches to the
> session there. Clicking through to Claude Desktop is not built yet.

## What it shows

A panel per live session, refreshed every 3 seconds:

- **Large:** its state (needs you, your turn, working) and how long it has been in it.
- **Medium:** how full the model's context window is, with a mark where it last compacted.
- **Small:** the main conversation's running sub-agents, model and plan mode, the app it runs in
  (VS Code, Desktop, terminal), tokens, time until the prompt cache expires, session age.

Sessions are grouped by project. The `ALL` tab shows one panel per project; a project with several
sessions shows the one that most needs you, with a coloured cell per session. Every project has its
own tab with a panel per session. [`docs/ux.md`](docs/ux.md) explains the design.

## Build and run

Needs the Go version named in [`go.mod`](go.mod) or newer, on macOS or Linux, and Claude Code's
`claude` command on the `PATH`.

```sh
make build              # builds bin/claudeview
bin/claudeview          # the live dashboard; ? shows the keys, q quits
bin/claudeview -list    # the sessions once, as a plain table (also when output is not a terminal)
bin/claudeview -ascii   # draw with ASCII characters only
bin/claudeview -version
```

It reads the session list from `claude agents --json` and the transcripts under `~/.claude` (or
`$CLAUDE_CONFIG_DIR`). The transcript format is internal to Claude Code: when a field changes, the
value shows as `–` until claudeview is updated.

## Development

`make` lists every target.

```sh
make hooks    # once: scan every commit and its message for secrets, in this clone
make check    # lint, tests, vulnerability check, secret scan: what CI runs
```

The first run downloads the pinned linters into `tools/bin`, checksum verified
([`tools/README.md`](tools/README.md)). The layout of the code and its conventions are in
[`CLAUDE.md`](CLAUDE.md). The tool's only dependencies are Bubble Tea and Lip Gloss, for the terminal
interface.

## Security

claudeview reads data that holds your prompts and code. It never changes session data, makes no
network connection and writes no session content to disk. Besides `claude agents --json` it starts
a program only when you ask it to open a session in VS Code: `code` and the system's opener for the
Claude extension's link, which can resume the session in the VS Code window that has focus.
[`SECURITY.md`](SECURITY.md) has the full rules, how to report a vulnerability, and what
contributors must never commit (real session data).

## License

Licensed under the [Apache License, Version 2.0](LICENSE). See [NOTICE](NOTICE) for the copyright notice.
