// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package app wires claudeview together and owns its lifecycle.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/aldgeu/claudeview/internal/dashboard"
	"github.com/aldgeu/claudeview/internal/livelist"
	"github.com/aldgeu/claudeview/internal/vscode"
)

// Name is the command's name, as typed and as shown in its output.
const Name = "claudeview"

// RefreshInterval is the time between two looks at the sessions.
const RefreshInterval = 3 * time.Second

// Config sets up the app.
type Config struct {
	Version         string
	ClaudeDirectory string                 // Claude Code's folder, which holds the transcripts
	ASCII           bool                   // draw with ASCII only
	Lister          Lister                 // the live sessions; nil runs `claude agents --json`
	Opener          dashboard.WindowOpener // brings a VS Code session's window forward; nil runs `code`
	Now             func() time.Time       // the clock; nil means time.Now
}

// App is the dashboard.
type App struct {
	config    Config
	collector *collector
}

// New builds the app.
func New(config Config) *App {
	if config.Lister == nil {
		config.Lister = livelist.Command{Path: "claude"}
	}
	if config.Opener == nil {
		config.Opener = vscode.New()
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	return &App{config: config, collector: newCollector(config.Lister, config.ClaudeDirectory, config.Now)}
}

// Run shows the live dashboard on output, reading keys from input, until the person quits or the
// context is done.
func (app *App) Run(ctx context.Context, input io.Reader, output io.Writer) error {
	return dashboard.Run(ctx, app.collector, input, output, dashboard.Options{
		Interval: RefreshInterval,
		ASCII:    app.config.ASCII,
		Now:      app.config.Now,
		Opener:   app.config.Opener,
	})
}

// List writes the live sessions once, as a plain table.
func (app *App) List(ctx context.Context, output io.Writer) error {
	sessions, err := app.collector.Collect(ctx)
	if err != nil {
		return err
	}
	return dashboard.WriteList(output, sessions, app.config.Now())
}

// ClaudeDirectory is the folder Claude Code keeps its data in: $CLAUDE_CONFIG_DIR, or else
// .claude in the home folder.
func ClaudeDirectory(getenv func(string) string) (string, error) {
	if directory := getenv("CLAUDE_CONFIG_DIR"); directory != "" {
		return directory, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the Claude folder: %w", err)
	}
	if home == "" {
		return "", errors.New("find the Claude folder: no home folder")
	}
	return filepath.Join(home, ".claude"), nil
}
