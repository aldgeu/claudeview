// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package transcript reads the facts the dashboard shows from a Claude Code session transcript:
// one JSON object per line, written by Claude Code as the session runs. The format is internal to
// Claude Code, so every field is optional: what is missing or malformed is left out, and never
// stops the reading.
package transcript

import (
	"encoding/json"
	"math"
	"time"
)

// Usage counts the tokens of one or more model responses.
type Usage struct {
	Input      int64 // input tokens not read from or written to the cache
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Total is every token the responses processed.
func (usage Usage) Total() int64 {
	return saturatingAdd(saturatingAdd(usage.Input, usage.Output), saturatingAdd(usage.CacheRead, usage.CacheWrite))
}

// Plus adds two usages of non-negative counts, stopping at the largest int64 rather than wrapping
// around on absurd input.
func (usage Usage) Plus(other Usage) Usage {
	return Usage{
		Input:      saturatingAdd(usage.Input, other.Input),
		Output:     saturatingAdd(usage.Output, other.Output),
		CacheRead:  saturatingAdd(usage.CacheRead, other.CacheRead),
		CacheWrite: saturatingAdd(usage.CacheWrite, other.CacheWrite),
	}
}

func saturatingAdd(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// Summary is what a transcript says about its session so far. Text fields come from session data
// and are untrusted. A zero value means the transcript did not say.
type Summary struct {
	Title          string // the title Claude Code generated for the session
	Model          string // the model of the latest response
	Branch         string // the git branch recorded with the latest entry
	Directory      string // the working directory recorded with the latest entry
	Entrypoint     string // where the session runs, such as "cli" or "claude-vscode"
	PermissionMode string // the permission mode of the latest prompt, such as "default" or "plan"

	Usage           Usage // every response so far
	ContextTokens   int64 // the context of the latest response: its input, cache reads and cache writes
	AutoCompactedAt int64 // the context size at which the latest automatic compaction ran

	LastPromptAt   time.Time     // the latest prompt typed by a person
	LastActivityAt time.Time     // the latest prompt, response or system entry
	LastResponseAt time.Time     // the latest response, which renewed the prompt cache
	CacheLifetime  time.Duration // the prompt cache lifetime the latest response asked for

	// Finished reports that the agent ended its work: its last entry is a final answer, or the
	// result of handing its report back.
	Finished bool

	recent []stamped
}

// TokensSince is the total of the responses recorded after since, as far back as RecentWindow.
func (summary Summary) TokensSince(since time.Time) int64 {
	var total int64
	for _, response := range summary.recent {
		if response.at.After(since) {
			total = saturatingAdd(total, response.usage.Total())
		}
	}
	return total
}

// RecentWindow is how far back TokensSince can look, counted from the latest response.
const RecentWindow = 15 * time.Minute

// stamped is the usage of one response and when it was recorded.
type stamped struct {
	at    time.Time
	usage Usage
}

// handBackTool is the tool a sub-agent calls to hand its report back, which ends its work.
const handBackTool = "SubagentHandback"

// Accumulator builds a Summary from transcript lines, one at a time. The zero value is ready.
type Accumulator struct {
	summary Summary
	total   Usage

	// A response is written as several lines that share a message ID and repeat its usage, so it
	// is counted once: the latest line of the message in progress is held here.
	pendingID    string
	pending      Usage
	pendingAt    time.Time
	pendingKnown bool

	lastKind     string // "user" or "assistant": the kind of the latest conversation entry
	stopReason   string // why the latest response stopped
	lastTool     string // the latest tool the agent called
	toolResultIn bool   // the latest user entry carried a tool result
}

// Add reads one line. A line that is not a JSON object, or that holds nothing of interest, is
// ignored.
func (accumulator *Accumulator) Add(line []byte) {
	var item entry
	if json.Unmarshal(line, &item) != nil {
		return
	}
	at := parseTime(item.Timestamp)
	switch item.Type {
	case "assistant":
		accumulator.addResponse(item, at)
	case "user":
		accumulator.addUser(item, at)
	case "system":
		accumulator.addSystem(item, at)
	case "ai-title":
		if item.AITitle != "" {
			accumulator.summary.Title = item.AITitle
		}
		return
	default:
		return
	}
	if item.GitBranch != "" {
		accumulator.summary.Branch = item.GitBranch
	}
	if item.Directory != "" {
		accumulator.summary.Directory = item.Directory
	}
	if item.Entrypoint != "" {
		accumulator.summary.Entrypoint = item.Entrypoint
	}
	if at.After(accumulator.summary.LastActivityAt) {
		accumulator.summary.LastActivityAt = at
	}
}

func (accumulator *Accumulator) addResponse(item entry, at time.Time) {
	message := item.Message
	if message == nil {
		return
	}
	accumulator.lastKind = "assistant"
	accumulator.stopReason = message.StopReason
	for _, block := range message.Content.blocks {
		if block.Type == "tool_use" && block.Name != "" {
			accumulator.lastTool = block.Name
		}
	}
	if message.Model == "" || message.Model == "<synthetic>" || message.Usage == nil {
		return // a message Claude Code made itself, not a model response
	}
	accumulator.summary.Model = message.Model
	usage := message.Usage.usage()
	accumulator.summary.ContextTokens = usage.Input + usage.CacheRead + usage.CacheWrite
	if at.After(accumulator.summary.LastResponseAt) {
		accumulator.summary.LastResponseAt = at
	}
	if lifetime := cacheLifetime(item.PromptCacheRequested, message.Usage); lifetime > 0 {
		accumulator.summary.CacheLifetime = lifetime
	}
	if message.ID == "" || message.ID != accumulator.pendingID {
		accumulator.commit()
	}
	accumulator.pendingID, accumulator.pending, accumulator.pendingAt, accumulator.pendingKnown = message.ID, usage, at, true
}

func (accumulator *Accumulator) addUser(item entry, at time.Time) {
	if item.PermissionMode != "" {
		accumulator.summary.PermissionMode = item.PermissionMode
	}
	if item.Message == nil {
		return
	}
	accumulator.lastKind = "user"
	content := item.Message.Content
	accumulator.toolResultIn = content.hasType("tool_result")
	typed := content.text || (content.hasType("text") && !accumulator.toolResultIn)
	if typed && !item.IsMeta && at.After(accumulator.summary.LastPromptAt) {
		accumulator.summary.LastPromptAt = at
	}
}

func (accumulator *Accumulator) addSystem(item entry, _ time.Time) {
	if item.Subtype != "compact_boundary" || item.CompactMetadata == nil {
		return
	}
	compaction := item.CompactMetadata
	if compaction.Trigger == "auto" && compaction.PreTokens > 0 {
		accumulator.summary.AutoCompactedAt = compaction.PreTokens
	}
	if compaction.PostTokens >= 0 {
		accumulator.summary.ContextTokens = compaction.PostTokens
	}
}

// commit counts the response held as pending.
func (accumulator *Accumulator) commit() {
	if !accumulator.pendingKnown {
		return
	}
	accumulator.total = accumulator.total.Plus(accumulator.pending)
	accumulator.summary.recent = append(accumulator.summary.recent, stamped{at: accumulator.pendingAt, usage: accumulator.pending})
	accumulator.pendingKnown = false
	cutoff := accumulator.pendingAt.Add(-RecentWindow)
	kept := accumulator.summary.recent[:0]
	for _, response := range accumulator.summary.recent {
		if !response.at.Before(cutoff) {
			kept = append(kept, response)
		}
	}
	accumulator.summary.recent = kept
}

// Summary returns what the lines read so far say.
func (accumulator *Accumulator) Summary() Summary {
	summary := accumulator.summary
	summary.Usage = accumulator.total
	summary.recent = append([]stamped(nil), accumulator.summary.recent...)
	if accumulator.pendingKnown {
		summary.Usage = summary.Usage.Plus(accumulator.pending)
		summary.recent = append(summary.recent, stamped{at: accumulator.pendingAt, usage: accumulator.pending})
	}
	summary.Finished = (accumulator.lastKind == "assistant" && final(accumulator.stopReason)) ||
		(accumulator.lastKind == "user" && accumulator.toolResultIn && accumulator.lastTool == handBackTool)
	return summary
}

// final reports whether a response that stopped for reason ended the agent's turn: anything but
// a call for a tool or a pause, which the agent continues after.
func final(reason string) bool {
	switch reason {
	case "", "tool_use", "pause_turn":
		return false
	default:
		return true
	}
}

// cacheLifetime is the prompt cache lifetime a response asked for: as recorded by Claude Code, or
// else as the response's cache writes show it.
func cacheLifetime(requested string, usage *usageJSON) time.Duration {
	switch requested {
	case "1h":
		return time.Hour
	case "5m":
		return 5 * time.Minute
	}
	if usage.CacheCreation != nil {
		switch {
		case usage.CacheCreation.OneHour > 0:
			return time.Hour
		case usage.CacheCreation.FiveMinutes > 0:
			return 5 * time.Minute
		}
	}
	return 0
}

func parseTime(text string) time.Time {
	if text == "" {
		return time.Time{}
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}
	}
	return at
}

// entry is the part of a transcript line that the summary reads.
type entry struct {
	Type                 string           `json:"type"`
	Subtype              string           `json:"subtype"`
	Timestamp            string           `json:"timestamp"`
	IsMeta               bool             `json:"isMeta"`
	GitBranch            string           `json:"gitBranch"`
	Directory            string           `json:"cwd"`
	Entrypoint           string           `json:"entrypoint"`
	PermissionMode       string           `json:"permissionMode"`
	PromptCacheRequested string           `json:"promptCacheRequested"`
	AITitle              string           `json:"aiTitle"`
	CompactMetadata      *compactMetadata `json:"compactMetadata"`
	Message              *message         `json:"message"`
}

type compactMetadata struct {
	Trigger    string `json:"trigger"`
	PreTokens  int64  `json:"preTokens"`
	PostTokens int64  `json:"postTokens"`
}

type message struct {
	ID         string     `json:"id"`
	Model      string     `json:"model"`
	StopReason string     `json:"stop_reason"`
	Usage      *usageJSON `json:"usage"`
	Content    content    `json:"content"`
}

type usageJSON struct {
	Input         int64 `json:"input_tokens"`
	Output        int64 `json:"output_tokens"`
	CacheRead     int64 `json:"cache_read_input_tokens"`
	CacheWrite    int64 `json:"cache_creation_input_tokens"`
	CacheCreation *struct {
		FiveMinutes int64 `json:"ephemeral_5m_input_tokens"`
		OneHour     int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

func (usage *usageJSON) usage() Usage {
	return Usage{
		Input:      max(usage.Input, 0),
		Output:     max(usage.Output, 0),
		CacheRead:  max(usage.CacheRead, 0),
		CacheWrite: max(usage.CacheWrite, 0),
	}
}

// content is a message's content: plain text, or a list of typed blocks. Only the block types and
// tool names are kept; the text itself is never read.
type content struct {
	text   bool
	blocks []block
}

type block struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// UnmarshalJSON reads either form, and ignores content of any other shape.
func (content *content) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		content.text = true
		return nil
	}
	var blocks []block
	if json.Unmarshal(data, &blocks) == nil {
		content.blocks = blocks
	}
	return nil
}

func (content content) hasType(kind string) bool {
	for _, block := range content.blocks {
		if block.Type == kind {
			return true
		}
	}
	return false
}
