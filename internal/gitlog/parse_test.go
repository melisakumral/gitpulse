package gitlog

import (
	"errors"
	"strings"
	"testing"
)

func TestParseFixture(t *testing.T) {
	cs, err := ParseFile("../../testdata/small.log")
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 5 {
		t.Fatalf("got %d commits, want 5", len(cs))
	}
	first := cs[0]
	if first.Author != "Bob Example" || first.Email != "bob@example.com" || first.Short() != "9f1c2e7a" {
		t.Errorf("header: %+v", first)
	}
	if got := first.When.Format("2006-01-02 15:04 -0700"); got != "2026-03-10 16:45 +0100" {
		t.Errorf("author offset lost: %s", got)
	}
	if first.Added() != 16 || first.Deleted() != 3 || first.Churn() != 19 {
		t.Errorf("totals: +%d -%d", first.Added(), first.Deleted())
	}
	ren := first.Files[0]
	if ren.Path != "internal/parse/lexer.go" || ren.OldPath != "internal/lexer.go" {
		t.Errorf("rename: %+v", ren)
	}
	logo := cs[1].Files[0]
	if !logo.Binary || logo.Churn() != 0 || logo.Path != "docs/logo.png" {
		t.Errorf("binary: %+v", logo)
	}
	if p := cs[1].Files[2].Path; p != "docs/café notes.md" {
		t.Errorf("quoted path not unquoted: %q", p)
	}
	if cs[2].Email != "alice@example.com" {
		t.Errorf("e-mail not lower-cased: %q", cs[2].Email)
	}
	last := cs[4]
	if len(last.Files) != 0 || last.Subject != "docs: empty commit with tabs\tin subject" {
		t.Errorf("empty commit: %+v", last)
	}
}

func TestParseCRLF(t *testing.T) {
	in := "commit\tabcdef1\tA\ta@example.com\t2026-01-02T03:04:05Z\ts\r\n\r\n1\t2\tx.go\r\n"
	cs, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Files[0].Path != "x.go" || cs[0].Files[0].Deleted != 2 {
		t.Errorf("got %+v", cs)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"orphan file line": "1\t2\tx.go\n",
		"bad hash":         "commit\tnothex!\tA\ta@example.com\t2026-01-02T03:04:05Z\ts\n",
		"short header":     "commit\tabcdef1\tA\n",
		"bad date":         "commit\tabcdef1\tA\ta@example.com\tyesterday\ts\n",
		"bad counts":       "commit\tabcdef1\tA\ta@example.com\t2026-01-02T03:04:05Z\ts\nx\t1\tf.go\n",
		"negative":         "commit\tabcdef1\tA\ta@example.com\t2026-01-02T03:04:05Z\ts\n-1\t1\tf.go\n",
		"missing path":     "commit\tabcdef1\tA\ta@example.com\t2026-01-02T03:04:05Z\ts\n1\t1\n",
	}
	for name, in := range cases {
		_, err := Parse(strings.NewReader(in))
		var pe *ParseError
		if !errors.As(err, &pe) {
			t.Errorf("%s: want ParseError, got %v", name, err)
			continue
		}
		if pe.Line < 1 || !strings.Contains(pe.Error(), "line ") {
			t.Errorf("%s: error lacks line: %v", name, pe)
		}
	}
}

func TestParseEmpty(t *testing.T) {
	cs, err := Parse(strings.NewReader("\n\n"))
	if err != nil || len(cs) != 0 {
		t.Errorf("got %v, %v", cs, err)
	}
}

func TestParseFileMissing(t *testing.T) {
	if _, err := ParseFile("../../testdata/does-not-exist.log"); err == nil {
		t.Error("missing file accepted")
	}
}
