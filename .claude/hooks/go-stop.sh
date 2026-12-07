#!/usr/bin/env bash
# Copyright 2026-2027 ALDG Advisory B.V.
# SPDX-License-Identifier: Apache-2.0

# Stop hook: before Claude ends its turn, check the Go module if it has uncommitted Go changes:
#   1. golangci-lint, as `make lint`
#   2. nilaway on the changed packages (possible nil panics)
#   3. go test -race -short ./... (failing tests only)
#   4. govulncheck, when go.mod or go.sum changed
# Silent on success, and when nothing changed since the last clean run. On failure: a short report
# on stderr and exit 2, which sends Claude back to fix it. That stops after MAX_BLOCKS attempts, or
# when the findings are the same as last time (a false positive Claude cannot fix, say): the
# report then goes to the user instead, and the same findings never block again.
set -uo pipefail

MAX_LINES=40      # total lines sent back to Claude
PER_TEST=12       # output lines kept per failing test
PER_NIL=4         # lines kept per nilaway finding (headline + nil flow)
MAX_BLOCKS=3

# What this session remembers between stops.
state="${TMPDIR:-/tmp}/claude-go-stop-$(jq -r '.session_id // "default"')"
counter="$state.count"          # how often the current findings blocked
last_findings="$state.hash"     # the findings of the previous stop
clean_tree="$state.clean"       # the working tree at the last clean run
scanned_deps="$state.vuln"      # go.mod and go.sum at the last clean govulncheck run

# shellcheck source=go-tools.sh
. "$(dirname "${BASH_SOURCE[0]}")/go-tools.sh"

# --- What changed? ------------------------------------------------------------
status="$(git status --porcelain --untracked-files=all -- '*.go' go.mod go.sum ':!tools' 2>/dev/null)"
[[ -n "$status" ]] || { rm -f "$counter" "$last_findings"; exit 0; }

# Every uncommitted file counts here, not only Go code: a test can read a fixture.
tree="$( { git diff HEAD; git ls-files --others --exclude-standard -z | xargs -0 shasum; } 2>/dev/null \
  | shasum -a 256 | cut -c1-16)"
[[ "$tree" == "$(cat "$clean_tree" 2>/dev/null)" ]] && exit 0

# Lines look like "A  go.mod" or " M internal/app/app.go": the name is the last word.
changed_packages="$(
  awk '{print $NF}' <<<"$status" | grep -E '\.go$' | xargs -n1 dirname 2>/dev/null | sort -u \
    | while read -r folder; do [[ -d "$folder" ]] && echo "./$folder"; done
)"

report=""

# --- 1. Lint --------------------------------------------------------------------
if find_tool golangci-lint; then
  report+="$(run_lint ./...)"$'\n'
else
  report+="golangci-lint is not installed: run \`make tools\`"$'\n'
fi

# --- 2. nilaway on the changed packages -----------------------------------------
if [[ -n "$changed_packages" ]] && find_tool nilaway; then
  # shellcheck disable=SC2086  # $changed_packages is a list of ./package paths
  nilaway_output="$("${tool_command[@]}" -include-pkgs="$(go list -m)" \
      -exclude-file-docstrings="Code generated" $changed_packages 2>&1)"
  nilaway_status=$?
  findings="$(awk -v per="$PER_NIL" '
      /\.go:[0-9]+:[0-9]+: / && !/^[[:space:]]/ { n=0 }          # new finding headline
      /\.go:[0-9]+/ || /^[[:space:]]+- / { if (n < per) print; n++ }
    ' <<<"$nilaway_output" | sed 's/^\(.*\): error: /\1: nilaway: /')"
  if [[ -n "$findings" ]]; then
    report+="$findings"$'\n'
  elif (( nilaway_status != 0 && nilaway_status != 3 )); then
    report+="nilaway could not run: $(head -n 2 <<<"$nilaway_output" | tr '\n' ' ')"$'\n'
  fi
fi

