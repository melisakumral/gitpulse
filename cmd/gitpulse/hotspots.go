package main

import (
	"io"

	"github.com/melisakumral/gitpulse/internal/report"
)

func init() {
	register(command{
		name:    "hotspots",
		usage:   "hotspots [flags] [repo]",
		summary: "files that change most often, ranked by commits and churn",
		run: func(args []string, stdout, stderr io.Writer) error {
			return runReport("hotspots", args, stdout, stderr, nil, report.Hotspots)
		},
	})
}
