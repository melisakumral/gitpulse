package analysis

import (
	"slices"
	"testing"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

func TestKeepersAndSolo(t *testing.T) {
	f := FileStat{Authors: []Share{
		{Email: "a", Share: 0.6}, {Email: "b", Share: 0.3}, {Email: "c", Share: 0.1},
	}}
	if got := Keepers(f); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("keepers: %v", got)
	}
	if Solo(f) {
		t.Error("60% share is not solo")
	}
	f.Authors = []Share{{Email: "a", Share: 0.85}, {Email: "b", Share: 0.15}}
	if !Solo(f) || !slices.Equal(Keepers(f), []string{"a"}) {
		t.Errorf("85%% share: solo=%v keepers=%v", Solo(f), Keepers(f))
	}
	if Solo(FileStat{}) {
		t.Error("file without authors is solo")
	}
}

func TestAuthors(t *testing.T) {
	cs := sample()
	names := Names(cs)
	fs := Files(cs, names, t0.AddDate(0, 0, 10))
	as := Authors(cs, fs, names)
	if len(as) != 3 || as[0].Email != "alice@example.com" {
		t.Fatalf("authors: %+v", as)
	}
	a := as[0]
	if a.Commits != 4 || a.Added != 147 || a.Deleted != 19 || a.Share != 0.667 {
		t.Errorf("alice totals: %+v", a)
	}
	// live files: handler (alice 3/4), README (alice 2/2), db (carol 1, alice 1;
	// carol owns it on churn)
	if a.Files != 3 || a.Owned != 2 || a.Solo != 1 {
		t.Errorf("alice ownership: files %d owned %d solo %d", a.Files, a.Owned, a.Solo)
	}
	if !a.First.Equal(t0) || !a.Last.Equal(t0.AddDate(0, 0, 7)) {
		t.Errorf("alice span: %v - %v", a.First, a.Last)
	}
}

func TestBusFactorOneOwner(t *testing.T) {
	var cs []gitlog.Commit
	for i := range 6 {
		cs = append(cs, mk("alice@example.com", 10-i, fc("f"+string(rune('a'+i))+".go", 10, 0)))
	}
	cs = append(cs, mk("bob@example.com", 0, fc("fa.go", 1, 0)))
	fs := Files(cs, Names(cs), t0)
	bf := ComputeBusFactor(fs)
	if bf.Value != 1 || !slices.Equal(bf.Authors, []string{"alice@example.com"}) || bf.Files != 6 {
		t.Errorf("bus factor: %+v", bf)
	}
}

func TestBusFactorSpread(t *testing.T) {
	// four authors, each the only keeper of two files
	var cs []gitlog.Commit
	for i, who := range []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com"} {
		cs = append(cs,
			mk(who, i, fc(who+"/one.go", 5, 0)),
			mk(who, i, fc(who+"/two.go", 5, 0)))
	}
	bf := ComputeBusFactor(Files(cs, Names(cs), t0))
	if bf.Value != 3 {
		t.Errorf("want 3 (removing 3 of 4 orphans 6 of 8 files), got %+v", bf)
	}
}

func TestBusFactorEmpty(t *testing.T) {
	if bf := ComputeBusFactor(nil); bf.Value != 0 || bf.Files != 0 {
		t.Errorf("got %+v", bf)
	}
}

func TestSoloFiles(t *testing.T) {
	cs := sample()
	fs := Files(cs, Names(cs), t0)
	solo := SoloFiles(fs)
	if len(solo) != 1 || solo[0].Path != "README.md" {
		t.Errorf("solo: %+v", solo)
	}
}
