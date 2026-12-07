// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package gitrepo_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aldgeu/claudeview/internal/gitrepo"
)

// writeFile creates path with text, and the folders above it.
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	main := filepath.Join(root, "example-api")
	writeFile(t, filepath.Join(main, ".git", "HEAD"), "ref: refs/heads/feature/login\n")
	writeFile(t, filepath.Join(main, ".git", "worktrees", "fix", "HEAD"), "0123456789abcdef0123456789abcdef01234567\n")
	worktree := filepath.Join(root, "example-api-fix")
	writeFile(t, filepath.Join(worktree, ".git"), "gitdir: "+filepath.Join(main, ".git", "worktrees", "fix")+"\n")
	if err := os.MkdirAll(filepath.Join(main, "internal", "server"), 0o750); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "plain")
	if err := os.MkdirAll(outside, 0o750); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		directory string
		want      gitrepo.Repository
		wantFound bool
	}{
		{name: "repository root", directory: main, want: gitrepo.Repository{Name: "example-api", Branch: "feature/login"}, wantFound: true},
		{name: "folder inside", directory: filepath.Join(main, "internal", "server"), want: gitrepo.Repository{Name: "example-api", Branch: "feature/login"}, wantFound: true},
		{name: "worktree, detached", directory: worktree, want: gitrepo.Repository{Name: "example-api", Branch: "0123456"}, wantFound: true},
		{name: "relative path", directory: "example-api"},
		{name: "empty", directory: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, found := gitrepo.Find(test.directory)
			if got != test.want || found != test.wantFound {
				t.Errorf("Find(%q) = %+v, %v; want %+v, %v", test.directory, got, found, test.want, test.wantFound)
			}
		})
	}
	// A folder outside any repository may still sit inside one higher up on this machine, so only
	// check that it does not report the test repository.
	if got, _ := gitrepo.Find(outside); got.Name == "example-api" {
		t.Errorf("Find(%q) = %+v, want no test repository", outside, got)
	}
}
