# Architecture

gitpulse is a single Go binary built from the standard library. Data flows
in one direction: history in, report out.

```mermaid
flowchart LR
    G[(git repository)] -->|git log --numstat| GL[gitlog<br/>run, parse, renames]
    F[(saved log file)] --> GL
    GL --> AN[analysis<br/>files, owners, activity, tree]
    AN --> RE[report<br/>table, json, markdown]
    AN --> SV[server<br/>state, API, SSE, token]
    SV --> UI[embedded dashboard]
    RE --> CLI[scan, hotspots, owners]
```

## Packages

| Package | Role |
|---|---|
| `internal/gitlog` | Builds the `git log` command line, runs it with `os/exec` (a missing git binary is reported as `ErrGitNotFound`), parses the numstat output and follows renames so a file keeps one history. |
| `internal/analysis` | Per-file sums and hotspot score, author totals, keepers and bus factor, weekly activity and the weekday-by-hour punchcard, file age buckets, and the directory tree used by the treemap. |
| `internal/report` | Renders the scan, hotspots and owners views as aligned tables, JSON or Markdown. |
| `internal/server` | Holds the current state, serves `/api/state`, `/api/file` and the `/api/events` stream behind a token guard, and re-reads the history when a saved log changes or on a refresh tick. |
| `internal/logging` | `log/slog` text or JSON handler for the serve command. |
| `cmd/gitpulse` | Command registry and the four commands. |

## Log format

gitpulse asks git for one header line per commit followed by numstat lines:

```
git log --numstat --no-merges --format='commit%x09%H%x09%an%x09%ae%x09%aI%x09%s'
```

The header starts with `commit` and a tab; numstat lines start with a digit
or `-` (binary files), so the two never collide. `%aI` keeps the author's
own UTC offset, which is what the commit-hour charts use. The same output
saved to a file can be read with `-log <file>`, so a repository is not
needed for analysis or for the dashboard.

## Metrics

- **Hotspot score**: `commits x ln(1 + lines changed)`; heat is the score
  divided by the highest score. Binary files score their commit count.
- **Keepers**: authors of at least 25% of a file's commits, plus its top
  author.
- **Bus factor**: greedily remove the author who keeps the most still-covered
  files until more than half of the live files have no keeper left.
- **Single-owner files**: the top author made at least 80% of the commits.
  Files whose owner has not committed for 60 days are counted as orphaned.
- **Deleted files**: a text file whose newest change only removed lines and
  whose history nets out at zero lines is treated as deleted and left out of
  the treemap and the ownership numbers.
- **Reference time**: ages are measured against the newest commit for a
  saved log (so its report does not drift) and against the current time for
  a live repository.

## Live updates

The server fingerprints the history by its newest hash and length. A poll of
the saved log's size and modification time, or the `-refresh` tick for a
repository, triggers a reload; only a changed fingerprint produces a new
version, which is announced to browsers as an `event: state` message. The
browser then fetches `/api/state` again.
