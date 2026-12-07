#!/usr/bin/env bash
# Copyright 2026-2027 ALDG Advisory B.V.
# SPDX-License-Identifier: Apache-2.0

# Sourced by the Go hooks: what they share. Moves the hook to the repository root, which is the Go
# module the hooks check (the tools module is not theirs), with the Makefile's Go settings.

root="$(git -C "${CLAUDE_PROJECT_DIR:?}" rev-parse --show-toplevel 2>/dev/null)" || exit 0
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

# run_lint ARGS...: golangci-lint run ARGS, reduced to one "file:line:col: message" line per issue
# with paths relative to the repository. Call `find_tool golangci-lint` first.
run_lint() {
  "${tool_command[@]}" run --show-stats=false --output.text.print-issued-lines=false \
    --output.text.colors=false "$@" 2>&1 \
    | sed -e "s#^$PWD/##" -e 's#^\./##' | grep -E '^[^ #].*\.go:[0-9]+'
}

# first_lines MAX: the first MAX lines of stdin, then how many were left out.
first_lines() {
  awk -v max="$1" 'NR <= max; END { if (NR > max) printf "... %d more lines not shown\n", NR - max }'
}
