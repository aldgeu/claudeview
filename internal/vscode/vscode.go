// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package vscode brings the VS Code window of a Claude Code session to the front: it runs `code`
// with the session's working directory, which focuses the window that has that folder open, then
// opens the Claude Code extension's link for the session, which switches the extension to it.
package vscode

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits on running a program: how long it may take, how long to wait for its output after it is
// stopped, and how much of its error output is kept for the message.
const (
	programTimeout = 10 * time.Second
	waitDelay      = time.Second
	maxErrorOutput = 1 << 10
)

// macOSCode is where the VS Code app keeps its `code` command, for when it is not on the PATH.
const macOSCode = "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code"

// Opener opens a session's VS Code window. Its zero value is not usable; build one with New.
type Opener struct {
	goos       string                                                               // the operating system, as runtime.GOOS names it
	lookPath   func(name string) (string, error)                                    // finds a program on the PATH
	fileExists func(path string) bool                                               // reports whether a file is there
	run        func(ctx context.Context, program string, arguments ...string) error // runs a program to its end
}

// New builds an Opener that runs the programs of this machine.
func New() Opener {
	return Opener{goos: runtime.GOOS, lookPath: exec.LookPath, fileExists: fileExists, run: runProgram}
}

// OpenWindow brings the VS Code window that has directory open to the front, and switches the
// Claude Code extension there to the session sessionID. Both come from session data and are checked
// before any program runs.
func (opener Opener) OpenWindow(ctx context.Context, directory, sessionID string) error {
	if err := validate(directory, sessionID); err != nil {
		return err
	}
	var linkOpenerName string
	switch opener.goos {
	case "darwin":
		linkOpenerName = "open"
	case "linux":
		linkOpenerName = "xdg-open"
	default:
		return fmt.Errorf("open VS Code: not supported on %s", opener.goos)
	}
	code, err := opener.findCode()
	if err != nil {
		return err
	}
	linkOpener, err := opener.lookPath(linkOpenerName)
	if err != nil {
		return fmt.Errorf("find %s: %w", linkOpenerName, err)
	}
	if err := opener.run(ctx, code, directory); err != nil {
		return fmt.Errorf("run code: %w", err)
	}
	if err := opener.run(ctx, linkOpener, sessionLink(sessionID)); err != nil {
		return fmt.Errorf("open the session's link: %w", err)
	}
	return nil
}

// findCode finds VS Code's `code` command: on the PATH, or on macOS inside the app.
func (opener Opener) findCode() (string, error) {
	path, err := opener.lookPath("code")
	if err == nil {
		return path, nil
	}
	if opener.goos == "darwin" && opener.fileExists(macOSCode) {
		return macOSCode, nil
	}
	return "", fmt.Errorf("find VS Code's code command: %w", err)
}

// sessionLink is the Claude Code extension's link that opens the session sessionID.
func sessionLink(sessionID string) string {
	link := url.URL{
		Scheme:   "vscode",
		Host:     "anthropic.claude-code",
		Path:     "/open",
		RawQuery: url.Values{"session": {sessionID}}.Encode(),
	}
	return link.String()
}

// validate checks the untrusted directory and session ID: the directory must be an absolute, clean
// path to a directory, without control characters, so that it can never be read as an option; the
// session ID must be a UUID in its canonical lowercase form.
func validate(directory, sessionID string) error {
	switch {
	case directory == "":
		return errors.New("no working directory")
	case !utf8.ValidString(directory) || strings.ContainsFunc(directory, unicode.IsControl):
		return errors.New("the working directory holds control characters")
	case !filepath.IsAbs(directory):
		return errors.New("the working directory is not an absolute path")
	case filepath.Clean(directory) != directory:
		return errors.New("the working directory is not a clean path")
	}
	info, err := os.Stat(directory)
	if err != nil {
		return fmt.Errorf("the working directory: %w", err)
	}
	if !info.IsDir() {
		return errors.New("the working directory is not a directory")
	}
	if !isUUID(sessionID) {
		return errors.New("the session ID is not a UUID")
	}
	return nil
}

// isUUID reports whether text is a UUID written as 8-4-4-4-12 lowercase hexadecimal digits.
func isUUID(text string) bool {
	if len(text) != 36 {
		return false
	}
	for index := range len(text) {
		character := text[index]
		switch index {
		case 8, 13, 18, 23:
			if character != '-' {
				return false
			}
		default:
			if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
				return false
			}
		}
	}
	return true
}

// fileExists reports whether path names something that can be looked at.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// runProgram runs program with arguments, without a shell, and waits for it. Its output is
// discarded; the start of its error output is kept for the error.
func runProgram(ctx context.Context, program string, arguments ...string) error {
	ctx, cancel := context.WithTimeout(ctx, programTimeout)
	defer cancel()
	errorOutput := cappedBuffer{limit: maxErrorOutput}
	process := exec.CommandContext(ctx, program, arguments...) //nolint:gosec // G204: program found by this package; argument is a validated absolute directory or a link built from a validated UUID
	process.Stderr = &errorOutput
	process.WaitDelay = waitDelay
	if err := process.Run(); err != nil {
		if message := strings.TrimSpace(string(errorOutput.data)); message != "" {
			return fmt.Errorf("%s: %w: %s", filepath.Base(program), err, message)
		}
		return fmt.Errorf("%s: %w", filepath.Base(program), err)
	}
	return nil
}

// cappedBuffer keeps the first limit bytes written to it and quietly drops the rest, so that a
// program that prints a lot neither fails nor fills memory.
type cappedBuffer struct {
	data  []byte
	limit int
}

// Write keeps what still fits and reports all of data as written.
func (buffer *cappedBuffer) Write(data []byte) (int, error) {
	if room := buffer.limit - len(buffer.data); room > 0 {
		buffer.data = append(buffer.data, data[:min(room, len(data))]...)
	}
	return len(data), nil
}
