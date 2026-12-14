package gitlog

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// ParseError reports a malformed line in a log.
type ParseError struct {
	Line int
	Text string
	Msg  string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("line %d: %s: %q", e.Line, e.Msg, e.Text)
}

// maxLine bounds a single log line; long subjects and deep paths fit easily.
const maxLine = 1 << 20

// Parse reads git log output produced with --numstat and --format=Format.
// Commits are returned in the order they appear (git prints newest first).
// Renamed paths are reported under their new name with OldPath set.
func Parse(r io.Reader) ([]Commit, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), maxLine)
	var (
		out  []Commit
		cur  *Commit
		line int
	)
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	for sc.Scan() {
		line++
		text := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(text) == "" {
			continue
		}
		if strings.HasPrefix(text, HeaderPrefix) {
			flush()
			c, err := parseHeader(text)
			if err != nil {
				return nil, &ParseError{Line: line, Text: text, Msg: err.Error()}
			}
			cur = &c
			continue
		}
		if cur == nil {
			return nil, &ParseError{Line: line, Text: text, Msg: "file line before any commit header"}
		}
		fc, err := parseNumstat(text)
		if err != nil {
			return nil, &ParseError{Line: line, Text: text, Msg: err.Error()}
		}
		cur.Files = append(cur.Files, fc)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read log: %w", err)
	}
	flush()
	return out, nil
}

// ParseFile parses a saved log file.
func ParseFile(path string) ([]Commit, error) {
	f, err := os.Open(path) // #nosec G304 -- the user names the log file to read
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	cs, err := Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cs, nil
}

func parseHeader(text string) (Commit, error) {
	parts := strings.SplitN(strings.TrimPrefix(text, HeaderPrefix), "\t", 5)
	if len(parts) < 4 {
		return Commit{}, errors.New("commit header needs hash, author, e-mail and date")
	}
	hash := parts[0]
	if len(hash) < 7 || strings.Trim(strings.ToLower(hash), "0123456789abcdef") != "" {
		return Commit{}, fmt.Errorf("bad commit hash %q", hash)
	}
	when, err := time.Parse(time.RFC3339, parts[3])
	if err != nil {
		return Commit{}, fmt.Errorf("bad author date %q", parts[3])
	}
	c := Commit{Hash: hash, Author: parts[1], Email: strings.ToLower(parts[2]), When: when}
	if len(parts) == 5 {
		c.Subject = parts[4]
	}
	return c, nil
}

func parseNumstat(text string) (FileChange, error) {
	parts := strings.SplitN(text, "\t", 3)
	if len(parts) != 3 || parts[2] == "" {
		return FileChange{}, errors.New("numstat line needs added, deleted and path")
	}
	var fc FileChange
	if parts[0] == "-" && parts[1] == "-" {
		fc.Binary = true
	} else {
		a, errA := strconv.Atoi(parts[0])
		d, errD := strconv.Atoi(parts[1])
		if errA != nil || errD != nil || a < 0 || d < 0 {
			return FileChange{}, errors.New("line counts must be numbers or -")
		}
		fc.Added, fc.Deleted = a, d
	}
	path := unquote(parts[2])
	if oldPath, newPath, ok := SplitRename(path); ok {
		fc.Path, fc.OldPath = newPath, oldPath
	} else {
		fc.Path = path
	}
	return fc, nil
}

// unquote undoes git's C-style quoting of unusual paths.
func unquote(p string) string {
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		if s, err := strconv.Unquote(p); err == nil {
			return s
		}
	}
	return p
}
