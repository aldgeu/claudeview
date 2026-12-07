// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aldgeu/claudeview/internal/catalog"
	"github.com/aldgeu/claudeview/internal/dashboard"
	"github.com/aldgeu/claudeview/internal/gitrepo"
	"github.com/aldgeu/claudeview/internal/livelist"
	"github.com/aldgeu/claudeview/internal/transcript"
)

// Lister gives the live sessions.
type Lister interface {
	List(ctx context.Context) ([]livelist.Session, error)
}

// rateWindow is the span the token rate is measured over.
const rateWindow = 5 * time.Minute

// maxMeta bounds what is read of a sub-agent's metadata file.
const maxMeta = 64 << 10

// collector builds the dashboard's sessions from the live list and the transcripts. It keeps a
// follower per transcript, so each refresh reads only what was added since the last one.
type collector struct {
	lister   Lister
	projects string // the folder holding a folder of transcripts per project
	now      func() time.Time

	mutex       sync.Mutex
	transcripts map[string]string               // session ID: its transcript's path
	followers   map[string]*transcript.Follower // transcript path: its follower
	metas       map[string]cachedMeta           // sub-agent transcript path: its metadata
}

func newCollector(lister Lister, claudeDirectory string, now func() time.Time) *collector {
	return &collector{
		lister:      lister,
		projects:    filepath.Join(claudeDirectory, "projects"),
		now:         now,
		transcripts: map[string]string{},
		followers:   map[string]*transcript.Follower{},
		metas:       map[string]cachedMeta{},
	}
}

// Collect lists the live sessions and reads what their transcripts add.
func (collector *collector) Collect(ctx context.Context) ([]dashboard.Session, error) {
	collector.mutex.Lock()
	defer collector.mutex.Unlock()
	live, err := collector.lister.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the sessions: %w", err)
	}
	now := collector.now()
	used := map[string]bool{}
	liveIDs := map[string]bool{}
	sessions := make([]dashboard.Session, 0, len(live))
	for _, entry := range live {
		liveIDs[entry.ID] = true
		sessions = append(sessions, collector.session(entry, now, used))
	}
	for path := range collector.followers {
		if !used[path] {
			delete(collector.followers, path)
			delete(collector.metas, path)
		}
	}
	for id := range collector.transcripts {
		if !liveIDs[id] {
			delete(collector.transcripts, id)
		}
	}
	return sessions, nil
}

// session describes one live session.
func (collector *collector) session(entry livelist.Session, now time.Time, used map[string]bool) dashboard.Session {
	session := dashboard.Session{
		ID:        entry.ID,
		Name:      entry.Name,
		Directory: entry.Directory,
		StartedAt: entry.StartedAt,
	}
	if session.ID == "" {
		session.ID = entry.BackgroundID
	}
	session.State, session.Reason = state(entry)
	if repository, found := gitrepo.Find(entry.Directory); found {
		session.Repository, session.Branch = repository.Name, repository.Branch
	}

	path := collector.transcriptPath(entry.ID)
	if path == "" {
		session.Since = since(session.State, entry.StartedAt, transcript.Summary{})
		return session
	}
	used[path] = true
	summary, err := collector.follow(path)
	if err == nil {
		session.HasTranscript = true
	}
	session.Title, session.Entrypoint, session.PermissionMode = summary.Title, summary.Entrypoint, summary.PermissionMode
	if session.Branch == "" {
		session.Branch = summary.Branch
	}
	if summary.Model != "" {
		model, _ := catalog.Lookup(summary.Model)
		session.Model, session.ModelID, session.ContextWindow = model.Name, summary.Model, model.ContextWindow
	}
	session.ContextTokens, session.AutoCompactedAt = summary.ContextTokens, summary.AutoCompactedAt
	session.CacheLifetime, session.CacheRenewedAt = summary.CacheLifetime, summary.LastResponseAt
	session.Since = since(session.State, entry.StartedAt, summary)

	usage, recent := summary.Usage, summary.TokensSince(now.Add(-rateWindow))
	var subagentUsage transcript.Usage
	session.Subagents, subagentUsage, recent = collector.subagents(path, entry.StartedAt, now, used, recent)
	session.LastMessageAt = summary.LastActivityAt
	for _, subagent := range session.Subagents {
		if subagent.LastMessageAt.After(session.LastMessageAt) {
			session.LastMessageAt = subagent.LastMessageAt
		}
	}
	usage = usage.Plus(subagentUsage)
	session.Tokens = dashboard.Tokens{Input: usage.Input, Output: usage.Output, CacheRead: usage.CacheRead, CacheWrite: usage.CacheWrite}
	session.TokensPerMinute = recent / int64(rateWindow/time.Minute)
	return session
}

