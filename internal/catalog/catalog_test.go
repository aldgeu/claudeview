// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package catalog_test

import (
	"testing"

	"github.com/aldgeu/claudeview/internal/catalog"
)

func TestLookup(t *testing.T) {
	t.Parallel()
	tests := []struct {
		id         string
		wantName   string
		wantWindow int64
		wantKnown  bool
	}{
		{id: "claude-fable-5-2", wantName: "fable-5.2", wantWindow: 1_000_000, wantKnown: true},
		{id: "claude-opus-5-5[1m]", wantName: "opus-5.5", wantWindow: 1_000_000, wantKnown: true},
		{id: "claude-haiku-5-5-20261101", wantName: "haiku-5.5", wantWindow: 1_000_000, wantKnown: true},
		{id: "claude-opus-4-8", wantName: "opus-4-8"},
		{id: "claude-opus-5", wantName: "opus-5"},
		{id: "", wantName: ""},
	}
	for _, test := range tests {
		model, known := catalog.Lookup(test.id)
		if model.Name != test.wantName || model.ContextWindow != test.wantWindow || known != test.wantKnown {
			t.Errorf("Lookup(%q) = %+v, %v; want name %q, window %d, %v",
				test.id, model, known, test.wantName, test.wantWindow, test.wantKnown)
		}
	}
}
