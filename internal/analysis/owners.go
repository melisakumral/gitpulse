package analysis

import (
	"sort"
	"time"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

// KeeperShare is the share of a file's commits that makes an author one
// of its keepers: someone who knows the file well enough to maintain it.
// The top author is always a keeper.
const KeeperShare = 0.25

// SoloShare is the top-author share above which a file counts as known
// by one person only.
const SoloShare = 0.8

// AuthorStat sums one author's work.
type AuthorStat struct {
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	Commits  int       `json:"commits"`
	Added    int       `json:"added"`
	Deleted  int       `json:"deleted"`
	Share    float64   `json:"share"` // fraction of all commits
	Files    int       `json:"files"` // live files touched
	Owned    int       `json:"owned"` // live files where this author is the top author
	Kept     int       `json:"kept"`  // live files where this author is a keeper
	Solo     int       `json:"solo"`  // live files only this author knows
	First    time.Time `json:"first"`
	Last     time.Time `json:"last"`
	IdleDays int       `json:"idleDays"` // since the last commit, set by Build
}

// BusFactor is the smallest number of authors whose departure would leave
// more than half of the live files without a keeper.
type BusFactor struct {
	Value   int      `json:"value"`
	Authors []string `json:"authors"` // e-mails, in the order they were removed
	Files   int      `json:"files"`   // live files considered
}

// Keepers returns the e-mails of a file's keepers, top author first.
func Keepers(f FileStat) []string {
	var out []string
	for i, a := range f.Authors {
		if i == 0 || a.Share >= KeeperShare {
			out = append(out, a.Email)
		}
	}
	return out
}

// Solo reports whether one person knows the file: the top author made at
// least SoloShare of its commits.
func Solo(f FileStat) bool { return f.OwnerShare() >= SoloShare }

// Authors sums commits per author and attributes file ownership.
func Authors(commits []gitlog.Commit, files []FileStat, names map[string]string) []AuthorStat {
	acc := map[string]*AuthorStat{}
	get := func(email string) *AuthorStat {
		a := acc[email]
		if a == nil {
			a = &AuthorStat{Email: email, Name: names[email]}
			acc[email] = a
		}
		return a
	}
	for _, c := range commits {
		a := get(c.Email)
		a.Commits++
		a.Added += c.Added()
		a.Deleted += c.Deleted()
		if a.First.IsZero() || c.When.Before(a.First) {
			a.First = c.When
		}
		if c.When.After(a.Last) {
			a.Last = c.When
		}
	}
	for _, f := range files {
		if f.Gone {
			continue
		}
		for _, sh := range f.Authors {
			get(sh.Email).Files++
		}
		get(f.Owner).Owned++
		for _, k := range Keepers(f) {
			get(k).Kept++
		}
		if Solo(f) {
			get(f.Owner).Solo++
		}
	}
	out := make([]AuthorStat, 0, len(acc))
	for _, a := range acc {
		if len(commits) > 0 {
			a.Share = round3(float64(a.Commits) / float64(len(commits)))
		}
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Commits != out[j].Commits {
			return out[i].Commits > out[j].Commits
		}
		return out[i].Email < out[j].Email
	})
	return out
}

// ComputeBusFactor removes authors one at a time, always the one who
// keeps the most still-covered files, until more than half of the live
// files have lost every keeper. The number removed is the bus factor.
func ComputeBusFactor(files []FileStat) BusFactor {
	var keepers [][]string
	for _, f := range files {
		if !f.Gone {
			keepers = append(keepers, Keepers(f))
		}
	}
	bf := BusFactor{Files: len(keepers)}
	if len(keepers) == 0 {
		return bf
	}
	removed := map[string]bool{}
	for {
		orphaned := 0
		load := map[string]int{}
		for _, ks := range keepers {
			alive := false
			for _, k := range ks {
				if !removed[k] {
					alive = true
					load[k]++
				}
			}
			if !alive {
				orphaned++
			}
		}
		if orphaned*2 > len(keepers) || len(load) == 0 {
			bf.Value = len(bf.Authors)
			return bf
		}
		best, bestN := "", -1
		for k, n := range load {
			if n > bestN || (n == bestN && k < best) {
				best, bestN = k, n
			}
		}
		removed[best] = true
		bf.Authors = append(bf.Authors, best)
	}
}

// SoloFiles returns the live files that only one person knows, hottest
// first.
func SoloFiles(files []FileStat) []FileStat {
	var out []FileStat
	for _, f := range files {
		if !f.Gone && Solo(f) {
			out = append(out, f)
		}
	}
	SortByScore(out)
	return out
}
