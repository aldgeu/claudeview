#!/bin/sh
# Copyright 2026-2027 ALDG Advisory B.V.
# SPDX-License-Identifier: Apache-2.0

# Installs the pinned release binaries into tools/bin (`make tools`, and before every target that
# uses them). Each archive is checked against the SHA-256 committed in tools/checksums.txt before
# anything in it is unpacked. Silent when the pinned versions are installed. Upgrading:
# tools/README.md.
set -eu

GOLANGCI_LINT_VERSION=2.15.0
GITLEAKS_VERSION=8.30.1

here=$(cd "$(dirname "$0")" && pwd)
bin="$here/bin"

# A system without a release archive stops at "no checksum" below.
os=$(go env GOHOSTOS)
arch=$(go env GOHOSTARCH)

work=$(mktemp -d "${TMPDIR:-/tmp}/claudeview-tools.XXXXXX")
trap 'rm -rf "$work"' EXIT

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d ' ' -f 1
	else
		shasum -a 256 "$1" | cut -d ' ' -f 1
	fi
}

# fetch NAME VERSION URL MEMBER: download the archive at URL, verify it, and install its file
# MEMBER as tools/bin/NAME. Does nothing when that version is already installed.
fetch() {
	name=$1 version=$2 url=$3 member=$4
	archive=${url##*/}
	if [ -x "$bin/$name" ] && [ "$(cat "$bin/.$name.version" 2>/dev/null)" = "$version" ]; then
		return
	fi

	expected=$(awk -v archive="$archive" '$2 == archive { print $1 }' "$here/checksums.txt")
	if [ -z "$expected" ]; then
		echo "tools: no checksum for $archive in tools/checksums.txt" >&2
		exit 1
	fi
	curl --proto '=https' --tlsv1.2 --fail --silent --show-error --location \
		--output "$work/$archive" "$url"
	actual=$(sha256 "$work/$archive")
	if [ "$actual" != "$expected" ]; then
		echo "tools: $archive has SHA-256 $actual, want $expected: not installed" >&2
		exit 1
	fi

	mkdir -p "$bin" "$work/$name"
	tar -xzf "$work/$archive" -C "$work/$name" "$member"
	mv "$work/$name/$member" "$bin/$name"
	chmod 0755 "$bin/$name"
	echo "$version" >"$bin/.$name.version"
	echo "tools: installed $name $version"
}

lint="golangci-lint-$GOLANGCI_LINT_VERSION-$os-$arch"
fetch golangci-lint "$GOLANGCI_LINT_VERSION" \
	"https://github.com/golangci/golangci-lint/releases/download/v$GOLANGCI_LINT_VERSION/$lint.tar.gz" \
	"$lint/golangci-lint"

# gitleaks names the amd64 archives x64.
leaks_arch=$arch
[ "$arch" = amd64 ] && leaks_arch=x64
fetch gitleaks "$GITLEAKS_VERSION" \
	"https://github.com/gitleaks/gitleaks/releases/download/v$GITLEAKS_VERSION/gitleaks_${GITLEAKS_VERSION}_${os}_${leaks_arch}.tar.gz" \
	gitleaks
