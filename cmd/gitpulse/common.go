package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/melisakumral/gitpulse/internal/analysis"
	"github.com/melisakumral/gitpulse/internal/gitlog"
	"github.com/melisakumral/gitpulse/internal/report"
)

// common holds the flags shared by the analysis commands.
type common struct {
	repo   string
	log    string
	since  string
	until  string
	max    int
	format string
	top    int
	stdin  io.Reader
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func (c *common) bind(fs *flag.FlagSet, withOutput bool) {
	fs.StringVar(&c.repo, "repo", ".", "repository to read with git log")
	fs.StringVar(&c.log, "log", "", "read a saved git log instead of running git (- for standard input)")
	fs.StringVar(&c.since, "since", "", "only commits after this date, e.g. 2026-01-01 or \"6 months ago\"")
	fs.StringVar(&c.until, "until", "", "only commits before this date")
	fs.IntVar(&c.max, "max", 0, "read at most this many commits (0 = all)")
	if withOutput {
		fs.StringVar(&c.format, "format", "table", "output format: table, json or markdown")
		fs.IntVar(&c.top, "top", 15, "rows in ranked lists (0 = all)")
	}
}

func (c *common) outFormat() (report.Format, error) { return report.ParseFormat(c.format) }

// commits reads the history, newest first, with renames followed.
func (c *common) commits(ctx context.Context) ([]gitlog.Commit, error) {
	if c.log == "" {
		return gitlog.Run(ctx, gitlog.Options{Repo: c.repo, Since: c.since, Until: c.until, Max: c.max})
	}
	var (
		cs  []gitlog.Commit
		err error
	)
	if c.log == "-" {
		in := c.stdin
		if in == nil {
			in = os.Stdin
		}
		cs, err = gitlog.Parse(in)
	} else {
		cs, err = gitlog.ParseFile(c.log)
	}
	if err != nil {
		return nil, err
	}
	cs = filterSaved(cs, c.since, c.until)
	if c.max > 0 && len(cs) > c.max {
		cs = cs[:c.max]
	}
	return gitlog.FollowRenames(cs), nil
}

// filterSaved applies -since and -until to a saved log. Only calendar
// dates are understood here; git itself reads the relative forms.
func filterSaved(cs []gitlog.Commit, since, until string) []gitlog.Commit {
	lo, errLo := time.Parse("2006-01-02", since)
	hi, errHi := time.Parse("2006-01-02", until)
	if errLo != nil && errHi != nil {
		return cs
	}
	out := cs[:0:0]
	for _, c := range cs {
		if errLo == nil && c.When.Before(lo) {
			continue
		}
		if errHi == nil && !c.When.Before(hi) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// options picks the reference time: now for a live repository, the newest
// commit for a saved log so its report does not drift.
func (c *common) options() analysis.Options {
	if c.log == "" {
		return analysis.Options{AsOf: time.Now()}
	}
	return analysis.Options{}
}

// analyse reads the history and builds the report.
func (c *common) analyse(ctx context.Context) (analysis.Report, error) {
	cs, err := c.commits(ctx)
	if err != nil {
		return analysis.Report{}, err
	}
	return analysis.Build(cs, c.options()), nil
}

// parseArgs parses flags that may appear before, between or after the
// positional arguments, which flag.Parse alone does not allow. A lone "--"
// ends flag parsing.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if rest[0] == "--" {
			return append(pos, rest[1:]...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

func errUsage(name string) error {
	return fmt.Errorf("too many arguments; run 'gitpulse %s -h'", name)
}

// flagSet is the flag set handed to command-specific flag hooks.
type flagSet = *flag.FlagSet
