package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/melisakumral/gitpulse/internal/gitlog"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func demoLoader(t *testing.T) func(context.Context) ([]gitlog.Commit, error) {
	t.Helper()
	return func(context.Context) ([]gitlog.Commit, error) {
		cs, err := gitlog.ParseFile("../../testdata/demo.log")
		if err != nil {
			return nil, err
		}
		return gitlog.FollowRenames(cs), nil
	}
}

func newTest(t *testing.T, cfg Config) *Server {
	t.Helper()
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:0"
	}
	if cfg.Token == "" {
		cfg.Token = "secret"
	}
	if cfg.Load == nil {
		cfg.Load = demoLoader(t)
	}
	cfg.Logger = quiet()
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheckBind(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:7979", "[::1]:80", "localhost:1"} {
		if err := CheckBind(ok, false); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"0.0.0.0:7979", "192.0.2.10:80", ":7979"} {
		if err := CheckBind(bad, false); err == nil || !strings.Contains(err.Error(), "-allow-remote") {
			t.Errorf("%s accepted: %v", bad, err)
		}
		if err := CheckBind(bad, true); err != nil {
			t.Errorf("%s refused with allow-remote: %v", bad, err)
		}
	}
	if err := CheckBind("nonsense", true); err == nil {
		t.Error("address without port accepted")
	}
}

func TestNewValidates(t *testing.T) {
	if _, err := New(Config{Addr: "127.0.0.1:0"}); err == nil {
		t.Error("missing loader accepted")
	}
	s, err := New(Config{Addr: "127.0.0.1:0", Load: demoLoader(t), Logger: quiet()})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Token()) != 32 {
		t.Errorf("random token %q", s.Token())
	}
}

func TestTokenGuardAndHeaders(t *testing.T) {
	s := newTest(t, Config{})
	h := s.Handler()
	cases := []struct {
		name string
		mod  func(*http.Request)
		want int
	}{
		{"none", func(*http.Request) {}, http.StatusUnauthorized},
		{"wrong", func(r *http.Request) { r.Header.Set(TokenHeader, "nope") }, http.StatusUnauthorized},
		{"header", func(r *http.Request) { r.Header.Set(TokenHeader, "secret") }, http.StatusOK},
		{"bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer secret") }, http.StatusOK},
		{"query", func(r *http.Request) { r.URL.RawQuery = "token=secret" }, http.StatusOK},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		c.mod(req)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, rec.Code, c.want)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" || rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: headers %v", c.name, rec.Header())
		}
	}
}

func TestStateAPI(t *testing.T) {
	s := newTest(t, Config{Source: "testdata/demo.log", Demo: true})
	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Header.Set(TokenHeader, "secret")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var st State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Version != 1 || !st.Demo || st.Source != "testdata/demo.log" || st.Error != "" {
		t.Errorf("state: version %d demo %v source %q err %q", st.Version, st.Demo, st.Source, st.Error)
	}
	if st.Report.Summary.Commits < 100 || st.Report.Tree == nil || len(st.Report.Recent) == 0 {
		t.Errorf("report missing parts: %+v", st.Report.Summary)
	}
	if st.Inactive != 60 || st.HotHeat != 0.5 {
		t.Errorf("thresholds: %d %v", st.Inactive, st.HotHeat)
	}
}

func TestFileAPI(t *testing.T) {
	s := newTest(t, Config{})
	get := func(q string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/file?"+q, nil)
		req.Header.Set(TokenHeader, "secret")
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	rec := get("path=" + url.QueryEscape("internal/api/handler.go"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"commits"`) {
		t.Errorf("file: %d %s", rec.Code, rec.Body.String())
	}
	if rec := get("path=nope.go"); rec.Code != http.StatusNotFound {
		t.Errorf("missing file: %d", rec.Code)
	}
	if rec := get(""); rec.Code != http.StatusBadRequest {
		t.Errorf("empty path: %d", rec.Code)
	}
}

func TestEmbeddedUI(t *testing.T) {
	s := newTest(t, Config{})
	for _, p := range []string{"/", "/app.js", "/styles.css", "/favicon.svg"} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestReloadOnlyWhenChanged(t *testing.T) {
	var mu sync.Mutex
	cs := []gitlog.Commit{{Hash: "aaaaaaa1", Email: "a@example.com", When: time.Now()}}
	fail := false
	load := func(context.Context) ([]gitlog.Commit, error) {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			return nil, errors.New("not a git repository")
		}
		return cs, nil
	}
	s := newTest(t, Config{Load: load})
	s.Reload(context.Background(), false)
	if v := s.State().Version; v != 1 {
		t.Fatalf("unchanged history bumped version to %d", v)
	}
	mu.Lock()
	cs = append([]gitlog.Commit{{Hash: "bbbbbbb2", Email: "b@example.com", When: time.Now()}}, cs...)
	mu.Unlock()
	s.Reload(context.Background(), false)
	if st := s.State(); st.Version != 2 || st.Report.Summary.Commits != 2 {
		t.Fatalf("new commit: version %d commits %d", st.Version, st.Report.Summary.Commits)
	}
	mu.Lock()
	fail = true
	mu.Unlock()
	s.Reload(context.Background(), false)
	st := s.State()
	if st.Version != 3 || st.Error == "" || st.Report.Summary.Commits != 2 {
		t.Errorf("failed load keeps old report and reports error: %+v", st.Error)
	}
	s.Reload(context.Background(), false)
	if s.State().Version != 3 {
		t.Error("same error bumped the version")
	}
}

func TestEventsAndWatch(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "history.log")
	src, err := os.ReadFile("../../testdata/small.log")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logFile, src, 0o600); err != nil {
		t.Fatal(err)
	}
	s := newTest(t, Config{
		Load: func(context.Context) ([]gitlog.Commit, error) {
			cs, err := gitlog.ParseFile(logFile)
			return gitlog.FollowRenames(cs), err
		},
		Watch: logFile,
		Poll:  20 * time.Millisecond,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, ln) }()

	resp, err := http.Get("http://" + ln.Addr().String() + "/api/events?token=secret")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	lines := make(chan string, 32)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	waitFor := func(want string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatalf("stream closed before %q", want)
				}
				if strings.Contains(l, want) {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %q", want)
			}
		}
	}
	waitFor(`"version":1`)
	extra := "commit\tfedcba9876543210\tErin Example\terin@example.com\t2026-03-12T10:00:00+03:00\tfeat: more\n\n2\t0\tREADME.md\n"
	if err := os.WriteFile(logFile, append([]byte(extra), src...), 0o600); err != nil {
		t.Fatal(err)
	}
	waitFor(`"version":2`)
	if n := s.State().Report.Summary.Commits; n != 6 {
		t.Errorf("after reload: %d commits", n)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
}

func TestFingerprint(t *testing.T) {
	if fingerprint(nil) != "empty" {
		t.Error("empty fingerprint")
	}
	if fingerprint([]gitlog.Commit{{Hash: "abc"}, {Hash: "def"}}) != "abc/2" {
		t.Error("fingerprint format")
	}
}
