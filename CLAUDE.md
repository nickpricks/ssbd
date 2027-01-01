# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Info

- **Go version**: 1.26.0 (main branch)
- **GitHub remote**: `nickpricks/ssbd` (directory name `passforge/` differs from repo name)
- **Dependencies**: Minimal — `cobra` (CLI), `x/term` (hidden password input). No other external deps.
- **Portfolio posture (2026-04-13):** Stays independent from AFP. Web vault UI + browser extension planned here, on top of the existing Go backbone — not merged into the AFP PWA (passwords belong in an extension sandbox, not a web app tab).

## Build & Dev Commands

```bash
make build                # Build binary → ./passforge
make test                 # go test -v ./...  (CI adds -race: go test -v -race ./...)
make bench                # go test -bench=. -benchmem ./...
make vet                  # go vet ./...
make fmt                  # go fmt ./...
make cover                # go test -cover ./...
make all                  # vet + test + bench
make clean                # Remove build artifacts + go cache
```

Run a single test:
```bash
go test -v -run TestName ./internal/core/
go test -v -run TestName ./cmd/passforge/
```

Run CLI without building:
```bash
go run ./cmd/passforge generate --length 20
make generate ARGS="--length 20"
```

## Architecture

Go CLI tool (Cobra) with all business logic in `internal/core/`. The CLI layer (`cmd/passforge/main.go`) is a thin shell that wires Cobra flags to config structs and calls core functions.

### Core library (`internal/core/`)

| File | Role |
|---|---|
| `config.go` | All config structs (`GeneratorConfig`, `PassphraseConfig`, `RotateConfig`, `ScoreResult`) and scoring constants. Data types only — no logic. |
| `errors.go` | Sentinel errors (`ErrWeak`, `ErrBreached`, `ErrInvalidConfig`, etc.) and `Msg*` format strings. All error messages centralized here. |
| `generator.go` | `Generate()` and `GeneratePassphrase()`. Uses `crypto/rand` exclusively. Fisher-Yates shuffle to guarantee all enabled character classes appear. |
| `scorer.go` | `Score()` — entropy → base score, subtract pattern penalties (sequences, repeats, keyboard walks, dictionary, leet-speak), add length bonus, clamp [0,100]. Also contains `leetMap` and `normalizeLeet()`. |
| `suggester.go` | `Suggest()` — examines password + ScoreResult, returns human-readable improvement tips. |
| `improve.go` | `Improve()` — builds a stronger password from a weak one: adds missing character classes (a missing letter case by flipping one random letter), then appends random characters: always `ImproveConfig.MinAdded` (default `ImproveRecommendedAdded`, 12), then more, up to `ImproveMaxAdded` (24) in all, while `Score()` is below `ImproveConfig.MinScore`. `Score()` does not see a guessable base inside a longer password, so `MinAdded` is the real protection; the CLI warns when `--min-added` is below 12. Above intensity 1 it first applies the rotator's `findMutations`/`randomVariant`. Validates its config and rejects invalid UTF-8. Out of reach: returns the result with `ErrTargetUnreached`. Random, not reproducible. |
| `rotator.go` | "Same Same But Different" engine. `Rotate()` (v1, same-length) and `RotateWithConfig()` (v2, variable-length ±3 chars). Variants are random (`crypto/rand`), not reproducible: each changes a number of mutation points (case flips, leet swaps) set by `RotateConfig.Intensity` (1–5, CLI `--intensity`/`-i`). `RotateConfig.MinScore` (CLI `--min-score`) discards variants that `Score()` below it. `variantSet` collects candidates under one budget (`RotateCandidateBudget`); when a change count is used up (`RotateStallLimit`) or none of its variants passes the gate, the search moves to the nearest other change counts (`changeLevels`). Mixed-radix enumeration only fills gaps in small mutation spaces. A shortfall returns the variants found with `ErrNoVariants`; the message blames the score only when the gate discarded something. `reverseLeet` is the inverse of `leetMap` from scorer.go. |
| `hibp.go` | `BreachChecker` interface and `HIBPChecker` (k-anonymity via HIBP API). The `NoOpChecker` test double lives in `hibp_test.go`, so it is unavailable to non-test code. |
| `dictionary.go` | ~200 common passwords, loaded into `map[string]struct{}` via `sync.Once`. Case-insensitive O(1) lookup. |
| `wordlist.go` | EFF Large Wordlist (7776 words) loaded via `//go:embed` + `sync.Once`. Used only by `GeneratePassphrase()`. |

### Cross-file relationships

- `scorer.go` defines `leetMap` (letter→leet); `rotator.go` defines `reverseLeet` (leet→letter) as its inverse. Changes to one must be reflected in the other.
- `ScoreResult` (config.go) has `MarkBreached()` method that caps score and sets the breach flag — used by CLI's `check` command after HIBP lookup.
- `improve.go` reuses `findMutations`, `randomVariant` and `changesForIntensity` from `rotator.go`; a change to mutation rules affects both commands.
- `classify()` (scorer.go) is the one definition of character classes for `Score()` and `Improve()`: anything that is not a cased letter or a digit is a symbol. `Suggest()` is stricter about symbols on purpose (`hasSymbols`).
- `rotate` and `improve` print partial results and still return the error (`ErrNoVariants`, `ErrTargetUnreached`); `improve` returns `ErrWeak` (exit 1) when the result still rates Weak.
- `Suggest()` (suggester.go) takes the output of `Score()` (scorer.go) — the `ScoreResult.Penalties` slice drives which suggestions are returned.

