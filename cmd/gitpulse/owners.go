package main

import (
	"fmt"
	"io"

	"github.com/melisakumral/gitpulse/internal/analysis"
	"github.com/melisakumral/gitpulse/internal/report"
)

func init() {
	register(command{
		name:    "owners",
		usage:   "owners [flags] [repo]",
		summary: "code ownership, bus factor and single-owner files",
		run:     runOwners,
	})
}

func runOwners(args []string, stdout, stderr io.Writer) error {
	return runReport("owners", args, stdout, stderr, func(fs flagSet) func(analysis.Report) error {
		minBus := fs.Int("min-bus-factor", 0, "exit with status 3 when the bus factor is below this")
		return func(r analysis.Report) error {
			if *minBus > 0 && r.BusFactor.Value < *minBus {
				_, _ = fmt.Fprintf(stderr, "gitpulse owners: bus factor %d is below %d\n", r.BusFactor.Value, *minBus)
				return exitError{code: 3}
			}
			return nil
		}
	}, report.Owners)
}
