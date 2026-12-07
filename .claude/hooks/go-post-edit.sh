#!/usr/bin/env bash
# Copyright 2026-2027 ALDG Advisory B.V.
# SPDX-License-Identifier: Apache-2.0

# PostToolUse hook (Edit|MultiEdit|Write): format the edited .go file, then run the fast linters
# on its package (the Stop hook runs all of them). Silent on success. On problems, prints a short
# "file:line:col: message" list to stderr and exits 2 so Claude fixes it.
set -uo pipefail

MAX_LINES=25

file="$(jq -r '.tool_input.file_path // empty')"
[[ "$file" == *.go && -f "$file" ]] || exit 0
folder="$(dirname "$file")"

# shellcheck source=go-tools.sh
. "$(dirname "${BASH_SOURCE[0]}")/go-tools.sh" "$folder"

# The file's path within its checkout, as git sees it: the path Claude used may reach the folder
# through a symlink. Only code of the module: no fixtures, not the tools module.
file="$(git -C "$folder" rev-parse --show-prefix)$(basename "$file")"
case "$file" in tools/*|.gocache/*|testdata/*|*/testdata/*) exit 0 ;; esac
head -n 5 "$file" | grep -qE '^// Code generated .* DO NOT EDIT\.$' && exit 0

# 1. Format in place with the configured formatters (gofumpt, goimports). Never blocks: a syntax
#    error surfaces in the lint below. Without golangci-lint only gofmt, which ships with Go; the
#    Stop hook reports that the linter is missing.
if ! find_tool golangci-lint; then
  gofmt -w "$file" >/dev/null 2>&1
  exit 0
fi
"${tool_command[@]}" fmt "$file" >/dev/null 2>&1

# 2. The fast linters on the file's package.
package="./$(dirname "$file")"
issues="$(run_lint --fast-only "$package")"
[[ -z "$issues" ]] && exit 0

{
  echo "go-post-edit: issues in $package. Fix them, then continue:"
  first_lines "$MAX_LINES" <<<"$issues"
} >&2
exit 2
