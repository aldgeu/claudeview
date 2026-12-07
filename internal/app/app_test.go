// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aldgeu/claudeview/internal/dashboard"
	"github.com/aldgeu/claudeview/internal/livelist"
	"github.com/aldgeu/claudeview/internal/transcript"
)

// fakeLister returns fixed sessions, or an error.
type fakeLister struct {
	sessions []livelist.Session
	err      error
}

func (lister fakeLister) List(context.Context) ([]livelist.Session, error) {
	return lister.sessions, lister.err
}

func at(text string) time.Time {
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		panic(err)
	}
	return parsed
}

// The fixture's clock, and a start before every fixture file was written.
var (
	now     = at("2026-12-07T09:25:00Z")
	started = at("2026-12-01T08:00:00Z")
)

func fixtureLister() fakeLister {
	return fakeLister{sessions: []livelist.Session{
		{ID: "11111111-1111-4111-8111-111111111111", Kind: "interactive", Name: "login-flow", Directory: "/Users/example/code/example-api", StartedAt: started, Status: "waiting", WaitingFor: "permission prompt"},
		{ID: "22222222-2222-4222-8222-222222222222", Kind: "interactive", Name: "docs", Directory: "/Users/example/code/example-api", StartedAt: started.Add(time.Hour), Status: "busy"},
		{ID: "33333333-3333-4333-8333-333333333333", Kind: "interactive", Directory: "/Users/example/code/example-web", StartedAt: started.Add(2 * time.Hour), Status: "idle"},
		{ID: "../../escape", Directory: "/Users/example/code/odd", Status: "strange"},
	}}
}

func fixtureApp(lister Lister) *App {
	return New(Config{
		Version:         "test",
		ClaudeDirectory: filepath.Join("testdata", "claude"),
		Lister:          lister,
		Now:             func() time.Time { return now },
	})
}

func TestCollect(t *testing.T) {
	t.Parallel()
	sessions, err := fixtureApp(fixtureLister()).collector.Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 4 {
		t.Fatalf("%d sessions, want 4", len(sessions))
	}
	login, docs, web, odd := sessions[0], sessions[1], sessions[2], sessions[3]

	checks := []struct {
		name      string
		got, want any
	}{
		{"login state", login.State, dashboard.StateNeedsYou},
		{"login reason", login.Reason, "permission"},
		{"login since: its latest entry", login.Since, at("2026-12-07T09:21:00Z")},
		{"login branch, from the transcript", login.Branch, "feature/login"},
		{"login title", login.Title, "Login endpoint"},
		{"login model", login.Model, "fable-5.2"},
		{"login window", login.ContextWindow, int64(1_000_000)},
		{"login context", login.ContextTokens, int64(240_010)},
		{"login plan mode", login.PlanMode(), true},
		{"login tokens, sub-agents included", login.Tokens.Total(), int64(241_000 + 1_100 + 2_900)},
		{"login rate: the last five minutes, over five", login.TokensPerMinute, int64((241_000 + 1_100) / 5)},
		{"login cache lifetime", login.CacheLifetime, time.Hour},
		{"login cache renewed", login.CacheRenewedAt, at("2026-12-07T09:21:00Z")},
		{"login sub-agents", len(login.Subagents), 2},
		{"login running sub-agents", login.RunningSubagents(), 1},
		{"login last message, a sub-agent's", login.LastMessageAt, at("2026-12-07T09:23:00Z")},
		{"docs state", docs.State, dashboard.StateWorking},
		{"docs since: its prompt", docs.Since, at("2026-12-07T09:24:00Z")},
		{"docs model, not in the catalogue", docs.Model, "opus-4-8"},
		{"docs window unknown", docs.ContextWindow, int64(0)},
		{"docs cache lifetime from the cache writes", docs.CacheLifetime, 5 * time.Minute},
		{"web has no transcript", web.HasTranscript, false},
		{"web idle since it started", web.Since, started.Add(2 * time.Hour)},
		{"odd state", odd.State, dashboard.StateUnknown},
		{"odd ID is not used as a path", odd.HasTranscript, false},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s: got %v, want %v", check.name, check.got, check.want)
		}
	}
	wantFirst := dashboard.Subagent{Type: "Explore", Description: "Find the handlers", Model: "haiku-5.5", Running: true, Background: true, Depth: 1, LastMessageAt: at("2026-12-07T09:23:00Z")}
	if subagent := login.Subagents[0]; subagent != wantFirst {
		t.Errorf("first sub-agent %+v, want %+v", subagent, wantFirst)
	}
}

func TestCollectForgetsEndedSessions(t *testing.T) {
	t.Parallel()
	lister := &changingLister{sessions: fixtureLister().sessions}
	application := fixtureApp(lister)
	if _, err := application.collector.Collect(t.Context()); err != nil {
		t.Fatal(err)
	}
	lister.sessions = lister.sessions[2:]
	if _, err := application.collector.Collect(t.Context()); err != nil {
		t.Fatal(err)
	}
	if followed := len(application.collector.followers); followed != 0 {
		t.Errorf("%d transcripts still followed, want 0", followed)
	}
}

