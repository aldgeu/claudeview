# claudeview

Claude ... View: see all (agent) sessions currently running and click through to them in VSCode or Claude Desktop.

claudeview is a command-line tool that shows the active and recent Claude sessions on your machine
in a terminal dashboard, so you keep an overview of what is running where.

> **Status: scaffold.** The repository, build and checks are in place. The dashboard itself is not
> built yet: the command starts, says so and exits.

## Build and run

Needs the Go version named in [`go.mod`](go.mod) or newer, on macOS or Linux.

```sh
make build            # builds bin/claudeview
bin/claudeview        # run it
bin/claudeview -version
```

## Development

`make` lists every target.

```sh
make hooks    # once: scan every commit and its message for secrets, in this clone
make check    # lint, tests, vulnerability check, secret scan: what CI runs
```

The first run downloads the pinned linters into `tools/bin`, checksum verified
([`tools/README.md`](tools/README.md)). The layout of the code and its conventions are in
[`CLAUDE.md`](CLAUDE.md). The tool has no dependencies beyond the Go standard library.

## Security

claudeview reads data that holds your prompts and code. It is read-only, makes no network
connection and writes no session content to disk. [`SECURITY.md`](SECURITY.md) has the full rules,
how to report a vulnerability, and what contributors must never commit (real session data).

## License

Licensed under the [Apache License, Version 2.0](LICENSE). See [NOTICE](NOTICE) for the copyright notice.