// state reads the session's state from the live list.
func state(entry livelist.Session) (dashboard.State, string) {
	switch entry.Status {
	case "busy":
		return dashboard.StateWorking, ""
	case "idle":
		return dashboard.StateYourTurn, ""
	case "waiting":
		switch entry.WaitingFor {
		case "permission prompt":
			return dashboard.StateNeedsYou, "permission"
		case "input needed":
			return dashboard.StateNeedsYou, "input"
		case "":
			return dashboard.StateNeedsYou, ""
		default:
			return dashboard.StateNeedsYou, entry.WaitingFor
		}
	}
	switch entry.State {
	case "working":
		return dashboard.StateWorking, ""
	case "blocked":
		return dashboard.StateNeedsYou, "blocked"
	case "done", "failed", "stopped":
		return dashboard.StateEnded, entry.State
	}
	return dashboard.StateUnknown, entry.Status
}

// since is when the session's state began, as its transcript records it: a working session since
// the prompt it works on, a waiting one since its latest entry. Nothing before the session started
// counts.
func since(state dashboard.State, startedAt time.Time, summary transcript.Summary) time.Time {
	var at time.Time
	switch state {
	case dashboard.StateWorking:
		at = summary.LastPromptAt
		if at.IsZero() {
			at = summary.LastActivityAt
		}
	case dashboard.StateYourTurn, dashboard.StateNeedsYou:
		at = summary.LastActivityAt
	default:
		return time.Time{}
	}
	if at.Before(startedAt) {
		return startedAt
	}
	return at
}

// transcriptPath finds the transcript of a session: <projects>/<project>/<session ID>.jsonl.
// It returns "" when there is none yet.
func (collector *collector) transcriptPath(id string) string {
	if !safeID(id) {
		return ""
	}
	if path, known := collector.transcripts[id]; known {
		if _, err := os.Stat(path); err == nil {
			return path
		}
		delete(collector.transcripts, id)
	}
	matches, err := filepath.Glob(filepath.Join(collector.projects, "*", id+".jsonl"))
	if err != nil || len(matches) == 0 {
		return ""
	}
	newest, newestTime := "", time.Time{}
	for _, match := range matches {
		if info, err := os.Stat(match); err == nil && info.Mode().IsRegular() && info.ModTime().After(newestTime) {
			newest, newestTime = match, info.ModTime()
		}
	}
	if newest != "" {
		collector.transcripts[id] = newest
	}
	return newest
}

// safeID reports whether id can name a file without leaving its folder or matching others.
func safeID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, character := range id {
		if !isIDCharacter(character) {
			return false
		}
	}
	return true
}

func isIDCharacter(character rune) bool {
	switch {
	case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z', character >= '0' && character <= '9':
		return true
	default:
		return character == '-' || character == '_'
	}
}

// follow reads what was added to the transcript at path.
func (collector *collector) follow(path string) (transcript.Summary, error) {
	follower, known := collector.followers[path]
	if !known {
		follower = transcript.NewFollower(path)
		collector.followers[path] = follower
	}
	summary, err := follower.Update()
	if err != nil {
		return summary, fmt.Errorf("follow %s: %w", filepath.Base(path), err)
	}
	return summary, nil
}

