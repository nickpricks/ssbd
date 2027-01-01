# PassForge — Architecture

Complete project structure, file reference, and setup guide.

> **Same Same But Different** — PassForge's signature rotation engine. One strong base, many unique variants.
> `p@sSwor4 → P@sSwor4 → p@sSw0r4 → pasSwor4 → p@$Swor4`

---

## Directory Structure

```
passforge/
│
├── cmd/                            # Executable entry points (one per target)
│   ├── passforge/                  # CLI application
│   │   ├── main.go                # Cobra command definitions, flag bindings, output formatting
│   │   └── main_test.go           # CLI tests: rotate/ssbd, improve, JSON, flags, errors, partial results
│   ├── passforge-web/             # Web server (M3 — Fiber) [planned; empty dir, not tracked by git]
│   └── passforge-desktop/         # Desktop app (M4 — Fyne) [planned; empty dir, not tracked by git]
│
├── internal/                       # Private packages (not importable by external code)
│   └── core/                      # Shared library — the brains of PassForge
│       ├── config.go              # Configuration structs and result types
│       ├── generator.go           # Password and passphrase generation (crypto/rand)
│       ├── scorer.go              # Strength scoring engine (entropy, patterns, leet-speak)
│       ├── dictionary.go          # Common password list (~200 entries, O(1) lookup)
│       ├── suggester.go           # Actionable improvement suggestions
│       ├── improve.go             # Builds a stronger password from a weak one
│       ├── hibp.go                # Have I Been Pwned k-anonymity breach check
│       ├── errors.go              # Centralized error constants and formatted message templates
│       ├── wordlist.go            # EFF wordlist loader (//go:embed, sync.Once)
│       ├── rotator.go             # "Same Same But Different" rotation variant engine
│       ├── wordlist/              # Embedded data
│       │   └── eff_large.txt      # EFF Large Wordlist — 7776 words for passphrases
│       ├── generator_test.go      # Tests: generation, character classes, exclusions, uniqueness
│       ├── rotator_test.go        # Tests: rotation variants, uniqueness, dedup, edge cases
│       ├── scorer_test.go         # Tests: scoring, penalties, leet-speak, labels
│       ├── suggester_test.go      # Tests: suggestion output for various password types
│       ├── hibp_test.go           # NoOpChecker test double only — no HIBPChecker tests yet
│       └── wordlist_test.go       # Tests: wordlist loading, word count, idempotency
│
├── Makefile                       # Build, test, bench, vet, fmt — all common tasks
├── .goreleaser.yaml               # GoReleaser config — cross-compiled release binaries
├── .github/workflows/             # ci.yml (vet, test -race, build) and release.yml (GoReleaser on v* tag)
├── .gitignore                     # Go binaries, IDE files, .env, .claude/, OS junk
├── go.mod                         # Go module definition and direct dependencies
├── go.sum                         # Dependency checksums (auto-managed by Go)
│
├── README.md                      # Project overview, features, scoring algorithm, roadmap
├── CLAUDE.md                      # Claude Code guidance for AI assistants working in this repo
├── WORKPLAN.md                    # Completed sprint tracker for v0.1.6 Security Hardening
├── docs/                          # All documentation (except README)
│   ├── review.md           # Code review findings
│   ├── README.md                  # Documentation index
│   ├── arch.md                    # This file — project structure, file map, setup guide
│   ├── help.md                    # Internal process overview (how scoring, generation, etc. work)
│   ├── help_ext.md                # External package reference (cobra, pflag, stdlib usage)
│   ├── man.md                     # Symbol-by-symbol source reference
│   ├── specs/
│   │   └── 2026-03-23-password-vault-design.md  # Password Vault design spec (v0.3.0)
│   └── plans/
│       ├── 2026-02-24-initial-plan.md           # Initial plan: architecture decisions, roadmap, risk register
│       └── 2026-11-03-ssbd-mini-cli.md          # Plan: stdlib-only Go + Rust mini rotation CLIs
```

---

## File Reference

### Documentation Files

