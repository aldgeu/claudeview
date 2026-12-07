// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package livelist reads the list of live Claude Code sessions from `claude agents --json`, the
// list Claude Code documents for other programs to read.
package livelist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"time"
)

// Session is one live session as the list describes it. Text fields come from session data and
// are untrusted.
type Session struct {
	ID           string    // the session ID, which names its transcript
	BackgroundID string    // the ID of a background session; empty for an interactive one
	Kind         string    // "interactive" or "background"
	Name         string    // the session's name
	Directory    string    // the working directory
	PID          int       // the process ID; 0 when not given
	StartedAt    time.Time // zero when not given
	Status       string    // "busy", "waiting" or "idle", for a live process
	WaitingFor   string    // what a waiting session waits for, such as "permission prompt"
	State        string    // a background session's state, such as "working" or "failed"
}

// entry is one element of the JSON list. Numbers are read as float64 so that an unexpected
// representation cannot fail the whole entry.
type entry struct {
	SessionID  string  `json:"sessionId"`
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Name       string  `json:"name"`
	Directory  string  `json:"cwd"`
	PID        float64 `json:"pid"`
	StartedAt  float64 `json:"startedAt"`
	Status     string  `json:"status"`
	WaitingFor string  `json:"waitingFor"`
	State      string  `json:"state"`
}

// latestMillis bounds a start time read from the list: anything later is not a time.
const latestMillis = 1e15

// Parse reads the output of `claude agents --json`. An entry that cannot be read, or that names no
// session, is skipped; only output that is not a JSON array is an error.
func Parse(data []byte) ([]Session, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("read the session list: %w", err)
	}
	sessions := make([]Session, 0, len(raw))
	for _, element := range raw {
		var item entry
		if json.Unmarshal(element, &item) != nil || (item.SessionID == "" && item.ID == "") {
			continue
		}
		session := Session{
			ID:           item.SessionID,
			BackgroundID: item.ID,
			Kind:         item.Kind,
			Name:         item.Name,
			Directory:    item.Directory,
			Status:       item.Status,
			WaitingFor:   item.WaitingFor,
			State:        item.State,
		}
		if item.PID > 0 && item.PID <= math.MaxInt32 {
			session.PID = int(item.PID)
		}
		if item.StartedAt > 0 && item.StartedAt < latestMillis {
			session.StartedAt = time.UnixMilli(int64(item.StartedAt))
		}
		sessions = append(sessions, session)
	}
	return sessions, nil
}

// Limits on running the command: how long it may take and how much it may print.
const (
	commandTimeout = 10 * time.Second
	maxOutput      = 8 << 20
	maxErrorOutput = 4 << 10
)

// errTooMuchOutput stops a command that prints more than the list can reasonably hold.
var errTooMuchOutput = errors.New("more output than expected")

// Command lists the sessions by running the claude command.
type Command struct {
	// Path is the claude command: a name looked up in PATH, or a path.
	Path string
}

// List runs `claude agents --json` and parses its output.
func (command Command) List(ctx context.Context) ([]Session, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	var output, errorOutput limitedBuffer
	output.limit, errorOutput.limit = maxOutput, maxErrorOutput
	process := exec.CommandContext(ctx, command.Path, "agents", "--json") //nolint:gosec // the claude command, with fixed arguments
	process.Stdout, process.Stderr = &output, &errorOutput
	process.WaitDelay = time.Second
	if err := process.Run(); err != nil {
		if message := strings.TrimSpace(errorOutput.String()); message != "" {
			return nil, fmt.Errorf("run %s agents --json: %w: %s", command.Path, err, message)
		}
		return nil, fmt.Errorf("run %s agents --json: %w", command.Path, err)
	}
	return Parse(output.Bytes())
}

// limitedBuffer is a bytes.Buffer that refuses to grow past its limit.
type limitedBuffer struct {
	bytes.Buffer
	limit int
}

// Write appends data, or fails once the limit would be passed.
func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	if buffer.Len()+len(data) > buffer.limit {
		return 0, errTooMuchOutput
	}
	return buffer.Buffer.Write(data)
}
