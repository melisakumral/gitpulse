package main

import (
	"context"
	"io"

	"github.com/melisakumral/gitpulse/internal/analysis"
	"github.com/melisakumral/gitpulse/internal/report"
)

func init() {
	register(command{
		name:    "scan",
		usage:   "scan [flags] [repo]",
		summary: "full check-up: summary, hotspots, authors, largest commits",
		run: func(args []string, stdout, stderr io.Writer) error {
			return runReport("scan", args, stdout, stderr, nil, report.Scan)
		},
	})
}

// view writes one report in the chosen format.
type view func(w io.Writer, r analysis.Report, f report.Format, top int) error

// runReport parses the shared flags, reads the history and writes v.
// extra binds command-specific flags and returns a check run after
// writing, used for exit-status gates.
func runReport(name string, args []string, stdout, stderr io.Writer,
	extra func(fs flagSet) func(analysis.Report) error, v view) error {
	var c common
	fs := newFlagSet(name, stderr)
	c.bind(fs, true)
	var check func(analysis.Report) error
	if extra != nil {
		check = extra(fs)
	}
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 1 {
		c.repo = pos[0]
	} else if len(pos) > 1 {
		return errUsage(name)
	}
	f, err := c.outFormat()
	if err != nil {
		return err
	}
	r, err := c.analyse(context.Background())
	if err != nil {
		return err
	}
	if err := v(stdout, r, f, c.top); err != nil {
		return err
	}
	if check != nil {
		return check(r)
	}
	return nil
}
