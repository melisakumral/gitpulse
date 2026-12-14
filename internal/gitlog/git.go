package gitlog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// ErrGitNotFound is returned when no git executable is on the PATH.
var ErrGitNotFound = errors.New("git executable not found in PATH")

// lookPath is replaced in tests.
var lookPath = exec.LookPath

// Options selects the history to read.
type Options struct {
	Repo     string // repository directory (default ".")
	Since    string // passed to --since, e.g. "6 months ago" or 2026-01-01
	Until    string // passed to --until
	Max      int    // --max-count when > 0
	Rev      string // revision or range, default HEAD
	Merges   bool   // include merge commits (off by default: their numstat repeats work)
	Pathspec []string
}

// Args builds the git command line for o, without the leading "git".
func Args(o Options) []string {
	repo := o.Repo
	if repo == "" {
		repo = "."
	}
	args := []string{
		"-C", repo,
		"-c", "core.quotepath=off",
		"log", "--numstat", "--no-color", "--date=iso-strict",
		"--format=" + Format,
	}
	if !o.Merges {
		args = append(args, "--no-merges")
	}
	if o.Since != "" {
		args = append(args, "--since="+o.Since)
	}
	if o.Until != "" {
		args = append(args, "--until="+o.Until)
	}
	if o.Max > 0 {
		args = append(args, "--max-count="+strconv.Itoa(o.Max))
	}
	rev := o.Rev
	if rev == "" {
		rev = "HEAD"
	}
	// "--end-of-options" stops a revision that starts with "-" from being
	// read as a flag.
	args = append(args, "--end-of-options", rev)
	if len(o.Pathspec) > 0 {
		args = append(args, "--")
		args = append(args, o.Pathspec...)
	}
	return args
}

// Run reads the history of a repository by running git log. It returns
// ErrGitNotFound (wrapped) when git is not installed, and git's own error
// message when the directory is not a repository.
func Run(ctx context.Context, o Options) ([]Commit, error) {
	bin, err := lookPath("git")
	if err != nil {
		return nil, fmt.Errorf("%w: install git, or read a saved log with -log <file>", ErrGitNotFound)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, Args(o)...) // #nosec G204 -- fixed git binary; arguments come from Args
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git log failed: %s", msg)
	}
	cs, err := Parse(&stdout)
	if err != nil {
		return nil, fmt.Errorf("parse git log: %w", err)
	}
	return FollowRenames(cs), nil
}