| File | Purpose | Audience |
|---|---|---|
| [README.md](../README.md) | Project overview — what PassForge is, features, tech stack, roadmap | Everyone (first thing you read) |
| [CLAUDE.md](../CLAUDE.md) | Claude Code guidance — build commands, architecture summary, conventions, project status | AI assistants and contributors using Claude Code |
| [plans/2026-02-24-initial-plan.md](plans/2026-02-24-initial-plan.md) | Implementation plan + codebase audit — platform strategy, milestones, feature tiers, design decisions, risk register | Contributors, architects |
| [review.md](review.md) | Code review findings — issues identified during automated review | Contributors, maintainers |
| [arch.md](arch.md) | This file — directory structure, file map, setup/run instructions | New developers, onboarding |
| [help.md](help.md) | Internal process overview — how generation, scoring, suggestions, breach checking work at a high level | Developers wanting to understand the logic |
| [help_ext.md](help_ext.md) | External package reference — what cobra, pflag, mousetrap do and how we use them; notable stdlib packages | Developers new to the dependencies |
| [man.md](man.md) | Symbol-by-symbol source reference — every function, known quirks, measured memory | Deep reference when reading source code |
| [WORKPLAN.md](../WORKPLAN.md) | Completed sprint tracker for v0.1.6 Security Hardening — broken down tasks and progress | Historical reference |

### Reading order for new contributors

1. **README.md** — what does this project do?
2. **CLAUDE.md** — build commands, conventions, and project status (especially useful for AI contributors)
3. **arch.md** (this file) — how is it organized? how do I run it?
4. **help.md** — how do the internals work?
5. **help_ext.md** — what are the external dependencies?
6. **man.md** — deep dive into specific files/functions
7. **plans/2026-02-24-initial-plan.md** — future plans, architecture decisions, and codebase audit
8. **WORKPLAN.md** — completed sprint tracker for v0.1.6

### Source Files

#### `cmd/passforge/main.go`

The CLI entry point. Defines seven cobra subcommands:

| Command | What it does | Core function called |
|---|---|---|
| `generate` | Random password | `core.Generate(cfg)` |
| `passphrase` | EFF wordlist passphrase | `core.GeneratePassphrase(cfg)` |
| `check` | Score a password's strength | `core.Score(pw)` + optional `HIBPChecker` |
| `suggest` | Improvement suggestions | `core.Score(pw)` (includes suggestions) |
| `rotate` / `ssbd` | Rotation variants (Same Same But Different) | `core.RotateWithConfig(pw, cfg)` |
| `improve` | A stronger password built from the given one | `core.Improve(pw, cfg)` |
| `bulk` | Generate N passwords | `core.Generate(cfg)` in a loop |

Global flag `--json` enables JSON output on all commands. Passwords can optionally be supplied via secure stdin or interactive hidden prompt to avoid bash-history leaks. Exit codes: `0` strong, `1` weak, `2` breached, `3` operational failure.

#### `internal/core/errors.go`

A central dictionary of all `Err...` base errors and `Msg...` string formatting templates used throughout the `core` library and CLI. Centralizes the string literals for easier maintenance, testing, and translation.

#### `internal/core/config.go`

Data types, named constants (defaults, thresholds, penalties) and `Validate()` methods. Defines:
- `GeneratorConfig` — length, character class toggles, exclusion list
- `PassphraseConfig` — word count, separator, capitalization, number suffix
- `RotateConfig` — count, min/max length, strict-length toggle, intensity, min score
- `ImproveConfig` — intensity, min score, min added
- `ImproveResult` — password, score before and after, label, random characters added, changed
- `ScoreResult` — score, label, entropy, penalties, suggestions, breach flag
- `LabelForScore()` — maps 0-100 score to Weak/Fair/Strong/Very Strong

#### `internal/core/generator.go`

Two public functions:
- `Generate(cfg)` — builds charset from config, reserves one random position per enabled class, then fills the rest from the full charset via `crypto/rand`
- `GeneratePassphrase(cfg)` — picks random words from EFF list, optionally capitalizes and appends a digit

Helper functions: `buildCharset()`, `enabledClassChars()`, `filterExcluded()`, `countEnabledClasses()`, `randomPermutation()`, `cryptoRandInt()`

