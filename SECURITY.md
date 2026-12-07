# Security

## Reporting a vulnerability

Please report it privately, through
[GitHub's private vulnerability reporting](https://github.com/aldgeu/claudeview/security/advisories/new),
and not in a public issue or pull request. Say what you found, how to reproduce it and which
version or commit it concerns.

Only the latest release, and `main` until there is one, receives fixes.

## What claudeview is allowed to do

claudeview reads Claude session data on your machine. That data holds your prompts, your code, file
paths and any secret that passed through a session, so the tool is held to these rules. A change
that breaks one is a security bug:

- **Read-only.** It never changes, moves or deletes session data. It reads three things: the
  output of `claude agents --json` (the list of live sessions Claude Code documents for other
  programs), the transcripts under Claude Code's folder with the metadata files of their sub-agents, and the `.git` files of a session's
  working directory. Besides `claude agents --json`, it starts a program only when you ask for it,
  by double-clicking the panel of a session that runs in VS Code or pressing `o` with it selected:
  `code` with that session's working directory, then the system's link opener (`open` on macOS,
  `xdg-open` on Linux) with the Claude Code extension's link carrying that session's ID. Both are
  checked first (an absolute, clean path to an existing directory; a UUID) and passed without a
  shell. The link can resume the session in whichever VS Code window has focus.
- **Local.** It makes no network connection and sends no telemetry.
- **No copies.** It writes no session content to disk: no cache, no log, no crash report. What it
  reads stays in memory, and only the few facts a panel shows are kept; message text is never read
  into memory beyond the line being parsed.
- **Terminal-safe.** Text from a session is untrusted input. Control characters and escape
  sequences are removed before it is shown, so a session cannot rewrite your terminal.

## If you contribute

- **Never commit real session data**: no session files, no pasted excerpts, no screenshots of
  them. Test fixtures are written by hand, live in a `testdata` folder and use `/Users/example` as
  the home directory. `.gitignore` refuses `*.jsonl` anywhere else.
- Run `make hooks` once per clone. It turns on a pre-commit scan (gitleaks) that refuses a commit
  holding a key, a token or a home directory path with a real user name. CI runs the same scan
  over the whole history.
- A new dependency is a deliberate decision: it is added to the allow-list in `.golangci.yml` in
  the same change, and `make vuln` (govulncheck) must stay clean.
