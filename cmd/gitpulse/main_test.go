package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

const demo = "../../testdata/demo.log"

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestUsageAndVersion(t *testing.T) {
	code, out, _ := runCLI()
	if code != 0 || !strings.Contains(out, "gitpulse scan") || !strings.Contains(out, "gitpulse serve") {
		t.Errorf("usage: %d %s", code, out)
	}
	if code, out, _ := runCLI("version"); code != 0 || !strings.HasPrefix(out, "gitpulse ") {
		t.Errorf("version: %d %q", code, out)
	}
	if code, _, errs := runCLI("frobnicate"); code != 2 || !strings.Contains(errs, "unknown command") {
		t.Errorf("unknown: %d %q", code, errs)
	}
	if code, _, _ := runCLI("scan", "-h"); code != 0 {
		t.Errorf("-h: %d", code)
	}
}

func TestScanFromLog(t *testing.T) {
	code, out, errs := runCLI("scan", "-log", demo, "-top", "3")
	if code != 0 {
		t.Fatalf("scan: %d %s", code, errs)
	}
	for _, want := range []string{"Summary", "265", "Hotspots", "internal/api/handler.go", "Largest commits"} {
		if !strings.Contains(out, want) {
			t.Errorf("scan output lacks %q", want)
		}
	}
}

func TestHotspotsJSONAndFlagsAfterArgs(t *testing.T) {
	code, out, errs := runCLI("hotspots", "-log", demo, "-format", "json", "-top", "4")
	if code != 0 {
		t.Fatalf("hotspots: %d %s", code, errs)
	}
	var files []map[string]any
	if err := json.Unmarshal([]byte(out), &files); err != nil || len(files) != 4 {
		t.Fatalf("json: %v, %d files", err, len(files))
	}
	if code, _, errs := runCLI("hotspots", "-format", "yaml", "-log", demo); code != 1 || !strings.Contains(errs, "unknown format") {
		t.Errorf("bad format: %d %q", code, errs)
	}
	if code, _, errs := runCLI("hotspots", "a", "b"); code != 1 || !strings.Contains(errs, "too many arguments") {
		t.Errorf("extra args: %d %q", code, errs)
	}
}

func TestOwnersGate(t *testing.T) {
	code, out, _ := runCLI("owners", "-log", demo, "-format", "markdown")
	if code != 0 || !strings.Contains(out, "### Bus factor") {
		t.Errorf("owners: %d", code)
	}
	code, _, errs := runCLI("owners", "-log", demo, "-min-bus-factor", "9")
	if code != 3 || !strings.Contains(errs, "below 9") {
		t.Errorf("gate: %d %q", code, errs)
	}
	if code, _, _ := runCLI("owners", "-log", demo, "-min-bus-factor", "1"); code != 0 {
		t.Errorf("gate passes: %d", code)
	}
}

func TestSavedLogFilters(t *testing.T) {
	_, all, _ := runCLI("scan", "-log", demo, "-format", "json")
	_, some, _ := runCLI("scan", "-log", demo, "-format", "json", "-since", "2026-10-01", "-until", "2026-11-01")
	_, few, _ := runCLI("scan", "-log", demo, "-format", "json", "-max", "10")
	count := func(s string) int {
		var v struct {
			Summary struct{ Commits int } `json:"summary"`
		}
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			t.Fatal(err)
		}
		return v.Summary.Commits
	}
	if a, s, f := count(all), count(some), count(few); s <= 0 || s >= a || f != 10 {
		t.Errorf("all %d, october %d, max 10 -> %d", a, s, f)
	}
}

func TestLogFromStdin(t *testing.T) {
	src, err := os.ReadFile("../../testdata/small.log")
	if err != nil {
		t.Fatal(err)
	}
	c := common{log: "-", stdin: bytes.NewReader(src)}
	cs, err := c.commits(context.Background())
	if err != nil || len(cs) != 5 {
		t.Errorf("stdin: %d commits, %v", len(cs), err)
	}
}

func TestMissingLog(t *testing.T) {
	code, _, errs := runCLI("scan", "-log", "../../testdata/none.log")
	if code != 1 || !strings.Contains(errs, "gitpulse scan:") {
		t.Errorf("missing log: %d %q", code, errs)
	}
}

func TestServeRefusesRemoteAndStdin(t *testing.T) {
	if code, _, errs := runCLI("serve", "-log", demo, "-addr", "0.0.0.0:0"); code != 1 || !strings.Contains(errs, "-allow-remote") {
		t.Errorf("remote: %d %q", code, errs)
	}
	if code, _, errs := runCLI("serve", "-log", "-"); code != 1 || !strings.Contains(errs, "standard input") {
		t.Errorf("stdin: %d %q", code, errs)
	}
}

func TestServeDemo(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	oldCtx, oldListen := serveCtx, serveListening
	defer func() { serveCtx, serveListening = oldCtx, oldListen }()
	serveCtx = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	addrc := make(chan string, 1)
	serveListening = func(a string) { addrc <- a }

	wd, _ := os.Getwd()
	if err := os.Chdir("../.."); err != nil { // -demo reads testdata/demo.log from the repository root
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()

	var out bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run([]string{"serve", "-demo", "-addr", "127.0.0.1:0", "-log-level", "error"}, &out, io.Discard)
	}()
	var addr string
	select {
	case addr = <-addrc:
	case <-time.After(10 * time.Second):
		t.Fatal("server did not start")
	}
	req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/state", nil)
	req.Header.Set("X-Gitpulse-Token", "demo")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Demo   bool   `json:"demo"`
		Source string `json:"source"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&st)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !st.Demo || st.Source != "testdata/demo.log" {
		t.Errorf("demo state: %d %+v", resp.StatusCode, st)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Errorf("serve exit %d", code)
	}
	if !strings.Contains(out.String(), "?token=demo#/overview") {
		t.Errorf("banner: %q", out.String())
	}
}
