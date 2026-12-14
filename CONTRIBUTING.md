# Contributing

Thanks for helping. Bug reports, ideas and pull requests are welcome.

## Build and test

```sh
go build ./...
go test ./...
go vet ./...
gofmt -l .        # must print nothing
```

Use the Go version declared in `go.mod`.

## Copyright header

Every source file (`.go`, `.sh`, `.yml`, `.yaml`) starts with the project's copyright header.
`scripts/check-headers.sh` lists any file that lacks it and exits non-zero; CI runs it. Copy the
header from an existing file into new ones.

## Pull requests

- Keep changes focused and add tests where behaviour changes.
- cashtop is read-only toward the pool: do not add writes to the pool install or mutating node RPC
  calls. The one exception is the opt-in log rotation.
- By contributing you agree that your work is released under the GPLv3, like the rest of the project.

Security issues: see [SECURITY.md](SECURITY.md) and do not open a public issue.
