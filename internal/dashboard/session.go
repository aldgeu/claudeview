// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package dashboard shows Claude sessions: as a live grid of panels in the terminal, or as a plain
// table. What it shows and why is decided in docs/ux.md.
package dashboard

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/aldgeu/claudeview/internal/termsafe"
)

// State is what a session is doing, as far as it concerns the person watching.
type State int

// The states, from the one that least needs a person to the one that most does.
const (
	StateUnknown  State = iota // the session list gave a status the dashboard does not know
	StateEnded                 // a background session that finished, failed or was stopped
	StateWorking               // running a turn
	StateYourTurn              // finished its turn; waiting for the next prompt
	StateNeedsYou              // stopped in the middle of work, waiting for a person
)

// Tokens counts the tokens a session processed.
type Tokens struct {
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Total is every token processed.
func (tokens Tokens) Total() int64 {
	return tokens.Input + tokens.Output + tokens.CacheRead + tokens.CacheWrite
}

// Subagent is a sub-agent a session's main conversation started. It is not a session of its own:
// the session list names only main conversations.
type Subagent struct {
	Type          string // such as "Explore" or "general-purpose"
	Description   string // the task it was given, in a few words
	Model         string // short model name
	Running       bool
	Background    bool      // started in the background: the main conversation went on without waiting
	Depth         int       // 1 for a sub-agent of the main conversation, 2 for one of a sub-agent, and so on
	LastMessageAt time.Time // its transcript's latest entry
}

// Session is everything the dashboard shows about one session. A zero value means unknown: the
// dashboard shows it as such and never guesses. Text fields may hold untrusted session data; the
// dashboard makes them terminal-safe before showing them.
type Session struct {
	ID         string
	Name       string // the session's name
	Title      string // the title Claude Code generated for the session
	Directory  string // the working directory
	Repository string // the git repository's name
	Branch     string
	Entrypoint string // where the session runs, such as "cli" or "claude-vscode"

	State     State
	Reason    string    // what a session that needs a person waits for, such as "permission"
	Since     time.Time // when the current state began
	StartedAt time.Time
	// LastMessageAt is the latest entry in the transcripts of the session and its sub-agents.
	LastMessageAt time.Time

	Model          string // short model name
	ModelID        string
	PermissionMode string // such as "default" or "plan"

	HasTranscript   bool  // the session's transcript was read: tokens and context are known
	ContextTokens   int64 // the context of the latest response
	ContextWindow   int64 // the model's context window; 0 when the model is not known
	AutoCompactedAt int64 // the context size of the latest automatic compaction; 0 when none

	Tokens          Tokens // the session and its sub-agents, from the start
	TokensPerMinute int64  // over the last few minutes

	CacheLifetime  time.Duration // the prompt cache lifetime the latest response asked for
	CacheRenewedAt time.Time     // the latest response, which renewed the cache

	Subagents []Subagent

	// altered is set by safe when making the ID or the directory terminal-safe changed them: they
	// then no longer name the session's own, and no program is given them.
	altered bool
}

// PlanMode reports whether the session is in plan mode.
func (session Session) PlanMode() bool { return session.PermissionMode == "plan" }

// RunningSubagents counts the sub-agents still at work.
func (session Session) RunningSubagents() int {
	running := 0
	for _, subagent := range session.Subagents {
		if subagent.Running {
			running++
		}
	}
	return running
}

// Dormant reports whether the session has gone still: nothing was written to it for longer than
// dormantAfter, or its prompt cache has expired.
func (session Session) Dormant(now time.Time) bool {
	if still := session.stillSince(); !still.IsZero() && now.Sub(still) > dormantAfter {
		return true
	}
	return session.CacheLifetime > 0 && !session.CacheRenewedAt.IsZero() && !now.Before(session.CacheRenewedAt.Add(session.CacheLifetime))
}

// stillSince is when the session last showed a sign of life: its latest message, or, for a session
// that has no transcript yet because it was never prompted, its start.
func (session Session) stillSince() time.Time {
	if !session.HasTranscript && session.LastMessageAt.IsZero() {
		return session.StartedAt
	}
	return session.LastMessageAt
}

// Unused reports whether the session was never prompted: it has no transcript yet.
func (session Session) Unused() bool { return !session.HasTranscript && session.LastMessageAt.IsZero() }

// Dead reports whether a session that is still listed has been silent for longer than
// deadAfter: it is most likely abandoned, its prompt cache long gone. An ended session is not dead
// in this sense; it already shows as ended.
func (session Session) Dead(now time.Time) bool {
	if session.State == StateEnded || session.State == StateUnknown {
		return false
	}
	still := session.stillSince()
	return !still.IsZero() && now.Sub(still) > deadAfter
}

// RunningTypes lists the types of the running sub-agents, each once, in the order they started.
func (session Session) RunningTypes() []string {
	var types []string
	seen := map[string]bool{}
	for _, subagent := range session.Subagents {
		if subagent.Running && !seen[subagent.Type] {
			seen[subagent.Type] = true
			types = append(types, subagent.Type)
		}
	}
	return types
}

// Host names the app the session runs in, from its transcript's entrypoint; "" when not known.
func (session Session) Host() string {
	switch session.Entrypoint {
	case "":
		return ""
	case "cli":
		return "terminal"
	case "claude-vscode":
		return "VS Code"
	case "claude-desktop":
		return "Desktop"
	case "sdk-ts", "sdk-py", "sdk-cli":
		return "SDK"
	default:
		return strings.TrimPrefix(session.Entrypoint, "claude-")
	}
}

// project names the project the session works on: its git repository (for a worktree, the main
// one), or else its folder.
func (session Session) project() string {
	switch {
	case session.Repository != "":
		return session.Repository
	case session.Directory != "":
		return filepath.Base(session.Directory)
	case session.Name != "":
		return session.Name
	default:
		return "unknown"
	}
}

// label names the session among all others: its project and branch.
func (session Session) label() string {
	if session.Branch != "" {
		return session.project() + " · " + session.Branch
	}
	return session.project()
}

// labelInProject names the session among its project's others: its branch and its name.
func (session Session) labelInProject() string {
	parts := make([]string, 0, 2)
	for _, part := range []string{session.Branch, session.Name} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return session.project()
	}
	return strings.Join(parts, " · ")
}

// safe returns the session with every text field made terminal-safe.
func (session Session) safe() Session {
	session.altered = termsafe.String(session.ID) != session.ID || termsafe.String(session.Directory) != session.Directory
	for _, field := range []*string{
		&session.ID, &session.Name, &session.Title, &session.Directory, &session.Repository, &session.Branch,
		&session.Entrypoint, &session.Reason, &session.Model, &session.ModelID, &session.PermissionMode,
	} {
		*field = termsafe.String(*field)
	}
	subagents := make([]Subagent, len(session.Subagents))
	for index, subagent := range session.Subagents {
		subagent.Type, subagent.Description, subagent.Model = termsafe.String(subagent.Type), termsafe.String(subagent.Description), termsafe.String(subagent.Model)
		subagents[index] = subagent
	}
	session.Subagents = subagents
	return session
}
