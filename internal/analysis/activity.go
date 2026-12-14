package analysis

import (
	"time"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

// Week is the activity of one calendar week, Monday to Sunday.
type Week struct {
	Start   string `json:"start"` // Monday, 2006-01-02
	Commits int    `json:"commits"`
	Churn   int    `json:"churn"`
	Authors int    `json:"authors"`
}

// Activity is when the team works. Days and hours are in each author's
// own time zone, as recorded in the commit.
type Activity struct {
	Weeks     []Week     `json:"weeks"`
	Punchcard [7][24]int `json:"punchcard"` // [weekday][hour], Monday = 0
	Weekdays  [7]int     `json:"weekdays"`  // Monday = 0
	Hours     [24]int    `json:"hours"`
}

// Bucket counts files in one age range.
type Bucket struct {
	Label string `json:"label"`
	Files int    `json:"files"`
}

// mondayIndex maps time.Weekday (Sunday = 0) to Monday = 0.
func mondayIndex(d time.Weekday) int { return (int(d) + 6) % 7 }

// civil returns the author-local calendar date as a UTC midnight, so
// date arithmetic is free of daylight-saving jumps.
func civil(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func weekStart(t time.Time) time.Time {
	day := civil(t)
	return day.AddDate(0, 0, -mondayIndex(day.Weekday()))
}

// Activities groups commits by week, weekday and hour. Weeks without
// commits between the first and the last are included with zero counts.
func Activities(commits []gitlog.Commit) Activity {
	var a Activity
	if len(commits) == 0 {
		a.Weeks = []Week{}
		return a
	}
	type acc struct {
		w       Week
		authors map[string]bool
	}
	weeks := map[time.Time]*acc{}
	var lo, hi time.Time
	for i, c := range commits {
		ws := weekStart(c.When)
		if i == 0 || ws.Before(lo) {
			lo = ws
		}
		if i == 0 || ws.After(hi) {
			hi = ws
		}
		w := weeks[ws]
		if w == nil {
			w = &acc{authors: map[string]bool{}}
			weeks[ws] = w
		}
		w.w.Commits++
		w.w.Churn += c.Churn()
		w.authors[c.Email] = true
		wd, h := mondayIndex(c.When.Weekday()), c.When.Hour()
		a.Punchcard[wd][h]++
		a.Weekdays[wd]++
		a.Hours[h]++
	}
	for ws := lo; !ws.After(hi); ws = ws.AddDate(0, 0, 7) {
		wk := Week{Start: ws.Format("2006-01-02")}
		if w := weeks[ws]; w != nil {
			wk.Commits, wk.Churn, wk.Authors = w.w.Commits, w.w.Churn, len(w.authors)
		}
		a.Weeks = append(a.Weeks, wk)
	}
	return a
}

// ageEdges are the upper bounds, in days, of the age buckets.
var ageEdges = []struct {
	max   int
	label string
}{
	{30, "< 1 month"},
	{90, "1-3 months"},
	{180, "3-6 months"},
	{365, "6-12 months"},
	{1 << 30, "> 1 year"},
}

// AgeBuckets counts live files by age since their first change, or, with
// idle set, by time since their last change.
func AgeBuckets(files []FileStat, idle bool) []Bucket {
	out := make([]Bucket, len(ageEdges))
	for i, e := range ageEdges {
		out[i].Label = e.label
	}
	for _, f := range files {
		if f.Gone {
			continue
		}
		d := f.AgeDays
		if idle {
			d = f.IdleDays
		}
		for i, e := range ageEdges {
			if d < e.max {
				out[i].Files++
				break
			}
		}
	}
	return out
}
