# Contributing to Pulse

Thank you for contributing to **Pulse** (`github.com/mevarx/Pulse`)! Before making changes, please read [AGENTS.md](AGENTS.md) for the full architecture, package map, and API contracts.

## Non-Negotiable Invariants

All pull requests must uphold these invariants (enforced in CI):

1. **Minimal Root Dependencies**: Root `go.mod` must depend strictly on the Go standard library plus `golang.org/x/sys` and `golang.org/x/term` — zero Charm (`charmbracelet/*` / `charm.land/*`) imports anywhere in the root module. Optional Ultraviolet support lives strictly in the isolated `backend/uv/` sub-module.
2. **Pure-Stdlib Core Packages**: `gfx/`, `clock/`, `cache/`, `layout/`, and `theme/` must remain 100% Go standard library (zero external imports).
3. **Zero Package-Level Mutable Globals**: Do not add global active themes, clocks, caches, hit maps, or registries. Keep all state scoped to `Program`, `Model`, `Registry`, or component structs.
4. **Parallel & Race-Free Tests**: Call `t.Parallel()` in every unit and integration test; everything must pass under `go test -race`.
5. **Cross-Platform Parity**: All packages (including `term/tty_unix.go` and `term/tty_windows.go`) must compile and pass `go vet` on both Linux/Unix and Windows (`GOOS=windows GOARCH=amd64`).
6. **Zero-Alloc Hot Paths**: Keep steady-state `gfx.Diff`, `gfx.Compositor`, `gfx.ApplyGlassRect`, `clock.TickDelay`, `clock.Curve.Eval`, `cache.BlockCache.Lookup`, and `cache.Coalescer` allocation-free (`0 B/op`, `0 allocs/op`).
7. **Zero-Idle-Tick Invariant**: When `pulse.View.LiveClock == false`, zero animation timers may be armed.

## Commit Conventions

Use [Conventional Commits](https://www.conventionalcommits.org/):

- `feat:` new functionality or widget/runtime capabilities
- `fix:` bug fixes
- `perf:` performance or allocation improvements
- `docs:` documentation updates (`README.md`, `AGENTS.md`, `CONTRIBUTING.md`)
- `test:` test or fuzz coverage additions
- `chore:` CI, build, licensing, or maintenance tasks

## Verification Checklist

Run the full verification suite before opening a PR:

```bash
# 1. Code formatting check (must produce no output)
gofmt -l .

# 2. Full race-detector test suite
go test -race -count=1 ./...

# 3. Static analysis
go vet ./...

# 4. Windows VT cross-compilation check
GOOS=windows GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go vet ./...

# 5. Input decoder fuzz test
go test -fuzz=FuzzDecodeInput -fuzztime=3s ./term/...

# 6. Hot-path zero-alloc benchmarks
go test -bench=. -benchmem -run='^$' ./gfx/... ./clock/... ./cache/...

# 7. Verify pure-stdlib isolation of core packages
go list -f '{{.ImportPath}}: {{.Imports}}' ./gfx ./clock ./cache ./layout ./theme

# 8. Optional Ultraviolet sub-module verification
(cd backend/uv && go test -race -count=1 ./... && go vet ./... && GOOS=windows GOARCH=amd64 go build ./...)
```

## License

By contributing to Pulse, you agree that your contributions will be licensed under the [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE).
