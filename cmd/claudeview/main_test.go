// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		arguments  []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "version", arguments: []string{"-version"}, wantStdout: "claudeview dev\n"},
		{name: "no arguments", wantStdout: "claudeview dev"},
		{name: "help", arguments: []string{"-h"}, wantStderr: "-version"},
		{name: "unknown flag", arguments: []string{"-nope"}, wantCode: 2, wantStderr: "-nope"},
		{name: "unexpected argument", arguments: []string{"extra"}, wantCode: 2, wantStderr: `claudeview: unexpected argument "extra"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(t.Context(), test.arguments, &stdout, &stderr)
			if code != test.wantCode {
				t.Errorf("exit code %d, want %d (stderr %q)", code, test.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), test.wantStdout) {
				t.Errorf("stdout %q, want it to contain %q", stdout.String(), test.wantStdout)
			}
			if !strings.Contains(stderr.String(), test.wantStderr) {
				t.Errorf("stderr %q, want it to contain %q", stderr.String(), test.wantStderr)
			}
			if test.wantStderr == "" && stderr.Len() > 0 {
				t.Errorf("stderr %q, want nothing", stderr.String())
			}
		})
	}
}
