package analysis

import (
	"testing"
	"time"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

var t0 = time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC) // a Monday

// mk builds a commit; files are "path:added:deleted" triples.
func mk(email string, day int, files ...gitlog.FileChange) gitlog.Commit {
	return gitlog.Commit{
		Hash:   "abcdef0123456789",
		Author: email[:1],
		Email:  email,
		When:   t0.AddDate(0, 0, day),
		Files:  files,
	}
}

func fc(path string, a, d int) gitlog.FileChange {
	return gitlog.FileChange{Path: path, Added: a, Deleted: d}
}

// sample is newest first.
func sample() []gitlog.Commit {
	return []gitlog.Commit{
		mk("bob@example.com", 9, fc("api/handler.go", 30, 20)),
		mk("alice@example.com", 7, fc("api/handler.go", 10, 5), fc("README.md", 2, 0)),
		mk("alice@example.com", 5, fc("api/handler.go", 40, 10)),
		mk("alice@example.com", 3, fc("store/db.go", 5, 0), fc("old.txt", 0, 4)),
		mk("carol@example.com", 1, fc("store/db.go", 100, 0), fc("old.txt", 4, 0)),
		mk("alice@example.com", 0, fc("api/handler.go", 80, 0), fc("README.md", 10, 0)),
	}
}

func byPath(fs []FileStat) map[string]FileStat {
	m := map[string]FileStat{}
	for _, f := range fs {
		m[f.Path] = f
	}
	return m
}

func TestFilesSums(t *testing.T) {
	cs := sample()
	fs := Files(cs, Names(cs), t0.AddDate(0, 0, 10))
	m := byPath(fs)
	h := m["api/handler.go"]
	if h.Commits != 4 || h.Added != 160 || h.Deleted != 35 || h.Churn != 195 {
		t.Errorf("handler sums: %+v", h)
	}
	if h.AgeDays != 10 || h.IdleDays != 1 {
		t.Errorf("handler age %d idle %d", h.AgeDays, h.IdleDays)
	}
	if h.Owner != "alice@example.com" || h.OwnerShare() != 0.75 || len(h.Authors) != 2 {
		t.Errorf("handler owner: %+v", h.Authors)
	}
	if h.Authors[0].Name != "a" {
		t.Errorf("author name: %q", h.Authors[0].Name)
	}
	if fs[0].Path != "api/handler.go" || fs[0].Heat != 1 {
		t.Errorf("hottest: %s heat %v", fs[0].Path, fs[0].Heat)
	}
	if !m["old.txt"].Gone || m["store/db.go"].Gone {
		t.Errorf("gone detection: old=%v db=%v", m["old.txt"].Gone, m["store/db.go"].Gone)
	}
}

func TestFilesOrderAndHeat(t *testing.T) {
	cs := sample()
	fs := Files(cs, Names(cs), t0)
	for i := 1; i < len(fs); i++ {
		if fs[i].Score > fs[i-1].Score {
			t.Errorf("not sorted at %d: %v > %v", i, fs[i].Score, fs[i-1].Score)
		}
		if fs[i].Heat < 0 || fs[i].Heat > 1 {
			t.Errorf("heat out of range: %v", fs[i].Heat)
		}
	}
	if fs[0].AgeDays != 0 {
		t.Errorf("asOf before history must clamp to zero, got %d", fs[0].AgeDays)
	}
}

func TestFilesDuplicatePathInCommit(t *testing.T) {
	cs := []gitlog.Commit{mk("a@example.com", 0, fc("x.go", 1, 0), fc("x.go", 2, 0))}
	f := Files(cs, Names(cs), t0)[0]
	if f.Commits != 1 || f.Added != 3 {
		t.Errorf("got %+v", f)
	}
}

func TestFilesBinary(t *testing.T) {
	cs := []gitlog.Commit{
		mk("a@example.com", 1, gitlog.FileChange{Path: "logo.png", Binary: true}),
		mk("a@example.com", 0, gitlog.FileChange{Path: "logo.png", Binary: true}),
	}
	f := Files(cs, Names(cs), t0)[0]
	if !f.Binary || f.Gone || f.Score != 2 {
		t.Errorf("binary: %+v", f)
	}
}

func TestNamesNewest(t *testing.T) {
	cs := []gitlog.Commit{
		{Email: "a@example.com", Author: "Alice Example"},
		{Email: "a@example.com", Author: "alice"},
	}
	if n := Names(cs)["a@example.com"]; n != "Alice Example" {
		t.Errorf("got %q", n)
	}
}
