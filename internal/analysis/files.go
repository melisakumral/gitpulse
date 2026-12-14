// Package analysis turns commit history into a health report: hotspots,
// code ownership and bus factor, weekly activity, commit hours and file
// age, plus a directory tree for the treemap.
package analysis

import (
	"math"
	"sort"
	"time"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

// Share is one author's part of a file's history.
type Share struct {
	Email   string  `json:"email"`
	Name    string  `json:"name"`
	Commits int     `json:"commits"`
	Churn   int     `json:"churn"`
	Share   float64 `json:"share"` // fraction of the file's commits
}

// FileStat sums the history of one path.
type FileStat struct {
	Path     string    `json:"path"`
	Commits  int       `json:"commits"`
	Added    int       `json:"added"`
	Deleted  int       `json:"deleted"`
	Churn    int       `json:"churn"`
	Binary   bool      `json:"binary,omitempty"`
	First    time.Time `json:"first"`
	Last     time.Time `json:"last"`
	AgeDays  int       `json:"ageDays"`  // since the first change
	IdleDays int       `json:"idleDays"` // since the last change
	Authors  []Share   `json:"authors"`  // largest share first
	Owner    string    `json:"owner"`    // e-mail of the top author
	Score    float64   `json:"score"`    // hotspot score, commits x log(1+churn)
	Heat     float64   `json:"heat"`     // score scaled to 0..1 against the hottest file
	Gone     bool      `json:"gone,omitempty"`
}

// OwnerShare is the top author's fraction of the file's commits.
func (f FileStat) OwnerShare() float64 {
	if len(f.Authors) == 0 {
		return 0
	}
	return f.Authors[0].Share
}

type fileAcc struct {
	stat    FileStat
	net     int // lines added minus deleted, oldest to newest
	lastAdd int // lines added by the newest change
	seenNew bool
	authors map[string]*Share
}

// Files sums the history of every path. names maps e-mail to display
// name. asOf is the reference time for ages. commits must be newest
// first, with renames already followed.
func Files(commits []gitlog.Commit, names map[string]string, asOf time.Time) []FileStat {
	acc := map[string]*fileAcc{}
	for _, c := range commits {
		seen := map[string]bool{} // a path listed twice in one commit counts once
		for _, f := range c.Files {
			a := acc[f.Path]
			if a == nil {
				a = &fileAcc{stat: FileStat{Path: f.Path, First: c.When, Last: c.When}, authors: map[string]*Share{}}
				acc[f.Path] = a
			}
			if !a.seenNew {
				a.seenNew, a.lastAdd = true, f.Added
			}
			if c.When.Before(a.stat.First) {
				a.stat.First = c.When
			}
			if c.When.After(a.stat.Last) {
				a.stat.Last = c.When
			}
			a.stat.Added += f.Added
			a.stat.Deleted += f.Deleted
			a.net += f.Added - f.Deleted
			a.stat.Binary = a.stat.Binary || f.Binary
			sh := a.authors[c.Email]
			if sh == nil {
				sh = &Share{Email: c.Email, Name: names[c.Email]}
				a.authors[c.Email] = sh
			}
			sh.Churn += f.Churn()
			if !seen[f.Path] {
				seen[f.Path] = true
				a.stat.Commits++
				sh.Commits++
			}
		}
	}
	out := make([]FileStat, 0, len(acc))
	maxScore := 0.0
	for _, a := range acc {
		s := a.stat
		s.Churn = s.Added + s.Deleted
		s.AgeDays = days(asOf.Sub(s.First))
		s.IdleDays = days(asOf.Sub(s.Last))
		// A text file whose newest change only removed lines and whose
		// history nets out at zero was most likely deleted.
		s.Gone = !s.Binary && a.lastAdd == 0 && s.Deleted > 0 && a.net <= 0
		for _, sh := range a.authors {
			sh.Share = float64(sh.Commits) / float64(s.Commits)
			s.Authors = append(s.Authors, *sh)
		}
		sortShares(s.Authors)
		s.Owner = s.Authors[0].Email
		s.Score = float64(s.Commits) * math.Log1p(float64(s.Churn))
		if s.Binary && s.Churn == 0 {
			s.Score = float64(s.Commits) // binary files have no line counts
		}
		maxScore = math.Max(maxScore, s.Score)
		out = append(out, s)
	}
	for i := range out {
		if maxScore > 0 {
			out[i].Heat = round3(out[i].Score / maxScore)
		}
		out[i].Score = round3(out[i].Score)
	}
	SortByScore(out)
	return out
}

// SortByScore orders files hottest first; ties go to more commits, then path.
func SortByScore(fs []FileStat) {
	sort.Slice(fs, func(i, j int) bool {
		if fs[i].Score != fs[j].Score {
			return fs[i].Score > fs[j].Score
		}
		if fs[i].Commits != fs[j].Commits {
			return fs[i].Commits > fs[j].Commits
		}
		return fs[i].Path < fs[j].Path
	})
}

func sortShares(s []Share) {
	sort.Slice(s, func(i, j int) bool {
		if s[i].Commits != s[j].Commits {
			return s[i].Commits > s[j].Commits
		}
		if s[i].Churn != s[j].Churn {
			return s[i].Churn > s[j].Churn
		}
		return s[i].Email < s[j].Email
	})
}

func days(d time.Duration) int {
	if d < 0 {
		return 0
	}
	return int(d.Hours() / 24)
}

func round3(f float64) float64 { return math.Round(f*1000) / 1000 }

// Names maps each author e-mail to the name used in that author's newest
// commit. commits must be newest first.
func Names(commits []gitlog.Commit) map[string]string {
	m := map[string]string{}
	for _, c := range commits {
		if _, ok := m[c.Email]; !ok {
			m[c.Email] = c.Author
		}
	}
	return m
}