### Data flow

Config structs flow in → core functions process → result structs flow out. The core has zero knowledge of how it's consumed (CLI, web, or desktop). The only external network call is the optional HIBP breach check.

### CLI commands and exit codes

Seven subcommands: `generate`, `passphrase`, `check`, `suggest`, `rotate` (alias: `ssbd`), `improve`, `bulk`. Global `--json` flag on all commands. Exit codes: 0 = strong, 1 = weak, 2 = breached, 3 = operational error.

## Key Conventions

- All randomness uses `crypto/rand` (never `math/rand`) — see `cryptoRandInt()` in generator.go
- Scoring constants are named in `config.go` (e.g., `DictionaryPenalty`, `WeakThreshold`) — reference these instead of magic numbers
- Embedded data (wordlist, dictionary) uses `sync.Once` for lazy loading
- Tests live alongside source files in `internal/core/` and `cmd/passforge/`
- The `internal/` directory prevents external imports — all public API is through the CLI
- Error handling: sentinel errors in `errors.go`, format strings prefixed `Msg*`, always wrap with `%w`
- Config structs have `Validate()` methods — call before passing to core functions
- Password input: `getPassword(args)` handles CLI arg, stdin pipe, and hidden terminal prompt
- CLI commands receive `*bool` pointer to `jsonOutput` — no global mutable state

## Project Status

v0.1.7 (random rotation, `--intensity`, `--version`, first GoReleaser release) was released 2027-01-01. `improve` and `rotate --min-score` are on `feature/min-score-improve`, unreleased (v0.2.0 scope). Next: v0.3.0 Password Vault (design spec in `docs/specs/`; no vault code yet). See `WORKPLAN.md` for detailed items and `README.md` roadmap table for the full version plan.

## CI/CD & Releases

- **CI**: `.github/workflows/ci.yml` — runs `vet`, `test -race`, `build` on push/PR to `main`
- **Release**: `.github/workflows/release.yml` — GoReleaser on a version tag push (`v[0-9]+.[0-9]+.[0-9]+*`), after `go vet` and `go test -race`; builds linux/darwin/windows × amd64/arm64
- **GoReleaser config**: `.goreleaser.yaml` — injects version via `ldflags -X main.version/commit/date`
- **To release**: `git tag v0.X.Y && git push origin v0.X.Y`
- **Version**: `main.go` receives `version`/`commit`/`date` from those ldflags; `passforge --version` prints them (defaults: `dev`/`none`/`unknown`)
- CI has run and passed on PR #2 (merged to main 2027-01-01). Tag `v0.1.7` was pushed on 2027-01-01 and the release workflow published it.

## Test Coverage

- `internal/core/`: ~85% coverage (feature/min-score-improve branch, 2027-01-02)
- `cmd/passforge/`: ~57% coverage (CLI integration tests for rotate/ssbd and improve commands)
- Rotate output is random: tests assert properties (count, uniqueness, length bounds, positions changed), never exact strings. Run `go test -race -count=20 ./...` when touching `rotator.go`.
- Open rotate test gaps and findings: `WORKPLAN.md` → "Rotate: open test gaps and findings".

## Design Docs

| File | Contents |
|---|---|
| `docs/plans/2026-02-24-initial-plan.md` | Implementation plan + codebase audit (March 2026) — architecture, milestones, feature tiers, design decisions |
| `WORKPLAN.md` | Detailed work items and known issues |
| `docs/plans/2026-11-03-ssbd-mini-cli.md` | Plan for stdlib-only Go + Rust reimplementations of v1 rotation under `mini/` (not yet started; no `mini/` dir). Pins the `leetMap` source order as a behavioural contract. |
| `docs/arch.md`, `docs/man.md`, `docs/help.md`, `docs/help_ext.md` | Structure/setup guide, per-file walkthrough, core-library explainer, dependency reference — must be updated alongside code changes |
| `docs/review.md` | Code review that drove v0.1.6 |
| `docs/specs/2026-03-23-password-vault-design.md` | Password Vault v0.3.0 design spec — AES-256-GCM + Argon2id vault, history hashing, sync interface |

### Version number locations

When inserting or renumbering milestones, update the roadmap tables in `README.md` and `docs/plans/2026-02-24-initial-plan.md` (section 10), plus the Project Status line in `CLAUDE.md`. The `docs/arch.md` Go version must also track `go.mod`. For releases, tag format is `v0.X.Y`.

## Known Issues (Deferred)

- **Module path mismatch**: `go.mod` declares `github.com/passforge/passforge` but repo is `github.com/nickpricks/ssbd`. `go install` won't work until fixed. Deferred to a future roadmap phase. GitHub Releases (binary downloads) work fine.
- **No CHANGELOG.md**: Consider adding one; GoReleaser changelog currently auto-generates from commit messages.
