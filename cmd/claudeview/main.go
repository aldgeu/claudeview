// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Command claudeview lists the active and recent Claude sessions on this machine in a terminal
// dashboard; with -version it prints its version and exits.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/aldgeu/claudeview/internal/app"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

// Exit codes: a failure while running, and a command line that cannot be read.
const (
	exitFailure = 1
	exitUsage   = 2
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run is the whole command without the process around it; it returns the exit code.
func run(ctx context.Context, arguments []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(app.Name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	printVersion := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitUsage // the flag set has already said what is wrong
	}
	if flags.NArg() > 0 {
		return fail(stderr, exitUsage, fmt.Errorf("unexpected argument %q", flags.Arg(0)))
	}

	if *printVersion {
		if _, err := fmt.Fprintln(stdout, app.Name, version); err != nil {
			return fail(stderr, exitFailure, err)
		}
		return 0
	}
	if err := app.New(version).Run(ctx, stdout); err != nil {
		return fail(stderr, exitFailure, err)
	}
	return 0
}

// fail reports err on stderr and returns code.
func fail(stderr io.Writer, code int, err error) int {
	_, _ = fmt.Fprintln(stderr, app.Name+":", err) // stderr is the last place to report to
	return code
}