# --- 3. Tests: JSON events -> build errors + failing tests only -----------------
# No -count=1: the test cache replays the packages whose code, dependencies and files read are
# unchanged.
if ! tests_json="$(go test -race -short -json ./... 2>/dev/null)"; then
  report+="$(
    jq -rs --argjson per "$PER_TEST" '
      def noise: test("^\\s*(=== (RUN|PAUSE|CONT|NAME)|--- (PASS|SKIP|FAIL)|PASS$|FAIL\\s|ok\\s|coverage:)");
      . as $all
      | (map(select(.Action=="build-output") | .Output) | join("")) as $build
      | (map(select(.Action=="fail" and .Test)) | map({p:.Package, t:.Test})) as $failed
      | (map(select(.Action=="fail" and (.Test|not))) | map(.Package) | unique) as $failpkgs
      | $build
      + ( $failed | map(. as $f
            | "FAIL \($f.p) \($f.t)\n"
            + ( [ $all[] | select(.Action=="output" and .Package==$f.p and .Test==$f.t)
                  | .Output | select(noise|not) ] | .[0:$per] | join("") ) ) | join("") )
      + ( $failpkgs | map(. as $p
            | if ($failed | any(.p==$p)) then "" else
                "FAIL \($p) (package-level)\n"
                + ( [ $all[] | select(.Action=="output" and .Package==$p and (.Test|not))
                      | .Output | select(noise|not) ] | .[0:$per] | join("") )
              end ) | join("") )
    ' <<<"$tests_json" 2>/dev/null
  )"$'\n'
  # The go command itself failed (no JSON): keep its own output.
  [[ -z "$tests_json" ]] && report+="go test: $(go test -short ./... 2>&1 | grep -vE '^(ok|\?)\s' | head -n 10)"$'\n'
fi

# --- 4. govulncheck, when the dependencies changed ------------------------------
# "Changed" is against the last commit, so an uncommitted go.mod would run it at every stop: run
# it only when go.mod and go.sum differ from its last clean run in this session.
if grep -qE ' go\.(mod|sum)$' <<<"$status"; then
  deps="$(cat go.mod go.sum 2>/dev/null | shasum -a 256 | cut -c1-16)"
  if [[ "$deps" != "$(cat "$scanned_deps" 2>/dev/null)" ]] && find_tool govulncheck; then
    vulnerabilities="$("${tool_command[@]}" ./... 2>&1)"
    case $? in
      0) echo "$deps" >"$scanned_deps" ;;
      3) report+="govulncheck: reachable vulnerabilities:"$'\n'
         report+="$(grep -E 'Vulnerability #|Found in:|Fixed in:|^\s+#1: ' <<<"$vulnerabilities")"$'\n' ;;
    esac
  fi
fi

# --- Result -------------------------------------------------------------------
report="$(sed -e "s#$PWD/##g" <<<"$report" | awk 'NF && !/^# / && !seen[$0]++')"
if [[ -z "$report" ]]; then
  rm -f "$counter" "$last_findings"; echo "$tree" >"$clean_tree"
  exit 0
fi

# Findings are compared by the lines that name a file or a failing test. The output under them
# (a race report, a panic) carries addresses that differ from run to run.
named="$(grep -E '^(FAIL |[^[:space:]]+\.go:[0-9]+)' <<<"$report")"
findings_hash="$(shasum -a 256 <<<"${named:-$report}" | cut -c1-16)"
blocks="$(cat "$counter" 2>/dev/null || echo 0)"
body="$(first_lines "$MAX_LINES" <<<"$report")"

# Same findings as last time, or too many attempts: stop blocking and tell the user. On exit 0
# only a systemMessage reaches anyone. The hash is kept, so these findings do not block again.
if [[ "$findings_hash" == "$(cat "$last_findings" 2>/dev/null)" ]] || (( blocks >= MAX_BLOCKS )); then
  rm -f "$counter"; echo "$findings_hash" >"$last_findings"
  jq -n --arg message "go-stop: these checks still fail; Claude was not asked to fix them again:"$'\n'"$body" \
    '{systemMessage: $message}'
  exit 0
fi

echo $((blocks + 1)) >"$counter"; echo "$findings_hash" >"$last_findings"
{
  echo "go-stop: checks failed (attempt $((blocks + 1))/$MAX_BLOCKS). Fix real issues before finishing."
  echo "If a nilaway finding is a false positive, do not add pointless nil checks; say so instead."
  echo "$body"
} >&2
exit 2