#### `internal/core/scorer.go`

Single public function `Score(password)` that returns a `ScoreResult`. Pipeline:
1. Calculate Shannon entropy → base score
2. Subtract penalties: sequences (-8/-15), repeats (-10/-20), keyboard walks (-10/-20), dictionary match (-40), leet-speak match (-30)
3. Add length bonus (up to +15 for passwords > 12 chars)
4. Clamp to 0-100
5. Generate suggestions via `Suggest()`

Helper functions: `calculateEntropy()`, `characterPoolSize()`, `entropyToBaseScore()`, `sequencePenalty()`, `repeatPenalty()`, `keyboardWalkPenalty()`, `normalizeLeet()`, `reverseString()`

#### `internal/core/dictionary.go`

~200 most common breached passwords stored as a Go slice, loaded into a `map[string]struct{}` on first access via `sync.Once`. Case-insensitive O(1) lookups.

#### `internal/core/improve.go`

`Improve(password, cfg)` — returns a stronger password built from the given one. Adds the missing character classes, then appends random characters: always `ImproveConfig.MinAdded` (12 by default), then more, up to `ImproveMaxAdded` (24) in all, while the score is below `ImproveConfig.MinScore`. Above intensity 1 it first applies the rotator's random case and leet swaps. When the target is out of reach it returns the result together with `ErrTargetUnreached`.

#### `internal/core/suggester.go`

`Suggest(password, result)` — examines the password and its score result, returns a list of human-readable improvement tips (missing classes, length, patterns, dictionary hits, breach warnings).

#### `internal/core/hibp.go`

HIBP k-anonymity protocol:
1. SHA-1 hash the password
2. Send first 5 hex chars to `api.pwnedpasswords.com/range/`
3. Check if remaining 35 chars appear in the response

Defines the `BreachChecker` interface:
- `HIBPChecker` — real HTTP client with 5s timeout and an `io.LimitReader` (1 MiB cap) to prevent DoS from maliciously large responses
- `NoOpChecker` — always returns false; defined in `hibp_test.go`, so it is available to tests only

#### `internal/core/rotator.go`

The "Same Same But Different" engine. Two public functions:
- `Rotate(base, count)` — v1 API, same-length substitution-only variants (delegates to `RotateWithConfig` with `StrictLength: true`)
- `RotateWithConfig(base, cfg)` — v2 API with full configuration: variable-length variants via insertions, appends, prepends, and repeat-dropping, constrained by `MinLength`/`MaxLength` (±3 chars from base)

Substitution mutations hit randomly chosen positions (`crypto/rand`), with `RotateConfig.Intensity` (1–5) setting how many. When that change count is used up, or none of its variants passes `MinScore`, the nearest other change counts are tried; mixed-radix enumeration then fills any gap in a small mutation space. One candidate budget bounds the search. Length mutations use a two-phase pipeline (random substitution variant, then length changes) with no enumeration fallback. Characters with no alternate, including letters with no case pair, are never changed. Deduplicates against the base and all prior variants.

#### `internal/core/wordlist.go`

Loads the EFF Large Wordlist (7776 words) via `//go:embed`. Parses the tab-separated format once on first call, caches the result. Used only by `GeneratePassphrase()`.

#### Test Files

Tests live alongside the code they test. `cmd/passforge/main_test.go` covers the CLI (ssbd alias, JSON output, length, intensity and min-score flags, rotate and improve error paths, partial results on a shortfall, stdin input, `check` exit codes); the rest are in `internal/core/`:
- `generator_test.go` — default config, custom lengths, character classes, exclusions, invalid input, uniqueness
- `rotator_test.go` — variant uniqueness, dedup, count validation, empty input, limited mutation points, structure preservation, variable-length growth/shrink, strict-length override, bounds validation, length mutation helpers, intensity levels, spread of random changes, enumeration fallback, non-Latin input, shortfall errors. Rotation output is random, so these assert properties (count, uniqueness, length, positions changed), never exact strings
- `improve_test.go` — target reached, missing classes, which letter flips, base kept at intensity 1 and changed above it, guessable base still extended, growth past the minimum, target out of reach, validation, invalid UTF-8
- `scorer_test.go` — empty passwords, common passwords, leet-speak, sequences, repeats, keyboard walks, strong passwords, length bonus, labels, generated-password-is-strong integration test
- `suggester_test.go` — short passwords, missing classes, common passwords, strong passwords
- `wordlist_test.go` — word count (7776), known words, idempotent loading

