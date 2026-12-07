// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Command claudeview shows the live Claude sessions on this machine in a terminal dashboard. With
// -list, or when its output is not a terminal, it prints them once as a table; with -version it
// prints its version.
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
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run is the whole command without the process around it; it returns the exit code.
func run(ctx context.Context, arguments []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(app.Name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	printVersion := flags.Bool("version", false, "print the version and exit")
	list := flags.Bool("list", false, "print the sessions once, as a plain table, and exit")
	ascii := flags.Bool("ascii", false, "draw with ASCII characters only")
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
	claudeDirectory, err := app.ClaudeDirectory(os.Getenv)
	if err != nil {
		return fail(stderr, exitFailure, err)
	}
	application := app.New(app.Config{Version: version, ClaudeDirectory: claudeDirectory, ASCII: *ascii})
	if *list || !isTerminal(stdout) {
		err = application.List(ctx, stdout)
	} else {
		err = application.Run(ctx, stdin, stdout)
	}
	if err != nil {
		return fail(stderr, exitFailure, err)
	}
	return 0
}

// isTerminal reports whether output is a terminal, which the live dashboard needs.
func isTerminal(output io.Writer) bool {
	file, ok := output.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// fail reports err on stderr and returns code.
func fail(stderr io.Writer, code int, err error) int {
	_, _ = fmt.Fprintln(stderr, app.Name+":", err) // stderr is the last place to report to
	return code
}
