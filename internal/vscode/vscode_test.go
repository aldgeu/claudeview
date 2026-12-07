// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package vscode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sessionID = "11111111-1111-4111-8111-111111111111"

func TestValidate(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	file := filepath.Join(directory, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		directory string
		sessionID string
		wantError bool
	}{
		{name: "good", directory: directory, sessionID: sessionID},
		{name: "empty directory", directory: "", sessionID: sessionID, wantError: true},
		{name: "relative", directory: "example-api", sessionID: sessionID, wantError: true},
		{name: "option", directory: "--new-window", sessionID: sessionID, wantError: true},
		{name: "parent", directory: directory + "/../" + filepath.Base(directory), sessionID: sessionID, wantError: true},
		{name: "trailing slash", directory: directory + "/", sessionID: sessionID, wantError: true},
		{name: "double slash", directory: filepath.Dir(directory) + "//" + filepath.Base(directory), sessionID: sessionID, wantError: true},
		{name: "missing", directory: filepath.Join(directory, "missing"), sessionID: sessionID, wantError: true},
		{name: "a file", directory: file, sessionID: sessionID, wantError: true},
		{name: "NUL", directory: directory + "\x00", sessionID: sessionID, wantError: true},
		{name: "escape", directory: directory + "\x1b[2J", sessionID: sessionID, wantError: true},
		{name: "newline", directory: directory + "\n", sessionID: sessionID, wantError: true},
		{name: "invalid UTF-8", directory: directory + "\xff", sessionID: sessionID, wantError: true},
		{name: "empty ID", directory: directory, sessionID: "", wantError: true},
		{name: "uppercase ID", directory: directory, sessionID: strings.ToUpper("aaaaaaaa-1111-4111-8111-111111111111"), wantError: true},
		{name: "braced ID", directory: directory, sessionID: "{" + sessionID + "}", wantError: true},
		{name: "ID without dashes", directory: directory, sessionID: strings.ReplaceAll(sessionID, "-", ""), wantError: true},
		{name: "ID with a query", directory: directory, sessionID: "11111111-1111-4111-8111-11111111&x=1", wantError: true},
		{name: "ID with a non-hex digit", directory: directory, sessionID: "g1111111-1111-4111-8111-111111111111", wantError: true},
		{name: "ID too long", directory: directory, sessionID: sessionID + "1", wantError: true},
	}
	for _, test := range tests {
		err := validate(test.directory, test.sessionID)
		if (err != nil) != test.wantError {
			t.Errorf("%s: error %v, want error %v", test.name, err, test.wantError)
		}
	}
}

// call is one program a test opener was asked to run.
type call struct {
	program   string
	arguments []string
}

// fakeOpener builds an Opener that runs nothing: it records the calls, and fails the program
// named failing.
func fakeOpener(goos string, onPath map[string]string, installed bool, failing string, calls *[]call) Opener {
	return Opener{
		goos: goos,
		lookPath: func(name string) (string, error) {
			if path, ok := onPath[name]; ok {
				return path, nil
			}
			return "", errors.New("not found")
		},
		fileExists: func(path string) bool { return installed && path == macOSCode },
		run: func(_ context.Context, program string, arguments ...string) error {
			*calls = append(*calls, call{program: program, arguments: arguments})
			if program == failing {
				return errors.New("exit status 1")
			}
			return nil
		},
	}
}

func TestOpenWindow(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	link := "vscode://anthropic.claude-code/open?session=" + sessionID
	both := map[string]string{"code": "/usr/local/bin/code", "open": "/usr/bin/open", "xdg-open": "/usr/bin/xdg-open"}
	tests := []struct {
		name      string
		goos      string
		onPath    map[string]string
		installed bool
		failing   string
		want      []call
		wantError bool
	}{
		{
			name: "macOS", goos: "darwin", onPath: both,
			want: []call{{"/usr/local/bin/code", []string{directory}}, {"/usr/bin/open", []string{link}}},
		},
		{
			name: "Linux", goos: "linux", onPath: both,
			want: []call{{"/usr/local/bin/code", []string{directory}}, {"/usr/bin/xdg-open", []string{link}}},
		},
		{
			name: "macOS, code only in the app", goos: "darwin", onPath: map[string]string{"open": "/usr/bin/open"}, installed: true,
			want: []call{{macOSCode, []string{directory}}, {"/usr/bin/open", []string{link}}},
		},
		{
			name: "Linux has no app to fall back on", goos: "linux", onPath: map[string]string{"xdg-open": "/usr/bin/xdg-open"}, installed: true,
			wantError: true,
		},
		{
			name: "no code", goos: "darwin", onPath: map[string]string{"open": "/usr/bin/open"}, wantError: true,
		},
		{
			name: "code fails: no link", goos: "darwin", onPath: both, failing: "/usr/local/bin/code",
			want: []call{{"/usr/local/bin/code", []string{directory}}}, wantError: true,
		},
		{
			name: "the link fails", goos: "linux", onPath: both, failing: "/usr/bin/xdg-open",
			want: []call{{"/usr/local/bin/code", []string{directory}}, {"/usr/bin/xdg-open", []string{link}}}, wantError: true,
		},
		{
			name: "other system", goos: "windows", onPath: both, wantError: true,
		},
	}
	for _, test := range tests {
		var calls []call
		opener := fakeOpener(test.goos, test.onPath, test.installed, test.failing, &calls)
		err := opener.OpenWindow(t.Context(), directory, sessionID)
		if (err != nil) != test.wantError {
			t.Errorf("%s: error %v, want error %v", test.name, err, test.wantError)
		}
		if !slices.EqualFunc(calls, test.want, func(a, b call) bool {
			return a.program == b.program && slices.Equal(a.arguments, b.arguments)
		}) {
			t.Errorf("%s: ran %v, want %v", test.name, calls, test.want)
		}
	}
}

func TestOpenWindowValidatesFirst(t *testing.T) {
	t.Parallel()
	var calls []call
	opener := fakeOpener("darwin", map[string]string{"code": "/usr/local/bin/code", "open": "/usr/bin/open"}, false, "", &calls)
	for _, directory := range []string{"relative", "/Users/example/missing-folder", t.TempDir() + "/."} {
		if err := opener.OpenWindow(t.Context(), directory, sessionID); err == nil {
			t.Errorf("%q: no error", directory)
		}
	}
	if err := opener.OpenWindow(t.Context(), t.TempDir(), "not-a-session"); err == nil {
		t.Error("a bad session ID: no error")
	}
	if len(calls) != 0 {
		t.Errorf("ran %v for invalid input", calls)
	}
}

func TestCappedBuffer(t *testing.T) {
	t.Parallel()
	buffer := cappedBuffer{limit: 5}
	for _, text := range []string{"abc", "defg", "hij"} {
		if written, err := buffer.Write([]byte(text)); written != len(text) || err != nil {
			t.Errorf("Write(%q) = %d, %v", text, written, err)
		}
	}
	if got := string(buffer.data); got != "abcde" {
		t.Errorf("kept %q, want abcde", got)
	}
}

func FuzzValidate(f *testing.F) {
	directory := f.TempDir()
	f.Add(directory, sessionID)
	f.Add("relative/path", "")
	f.Add("/a/../b", "11111111-1111-4111-8111-11111111111G")
	f.Add("/\x00", "{11111111-1111-4111-8111-111111111111}")
	f.Fuzz(func(t *testing.T, directory, sessionID string) {
		if validate(directory, sessionID) == nil {
			if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || !isUUID(sessionID) {
				t.Errorf("accepted %q, %q", directory, sessionID)
			}
		}
	})
}
