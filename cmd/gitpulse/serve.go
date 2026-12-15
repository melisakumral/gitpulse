package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/melisakumral/gitpulse/internal/analysis"
	"github.com/melisakumral/gitpulse/internal/gitlog"
	"github.com/melisakumral/gitpulse/internal/logging"
	"github.com/melisakumral/gitpulse/internal/server"
)

// demoLog is the bundled fictional history used by serve -demo.
const demoLog = "testdata/demo.log"

func init() {
	register(command{
		name:    "serve",
		usage:   "serve [flags] [repo]",
		summary: "open the dashboard on 127.0.0.1 with live updates",
		run:     runServe,
	})
}

// serveCtx lets tests stop the server; it is a signal context otherwise.
var serveCtx = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// serveListening is called with the listener address once serving starts.
var serveListening = func(string) {}

func runServe(args []string, stdout, stderr io.Writer) error {
	var c common
	fs := newFlagSet("serve", stderr)
	c.bind(fs, false)
	addr := fs.String("addr", "127.0.0.1:7979", "listen address")
	token := fs.String("token", os.Getenv("GITPULSE_TOKEN"), "access token (default: $GITPULSE_TOKEN, else random and printed at start)")
	allowRemote := fs.Bool("allow-remote", false, "allow listening on a non-loopback address")
	demo := fs.Bool("demo", false, "serve the bundled demo history ("+demoLog+") with the token \"demo\" unless one is given")
	refresh := fs.Duration("refresh", 30*time.Second, "re-read the repository this often (0 disables; saved logs are watched instead)")
	level := fs.String("log-level", "info", "log level: debug, info, warn, error")
	asJSON := fs.Bool("log-json", false, "write logs as JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 1 {
		c.repo = pos[0]
	} else if len(pos) > 1 {
		return errUsage("serve")
	}
	if *demo {
		if c.log == "" {
			c.log = demoLog
		}
		if *token == "" {
			*token = "demo"
		}
	}
	if c.log == "-" {
		return errors.New("serve cannot watch standard input; save the log to a file and pass -log <file>")
	}
	log, err := logging.New(stderr, *level, *asJSON)
	if err != nil {
		return err
	}
	cfg := server.Config{
		Addr:        *addr,
		Token:       *token,
		AllowRemote: *allowRemote,
		Load:        func(ctx context.Context) ([]gitlog.Commit, error) { return c.commits(ctx) },
		Options:     func() analysis.Options { return c.options() },
		Demo:        *demo,
		Logger:      log,
	}
	if c.log != "" {
		cfg.Source, cfg.Watch = c.log, c.log
	} else {
		cfg.Source, cfg.Refresh = absPath(c.repo), *refresh
	}
	srv, err := server.New(cfg)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://%s/?token=%s#/overview", ln.Addr(), srv.Token())
	_, _ = fmt.Fprintf(stdout, "gitpulse dashboard: %s\n", url)
	log.Info("serving", "addr", ln.Addr().String(), "source", cfg.Source)
	serveListening(ln.Addr().String())
	ctx, stop := serveCtx()
	defer stop()
	return srv.Serve(ctx, ln)
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