// changingLister returns whatever sessions the test last gave it.
type changingLister struct{ sessions []livelist.Session }

func (lister *changingLister) List(context.Context) ([]livelist.Session, error) {
	return lister.sessions, nil
}

func TestList(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	if err := fixtureApp(fixtureLister()).List(t.Context(), &output); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{"STATE", "needs you: permission", "example-api", "feature/login", "fable-5.2", "plan", "24%", "245k", "1 running/1 done", "working", "example-web"} {
		if !strings.Contains(text, want) {
			t.Errorf("list does not hold %q:\n%s", want, text)
		}
	}
	if strings.ContainsRune(text, '\x1b') {
		t.Errorf("list holds an escape character:\n%q", text)
	}
}

func TestListReportsTheListError(t *testing.T) {
	t.Parallel()
	errMissing := errors.New("claude: not found")
	err := fixtureApp(fakeLister{err: errMissing}).List(t.Context(), &bytes.Buffer{})
	if !errors.Is(err, errMissing) {
		t.Errorf("error %v, want it to wrap %v", err, errMissing)
	}
}

func TestClaudeDirectory(t *testing.T) {
	t.Parallel()
	directory, err := ClaudeDirectory(func(name string) string {
		if name == "CLAUDE_CONFIG_DIR" {
			return "/Users/example/claude-config"
		}
		return ""
	})
	if err != nil || directory != "/Users/example/claude-config" {
		t.Errorf("ClaudeDirectory = %q, %v; want the configured folder", directory, err)
	}
	directory, err = ClaudeDirectory(func(string) string { return "" })
	if err != nil || filepath.Base(directory) != ".claude" {
		t.Errorf("ClaudeDirectory = %q, %v; want .claude in the home folder", directory, err)
	}
}

func TestRunning(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	after, before := started.Add(time.Minute), started.Add(-time.Minute)
	tests := []struct {
		name     string
		finished string
		final    bool // the transcript ends with a final response
		written  time.Time
		want     bool
	}{
		{name: "metadata says running", finished: "null", final: true, written: after, want: true},
		{name: "metadata says done", finished: "true", written: after, want: false},
		{name: "older metadata: transcript not final", written: after, want: true},
		{name: "older metadata: transcript final", final: true, written: after, want: false},
		{name: "from before the session started", finished: "null", written: before, want: false},
		{name: "unexpected value: transcript decides", finished: `"yes"`, final: true, written: after, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			meta := subagentMeta{}
			if test.finished != "" {
				meta.Finished = json.RawMessage(test.finished)
			}
			if got := running(meta, transcript.Summary{Finished: test.final}, test.written, started); got != test.want {
				t.Errorf("running %v, want %v", got, test.want)
			}
		})
	}
}

func TestSubagentFinishIsSeen(t *testing.T) {
	t.Parallel()
	const id = "33333333-3333-4333-8333-333333333333"
	claude := t.TempDir()
	folder := filepath.Join(claude, "projects", "-Users-example-code-example-api")
	subagents := filepath.Join(folder, id, "subagents")
	if err := os.MkdirAll(subagents, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string, modified time.Time) {
		if err := os.WriteFile(path, []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	write(filepath.Join(folder, id+".jsonl"), `{"type":"ai-title","aiTitle":"t"}`, now)
	write(filepath.Join(subagents, "agent-b1.jsonl"), `{"type":"ai-title","aiTitle":"s"}`, now)
	meta := filepath.Join(subagents, "agent-b1.meta.json")
	write(meta, `{"agentType":"Explore","finished":null}`, now)

	collector := newCollector(fakeLister{sessions: []livelist.Session{
		{ID: id, Directory: "/Users/example/code/example-api", Status: "busy", StartedAt: now.Add(-time.Hour)},
	}}, claude, func() time.Time { return now })
	for _, step := range []struct {
		name string
		want int
	}{{"while it runs", 1}, {"once it is done", 0}} {
		sessions, err := collector.Collect(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(sessions) != 1 {
			t.Fatalf("%s: %d sessions, want 1", step.name, len(sessions))
		}
		if got := sessions[0].RunningSubagents(); got != step.want {
			t.Errorf("%s: %d running, want %d", step.name, got, step.want)
		}
		write(meta, `{"agentType":"Explore","finished":true}`, now.Add(time.Second))
	}
}

// fakeOpener opens nothing.
type fakeOpener struct{}

func (fakeOpener) OpenWindow(context.Context, string, string) error { return nil }

func TestOpener(t *testing.T) {
	t.Parallel()
	if _, ok := New(Config{Opener: fakeOpener{}}).config.Opener.(fakeOpener); !ok {
		t.Error("the opener given is not the one used")
	}
	if New(Config{}).config.Opener == nil {
		t.Error("no opener by default")
	}
}
