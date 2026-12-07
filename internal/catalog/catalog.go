// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package catalog knows the current Claude models: their short names and context windows.
package catalog

import "strings"

// Model is a Claude model the dashboard knows.
type Model struct {
	ID            string // the model ID, such as "claude-opus-5-5"
	Name          string // a short name for display, such as "opus-5.5"
	ContextWindow int64  // in tokens
}

const oneMillion = 1_000_000

// models are the current Claude models. Only the latest of each line is listed: an older model
// is shown by its ID, without a context window.
func models() []Model {
	return []Model{
		{ID: "claude-fable-5-2", Name: "fable-5.2", ContextWindow: oneMillion},
		{ID: "claude-mythos-5-2", Name: "mythos-5.2", ContextWindow: oneMillion},
		{ID: "claude-opus-5-5", Name: "opus-5.5", ContextWindow: oneMillion},
		{ID: "claude-sonnet-5-5", Name: "sonnet-5.5", ContextWindow: oneMillion},
		{ID: "claude-haiku-5-5", Name: "haiku-5.5", ContextWindow: oneMillion},
	}
}

// Lookup finds the model named by id. An ID may carry a date or a bracketed variant, such as
// "claude-opus-5-5-20261101" or "claude-opus-5-5[1m]". For an unknown model, Lookup returns a
// Model with a short name and no context window, and false.
func Lookup(id string) (Model, bool) {
	base, _, _ := strings.Cut(id, "[")
	for _, model := range models() {
		if base == model.ID || strings.HasPrefix(base, model.ID+"-") {
			return model, true
		}
	}
	return Model{ID: id, Name: strings.TrimPrefix(id, "claude-")}, false
}
