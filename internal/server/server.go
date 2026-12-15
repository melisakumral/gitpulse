// Package server hosts the gitpulse dashboard: the embedded UI, a JSON
// API and a server-sent event stream, behind a token guard.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/melisakumral/gitpulse/internal/analysis"
	"github.com/melisakumral/gitpulse/internal/gitlog"
)

// TokenHeader carries the access token on API requests.
const TokenHeader = "X-Gitpulse-Token" // #nosec G101 -- a header name, not a secret

// Config configures a Server.
type Config struct {
	Addr        string
	Token       string // random when empty
	AllowRemote bool
	// Load reads the history, newest first with renames followed. It is
	// called at start, when the watched log file changes and on every
	// refresh tick.
	Load    func(ctx context.Context) ([]gitlog.Commit, error)
	Options func() analysis.Options // analysis options per rebuild; zero options when nil
	Source  string                  // shown in the dashboard: repository path or log file
	Demo    bool                    // the history is the bundled demo log
	Watch   string                  // saved log file to poll for changes; empty disables
	Poll    time.Duration           // watch poll interval (default 2s)
	Refresh time.Duration           // re-read the repository this often; 0 disables
	Ping    time.Duration           // keep-alive comment interval on the event stream (default 25s)
	Now     func() time.Time
	Logger  *slog.Logger
}

// Server is the dashboard server.
type Server struct {
	cfg Config

	mu      sync.RWMutex
	state   State
	print   string
	version int
	subs    map[chan string]struct{}
}

// New validates the configuration and reads the history once.
func New(cfg Config) (*Server, error) {
	if cfg.Load == nil {
		return nil, errors.New("server: no history loader")
	}
	if err := CheckBind(cfg.Addr, cfg.AllowRemote); err != nil {
		return nil, err
	}
	if cfg.Token == "" {
		t, err := NewToken()
		if err != nil {
			return nil, err
		}
		cfg.Token = t
	}
	if cfg.Poll <= 0 {
		cfg.Poll = 2 * time.Second
	}
	if cfg.Ping <= 0 {
		cfg.Ping = 25 * time.Second
	}
	if cfg.Options == nil {
		cfg.Options = func() analysis.Options { return analysis.Options{} }
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	s := &Server{cfg: cfg, subs: map[chan string]struct{}{}}
	s.Reload(context.Background(), true)
	return s, nil
}

// Token returns the access token.
func (s *Server) Token() string { return s.cfg.Token }

// NewToken returns a random 128-bit hex token.
func NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CheckBind refuses non-loopback listen addresses unless allowRemote is set.
func CheckBind(addr string, allowRemote bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if allowRemote || host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to listen on %q: the dashboard binds to loopback only; pass -allow-remote to expose it", addr)
	}
	return nil
}

// Reload reads the history and rebuilds the state when it changed (or
// always, with force). Subscribers are told about a new version.
func (s *Server) Reload(ctx context.Context, force bool) {
	cs, err := s.cfg.Load(ctx)
	s.mu.Lock()
	if err != nil {
		changed := s.state.Error != err.Error()
		s.state.Error = err.Error()
		if changed {
			s.version++
			s.state.Version = s.version
		}
		v := s.version
		s.mu.Unlock()
		s.cfg.Logger.Warn("history load failed", "err", err)
		if changed {
			s.broadcast(stateEvent(v))
		}
		return
	}
	fp := fingerprint(cs)
	if !force && fp == s.print && s.state.Error == "" {
		s.mu.Unlock()
		return
	}
	st := BuildState(cs, s.cfg.Options(), s.cfg.Now())
	s.version++
	st.Version, st.Source, st.Demo = s.version, s.cfg.Source, s.cfg.Demo
	s.state, s.print = st, fp
	v := s.version
	s.mu.Unlock()
	s.cfg.Logger.Info("history loaded", "commits", len(cs), "files", st.Report.Summary.Files, "version", v)
	s.broadcast(stateEvent(v))
}

func stateEvent(v int) string { return fmt.Sprintf("event: state\ndata: {\"version\":%d}\n\n", v) }

func (s *Server) broadcast(msg string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subs {
		select {
		case ch <- msg:
		default: // a slow client misses an event and catches up on the next
		}
	}
}

// State returns the current dashboard state.
func (s *Server) State() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err) // the embedded tree is fixed at build time
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	mux.Handle("GET /api/state", s.guard(http.HandlerFunc(s.handleState)))
	mux.Handle("GET /api/file", s.guard(http.HandlerFunc(s.handleFile)))
	mux.Handle("GET /api/events", s.guard(http.HandlerFunc(s.handleEvents)))
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// guard accepts the token from the header, a bearer token or, for
// EventSource which cannot set headers, the token query parameter.
func (s *Server) guard(next http.Handler) http.Handler {
	want := []byte(s.cfg.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(TokenHeader)
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or wrong token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.State())
}

// handleFile returns one file's statistics, for the detail drawer.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" || len(path) > 1024 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path must be 1-1024 characters"})
		return
	}
	for _, f := range s.State().Report.Files {
		if f.Path == path {
			writeJSON(w, http.StatusOK, f)
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such file in the history"})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Connection", "keep-alive")
	ch := make(chan string, 4)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	v := s.version
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()
	_, _ = fmt.Fprint(w, "retry: 3000\n"+stateEvent(v))
	fl.Flush()
	ping := time.NewTicker(s.cfg.Ping)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = fmt.Fprint(w, msg)
		case <-ping.C:
			_, _ = fmt.Fprint(w, ": ping\n\n")
		}
		fl.Flush()
	}
}

// Watch polls the saved log file and reloads when its size or
// modification time changes, and re-reads the repository on every
// refresh tick. It returns when ctx is done.
func (s *Server) Watch(ctx context.Context) {
	if s.cfg.Watch == "" && s.cfg.Refresh <= 0 {
		return
	}
	stamp := func() string {
		fi, err := os.Stat(s.cfg.Watch)
		if err != nil {
			return "missing"
		}
		return fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
	}
	var poll, refresh <-chan time.Time
	last := ""
	if s.cfg.Watch != "" {
		last = stamp()
		t := time.NewTicker(s.cfg.Poll)
		defer t.Stop()
		poll = t.C
	}
	if s.cfg.Refresh > 0 {
		t := time.NewTicker(s.cfg.Refresh)
		defer t.Stop()
		refresh = t.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-poll:
			if cur := stamp(); cur != last {
				last = cur
				s.Reload(ctx, false)
			}
		case <-refresh:
			s.Reload(ctx, false)
		}
	}
}

// Serve serves on ln until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go s.Watch(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
		return nil
	}
}
