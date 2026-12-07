// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package transcript_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aldgeu/claudeview/internal/transcript"
)

func at(text string) time.Time {
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestFollowerReadsTheFixture(t *testing.T) {
	t.Parallel()
	summary, err := transcript.NewFollower(filepath.Join("testdata", "session.jsonl")).Update()
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"title", summary.Title, "Login endpoint"},
		{"model", summary.Model, "claude-fable-5-2"},
		{"branch", summary.Branch, "feature/login"},
		{"directory", summary.Directory, "/Users/example/code/example-api"},
		{"entrypoint", summary.Entrypoint, "cli"},
		{"permission mode", summary.PermissionMode, "plan"},
		// msg_01 counts once, with its latest usage; msg_02 is added to it.
		{"usage", summary.Usage, transcript.Usage{Input: 15, Output: 520, CacheRead: 200000, CacheWrite: 60000}},
		{"context", summary.ContextTokens, int64(240005)},
		{"auto-compacted at", summary.AutoCompactedAt, int64(367000)},
		{"last prompt", summary.LastPromptAt, at("2026-12-07T09:20:00Z")},
		{"last activity", summary.LastActivityAt, at("2026-12-07T09:20:30Z")},
		{"last response", summary.LastResponseAt, at("2026-12-07T09:20:30Z")},
		{"cache lifetime", summary.CacheLifetime, time.Hour},
		{"finished", summary.Finished, true},
		{"tokens in the last minute", summary.TokensSince(at("2026-12-07T09:19:30Z")), int64(240405)},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s: got %v, want %v", check.name, check.got, check.want)
		}
	}
}

func TestSummary(t *testing.T) {
	t.Parallel()
	const (
		toolUse  = `{"type":"assistant","timestamp":"2026-12-07T09:00:00Z","message":{"id":"a","model":"claude-opus-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","name":"Bash"}],"usage":{"input_tokens":1}}}`
		handBack = `{"type":"assistant","timestamp":"2026-12-07T09:00:00Z","message":{"id":"b","model":"claude-opus-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","name":"SubagentHandback"}],"usage":{"input_tokens":1}}}`
		result   = `{"type":"user","timestamp":"2026-12-07T09:00:01Z","message":{"content":[{"type":"tool_result"}]}}`
		answer   = `{"type":"assistant","timestamp":"2026-12-07T09:00:02Z","message":{"id":"c","model":"claude-opus-5-5","stop_reason":"end_turn","content":[{"type":"text","text":"done"}],"usage":{"output_tokens":1}}}`
	)
	tests := []struct {
		name         string
		lines        []string
		wantFinished bool
		wantModel    string
		wantLifetime time.Duration
	}{
		{name: "empty", lines: nil},
		{name: "working on a tool", lines: []string{toolUse, result}, wantModel: "claude-opus-5-5"},
		{name: "final answer", lines: []string{toolUse, result, answer}, wantFinished: true, wantModel: "claude-opus-5-5"},
		{name: "stop sequence is final", lines: []string{toolUse, result, strings.Replace(answer, "end_turn", "stop_sequence", 1)}, wantFinished: true, wantModel: "claude-opus-5-5"},
		{name: "handed back", lines: []string{toolUse, result, handBack, result}, wantFinished: true, wantModel: "claude-opus-5-5"},
		{name: "synthetic message is no response", lines: []string{toolUse, `{"type":"assistant","message":{"model":"<synthetic>","usage":{"input_tokens":5}}}`}, wantModel: "claude-opus-5-5"},
		{
			name:         "cache lifetime from the cache writes",
			lines:        []string{`{"type":"assistant","message":{"id":"d","model":"claude-haiku-5-5","usage":{"cache_creation":{"ephemeral_5m_input_tokens":9}}}}`},
			wantModel:    "claude-haiku-5-5",
			wantLifetime: 5 * time.Minute,
		},
		{name: "wrong types are ignored", lines: []string{`{"type":"assistant","message":{"model":7}}`, `[]`, `{"type":"user","message":{"content":{"x":1}}}`}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var accumulator transcript.Accumulator
			for _, line := range test.lines {
				accumulator.Add([]byte(line))
			}
			summary := accumulator.Summary()
			if summary.Finished != test.wantFinished || summary.Model != test.wantModel || summary.CacheLifetime != test.wantLifetime {
				t.Errorf("finished %v, model %q, lifetime %v; want %v, %q, %v",
					summary.Finished, summary.Model, summary.CacheLifetime, test.wantFinished, test.wantModel, test.wantLifetime)
			}
		})
	}
}

func TestFollowerReadsOnlyWhatWasAdded(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	line := func(id string, output int) string {
		return `{"type":"assistant","timestamp":"2026-12-07T09:00:00Z","message":{"id":"` + id +
			`","model":"claude-opus-5-5","usage":{"output_tokens":` + strconv.Itoa(output) + `}}}`
	}
	write := func(text string, flag int) {
		file, err := os.OpenFile(path, flag|os.O_WRONLY|os.O_CREATE, 0o600) //nolint:gosec // a file in the test's own temporary folder
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.WriteString(text); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	follower := transcript.NewFollower(path)
	steps := []struct {
		name       string
		text       string
		flag       int
		wantOutput int64
	}{
		{name: "first line", text: line("a", 1) + "\n", flag: os.O_TRUNC, wantOutput: 1},
		{name: "half a line is held back", text: line("b", 2)[:20], flag: os.O_APPEND, wantOutput: 1},
		{name: "the rest of it", text: line("b", 2)[20:] + "\n", flag: os.O_APPEND, wantOutput: 3},
		{name: "a rewritten file starts again", text: line("c", 4) + "\n", flag: os.O_TRUNC, wantOutput: 4},
	}
	for _, step := range steps {
		write(step.text, step.flag)
		summary, err := follower.Update()
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if summary.Usage.Output != step.wantOutput {
			t.Errorf("%s: output tokens %d, want %d", step.name, summary.Usage.Output, step.wantOutput)
		}
	}
}

func TestFollowerSkipsOverlongLines(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	long := `{"type":"ai-title","aiTitle":"` + strings.Repeat("x", 17<<20) + `"}`
	short := `{"type":"ai-title","aiTitle":"kept"}`
	if err := os.WriteFile(path, []byte(long+"\n"+short+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	summary, err := transcript.NewFollower(path).Update()
	if err != nil {
		t.Fatal(err)
	}
	if summary.Title != "kept" {
		t.Errorf("title %.20q, want the short line's", summary.Title)
	}
}

func TestFollowerReportsAMissingFile(t *testing.T) {
	t.Parallel()
	if _, err := transcript.NewFollower(filepath.Join(t.TempDir(), "gone.jsonl")).Update(); err == nil {
		t.Error("no error for a missing transcript")
	}
}

func FuzzAccumulator(f *testing.F) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "session.jsonl"))
	if err != nil {
		f.Fatal(err)
	}
	for line := range strings.SplitSeq(string(fixture), "\n") {
		f.Add([]byte(line))
	}
	f.Fuzz(func(t *testing.T, line []byte) {
		var accumulator transcript.Accumulator
		accumulator.Add(line)
		accumulator.Add(line) // the same message twice counts once
		summary := accumulator.Summary()
		usage := summary.Usage
		if usage.Input < 0 || usage.Output < 0 || usage.CacheRead < 0 || usage.CacheWrite < 0 {
			t.Fatalf("negative usage %+v from %q", usage, line)
		}
	})
}
