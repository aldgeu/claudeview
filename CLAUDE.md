# CLAUDE.md — claudeview

A Go command-line tool: a terminal dashboard of the live Claude Code sessions on this machine.
What it does and how to build it: [`README.md`](README.md).

## This repository is public

Everything committed here is published, history included. A leak cannot be taken back.

- **Never commit real Claude session data**: no session files, excerpts or screenshots, no paths or
  project names taken from the machine you run on. Fixtures are written by hand, live in `testdata/` and
  use `/Users/example` as the home directory.
- **Never copy from a private repository**: no code, comments, names, URLs or documents. Write it
  new, for this project.
- **No secrets, no personal data**: no keys, tokens, email addresses, host names or user names, in
  code, tests, comments, commit messages or examples alike.
- `make secrets` (gitleaks, `.gitleaks.toml`) must pass before anything is committed.
- The security rules the tool itself is held to are in [`SECURITY.md`](SECURITY.md): read-only
  (another program only when the person asks for it), local, no copies of session content,
  terminal-safe output. Read it before touching code that reads or shows session data.
- What a panel shows and how the grid behaves is decided in [`docs/ux.md`](docs/ux.md). Read it
  before touching the view.

## Layout

```
cmd/claudeview/main.go   wiring only: flags, signals, exit code
internal/app/            composition root: builds the parts and owns their lifecycle
internal/<feature>/      one concern per folder, created when first needed, not before:
  livelist/              runs `claude agents --json`, the documented list of live sessions
  transcript/            reads transcripts incrementally into a summary (internal format: tolerant)
  catalog/               the current models' short names and context windows
  gitrepo/               a directory's repository and branch, from .git files
  termsafe/              strips terminal controls from untrusted text
  vscode/                brings a VS Code session's window to the front (`code`, then its link)
  dashboard/             the Bubble Tea view and the plain -list table
tools/                   the pinned developer tools (tools/README.md); never imported
```

- Dependency direction: `cmd` → `app` → features. A feature never imports another feature's
  internals. Interfaces are declared by the code that uses them.
- No grab-bag packages (`util`, `common`, `helpers`, `models`). No global mutable state and no
  `init()` with side effects: what a component needs is passed to its constructor.

## Working with the code

`make` lists the targets. `make check` (lint, tests with the race detector, govulncheck, secret
scan) must pass before a change is done; it installs the pinned linters on first use.

- **In Claude Code's sandbox** Go and the linter cannot write their caches in the home folder, and
  the sandbox is deliberately not widened to them: every other Go project on the machine trusts
  those. A SessionStart hook (`.claude/settings.json`) sets `GOCACHE` and `GOLANGCI_LINT_CACHE` to
  folders under `.gocache/` (ignored) for every command of a session. `make vuln` and `make tools`
  need the network and run outside the sandbox.
- **External modules are the user's decision.** Bubble Tea v2 and Lip Gloss v2 are the only ones. Before
  adding a module, say what it is needed for, what the alternative costs, and what it pulls in; then
  wait for a yes. An approved module is added to the allow-list in `.golangci.yml` in the same
  change.
- **Errors** are returned and wrapped with context (`fmt.Errorf("read session: %w", err)`), compared
  with `errors.Is` / `errors.As`, and reported once, in `main`.
- **Tests** use the standard library's `testing`, table-driven, beside the code. No assertion or
  mocking framework: fakes are small hand-written types. Every parser of session data gets a fuzz
  test.
- **Style**: gofumpt and goimports (`make fmt`); explicit names without abbreviations beyond Go's
  idioms (`ctx`, `err`, `ok`); a doc comment on every exported identifier.
- Every source file starts with the licence header, then a blank line:

  ```go
  // Copyright 2026-2027 ALDG Advisory B.V.
  // SPDX-License-Identifier: Apache-2.0
  ```
