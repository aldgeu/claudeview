# Tools

The developer and CI tools, pinned here so that everyone and CI run the same versions. None of
them is part of the claudeview binary: `tools/go.mod` is a module of its own, and the root `go.mod`
never requires a tool.

| Tool | Version pinned in | Used by |
|---|---|---|
| golangci-lint | `install.sh`, `checksums.txt` | `make lint`, `make fmt` |
| gitleaks | `install.sh`, `checksums.txt` | `make secrets`, the commit hooks |
| govulncheck | `go.mod`, `go.sum` | `make vuln` |
| nilaway | `go.mod`, `go.sum` (a commit: it has no releases) | the Claude Code stop hook (`.claude/hooks/go-stop.sh`) |

## Release binaries: golangci-lint and gitleaks

`make tools` runs `install.sh`, which downloads the official release archive for this system
(macOS or Linux, amd64 or arm64) into `tools/bin/` (not committed). An archive is unpacked only
when its SHA-256 equals the one committed in `checksums.txt`, so a release that is replaced after
we pinned it is refused. Every make target that uses one of them runs `install.sh` first, which
does nothing when the pinned versions are installed, so a changed pin is picked up without
anyone having to remember it.

golangci-lint is a binary and not a `tool` line because its own documentation advises against
building it inside another module.

To upgrade one:

1. Read the release notes.
2. Change its version in `install.sh`.
3. Replace its four lines in `checksums.txt` with the lines for the same archives from the
   checksums file published with the new release.
4. Run `make check`.

## Go tools: govulncheck and nilaway

Built from source at the versions in `tools/go.mod`, verified by `tools/go.sum`:

```sh
go tool -modfile=tools/go.mod govulncheck ./...                              # make vuln
go tool -modfile=tools/go.mod nilaway -include-pkgs="$(go list -m)" ./...    # possible nil panics
```

To add or upgrade one, from this folder: `go get -tool <package>@<version>`, then `go mod tidy`.
Dependabot proposes upgrades for this module.
