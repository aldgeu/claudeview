# Copyright 2026-2027 ALDG Advisory B.V.
# SPDX-License-Identifier: Apache-2.0

# claudeview: `make` lists the targets. Written for the GNU Make 3.81 macOS ships.

NAME := claudeview
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# Build and test with the installed Go toolchain, never a downloaded one, and without a go.work.
export GOTOOLCHAIN := local
export GOWORK := off

# The pinned tools (tools/README.md).
LINT := tools/bin/golangci-lint
LEAKS := tools/bin/gitleaks --no-banner --redact

.DEFAULT_GOAL := help
.PHONY: help run build test cover lint fmt vuln secrets secrets-staged secrets-message check tools hooks clean

help: ## list the targets
	@awk -F ':.*## ' '/^[a-z-]+:.*## /{ printf "  %-8s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

run: ## run from source
	go run ./cmd/$(NAME)

build: ## build bin/claudeview: static, version stamped
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/$(NAME) ./cmd/$(NAME)

test: ## unit tests, with the race detector
	go test -race ./...

cover: ## unit tests with coverage; prints the total
	go test -race -coverprofile=cover.out ./...
	go tool cover -func=cover.out | tail -n 1

lint: tools ## golangci-lint: must report 0 issues
	$(LINT) run ./...

fmt: tools ## format (gofumpt, goimports)
	$(LINT) fmt ./...

vuln: ## govulncheck: reachable vulnerabilities (fetches the vulnerability database)
	go tool -modfile=tools/go.mod govulncheck ./...

# Three scans: the history, what is staged, and what is not staged. The last one includes new
# files: they are announced (intent to add, which stores none of their content) in a scratch copy
# of the index, so that the real index is left alone.
secrets: tools ## gitleaks: secrets and personal paths in the history and in everything not yet committed
	$(LEAKS) git
	@$(LEAKS) git --pre-commit --staged
	@index="$$(git rev-parse --git-path index)" && trap 'rm -f "$$index.scan"' EXIT && \
		cp "$$index" "$$index.scan" && export GIT_INDEX_FILE="$$index.scan" && \
		git add --intent-to-add --all && $(LEAKS) git --pre-commit

secrets-staged: tools # the pre-commit hook: staged changes only
	@$(LEAKS) git --pre-commit --staged

secrets-message: tools # the commit-msg hook: the commit message in the file $(MESSAGE)
	@$(LEAKS) stdin <"$(MESSAGE)"

check: lint test vuln secrets ## everything a change must pass

tools: ## install the pinned golangci-lint and gitleaks into tools/bin unless already there (downloads, checksum verified)
	@sh tools/install.sh

hooks: ## turn on the secret scan of every commit and its message for this clone (.githooks)
	git config core.hooksPath .githooks

clean: ## remove build output and coverage
	rm -rf bin cover.out
