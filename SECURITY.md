# Security policy

## Supported versions

Only the latest release receives fixes.

## Reporting a vulnerability

Please open a private security advisory on GitHub
(Security tab, "Report a vulnerability") instead of a public issue. Include
the version, the steps to reproduce and the impact you observed. You will get
a reply within a week.

## Design notes

- gitpulse only reads history. It runs `git log` with a fixed argument list
  (a revision is passed after `--end-of-options`) and never writes to the
  repository.
- `gitpulse serve` listens on 127.0.0.1 by default and refuses any other
  address unless `-allow-remote` is given.
- Every API request needs the access token (header `X-Gitpulse-Token`,
  `Authorization: Bearer`, or the `token` query parameter used by the event
  stream). Tokens are compared in constant time. A random 128-bit token is
  created when none is given; `-demo` uses the token `demo` unless one is set.
- The dashboard shows author names and e-mail addresses from the history.
  Treat it like the repository itself when exposing it.
- Responses carry `Cache-Control: no-cache`, a restrictive
  Content-Security-Policy and `X-Frame-Options: DENY`.