// subagents reads the sub-agent transcripts beside a session's transcript, in
// <session ID>/subagents/agent-<agent ID>.jsonl, with the metadata file beside each. It returns
// them, the tokens they used, and recent plus their tokens since the rate window began.
func (collector *collector) subagents(path string, startedAt, now time.Time, used map[string]bool, recent int64) ([]dashboard.Subagent, transcript.Usage, int64) {
	folder := filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents")
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, transcript.Usage{}, recent
	}
	var (
		subagents []dashboard.Subagent
		usage     transcript.Usage
	)
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasPrefix(name, "agent-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		subagentPath := filepath.Join(folder, name)
		info, err := entry.Info()
		if err != nil {
			continue
		}
		used[subagentPath] = true
		summary, err := collector.follow(subagentPath)
		if err != nil {
			continue
		}
		usage = usage.Plus(summary.Usage)
		recent += summary.TokensSince(now.Add(-rateWindow))
		meta := collector.meta(subagentPath)
		modelID := meta.Model
		if !strings.HasPrefix(modelID, "claude-") {
			modelID = summary.Model
		}
		model, _ := catalog.Lookup(modelID)
		depth := 1
		if meta.SpawnDepth >= 1 && meta.SpawnDepth <= maxDepth {
			depth = int(meta.SpawnDepth)
		}
		subagents = append(subagents, dashboard.Subagent{
			Type:          meta.AgentType,
			Description:   meta.Description,
			Model:         model.Name,
			Running:       running(meta, summary, info.ModTime(), startedAt),
			Background:    meta.RequestShape == "background",
			Depth:         depth,
			LastMessageAt: summary.LastActivityAt,
		})
	}
	return subagents, usage, recent
}

// maxDepth bounds the nesting depth read from a sub-agent's metadata.
const maxDepth = 8

// running reports whether a sub-agent is still at work. Its metadata says so when it has a
// finished field: true once it is done, null while it runs. Older metadata has no such field; then
// its transcript decides: no final response yet. Either way a sub-agent whose transcript was last
// written before the session started belongs to an earlier run of it, and is not running.
func running(meta subagentMeta, summary transcript.Summary, written, startedAt time.Time) bool {
	if written.Before(startedAt) {
		return false
	}
	switch strings.TrimSpace(string(meta.Finished)) {
	case "true":
		return false
	case "null", "false":
		return true
	default:
		return !summary.Finished
	}
}

// subagentMeta is the part of a sub-agent's metadata file the dashboard uses.
type subagentMeta struct {
	AgentType    string          `json:"agentType"`
	Description  string          `json:"description"`
	Model        string          `json:"model"`
	RequestShape string          `json:"requestShape"` // "background" or "foreground"
	SpawnDepth   float64         `json:"spawnDepth"`   // 1 for a sub-agent of the main conversation
	Finished     json.RawMessage `json:"finished"`     // true when done, null while running; absent in older files
}

// cachedMeta is a metadata file as read, and when it was last changed.
type cachedMeta struct {
	meta     subagentMeta
	modified time.Time
	size     int64
}

// meta reads the metadata file beside a sub-agent's transcript, again only when it changed: it
// records when the sub-agent finishes.
func (collector *collector) meta(subagentPath string) subagentMeta {
	path := strings.TrimSuffix(subagentPath, ".jsonl") + ".meta.json"
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		delete(collector.metas, subagentPath)
		return subagentMeta{}
	}
	if cached, known := collector.metas[subagentPath]; known && cached.modified.Equal(info.ModTime()) && cached.size == info.Size() {
		return cached.meta
	}
	var meta subagentMeta
	file, err := os.Open(path) //nolint:gosec // a file in the Claude folder, named after a sub-agent transcript found there
	if err == nil {
		data, readErr := io.ReadAll(io.LimitReader(file, maxMeta))
		_ = file.Close() // read-only: closing cannot lose data
		if readErr != nil || json.Unmarshal(data, &meta) != nil {
			meta = subagentMeta{}
		}
	}
	collector.metas[subagentPath] = cachedMeta{meta: meta, modified: info.ModTime(), size: info.Size()}
	return meta
}
