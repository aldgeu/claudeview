// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package livelist_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aldgeu/claudeview/internal/livelist"
)

func TestParseFixture(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := livelist.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 3 {
		t.Fatalf("%d sessions, want 3 (the entry without an ID is skipped): %+v", len(sessions), sessions)
	}
	first := sessions[0]
	want := livelist.Session{
		ID:         "11111111-1111-4111-8111-111111111111",
		Kind:       "interactive",
		Name:       "login-flow",
		Directory:  "/Users/example/code/example-api",
		PID:        4242,
		StartedAt:  time.UnixMilli(1796642400000),
		Status:     "waiting",
		WaitingFor: "permission prompt",
	}
	if !first.StartedAt.Equal(want.StartedAt) {
		t.Errorf("StartedAt %v, want %v", first.StartedAt, want.StartedAt)
	}
	first.StartedAt = want.StartedAt
	if first != want {
		t.Errorf("first session\n got %+v\nwant %+v", first, want)
	}
	if background := sessions[2]; background.BackgroundID != "bg-7" || background.State != "failed" {
		t.Errorf("background session %+v, want ID bg-7 and state failed", background)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		data    string
		want    int
		wantErr bool
	}{
		{name: "empty list", data: `[]`, want: 0},
		{name: "not a list", data: `{"sessionId":"x"}`, wantErr: true},
		{name: "not JSON", data: `claude: command failed`, wantErr: true},
		{name: "wrong field type skips the entry", data: `[{"sessionId":"a","pid":"x"},{"sessionId":"b"}]`, want: 1},
		{name: "unknown fields are ignored", data: `[{"sessionId":"a","newField":{"x":1}}]`, want: 1},
		{name: "start time out of range", data: `[{"sessionId":"a","startedAt":1e300,"pid":-1}]`, want: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			sessions, err := livelist.Parse([]byte(test.data))
			if (err != nil) != test.wantErr {
				t.Fatalf("error %v, want error: %v", err, test.wantErr)
			}
			if len(sessions) != test.want {
				t.Errorf("%d sessions, want %d", len(sessions), test.want)
			}
			for _, session := range sessions {
				if session.PID < 0 || (!session.StartedAt.IsZero() && session.StartedAt.Year() > 9999) {
					t.Errorf("out-of-range value kept: %+v", session)
				}
			}
		})
	}
}

func TestCommandReportsAMissingCommand(t *testing.T) {
	t.Parallel()
	command := livelist.Command{Path: filepath.Join(t.TempDir(), "no-such-claude")}
	if _, err := command.List(t.Context()); err == nil {
		t.Error("no error for a command that does not exist")
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{`[]`, `[{"sessionId":"a","startedAt":1796642400000,"pid":1,"status":"busy"}]`, `[{"id":"b","state":"done"}]`, `null`, `[1,"x",null]`} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		sessions, err := livelist.Parse(data)
		if err != nil {
			return
		}
		for _, session := range sessions {
			if session.ID == "" && session.BackgroundID == "" {
				t.Fatalf("session without an ID: %+v", session)
			}
			if session.PID < 0 {
				t.Fatalf("negative PID: %+v", session)
			}
		}
	})
}
