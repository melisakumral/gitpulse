package gitlog

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestArgs(t *testing.T) {
	got := Args(Options{})
	want := []string{"-C", ".", "-c", "core.quotepath=off", "log", "--numstat", "--no-color",
		"--date=iso-strict", "--format=" + Format, "--no-merges", "--end-of-options", "HEAD"}
	if !slices.Equal(got, want) {
		t.Errorf("defaults:\n got %q\nwant %q", got, want)
	}
	got = Args(Options{Repo: "/src/app", Since: "6 months ago", Until: "2026-06-01", Max: 50,
		Rev: "main", Merges: true, Pathspec: []string{"internal"}})
	line := strings.Join(got, " ")
	for _, part := range []string{"-C /src/app", "--since=6 months ago", "--until=2026-06-01",
		"--max-count=50", "--end-of-options main -- internal"} {
		if !strings.Contains(line, part) {
			t.Errorf("missing %q in %q", part, line)
		}
	}
	if slices.Contains(got, "--no-merges") {
		t.Error("--no-merges with Merges set")
	}
}

func TestRunWithoutGit(t *testing.T) {
	old := lookPath
	defer func() { lookPath = old }()
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	_, err := Run(context.Background(), Options{})
	if !errors.Is(err, ErrGitNotFound) {
		t.Fatalf("got %v, want ErrGitNotFound", err)
	}
	if !strings.Contains(err.Error(), "-log") {
		t.Errorf("error does not point to -log: %v", err)
	}
}

func TestRunNotARepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	_, err := Run(context.Background(), Options{Repo: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "git log failed") {
		t.Errorf("got %v", err)
	}
}

func TestRunRealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.name=Test Example", "-c", "user.email=test@example.com",
			"-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("a.txt", "one\ntwo\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	git("mv", "a.txt", "b.txt")
	write("b.txt", "one\ntwo\nthree\n")
	git("add", ".")
	git("commit", "-q", "-m", "rename and grow")

	cs, err := Run(context.Background(), Options{Repo: dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].Subject != "rename and grow" || cs[1].Author != "Test Example" {
		t.Fatalf("commits: %+v", cs)
	}
	for _, c := range cs {
		for _, f := range c.Files {
			if f.Path != "b.txt" {
				t.Errorf("%s: path %q, want b.txt after following the rename", c.Subject, f.Path)
			}
		}
	}
}
