package analysis

import (
	"encoding/json"
	"testing"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

func TestBuildSummary(t *testing.T) {
	r := Build(sample(), Options{Largest: 2, Recent: 3})
	s := r.Summary
	if s.Commits != 6 || s.Authors != 3 || s.Files != 3 || s.GoneFiles != 1 {
		t.Errorf("counts: %+v", s)
	}
	if s.Added != 281 || s.Deleted != 39 || s.SpanDays != 9 {
		t.Errorf("lines/span: %+v", s)
	}
	if !s.AsOf.Equal(s.Last) {
		t.Errorf("asOf defaults to the newest commit: %v vs %v", s.AsOf, s.Last)
	}
	if s.BusFactor != r.BusFactor.Value || s.SoloFiles != len(r.Solo) || s.Hotspots < 1 || s.Orphaned != 0 {
		t.Errorf("derived: %+v", s)
	}
	if len(r.Largest) != 2 || r.Largest[0].Added+r.Largest[0].Deleted != 104 {
		t.Errorf("largest: %+v", r.Largest)
	}
	if len(r.Recent) != 3 || r.Recent[0].Author != "b" || r.Recent[0].Hash != "abcdef01" || r.Recent[0].Paths[0] != "api/handler.go" {
		t.Errorf("recent: %+v", r.Recent)
	}
	if len(r.LiveFiles()) != 3 || r.AuthorName("carol@example.com") != "c" || r.AuthorName("x@example.com") != "x@example.com" {
		t.Error("helpers")
	}
	if r.Tree == nil || r.Tree.Files != 3 {
		t.Errorf("tree: %+v", r.Tree)
	}
}

func TestBuildEmptyMarshals(t *testing.T) {
	r := Build(nil, Options{})
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"files", "solo", "recent", "largest"} {
		if v, ok := back[k].([]any); !ok || len(v) != 0 {
			t.Errorf("%s should be an empty list, got %#v", k, back[k])
		}
	}
}

func TestBuildDemoLog(t *testing.T) {
	cs, err := gitlog.ParseFile("../../testdata/demo.log")
	if err != nil {
		t.Fatal(err)
	}
	r := Build(gitlog.FollowRenames(cs), Options{})
	if r.Summary.Commits < 100 || r.Summary.Authors != 5 {
		t.Errorf("demo summary: %+v", r.Summary)
	}
	if r.Summary.BusFactor < 1 || r.Summary.BusFactor > 3 || r.Summary.SoloFiles == 0 || r.Summary.Orphaned == 0 {
		t.Errorf("demo should show ownership risk: %+v", r.Summary)
	}
	for _, a := range r.Authors {
		if len(a.Email) < 12 || a.Email[len(a.Email)-12:] != "@example.com" {
			t.Errorf("demo author outside example.com: %s", a.Email)
		}
	}
}

func TestMedian(t *testing.T) {
	if median(nil) != 0 || median([]int{3, 1, 2}) != 2 || median([]int{4, 1}) != 4 {
		t.Error("median")
	}
}
