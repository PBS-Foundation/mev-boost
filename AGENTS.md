# Working on MEV-Boost

- Read [CONTRIBUTING.md](CONTRIBUTING.md) for issue discussion, personal-fork branches, small PRs, and unit-test expectations. Use [SECURITY.md](SECURITY.md) for vulnerability reports and [RELEASE.md](RELEASE.md) for maintainer release procedures.
- The Go module is `github.com/flashbots/mev-boost`, despite the repository's PBS Foundation ownership. Keep existing import paths.
- `cli/` owns flags, network selection, YAML parsing, and config watching; `config/` owns shared settings and mux validation; `server/` owns HTTP handlers and relay orchestration. `server/types/` holds relay and Gloas types.
- Both `main.go` and `cmd/mev-boost/main.go` call `cli.Main`. The Makefile builds `cmd/mev-boost`; `cmd/test-cli` is a separate manual testing utility.

## Toolchain and orbs

- Use Go 1.25 and the tool versions in `.github/workflows/lint.yml`. `.agents/setup` installs a pinned Go patch, those lint tools, and gci for `make fmt`, downloads modules, and warms test builds without executing tests.
- Amp runs `.agents/setup` when preparing an orb snapshot. Run `./.agents/setup` to repair missing tools; it is safe to repeat. Tools live in `$HOME/.local/bin`, with module and build caches outside the checkout.
- Local build and unit tests need no `.env` file, credentials, live relays, database, or persistent server. Race tests require a C compiler, which setup also provides.
- External devnet tooling is outside the current setup. Do not use the legacy mergemock workflow for agent verification.

## Build and local checks

Run commands from the repository root. The Makefile is the source of truth.

```sh
make build                    # produces ./mev-boost, with version linker flags
./mev-boost -help             # local startup smoke check, without contacting relays
make build-testcli            # produces ./test-cli
make test                     # CGO_ENABLED=0 go test ./...
make lint                     # gofmt, gofumpt, staticcheck, golangci-lint
make test-coverage            # CI test command; writes ignored coverage.out
make test-race                # CGO_ENABLED=1 go test -race ./...
```

- During iteration, run the affected package/test with caching disabled, for example `CGO_ENABLED=0 go test ./server -run '^TestGetPayloadForks$' -count=1` or `CGO_ENABLED=0 go test ./cli -run '^TestConfigWatcherWatchLive$' -count=1`.
- Before handing off Go changes, run `make build`, `make test`, and `make lint`. Run `make test-race` for shared state, goroutines, deadlines, or config-reload changes. Report existing failures separately from failures introduced by the change.
- Format changed Go files with `gofmt -w` and `gofumpt -extra -w`. `make fmt` rewrites the entire tree, runs gci, and runs `go mod tidy`; use it only when those broader edits are intended.
- When dependencies change, run `go mod tidy` and inspect `go.mod`/`go.sum`. Do not run tidy as a setup step.
- `make clean` runs `git clean -fdx`, deleting untracked and ignored files. Remove specific generated outputs instead of using it for routine cleanup.

## Relay and protocol tests

- Use the `testing-relay-changes` skill for changes to relay selection, registration, payloads, deadlines, fork encodings, mux routing, or Gloas authentication.
- Extend `server/service_test.go`'s `newTestBackend` and router-request helpers, `server/mock/`'s HTTP relays, and existing `testdata/` fork fixtures. Config-watcher tests live in `cli/config_test.go`; mux tests live in `server/mux_test.go`.
- Preserve the harness's slot-relative genesis time when writing timing tests. Distinguish legacy best-bid selection from Gloas routing to one authenticated builder.

## CI and releases

- `.github/workflows/tests.yml` runs `make test-coverage` and uploads coverage to Codecov. `.github/workflows/lint.yml` checks `go mod tidy` leaves the committed tree unchanged, installs pinned tools, and runs `make lint`. Both run on PRs and pushes to `develop`.
- To check tidy on a dirty worktree, compare dependency-file diffs before and after running it. CI's `git diff-index --quiet HEAD` is a clean-tree check, not a safe way to distinguish existing edits.
- `.github/workflows/release.yaml` triggers on `v*` tags and publishes artifacts and container images. Do not push release tags as a build-verification step.
