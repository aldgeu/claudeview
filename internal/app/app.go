// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package app wires claudeview together and owns its lifecycle.
package app

import (
	"context"
	"fmt"
	"io"
)

// Name is the command's name, as typed and as shown in its output.
const Name = "claudeview"

// App is the dashboard.
type App struct {
	version string
}

// New builds the app. Version is the build's version.
func New(version string) *App {
	return &App{version: version}
}

// Run shows the dashboard on output until the context is done. The dashboard is not built yet:
// Run says so and returns.
func (app *App) Run(_ context.Context, output io.Writer) error {
	if _, err := fmt.Fprintf(output, "%s %s: the dashboard is not built yet\n", Name, app.version); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}
