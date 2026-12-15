package server

import (
	"strconv"
	"time"

	"github.com/melisakumral/gitpulse/internal/analysis"
	"github.com/melisakumral/gitpulse/internal/gitlog"
)

// maxFiles caps the file list sent to the dashboard; the treemap still
// covers every file.
const maxFiles = 500

// State is what the dashboard renders.
type State struct {
	Version   int             `json:"version"`
	Source    string          `json:"source"`
	Demo      bool            `json:"demo"`
	Error     string          `json:"error,omitempty"`
	Generated time.Time       `json:"generated"`
	Report    analysis.Report `json:"report"`
	// Inactive is the number of days without a commit after which an
	// author counts as gone.
	Inactive int     `json:"inactiveDays"`
	HotHeat  float64 `json:"hotHeat"`
}

// BuildState analyses commits for the dashboard.
func BuildState(commits []gitlog.Commit, opts analysis.Options, generated time.Time) State {
	r := analysis.Build(commits, opts)
	if len(r.Files) > maxFiles {
		r.Files = r.Files[:maxFiles]
	}
	return State{
		Generated: generated,
		Report:    r,
		Inactive:  analysis.InactiveDays,
		HotHeat:   analysis.HotHeat,
	}
}

// fingerprint identifies a history cheaply: newest hash and length.
func fingerprint(cs []gitlog.Commit) string {
	if len(cs) == 0 {
		return "empty"
	}
	return cs[0].Hash + "/" + strconv.Itoa(len(cs))
}
