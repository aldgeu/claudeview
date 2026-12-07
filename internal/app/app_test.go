// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package app_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/aldgeu/claudeview/internal/app"
)

func TestRunNamesTheVersion(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	if err := app.New("1.2.3").Run(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	if want := "claudeview 1.2.3: the dashboard is not built yet\n"; output.String() != want {
		t.Errorf("output %q, want %q", output.String(), want)
	}
}

func TestRunReturnsTheWriteError(t *testing.T) {
	t.Parallel()
	errClosed := errors.New("closed")
	err := app.New("dev").Run(t.Context(), failingWriter{err: errClosed})
	if !errors.Is(err, errClosed) {
		t.Errorf("error %v, want it to wrap %v", err, errClosed)
	}
}

// failingWriter refuses every write.
type failingWriter struct{ err error }

func (writer failingWriter) Write([]byte) (int, error) { return 0, writer.err }
