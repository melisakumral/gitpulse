# Contributing

Thanks for taking the time to improve gitpulse.

## Development

gitpulse uses only the Go standard library. You need Go 1.25 or newer, git
for the integration tests and, for linting, golangci-lint v2.

```sh
make fmt vet lint test   # or the individual go commands
make demo                # dashboard over testdata/demo.log, token "demo"
```

The dashboard lives in `internal/server/ui` as plain HTML, CSS and
JavaScript. There is no build step: edit, rebuild the binary, reload.

## Guidelines

- Keep commits small and focused; use Conventional Commit messages
  (`feat(analysis): ...`, `fix(ui): ...`, `test(gitlog): ...`).
- Add a test with every behaviour change. Parser changes need a case in
  `testdata/small.log` or an inline log in `internal/gitlog/parse_test.go`.
- Test data uses fictional people with `example.com` addresses only.
- Do not add third-party dependencies.
