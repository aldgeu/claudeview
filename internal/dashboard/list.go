// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package dashboard

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// WriteList writes the sessions as a plain table, without colour or control sequences: for a
// pipe, a file or a quick look.
func WriteList(output io.Writer, sessions []Session, now time.Time) error {
	sorted := order(sessions, false, now)
	table := tabwriter.NewWriter(output, 0, 0, 2, ' ', 0)
	rows := [][]string{{"STATE", "FOR", "REPOSITORY", "BRANCH", "MODEL", "MODE", "CONTEXT", "TOKENS", "CACHE", "LAST", "SUBAGENTS", "HOST", "AGE"}}
	for _, session := range sorted {
		session = session.safe()
		state := strings.ToLower(word(session.State))
		if session.Reason != "" {
			state += ": " + session.Reason
		}
		if session.diedSilent(now) {
			state = "dead (" + state + ")"
		}
		since, age, last := "-", "-", "-"
		if !session.LastMessageAt.IsZero() {
			last = duration(now.Sub(session.LastMessageAt))
		}
		if !session.Since.IsZero() {
			since = duration(now.Sub(session.Since))
		}
		if !session.StartedAt.IsZero() {
			age = duration(now.Sub(session.StartedAt))
		}
		contextText, tokens := "-", "-"
		if session.HasTranscript {
			contextText = count(session.ContextTokens)
			if session.ContextWindow > 0 {
				contextText = fmt.Sprintf("%d%%", session.ContextTokens*100/session.ContextWindow)
			}
			tokens = count(session.Tokens.Total())
		}
		cache := "-"
		if session.CacheLifetime > 0 && !session.CacheRenewedAt.IsZero() {
			if left := session.CacheRenewedAt.Add(session.CacheLifetime).Sub(now); left > 0 {
				cache = duration(left + time.Minute - 1)
			} else {
				cache = "cold"
			}
		}
		name := session.Repository
		if name == "" {
			name = session.label()
		}
		rows = append(rows, []string{
			state, since, dash(name), dash(session.Branch), dash(session.Model), dash(session.PermissionMode),
			contextText, tokens, cache, last, subagents(session), dash(session.Host()), age,
		})
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(table, strings.Join(row, "\t")); err != nil {
			return fmt.Errorf("write the list: %w", err)
		}
	}
	if err := table.Flush(); err != nil {
		return fmt.Errorf("write the list: %w", err)
	}
	return nil
}

// subagents counts a session's running sub-agents, and the finished ones after a slash.
func subagents(session Session) string {
	if len(session.Subagents) == 0 {
		return "-"
	}
	running := session.RunningSubagents()
	return strconv.Itoa(running) + " running/" + strconv.Itoa(len(session.Subagents)-running) + " done"
}

// dash stands in for an unknown value in the table.
func dash(text string) string {
	if text == "" {
		return "-"
	}
	return strings.ReplaceAll(text, "\t", " ")
}
