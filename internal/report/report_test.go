package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/melisakumral/gitpulse/internal/analysis"
	"github.com/melisakumral/gitpulse/internal/gitlog"
)

func demo(t *testing.T) analysis.Report {
	t.Helper()
	cs, err := gitlog.ParseFile("../../testdata/demo.log")
	if err != nil {
		t.Fatal(err)
	}
	return analysis.Build(gitlog.FollowRenames(cs), analysis.Options{})
}

func TestParseFormat(t *testing.T) {
	for in, want := range map[string]Format{"": Table, "TABLE": Table, "json": JSON, "md": Markdown, "markdown": Markdown} {
		got, err := ParseFormat(in)
		if err != nil || got != want {
			t.Errorf("ParseFormat(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseFormat("yaml"); err == nil {
		t.Error("yaml accepted")
	}
}

func TestScanTable(t *testing.T) {
	var b bytes.Buffer
	if err := Scan(&b, demo(t), Table, 5); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"Summary", "bus factor", "Hotspots", "internal/api/handler.go", "Authors", "Alice", "Largest commits"} {
		if !strings.Contains(out, want) {
			t.Errorf("scan table lacks %q", want)
		}
	}
	if n := strings.Count(out, "  1  "); n < 1 {
		t.Error("hotspot rank column missing")
	}
}

func TestHotspotsLimitAndJSON(t *testing.T) {
	r := demo(t)
	var b bytes.Buffer
	if err := Hotspots(&b, r, JSON, 3); err != nil {
		t.Fatal(err)
	}
	var files []analysis.FileStat
	if err := json.Unmarshal(b.Bytes(), &files); err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].Path != r.LiveFiles()[0].Path {
		t.Errorf("json hotspots: %d, first %q", len(files), files[0].Path)
	}
	for _, f := range files {
		if f.Gone {
			t.Errorf("deleted file listed: %s", f.Path)
		}
	}
}

func TestOwnersMarkdown(t *testing.T) {
	var b bytes.Buffer
	if err := Owners(&b, demo(t), Markdown, 0); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"### Bus factor", "### Authors", "### Single-owner files", "| author | commits |", "---:|", "Dave"} {
		if !strings.Contains(out, want) {
			t.Errorf("owners markdown lacks %q", want)
		}
	}
}

func TestOwnersJSON(t *testing.T) {
	var b bytes.Buffer
	if err := Owners(&b, demo(t), JSON, 2); err != nil {
		t.Fatal(err)
	}
	var o OwnersJSON
	if err := json.Unmarshal(b.Bytes(), &o); err != nil {
		t.Fatal(err)
	}
	if o.BusFactor.Value < 1 || len(o.Solo) != 2 || len(o.Authors) != 5 {
		t.Errorf("owners json: %+v", o)
	}
}

func TestEmptyReport(t *testing.T) {
	r := analysis.Build(nil, analysis.Options{})
	for _, f := range []Format{Table, Markdown, JSON} {
		var b bytes.Buffer
		if err := Scan(&b, r, f, 10); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if f == Table && !strings.Contains(b.String(), "(none)") {
			t.Errorf("empty table lacks placeholder: %s", b.String())
		}
		if f == Markdown && !strings.Contains(b.String(), "_None._") {
			t.Errorf("empty markdown lacks placeholder")
		}
		if f == JSON && !strings.Contains(b.String(), `"hotspots": []`) {
			t.Errorf("empty json hotspots not a list: %s", b.String())
		}
	}
}

func TestHelpers(t *testing.T) {
	if mdEscape("a|b\nc\\") != `a\|b c\\` {
		t.Errorf("mdEscape: %q", mdEscape("a|b\nc\\"))
	}
	if bar(0) != ".........." || bar(1) != "##########" || bar(0.46) != "#####....." || bar(2) != "##########" {
		t.Errorf("bar: %q %q", bar(0.46), bar(2))
	}
	if pct(0.666) != "67%" {
		t.Errorf("pct: %s", pct(0.666))
	}
	if ago(0) != "today" || ago(1) != "1 day ago" || ago(12) != "12 days ago" || ago(120) != "3 months ago" {
		t.Errorf("ago: %s %s", ago(12), ago(120))
	}
	if busiest([7]int{}) != "-" || busiest([7]int{1, 5, 2}) != "Tue (5 commits)" {
		t.Errorf("busiest: %s", busiest([7]int{1, 5, 2}))
	}
}
