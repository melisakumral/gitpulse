package report

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/melisakumral/gitpulse/internal/analysis"
)

const day = "2006-01-02"

// ScanJSON is the JSON shape of the scan report.
type ScanJSON struct {
	Summary   analysis.Summary      `json:"summary"`
	Hotspots  []analysis.FileStat   `json:"hotspots"`
	Authors   []analysis.AuthorStat `json:"authors"`
	BusFactor analysis.BusFactor    `json:"busFactor"`
	Largest   []analysis.Change     `json:"largest"`
	Weekdays  [7]int                `json:"weekdays"`
	Hours     [24]int               `json:"hours"`
	Ages      []analysis.Bucket     `json:"ages"`
}

// OwnersJSON is the JSON shape of the owners report.
type OwnersJSON struct {
	BusFactor analysis.BusFactor    `json:"busFactor"`
	Authors   []analysis.AuthorStat `json:"authors"`
	Solo      []analysis.FileStat   `json:"solo"`
	Orphaned  int                   `json:"orphaned"`
}

func limit[T any](xs []T, n int) []T {
	if n > 0 && len(xs) > n {
		return xs[:n]
	}
	if xs == nil {
		return []T{}
	}
	return xs
}

var weekdays = [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// Scan writes the overall check-up: headline numbers, the hottest files,
// the authors and the largest commits.
func Scan(w io.Writer, r analysis.Report, f Format, top int) error {
	hot := limit(r.LiveFiles(), top)
	if f == JSON {
		return writeJSON(w, ScanJSON{
			Summary: r.Summary, Hotspots: hot, Authors: r.Authors, BusFactor: r.BusFactor,
			Largest: r.Largest, Weekdays: r.Activity.Weekdays, Hours: r.Activity.Hours, Ages: r.Ages,
		})
	}
	s := r.Summary
	summary := grid{
		title:  "Summary",
		header: []string{"metric", "value"},
		right:  map[int]bool{1: true},
		rows: [][]string{
			{"commits", strconv.Itoa(s.Commits)},
			{"authors", strconv.Itoa(s.Authors)},
			{"files", fmt.Sprintf("%d live, %d deleted", s.Files, s.GoneFiles)},
			{"lines", fmt.Sprintf("+%d -%d", s.Added, s.Deleted)},
			{"period", fmt.Sprintf("%s to %s (%d days)", s.First.Format(day), s.Last.Format(day), s.SpanDays)},
			{"hotspots", strconv.Itoa(s.Hotspots)},
			{"bus factor", strconv.Itoa(s.BusFactor)},
			{"single-owner files", strconv.Itoa(s.SoloFiles)},
			{"files of inactive owners", strconv.Itoa(s.Orphaned)},
			{"median file age", fmt.Sprintf("%d days", s.MedianAge)},
			{"busiest weekday", busiest(r.Activity.Weekdays)},
		},
	}
	parts := []grid{summary, hotGrid("Hotspots", hot, r), authorGrid(r.Authors), changeGrid(r.Largest)}
	return render(w, f, parts)
}

// Hotspots writes the most frequently changed files.
func Hotspots(w io.Writer, r analysis.Report, f Format, top int) error {
	hot := limit(r.LiveFiles(), top)
	if f == JSON {
		return writeJSON(w, hot)
	}
	return render(w, f, []grid{hotGrid("", hot, r)})
}

// Owners writes authorship: who owns how much, the bus factor and the
// files only one person knows.
func Owners(w io.Writer, r analysis.Report, f Format, top int) error {
	solo := limit(r.Solo, top)
	if f == JSON {
		return writeJSON(w, OwnersJSON{BusFactor: r.BusFactor, Authors: r.Authors, Solo: solo, Orphaned: r.Summary.Orphaned})
	}
	var names []string
	for _, e := range r.BusFactor.Authors {
		names = append(names, r.AuthorName(e))
	}
	bus := grid{
		title:  "Bus factor",
		header: []string{"value", "files", "authors whose loss orphans most files"},
		rows:   [][]string{{strconv.Itoa(r.BusFactor.Value), strconv.Itoa(r.BusFactor.Files), joinOr(names)}},
	}
	sg := grid{title: "Single-owner files", header: []string{"file", "owner", "share", "commits", "owner idle"}, right: map[int]bool{2: true, 3: true}}
	idle := map[string]int{}
	for _, a := range r.Authors {
		idle[a.Email] = a.IdleDays
	}
	for _, fs := range solo {
		sg.rows = append(sg.rows, []string{fs.Path, r.AuthorName(fs.Owner), pct(fs.OwnerShare()),
			strconv.Itoa(fs.Commits), fmt.Sprintf("%dd", idle[fs.Owner])})
	}
	return render(w, f, []grid{bus, authorGrid(r.Authors), sg})
}

func render(w io.Writer, f Format, parts []grid) error {
	for i, g := range parts {
		if i > 0 {
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
		}
		var err error
		if f == Markdown {
			err = g.markdown(w)
		} else {
			err = g.table(w)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func hotGrid(title string, files []analysis.FileStat, r analysis.Report) grid {
	g := grid{
		title:  title,
		header: []string{"#", "file", "commits", "churn", "heat", "owner", "share", "last change"},
		right:  map[int]bool{0: true, 2: true, 3: true, 6: true},
	}
	for i, f := range files {
		g.rows = append(g.rows, []string{
			strconv.Itoa(i + 1), f.Path, strconv.Itoa(f.Commits), strconv.Itoa(f.Churn),
			bar(f.Heat), r.AuthorName(f.Owner), pct(f.OwnerShare()), ago(f.IdleDays),
		})
	}
	return g
}

func authorGrid(as []analysis.AuthorStat) grid {
	g := grid{
		title:  "Authors",
		header: []string{"author", "commits", "share", "lines", "files owned", "single-owner", "last commit"},
		right:  map[int]bool{1: true, 2: true, 4: true, 5: true},
	}
	for _, a := range as {
		name := a.Name
		if name == "" {
			name = a.Email
		}
		g.rows = append(g.rows, []string{
			name, strconv.Itoa(a.Commits), pct(a.Share), fmt.Sprintf("+%d -%d", a.Added, a.Deleted),
			strconv.Itoa(a.Owned), strconv.Itoa(a.Solo), a.Last.Format(day),
		})
	}
	return g
}

func changeGrid(cs []analysis.Change) grid {
	g := grid{
		title:  "Largest commits",
		header: []string{"commit", "author", "date", "files", "lines", "subject"},
		right:  map[int]bool{3: true},
	}
	for _, c := range cs {
		g.rows = append(g.rows, []string{
			c.Hash, c.Author, c.When.Format(day), strconv.Itoa(c.Files),
			fmt.Sprintf("+%d -%d", c.Added, c.Deleted), c.Subject,
		})
	}
	return g
}

func busiest(days [7]int) string {
	best := 0
	for i, n := range days {
		if n > days[best] {
			best = i
		}
	}
	if days[best] == 0 {
		return "-"
	}
	return fmt.Sprintf("%s (%d commits)", weekdays[best], days[best])
}

func ago(days int) string {
	switch {
	case days == 0:
		return "today"
	case days == 1:
		return "1 day ago"
	case days < 60:
		return fmt.Sprintf("%d days ago", days)
	}
	return fmt.Sprintf("%d months ago", int(float64(days)/30.44))
}

func joinOr(xs []string) string {
	if len(xs) == 0 {
		return "-"
	}
	return strings.Join(xs, ", ")
}

