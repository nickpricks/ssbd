# WORKPLAN — PassForge v0.1.6: Security Hardening

> Current focus: address critical and high-severity findings from [code review](docs/review.md).

---

## Tracker

| # | Task | Priority | Status |
|---|------|----------|--------|
| 1 | Stdin/prompt password input | Critical | done |
| 2 | HIBP hard-fail on `--breach` errors | Critical | done |
| 3 | `io.LimitReader` on HIBP response | High | done |
| 4 | Keyboard walk penalty fix (largest-first) | High | done |
| 5 | Rune-based entropy scoring | High | done |
| 6 | `ScoreResult.MarkBreached()` method | Medium | done |
| 7 | Distinct exit codes + typed errors from `RunE` | Medium | done |
| 8 | Typed errors in rotator | Medium | done |
| 9 | Config `Validate()` methods | Medium | done |
| 10 | Wordlist size validation | Low | done |
| 11 | Cleanup: SymbolPoolSize, dead code, NoOpChecker, global state, flag UX | Low | done |
| 12 | Test coverage: CLI integration, HIBP mock, Unicode, bulk, passphrase | — | partial — no HIBP mock-server test and no `bulk` CLI test exist (checked 2026-12-30) |
| 13 | Updations of docs/arch (Complete project structure, file reference, and setup guide), docs/man (Line-by-line documentation of every source file in the project.), help (How the core library works, explained simply.), helpext (Reference for all third-party dependencies used by PassForge. with a bit of explanation.) | — | done |

---

## Details

### 1. Stdin/prompt password input (Critical)

**Files:** `cmd/passforge/main.go`

CLI args are visible via `ps aux` / `/proc/<pid>/cmdline`. Read from stdin when `-` is passed or no arg is given; prompt with hidden echo otherwise.

```bash
echo "MySecret123!" | passforge check -
passforge check          # prompts with hidden input
```

### 2. HIBP hard-fail (Critical)

**Files:** `cmd/passforge/main.go`

When `--breach` is explicit and the check fails (network, HTTP 429/503, DNS), exit with code 3 ("breach check inconclusive") instead of silently proceeding as "not breached." Add `--breach-warn-only` flag for opt-in soft failure.

### 3. `io.LimitReader` on HIBP response (High)

**File:** `internal/core/hibp.go:54`

```go
body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 1 MiB cap
```

### 4. Keyboard walk penalty fix (High)

**File:** `internal/core/scorer.go:211-233`

Iterate from largest to smallest window size so `qwertyuiop` (10 chars) returns `KeyboardPenaltyLarge` instead of matching `qwer` first at window size 4.

### 5. Rune-based entropy scoring (High)

**Files:** `internal/core/scorer.go:99,67` · `internal/core/suggester.go:13`

Replace `len(password)` with `utf8.RuneCountInString(password)` for correct entropy on multi-byte Unicode input.

### 6. `ScoreResult.MarkBreached()` (Medium)

**File:** `internal/core/scorer.go` (new method)

Atomic method to set `Breached`, cap `Score`, update `Label`, append penalty and suggestion — prevents inconsistent state from manual field mutation.

### 7. Distinct exit codes (Medium)

**File:** `cmd/passforge/main.go`

- 0 = strong, 1 = weak, 2 = breached, 3 = operational error
- Return typed errors from `RunE`, handle exit codes in `main()` after `Execute()`
- Remove `os.Exit` calls inside Cobra handlers

### 8. Typed errors in rotator (Medium)

**File:** `internal/core/rotator.go`

Distinguish recoverable constraint errors from fatal `crypto/rand` failures so callers know when to retry vs. abort.

### 9. Config `Validate()` methods (Medium)

Add `Validate()` to `GeneratorConfig`, `PassphraseConfig`, `RotateConfig` to catch zero-value and invalid states early rather than deferring to consumer functions.

### 10. Wordlist size validation (Low)

**File:** `internal/core/wordlist.go`

After parsing, validate a minimum word count (~7000) to catch silent data loss from format corruption.

### 11. Cleanup items (Low)

- Fix `SymbolPoolSize` 32 → 31 (`internal/core/scorer.go`)
- Remove `normalizeBase` dead code or move to test file (`internal/core/rotator.go`)
- Move `NoOpChecker` to test file (`internal/core/hibp.go`)
- Eliminate global `jsonOutput` var — pass via command context or struct
- Consider `--no-upper`, `--no-lower` flag pattern for disabling defaults

### 12. Test coverage gaps

| Area | Gap | Status (checked 2026-12-30) |
|------|-----|-----|
| CLI integration | No tests for exit codes or JSON output | Closed for `check` and `rotate`/`ssbd`; other commands still untested |
| HIBP checker | No mock HTTP server tests | Open |
| Unicode | No multi-byte character tests for scorer | Open for scorer; rotator now has non-Latin tests |
| `bulkCmd` | Untested | Open |
| `GeneratePassphrase` | `AddNumber: true` path untested | Open |
| `cryptoRandInt` | Error paths untested | Open; needs an injectable random source |
| Rotator | Partial-result-with-error path untested | Closed: both the same-length and variable-length paths are tested |

---

## After v0.1.6

