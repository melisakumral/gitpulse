<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img src="docs/assets/wordmark-light.svg" alt="gitpulse" width="300">
  </picture>
</p>

<p align="center">A check-up for a git repository: hotspots, code ownership, bus factor and team rhythm, read from the commit history.</p>

<p align="center">
  <a href="https://github.com/melisakumral/gitpulse/actions/workflows/ci.yml"><img src="https://github.com/melisakumral/gitpulse/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/melisakumral/gitpulse/actions/workflows/codeql.yml"><img src="https://github.com/melisakumral/gitpulse/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <img src="https://img.shields.io/badge/go-1.25-00ADD8" alt="Go 1.25">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

## What it does

Git keeps every change ever made to a codebase. gitpulse reads that history
with `git log --numstat` and answers the questions a team lead asks before a
refactor or a hand-over:

- **Where does the code keep changing?** Files are ranked by commits times
  the log of lines changed. Code that changes all the time is where defects
  tend to collect. The largest commits are listed too.
- **Who knows what?** For every file gitpulse works out who wrote most of
  it, which files only one person knows, and the **bus factor**: how many
  people could leave before more than half of the files have nobody left
  who knows them. Files owned by someone who has been quiet for 60 days are
  flagged.
- **When does the team work?** Commits per week, a weekday-by-hour
  punchcard in each author's own time zone, and how old and how idle the
  files are.

Renames are followed, merge commits are skipped by default and deleted
files are left out of the ownership numbers. The same report is available
on the command line (table, JSON or Markdown) and in a local dashboard
whose signature view is a treemap of the file tree, coloured from teal to
coral by change rate, with a stream of recent commits running underneath.

gitpulse needs git to read a repository. A saved log works without git and
without the repository, which is how the bundled demo runs.

## Architecture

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

Standard library only; the dashboard is plain HTML, CSS and JavaScript
embedded with `go:embed`. See [docs/architecture.md](docs/architecture.md)
for the log format and the exact metric definitions.

## Screenshots

The dashboard over the bundled demo history (`gitpulse serve -demo`), a
fictional five-person team.

| Overview | Treemap |
|---|---|
| ![Overview](docs/screenshots/overview.png) | ![Treemap](docs/screenshots/treemap.png) |
| **Hotspots** | **Ownership** |
| ![Hotspots](docs/screenshots/hotspots.png) | ![Ownership](docs/screenshots/ownership.png) |
| **Timeline** | **About** |
| ![Timeline](docs/screenshots/timeline.png) | ![About](docs/screenshots/about.png) |

## Install

```sh
go install github.com/melisakumral/gitpulse/cmd/gitpulse@latest
```

Or download a binary for Linux, macOS or Windows (amd64 and arm64) from the
[releases page](https://github.com/melisakumral/gitpulse/releases). To build
from a checkout: `make build` (output in `bin/`).

## Usage

```
gitpulse scan     [flags] [repo]   full check-up: summary, hotspots, authors, largest commits
gitpulse hotspots [flags] [repo]   files that change most often
gitpulse owners   [flags] [repo]   code ownership, bus factor and single-owner files
gitpulse serve    [flags] [repo]   dashboard on 127.0.0.1 with live updates
gitpulse version
```

Shared flags:

| Flag | Meaning |
|---|---|
| `-repo DIR` | repository to read (default `.`; a positional argument works too) |
| `-log FILE` | read a saved log instead of running git (`-` for standard input) |
| `-since`, `-until` | limit the period, e.g. `2026-01-01` or `"6 months ago"` |
| `-max N` | read at most N commits |
| `-format` | `table` (default), `json` or `markdown` |
| `-top N` | rows in ranked lists (default 15, 0 for all) |

```sh
$ gitpulse hotspots -log testdata/demo.log -top 5
  #  file                          commits  churn  heat        owner  share  last change
  1  internal/api/handler.go       25       968    ##########  Alice  60%    4 days ago
  2  internal/queue/worker.go      23       662    #########.  Alice  65%    3 days ago
  3  web/src/components/Inbox.tsx  20       779    ########..  Bob    90%    today
  4  README.md                     19       684    #######...  Alice  53%    1 day ago
  5  web/src/styles.css            19       597    #######...  Bob    84%    today

$ gitpulse owners -min-bus-factor 2 .     # exit status 3 when the bus factor is below 2
$ gitpulse scan -format markdown . > HEALTH.md
```

### Saved logs

Any history can be analysed offline. Produce the log on a machine that has
the repository:

```sh
git log --numstat --no-merges \
  --format='commit%x09%H%x09%an%x09%ae%x09%aI%x09%s' > history.log
gitpulse scan -log history.log
```

With a saved log, ages are measured against its newest commit, so the
report stays the same over time.

### Dashboard

```sh
gitpulse serve -repo . -refresh 30s   # re-reads the repository every 30 seconds
gitpulse serve -log history.log       # reloads when the file changes
gitpulse serve -demo                  # bundled demo history, token "demo"
```

The command prints the address to open, including the access token. Pages:
Overview, Treemap, Hotspots, Ownership, Timeline and About. Click a file
anywhere to open its details; hover a commit in the stream to light up the
files it touched. A container image and a compose file for a loopback-only
demo are in `Dockerfile` and `deploy/docker-compose.yml`.

## Security note

gitpulse only reads history; it never writes to the repository. The
dashboard binds to 127.0.0.1 and refuses other addresses unless
`-allow-remote` is passed. Every API call needs the access token
(`GITPULSE_TOKEN` or `-token`, random when unset), compared in constant
time. The dashboard shows author names and e-mail addresses, so expose it
only to people who may see the repository. See [SECURITY.md](SECURITY.md).

## License

MIT, Copyright (c) 2026 Melisa. See [LICENSE](LICENSE).
