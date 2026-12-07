// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package gitrepo finds the git repository a directory belongs to, by reading its files: it never
// runs git.
package gitrepo

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Repository is a git repository as seen from a directory inside it.
type Repository struct {
	Name   string // the name of the repository's folder; for a worktree, the main repository's
	Branch string // the checked-out branch, or the short commit ID when none is
}

// maxFile bounds what is read from .git and HEAD files, which are a line long.
const maxFile = 4 << 10

// Find walks up from directory to the nearest folder holding .git. It reports false when there is
// none, or when it cannot be read.
func Find(directory string) (Repository, bool) {
	if directory == "" || !filepath.IsAbs(directory) {
		return Repository{}, false
	}
	for current := filepath.Clean(directory); ; {
		dotGit := filepath.Join(current, ".git")
		if info, err := os.Lstat(dotGit); err == nil {
			return read(current, dotGit, info)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return Repository{}, false
		}
		current = parent
	}
}

// read describes the repository whose working tree is at root.
func read(root, dotGit string, info os.FileInfo) (Repository, bool) {
	repository := Repository{Name: filepath.Base(root)}
	gitDirectory := dotGit
	if !info.IsDir() { // a worktree or submodule: .git names the real git directory
		target, ok := readLine(dotGit)
		path, found := strings.CutPrefix(target, "gitdir: ")
		if !ok || !found {
			return Repository{}, false
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		gitDirectory = filepath.Clean(path)
		separator := string(filepath.Separator)
		if main, _, isWorktree := strings.Cut(gitDirectory, separator+".git"+separator+"worktrees"+separator); isWorktree {
			repository.Name = filepath.Base(main)
		}
	}
	head, ok := readLine(filepath.Join(gitDirectory, "HEAD"))
	if !ok {
		return repository, true
	}
	if branch, isBranch := strings.CutPrefix(head, "ref: refs/heads/"); isBranch {
		repository.Branch = branch
	} else if len(head) >= 7 && !strings.HasPrefix(head, "ref:") {
		repository.Branch = head[:7]
	}
	return repository, true
}

// readLine returns the first line of a small file.
func readLine(path string) (string, bool) {
	file, err := os.Open(path) //nolint:gosec // reads git's own files below a session's working directory
	if err != nil {
		return "", false
	}
	defer func() { _ = file.Close() }() // read-only: closing cannot lose data
	data, err := io.ReadAll(io.LimitReader(file, maxFile))
	if err != nil {
		return "", false
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.TrimSpace(line), true
}