The following are deferred to **M1.x / v0.2.0 (CLI Polish)**:

- `improve.go` — password improvement engine (`passforge improve`) — done 2027-01-01; does not yet break patterns (sequences, repeats, keyboard walks), it outgrows them by adding characters. `Score()` still rates a common password inside a longer string as strong (`Password4<u-E^9` scored 82), which is why `improve` always appends 12 random characters by default; a substring dictionary check in the scorer is open
- Scoring gate — `--min-score` flag on `rotate` — done 2027-01-01
- Review of both (2027-01-02, six reviewers, 22 findings) — fixed, except these left open on purpose:
  - `improve --intensity 1` means "leave the original" while `rotate --intensity 1` changes one character; an intensity 0 for `improve` would align them
  - `RotateWithConfig` does not call `Validate()`: the core treats intensity 0 as the default, `Validate()` rejects it
  - `Suggest` keeps a stricter symbol rule (`hasSymbols`) than `classify()`, which `Score` and `Improve` share
  - `improve --json` carries no warning field; the low `--min-added` warning goes to stderr only
  - `ImproveResult.RandomAdded` does not count characters added to fill a missing class
- CI pipeline (fmt, vet, staticcheck, test matrix)
- GoReleaser + Homebrew tap
- Expanded dictionary (~100k SecLists)
- Shell completions (bash/zsh/fish)
- `HIBPChecker` tests against an `httptest` server; `bulk` CLI test (left over from item 12)
- `version`/`commit`/`date` vars + `rootCmd.Version` in `main.go` (GoReleaser already passes them) — done 2026-12-30

### Rotate: open test gaps and findings (recorded 2026-12-30)

Found while testing the random-rotation / `--intensity` change. Item 5 is fixed; the rest are open.

| # | Item | Where | Note |
|---|---|---|---|
| 1 | Random-source failure paths untested | `rotator.go` (7 blocks returning `ErrRandFailure`) | `cryptoRandInt` has no injection point; needs an injectable random source first |
| 2 | Dead guards, cannot be covered | `rotator.go`: `minLen < 1`, empty `lenMuts`, `step < 1`, three checks in `applyLengthMutation` | Remove or keep as defensive; decide |
| 3 | Shrink-only bounds can report fewer variants than exist | `generateVariableLengthVariants` | Variable-length path has no enumeration fallback. Fails loudly (exit 3, partial results). Pinned by `TestRotateWithConfig_VariableLengthShortfall` |
| 4 | Inverted range in error text | bounds more than 3 from base, e.g. `aabcdefgh --max-length 5` → "outside bounds [6, 5]" | Error is right, wording is wrong. Pinned by `TestRotateWithConfig_BoundsBeyondDeltaYieldNothing` |
| 5 | ~~Partial variants dropped by the CLI on error~~ | `rotateCmd` in `main.go` | Fixed 2027-01-02: the variants found are printed, then the error (exit 3). Pinned by `TestRotateCmd_PrintsPartialResultsOnShortfall` |
| 6 | Exit code 3 not directly tested | `main()` calls `os.Exit` | Tests only prove the error is not `ErrWeak`/`ErrBreached` |
| 7 | Hidden terminal prompt untested | `getPassword` (50%) | Needs a real terminal; also discards the `os.Stdin.Stat()` error |
| 8 | Flaky `TestGeneratePassphrase_Capitalize` | `generator_test.go` | Splits on `-`, but the wordlist has hyphenated words (`yo-yo`, `t-shirt`). Test bug; same hyphen makes `--separator -` output ambiguous |
| 9 | `RotateConfig.Intensity` comment says "0 = default" but `Validate()` rejects 0 | `config.go` | Core treats 0 as level 1; only `Validate()` callers see the rejection |

### Other findings (recorded 2026-12-30, while rewriting `docs/man.md`)

| # | Item | Where | Note |
|---|---|---|---|
| 1 | `bulk --count` with a negative value panics | `bulkCmd` in `main.go` | `makeslice: cap out of range`; `--count` is never validated |
| 2 | Leet-speak suggestion is unreachable | `Suggest` in `suggester.go` | The leet penalty text also contains "common password", and that `switch` branch comes first |
| 3 | Keyboard walk returns on the first matching row | `keyboardWalkPenalty` in `scorer.go` | A 4-key walk on an earlier row hides a 6-key walk on a later one (from reading the loop) |
| 4 | Scorer symbol pool is 31, `symbolChars` has 30 | `characterPoolSize` in `scorer.go` | Already noted in the initial plan |
| 5 | `--json` output escapes `<`, `>`, `&` (e.g. `\u003c`) | `printJSON` in `main.go` | Valid JSON, but a password copied from the raw text is wrong. Fix: `enc.SetEscapeHTML(false)` |
| 6 | Release tag filter also matches pre-release tags (`v1.2.3-rc1`) | `release.yml`, `.goreleaser.yaml` | No `release.prerelease` setting, so such a tag publishes as a normal release |

See [the initial plan](docs/plans/2026-02-24-initial-plan.md) for the full roadmap.

---

*Updated 2026-03-06. Item 12 status and leftovers corrected 2026-12-30; rotate test gaps added 2026-12-30.*
