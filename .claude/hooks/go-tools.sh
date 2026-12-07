#!/usr/bin/env bash
# Copyright 2026-2027 ALDG Advisory B.V.
# SPDX-License-Identifier: Apache-2.0

# Sourced by the Go hooks, with a folder inside the checkout as its argument: what they share.
# Moves the hook to the root of that checkout (a git worktree is its own), which is the Go module
# the hooks check (the tools module is not theirs), with the Makefile's Go settings.

root="$(git -C "$1" rev-parse --show-toplevel 2>/dev/null)" || exit 0
cd "$root" && [[ -f go.mod ]] || exit 0
export GOWORK=off GOTOOLCHAIN=local   # as the Makefile: no go.work, never a downloaded toolchain

# find_tool NAME: sets tool_command to what runs the pinned developer tool NAME (tools/README.md):
# the binary in tools/bin, or else the one Go builds from the tools module. Fails when there is
# neither. Nothing unpinned, from PATH say, is ever used in their place.
find_tool() {
  local built
  if [[ -x "tools/bin/$1" ]]; then
    tool_command=("tools/bin/$1")
  elif built="$(go tool -modfile=tools/go.mod -n "$1" 2>/dev/null)" && [[ -x "$built" ]]; then
    tool_command=("$built")
  else
    return 1
  fi
}

# strip_root: removes the absolute path of the checkout from the lines on stdin. Compares text,
# not a pattern: a path may hold any character.
strip_root() {
  awk -v root="$PWD/" '{
    while ((at = index($0, root))) $0 = substr($0, 1, at - 1) substr($0, at + length(root))
    print
  }'
}

# run_lint ARGS...: golangci-lint run ARGS, reduced to one "file:line:col: message" line per issue
# with paths relative to the repository, plus a line when the linter itself failed (a broken
# config, a package that does not load), so that this is never read as "no issues". Call
# `find_tool golangci-lint` first.
run_lint() {
  local output status
  output="$("${tool_command[@]}" run --show-stats=false --output.text.print-issued-lines=false \
    --output.text.colors=false "$@" 2>&1)"
  status=$?
  strip_root <<<"$output" | sed 's#^\./##' | grep -E '^[^ #].*\.go:[0-9]+'
  # 0: no issues. 1: issues, listed above. 5: no Go files in the package.
  case $status in
    0|1|5) ;;
    *) echo "golangci-lint could not run (exit $status): $(head -n 3 <<<"$output" | tr '\n' ' ')" ;;
  esac
}

# first_lines MAX: the first MAX lines of stdin, then how many were left out.
first_lines() {
  awk -v max="$1" 'NR <= max; END { if (NR > max) printf "... %d more lines not shown\n", NR - max }'
}
