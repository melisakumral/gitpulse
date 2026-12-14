// Package gitlog reads commit history: it runs `git log --numstat` and
// parses its output into commits with per-file line counts.
package gitlog

import "time"

// HeaderPrefix starts every commit header line in the log format that
// gitpulse asks git for. Numstat lines begin with a digit or "-", so the
// prefix never collides with them.
const HeaderPrefix = "commit\t"

// Format is the --format argument passed to git log. Fields are separated
// by tabs: hash, author name, author e-mail, author date (strict ISO 8601,
// with the author's own offset) and subject.
const Format = "commit%x09%H%x09%an%x09%ae%x09%aI%x09%s"

// Commit is one commit and the files it touched.
type Commit struct {
	Hash    string       `json:"hash"`
	Author  string       `json:"author"`
	Email   string       `json:"email"`
	When    time.Time    `json:"when"`
	Subject string       `json:"subject"`
	Files   []FileChange `json:"files"`
}

// FileChange is one numstat line.
type FileChange struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"` // set when the change is a rename
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary,omitempty"` // git prints "-" counts for binary files
}

// Churn is the number of lines added plus deleted.
func (f FileChange) Churn() int { return f.Added + f.Deleted }

// Added is the number of lines the commit added across all files.
func (c Commit) Added() int {
	n := 0
	for _, f := range c.Files {
		n += f.Added
	}
	return n
}

// Deleted is the number of lines the commit deleted across all files.
func (c Commit) Deleted() int {
	n := 0
	for _, f := range c.Files {
		n += f.Deleted
	}
	return n
}

// Churn is the number of lines the commit added plus deleted.
func (c Commit) Churn() int { return c.Added() + c.Deleted() }

// Short is the abbreviated commit hash.
func (c Commit) Short() string {
	if len(c.Hash) > 8 {
		return c.Hash[:8]
	}
	return c.Hash
}