---

## Setup

### Prerequisites

- **Go 1.26+** (go.mod specifies `go 1.26.0`)
- **Git** (to clone the repo)

### Clone and Build

```bash
# Clone
git clone https://github.com/nickpricks/ssbd.git passforge
cd passforge

# Download dependencies
go mod tidy

# Build the CLI binary
go build -o passforge ./cmd/passforge

# Or install globally
go install ./cmd/passforge
```

### Run

```bash
# Generate a 20-char password
./passforge generate --length 20

# Generate a 4-word passphrase
./passforge passphrase --words 4 --separator "-"

# Check strength of a password
./passforge check "MyP@ssw0rd"

# Check with breach detection (hits HIBP API)
./passforge check --breach "password123"

# Get improvement suggestions
./passforge suggest "hello123"

# Build a stronger password from a weak one (random output)
./passforge improve "summer2024"

# Bulk generate 10 passwords as JSON
./passforge bulk --count 10 --length 16 --json

# Generate digits-only PIN
./passforge generate --length 6 --no-upper --no-lower --no-symbols

# Exclude ambiguous characters
./passforge generate --length 20 --exclude "0OIl1"

# Rotation variants — same length (default)
./passforge rotate "p@sSwor4" --count 5

# Rotation variants — variable length
./passforge rotate "p@sSwor4" --count 5 --min-length 8 --max-length 11

# Rotation variants — strict length (force same as base)
./passforge rotate "p@sSwor4" --count 5 --strict-length
```

### Run Tests

```bash
# All tests
go test ./...

# Verbose output
go test ./... -v

# With coverage
go test ./... -cover

# Specific package
go test ./internal/core/ -v
```

### Development

A `Makefile` is provided for common tasks. Run `make help` to see all targets.

```bash
make build                    # Build the passforge binary
make generate ARGS="-l 20"    # Run without building (one target per subcommand)
make test                     # All tests (verbose)
make bench                    # Benchmarks with memory stats
make vet                      # Static analysis
make fmt                      # Format all Go files
make cover                    # Tests with coverage report
make all                      # vet + test + bench
make clean                    # Remove build artifacts
```

Or use raw Go commands:

```bash
go fmt ./...
go vet ./...
go build ./...
go run ./cmd/passforge generate --length 20
```

---

## Architecture Diagram

```
┌─────────────────────────────────────────────────────────┐
│                     User Interface                       │
├──────────────┬──────────────────┬───────────────────────┤
│  CLI (cobra) │  Web (Fiber) M3  │  Desktop (Fyne) M4   │
│  cmd/passforge│ cmd/passforge-web│ cmd/passforge-desktop │
└──────┬───────┴────────┬─────────┴──────────┬────────────┘
       │                │                    │
       └────────────────┼────────────────────┘
                        │
                        ▼
       ┌────────────────────────────────┐
       │        internal/core           │
       │    (shared library — no UI)    │
       ├────────────────────────────────┤
       │  Generate()      → password    │
       │  GeneratePassphrase() → phrase │
       │  Score()         → result      │
       │  Suggest()       → []string    │
       │  IsBreached()    → bool        │
       └───────┬──────────────┬─────────┘
               │              │
        ┌──────┴──────┐  ┌───┴────────────┐
        │  Embedded   │  │  HIBP API      │
        │  wordlist   │  │  (optional,    │
        │  dictionary │  │   network)     │
        └─────────────┘  └────────────────┘
```

All three UI targets (CLI, Web, Desktop) call the same `internal/core` library. The core has zero knowledge of how it's being consumed. Data flows in via config structs, out via result structs. The only external network call is the optional HIBP breach check.
