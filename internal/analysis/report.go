package analysis

import (
	"sort"
	"time"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

// Summary holds the headline numbers.
type Summary struct {
	Commits    int       `json:"commits"`
	Authors    int       `json:"authors"`
	Files      int       `json:"files"`     // live files
	GoneFiles  int       `json:"goneFiles"` // files that look deleted
	Added      int       `json:"added"`
	Deleted    int       `json:"deleted"`
	First      time.Time `json:"first"`
	Last       time.Time `json:"last"`
	SpanDays   int       `json:"spanDays"`
	AsOf       time.Time `json:"asOf"`
	Hotspots   int       `json:"hotspots"`  // live files with heat >= HotHeat
	SoloFiles  int       `json:"soloFiles"` // live files one person knows
	BusFactor  int       `json:"busFactor"`
	MedianAge  int       `json:"medianAgeDays"`
	MedianIdle int       `json:"medianIdleDays"`
	Orphaned   int       `json:"orphaned"` // live files whose owner has been idle for InactiveDays
}

// InactiveDays is how long an author must be quiet to count as gone.
const InactiveDays = 60

// HotHeat is the heat from which a file is called a hotspot.
const HotHeat = 0.5

// Change is one commit in summary form.
type Change struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	Email   string    `json:"email"`
	When    time.Time `json:"when"`
	Subject string    `json:"subject"`
	Files   int       `json:"files"`
	Added   int       `json:"added"`
	Deleted int       `json:"deleted"`
	Paths   []string  `json:"paths"` // files touched, at most maxPaths
}

// Report is the full analysis of a history.
type Report struct {
	Summary   Summary      `json:"summary"`
	Files     []FileStat   `json:"files"` // live and gone, hottest first
	Authors   []AuthorStat `json:"authors"`
	BusFactor BusFactor    `json:"busFactor"`
	Solo      []FileStat   `json:"solo"`
	Activity  Activity     `json:"activity"`
	Ages      []Bucket     `json:"ages"`
	Idle      []Bucket     `json:"idle"`
	Largest   []Change     `json:"largest"`
	Recent    []Change     `json:"recent"` // newest first
	Tree      *Node        `json:"tree"`
}

// Options tunes Build.
type Options struct {
	// AsOf is the reference time for ages. Zero means the newest commit,
	// which keeps a saved log's report stable over time.
	AsOf    time.Time
	Largest int // largest changes kept (default 10)
	Recent  int // recent commits kept (default 120)
}

// Build analyses commits, which must be newest first with renames followed.
func Build(commits []gitlog.Commit, o Options) Report {
	if o.Largest <= 0 {
		o.Largest = 10
	}
	if o.Recent <= 0 {
		o.Recent = 120
	}
	var r Report
	s := &r.Summary
	for i, c := range commits {
		s.Added += c.Added()
		s.Deleted += c.Deleted()
		if i == 0 || c.When.Before(s.First) {
			s.First = c.When
		}
		if i == 0 || c.When.After(s.Last) {
			s.Last = c.When
		}
	}
	s.Commits = len(commits)
	s.AsOf = o.AsOf
	if s.AsOf.IsZero() {
		s.AsOf = s.Last
	}
	s.SpanDays = days(s.Last.Sub(s.First))

	names := Names(commits)
	r.Files = Files(commits, names, s.AsOf)
	r.Authors = Authors(commits, r.Files, names)
	r.BusFactor = ComputeBusFactor(r.Files)
	r.Solo = SoloFiles(r.Files)
	r.Activity = Activities(commits)
	r.Ages = AgeBuckets(r.Files, false)
	r.Idle = AgeBuckets(r.Files, true)
	r.Tree = Tree(r.Files)

	var ages, idle []int
	for _, f := range r.Files {
		if f.Gone {
			s.GoneFiles++
			continue
		}
		s.Files++
		if f.Heat >= HotHeat {
			s.Hotspots++
		}
		ages = append(ages, f.AgeDays)
		idle = append(idle, f.IdleDays)
	}
	s.Authors = len(r.Authors)
	s.SoloFiles = len(r.Solo)
	s.BusFactor = r.BusFactor.Value
	s.MedianAge, s.MedianIdle = median(ages), median(idle)
	idleBy := map[string]int{}
	for i := range r.Authors {
		r.Authors[i].IdleDays = days(s.AsOf.Sub(r.Authors[i].Last))
		idleBy[r.Authors[i].Email] = r.Authors[i].IdleDays
	}
	for _, f := range r.Files {
		if !f.Gone && idleBy[f.Owner] >= InactiveDays {
			s.Orphaned++
		}
	}

	all := make([]Change, len(commits))
	for i, c := range commits {
		all[i] = change(c, names)
	}
	r.Recent = all[:min(o.Recent, len(all))]
	largest := make([]Change, len(all))
	copy(largest, all)
	sort.SliceStable(largest, func(i, j int) bool {
		return largest[i].Added+largest[i].Deleted > largest[j].Added+largest[j].Deleted
	})
	r.Largest = largest[:min(o.Largest, len(largest))]
	if r.Solo == nil {
		r.Solo = []FileStat{}
	}
	if r.Files == nil {
		r.Files = []FileStat{}
	}
	return r
}

// LiveFiles returns the files that still seem to exist, hottest first.
func (r Report) LiveFiles() []FileStat {
	out := make([]FileStat, 0, len(r.Files))
	for _, f := range r.Files {
		if !f.Gone {
			out = append(out, f)
		}
	}
	return out
}

// AuthorName returns the display name for an e-mail, or the e-mail.
func (r Report) AuthorName(email string) string {
	for _, a := range r.Authors {
		if a.Email == email && a.Name != "" {
			return a.Name
		}
	}
	return email
}

func change(c gitlog.Commit, names map[string]string) Change {
	name := names[c.Email]
	if name == "" {
		name = c.Author
	}
	return Change{
		Hash: c.Short(), Author: name, Email: c.Email, When: c.When, Subject: c.Subject,
		Files: len(c.Files), Added: c.Added(), Deleted: c.Deleted(), Paths: paths(c),
	}
}

func median(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	return s[len(s)/2]
}

// maxPaths bounds the file list kept on a summarised commit.
const maxPaths = 24

func paths(c gitlog.Commit) []string {
	out := make([]string, 0, min(len(c.Files), maxPaths))
	for _, f := range c.Files {
		if len(out) == maxPaths {
			break
		}
		out = append(out, f.Path)
	}
	return out
}
