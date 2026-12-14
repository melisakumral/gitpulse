package gitlog

import "testing"

func TestSplitRename(t *testing.T) {
	cases := []struct {
		in, old, new string
		ok           bool
	}{
		{"a.go", "", "", false},
		{"old.go => new.go", "old.go", "new.go", true},
		{"src/{a => b}/x.go", "src/a/x.go", "src/b/x.go", true},
		{"src/{ => sub}/x.go", "src/x.go", "src/sub/x.go", true},
		{"src/{sub => }/x.go", "src/sub/x.go", "src/x.go", true},
		{"{a => b}/x.go", "a/x.go", "b/x.go", true},
		{"docs/{x}.md", "", "", false},
	}
	for _, c := range cases {
		o, n, ok := SplitRename(c.in)
		if ok != c.ok || o != c.old || n != c.new {
			t.Errorf("SplitRename(%q) = %q, %q, %v; want %q, %q, %v", c.in, o, n, ok, c.old, c.new, c.ok)
		}
	}
}

func TestFollowRenames(t *testing.T) {
	cs, err := ParseFile("../../testdata/small.log")
	if err != nil {
		t.Fatal(err)
	}
	FollowRenames(cs)
	n := 0
	for _, c := range cs {
		for _, f := range c.Files {
			if f.Path == "internal/lexer.go" {
				t.Errorf("%s still names the old path", c.Short())
			}
			if f.Path == "internal/parse/lexer.go" {
				n++
			}
		}
	}
	if n != 3 {
		t.Errorf("history under the new name: %d changes, want 3", n)
	}
}

func TestFollowRenamesChain(t *testing.T) {
	// newest first: b -> c, then a -> b, then an edit to a
	cs := []Commit{
		{Files: []FileChange{{Path: "c.go", OldPath: "b.go"}}},
		{Files: []FileChange{{Path: "b.go", OldPath: "a.go"}}},
		{Files: []FileChange{{Path: "a.go", Added: 3}}},
	}
	FollowRenames(cs)
	if p := cs[2].Files[0].Path; p != "c.go" {
		t.Errorf("chained rename: %q, want c.go", p)
	}
}
