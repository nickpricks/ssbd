# SSBD Mini CLI (Go + Rust, stdlib-only) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

> ⚠️ **Read before executing (noted 2026-12-30).** This plan reimplements the *old* v1 behaviour: exhaustive mixed-radix enumeration in a pinned order. The main engine in `internal/core/rotator.go` has since become random (`crypto/rand`, `--intensity`); enumeration survives there only as a fallback for short passwords. So the two mini CLIs would no longer match `passforge rotate` output. The `rotator.go:381-425` and `rotator.go:429-450` line references below are also stale — find `findMutations` and `applyMutationCycle` by name. `findMutations` now drops positions with no alternates, which the plan's fixtures do not account for. Decide first whether the mini CLIs should stay deterministic (a deliberate fork) or follow the random engine.

**Goal:** Two from-scratch, zero-dependency CLIs (`mini/go`, then `mini/rust`) that reimplement passforge's v1 same-length "Same Same But Different" rotation, built one small piece at a time so the Go and Rust versions can be read side by side.

**Architecture:** Each CLI is a thin `run(args, stdin, stdout, stderr) -> exit code` shell over six single-purpose units: leet table, mutation-point discovery, mixed-radix enumeration (`rotate`), arg parsing, password input, output. Neither imports `internal/core`; both are checked against one shared TSV fixture of expected variants, then diffed binary-vs-binary. The Rust tasks (9–16) mirror the Go tasks (1–8) one-to-one, same unit boundaries, same names modulo language casing.

**Tech Stack:** Go 1.26.0 (stdlib only: `encoding/json`, `io`, `os`, `unicode`, `testing`). Rust edition 2024 (std only, `#[test]` + `tests/` integration tests). No Cobra, no clap, no serde.

**Spec:** No standalone spec file. Requirements are the brief from Nick (2026-11-03) reproduced in Global Constraints below, plus the reference behaviour in `internal/core/rotator.go` (`Rotate`, `findMutations`, `applyMutationCycle`, `reverseLeet`) and `internal/core/scorer.go` (`leetMap`). Read those two files before Task 1.

## Global Constraints

- Command line: `ssbd-mini <password|-> [-n|--count N] [--json]`. Password from argument, `-` means read stdin, neither → usage error. No hidden-terminal prompt (that needs `x/term` / a crate; out of scope — say so in `--help`).
- Behaviour = v1 same-length rotation only: case flips + leet swaps. No variable-length variants, no scoring gate, no HIBP, no vault.
- Leet table = `leetMap` from `internal/core/scorer.go`, **in source order** (`@ 4 8 ( 3 6 # 1 ! | 0 $ 5 7 + 2`). The reverse map preserves that order (so `a → [@ 4]`, `i → [1 ! |]`, `s → [$ 5]`, `t → [7 +]`). This is what makes the mini deterministic; see Review Focus.
- Variant ordering (pinned): cycle `c = 0, 1, 2, …`; `remaining = c + 1`; for each mutation point in **position order**, `choices = len(alternates)+1`, `pick = remaining % choices`, `remaining /= choices`; `pick == 0` keeps the original, else `alternates[pick-1]`. Alternates order per position: case flip, then leet forms of the lowercased letter, then (if the char is a leet char) plain lowercase, plain uppercase; deduped, original excluded. The leftmost mutable position is the least-significant digit.
- Enumeration is exhaustive, not attempt-capped: the variant space is `∏ choices`; cycles run `0 .. space-2` (so `remaining` never wraps and never equals 0 = the base). `space` is computed with saturating multiplication (overflow → `u64::MAX` / `math.MaxUint64`).
- Fewer than N variants exist (pinned): print every variant that exists, write `warning: only K of N variants possible` to stderr, exit **1**. Zero mutable positions is an input error, exit 3, nothing on stdout.
- Exit codes (pinned): `0` all N variants printed · `1` partial (K < N printed) · `2` usage error (bad flag, bad `--count`, missing password, extra argument) · `3` input error (empty password after trim, no mutable positions, stdin read failure). `--help`/`-h` prints usage to stdout, exit 0.
- `--count` default **5**; must parse as an integer ≥ 1. Accepted forms: `-n N`, `--count N`, `--count=N`. `--` ends flag parsing so a password beginning with `-` can be given (`ssbd-mini -- -secret`).
- Stdin password: read all, trim leading/trailing whitespace (parity with `getPassword` in `cmd/passforge/main.go`, which uses `strings.TrimSpace`).
- Plain output: one line per variant, `N: variant`, 1-based (parity with passforge). JSON output: exactly `{"base":"<base>","variants":["v1","v2"]}` + `\n`, compact, no HTML escaping, `variants` is `[]` never `null`. Go and Rust output must be byte-identical for the fixture inputs.
- Error lines: `error: <message>` on stderr, then (for usage errors only) the usage text. Messages are pinned in Tasks 5, 6, 3 so both languages print the same bytes.
- Layout: `mini/fixtures/rotate.tsv` (shared), `mini/go/` (own `go.mod`, module `ssbd-mini`, `go 1.26.0`, package `main`, must NOT import `github.com/passforge/passforge/...`), `mini/rust/` (Cargo crate `ssbd-mini`, `edition = "2024"`, empty `[dependencies]`, lib + bin targets). The root `go vet ./...` / `go test ./...` skip `mini/go` automatically because it has its own `go.mod`.
- Toolchains verified on this machine 2026-11-03: `go version go1.27.3 darwin/arm64` (satisfies `go 1.26.0`), `rustc 1.99.0 (b940084d7 2026-09-28)`, `cargo 1.99.0 (5f94df478 2026-08-27)`.
- Tests first in every task, built-in frameworks only (`go test`, `cargo test`). Fixture rows are the cases ported from `internal/core/rotator_test.go` (`BasicVariants`, `SameLength`, `PreservesStructure`, `SimplePassword`, `AllDigitsNoMutations`, `SingleChar`) with exact expected values.
- Git: commit messages follow `/Users/nick/.claude/rules/git-commits.md` (imperative, capitalised, subject < 50 chars, no `Co-Authored-By`). **The executor asks Nick before running every `git commit`.** No push, no tag, no deploy steps anywhere in this plan.

## Review Focus

1. A password that begins with `-` (e.g. `-secret`): it must be accepted after `--`, and without `--` it must be reported as an unknown flag, not silently treated as stdin. → test in Task 5 / Task 13.
2. Stdin with CRLF or surrounding whitespace (`"  p@sSwor4\r\n"`): the variants must be of `p@sSwor4`, not of a 12-char string. → test in Task 6 / Task 14.
3. A long all-letter password (40 × `a`): the variant space is 4^40 ≈ 1.2e24, which overflows `uint64`; the program must still return the first N variants instantly and not panic/loop. → test in Task 3 / Task 11.
4. A password containing `"` or `\` under `--json`: output must stay valid JSON and both languages must escape identically (`\"`, `\\`). → test in Task 7 / Task 15.
5. Letters whose case mapping is not a single char (`ß` → `SS` in Rust; Go's `unicode.ToUpper('ß')` returns `ß`): a same-length tool must offer no case alternate for them, so `ß` alone has zero mutable positions in **both** languages. → fixture row `ß	1	ERR` (Task 1) + Rust unit test in Task 10. Known, accepted divergence: `İ` (U+0130) lowercases to one rune in Go but two chars in Rust; it is excluded from the fixture and documented in Task 10.

---

### Task 1: Go scaffold, shared fixture, leet table

**Files:**
- Create: `mini/fixtures/rotate.tsv`
- Create: `mini/go/go.mod`
- Create: `mini/go/leet.go`
- Create: `mini/go/leet_test.go`
- Modify: `.gitignore` (append `/mini/go/ssbd-mini` and `/mini/rust/target/`)

**Interfaces:**
- Consumes: nothing.
- Produces: `type leetPair struct { leet, plain rune }`, `var leetTable []leetPair` (16 entries, scorer.go source order), `func leetToPlain(r rune) (rune, bool)`, `func plainToLeet(plain rune) []rune` (table order, nil when none).
- Produces (fixture, read by Tasks 4 and 12): tab-separated, `#` lines are comments, columns `base`, `count`, then expected variants in order; a single trailing column `ERR` means "no mutable positions → error".

- [ ] **Step 1: Write the fixture**

`mini/fixtures/rotate.tsv` (tabs between columns; values computed from the pinned algorithm — do not retype from memory, copy this block):

```
# base	count	expected variants in order, or ERR (no mutable positions)
p@sSwor4	5	P@sSwor4	pasSwor4	PasSwor4	pAsSwor4	PAsSwor4
password	3	Password	pAssword	PAssword
a	1	A
a	5	A	@	4
aB	20	AB	@B	4B	ab	Ab	@b	4b	a8	A8	@8	48
Zz2	8	zz2	2z2	ZZ2	zZ2	2Z2	Z22	z22	222
héllo	3	Héllo	#éllo	hÉllo
999	1	ERR
ß	1	ERR
```

Rows `a 5` (3 of 5 exist) and `aB 20` (11 of 20 exist) pin the partial behaviour.

- [ ] **Step 2: Write `mini/go/go.mod`**

```
module ssbd-mini

go 1.26.0
```

- [ ] **Step 3: Write the failing tests in `mini/go/leet_test.go`**

```go
func TestLeetToPlain(t *testing.T) {
	cases := []struct{ in, want rune; ok bool }{{'@', 'a', true}, {'4', 'a', true}, {'|', 'i', true}, {'x', 0, false}, {'9', 0, false}}
	for _, c := range cases {
		got, ok := leetToPlain(c.in)
		if ok != c.ok || got != c.want { t.Errorf("leetToPlain(%q) = %q,%v want %q,%v", c.in, got, ok, c.want, c.ok) }
	}
}

func TestPlainToLeetPreservesTableOrder(t *testing.T) {
	cases := []struct{ in rune; want string }{{'a', "@4"}, {'i', "1!|"}, {'s', "$5"}, {'t', "7+"}, {'o', "0"}, {'x', ""}}
	for _, c := range cases {
		if got := string(plainToLeet(c.in)); got != c.want { t.Errorf("plainToLeet(%q) = %q want %q", c.in, got, c.want) }
	}
}

func TestLeetTableHas16Entries(t *testing.T) {
	if len(leetTable) != 16 { t.Fatalf("got %d entries", len(leetTable)) }
}
```

- [ ] **Step 4: Run to verify failure**

Run: `cd mini/go && go test ./...`
Expected: FAIL — `undefined: leetToPlain` (compile error).

- [ ] **Step 5: Implement `mini/go/leet.go`**

`leetTable` is a slice literal in exactly this order: `@→a 4→a 8→b (→c 3→e 6→g #→h 1→i !→i |→i 0→o $→s 5→s 7→t +→t 2→z`. Both lookups are linear scans over the slice (16 entries; a map would lose order).

- [ ] **Step 6: Run to verify pass**

Run: `cd mini/go && go test ./... && go vet ./...`
Expected: `ok  ssbd-mini`

- [ ] **Step 7: Append to `.gitignore`** the two lines `/mini/go/ssbd-mini` and `/mini/rust/target/`.

- [ ] **Step 8: Commit (ask first)**

```bash
git add .gitignore mini/fixtures/rotate.tsv mini/go/go.mod mini/go/leet.go mini/go/leet_test.go
git commit -m "Add ssbd-mini Go scaffold, leet table and fixture"
```

---

### Task 2: Go mutation-point discovery

**Files:**
- Create: `mini/go/mutate.go`
- Create: `mini/go/mutate_test.go`

**Interfaces:**
- Consumes: `leetToPlain`, `plainToLeet` (Task 1).
- Produces: `type mutation struct { pos int; original rune; alternates []rune }`, `func findMutations(runes []rune) []mutation` (position order; positions with no alternates are omitted).

- [ ] **Step 1: Write the failing tests**

```go
func TestFindMutations_PasswordFixture(t *testing.T) {
	muts := findMutations([]rune("p@sSwor4"))
	want := []struct{ pos int; alts string }{{0, "P"}, {1, "aA"}, {2, "S$5"}, {3, "s$5"}, {4, "W"}, {5, "O0"}, {6, "R"}, {7, "aA"}}
	if len(muts) != len(want) { t.Fatalf("got %d mutations want %d", len(muts), len(want)) }
	for i, w := range want {
		if muts[i].pos != w.pos || string(muts[i].alternates) != w.alts {
			t.Errorf("mutation %d = pos %d alts %q, want pos %d alts %q", i, muts[i].pos, string(muts[i].alternates), w.pos, w.alts)
		}
	}
}

func TestFindMutations_LeetCharOffersBothCases(t *testing.T) {
	muts := findMutations([]rune("Zz2"))
	if string(muts[2].alternates) != "zZ" { t.Errorf("'2' alternates = %q want \"zZ\"", string(muts[2].alternates)) }
	if string(muts[0].alternates) != "z2" { t.Errorf("'Z' alternates = %q want \"z2\"", string(muts[0].alternates)) }
}

func TestFindMutations_NoneForDigitsAndEszett(t *testing.T) {
	for _, in := range []string{"999", "ß", "", "-_."} {
		if got := findMutations([]rune(in)); len(got) != 0 { t.Errorf("%q: got %d mutations want 0", in, len(got)) }
	}
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/go && go test -run TestFindMutations ./...` → FAIL `undefined: findMutations`.

- [ ] **Step 3: Implement `findMutations` in `mini/go/mutate.go`**

Mirror `findMutations` in `internal/core/rotator.go:381-425` with the ordered table: for each rune, if `unicode.IsLetter(r)` append the case flip (`ToLower` if `IsUpper`, else `ToUpper`) then `plainToLeet(unicode.ToLower(r))`; if `leetToPlain(r)` hits, append plain and `unicode.ToUpper(plain)`; dedup in first-seen order excluding `r` (a private `dedupRunes(alts []rune, original rune) []rune`). Note `ToUpper('ß') == 'ß'`, so it is removed by the dedup — that is the ß pin.

- [ ] **Step 4: Run to verify pass** — `cd mini/go && go test ./... && go vet ./...` → `ok`.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/go/mutate.go mini/go/mutate_test.go
git commit -m "Add mutation-point discovery to ssbd-mini Go"
```

---

### Task 3: Go mixed-radix enumeration and `rotate`

**Files:**
- Create: `mini/go/rotate.go`
- Create: `mini/go/rotate_test.go`

**Interfaces:**
- Consumes: `mutation`, `findMutations` (Task 2).
- Produces: `func applyCycle(base []rune, muts []mutation, cycle uint64) []rune`; `func variantSpace(muts []mutation) uint64` (saturating at `math.MaxUint64`); sentinel errors `errEmptyBase = errors.New("password is empty")`, `errBadCount = errors.New("count must be at least 1")`, `errNoMutations = errors.New("password has no positions that can be varied (need letters or leet-speak characters)")`; `func rotate(base string, count int) ([]string, error)` — returns up to `count` variants in cycle order; fewer than `count` with a nil error when the space is exhausted; the three sentinels otherwise.

- [ ] **Step 1: Write the failing tests**

```go
func TestApplyCycle_FirstCyclesOfPasswordFixture(t *testing.T) {
	base := []rune("p@sSwor4")
	muts := findMutations(base)
	want := []string{"P@sSwor4", "pasSwor4", "PasSwor4", "pAsSwor4", "PAsSwor4"}
	for c, w := range want {
		if got := string(applyCycle(base, muts, uint64(c))); got != w { t.Errorf("cycle %d = %q want %q", c, got, w) }
	}
}

func TestVariantSpace(t *testing.T) {
	if got := variantSpace(findMutations([]rune("aB"))); got != 12 { t.Errorf("aB space = %d want 12", got) }
	if got := variantSpace(findMutations([]rune(strings.Repeat("a", 40)))); got != math.MaxUint64 { t.Errorf("40×a space = %d want saturated", got) }
}

func TestRotate_PartialWhenSpaceExhausted(t *testing.T) {
	got, err := rotate("a", 5)
	if err != nil || strings.Join(got, ",") != "A,@,4" { t.Fatalf("got %v, %v", got, err) }
}

func TestRotate_LongPasswordDoesNotOverflow(t *testing.T) {
	got, err := rotate(strings.Repeat("a", 40), 3)
	if err != nil || len(got) != 3 || got[0] != "A"+strings.Repeat("a", 39) { t.Fatalf("got %v, %v", got, err) }
}

func TestRotate_Errors(t *testing.T) {
	if _, err := rotate("", 1); !errors.Is(err, errEmptyBase) { t.Errorf("empty: %v", err) }
	if _, err := rotate("abc", 0); !errors.Is(err, errBadCount) { t.Errorf("count 0: %v", err) }
	if _, err := rotate("999", 1); !errors.Is(err, errNoMutations) { t.Errorf("999: %v", err) }
}

func TestRotate_UniqueSameLengthDiffersFromBase(t *testing.T) {
	// Ported from TestRotate_BasicVariants / _SameLength in internal/core/rotator_test.go.
	got, _ := rotate("p@sSwor4", 50)
	seen := map[string]bool{"p@sSwor4": true}
	for _, v := range got {
		if seen[v] || len([]rune(v)) != 8 { t.Errorf("bad variant %q", v) }
		seen[v] = true
	}
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/go && go test -run 'TestApplyCycle|TestVariantSpace|TestRotate' ./...` → FAIL, undefined symbols.

- [ ] **Step 3: Implement `mini/go/rotate.go`**

`applyCycle` is `applyMutationCycle` from `rotator.go:429-450` with `uint64` arithmetic. `variantSpace` multiplies `len(alternates)+1` per mutation; before each multiply check `space > math.MaxUint64/choices` and return `math.MaxUint64` if so. `rotate`: validate (`count < 1` → `errBadCount`; empty → `errEmptyBase`; no mutations → `errNoMutations`), then `for cycle := uint64(0); cycle < space-1 && len(out) < count; cycle++` append `string(applyCycle(...))`. Keep a `seen` map as a defensive dedup; the test above will show it never fires, which is the point of the pinned enumeration.

- [ ] **Step 4: Run to verify pass** — `cd mini/go && go test ./... && go vet ./...` → `ok`.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/go/rotate.go mini/go/rotate_test.go
git commit -m "Add mixed-radix rotate to ssbd-mini Go"
```

---

### Task 4: Go fixture-driven test

**Files:**
- Create: `mini/go/fixture_test.go`

**Interfaces:**
- Consumes: `rotate` (Task 3), `mini/fixtures/rotate.tsv` (Task 1).
- Produces: `func loadFixture(t *testing.T) []fixtureCase` with `type fixtureCase struct { base string; count int; want []string; wantErr bool }` (also used by Task 8's CLI test).

- [ ] **Step 1: Write the test**

```go
func TestRotate_MatchesSharedFixture(t *testing.T) {
	for _, c := range loadFixture(t) {
		got, err := rotate(c.base, c.count)
		if c.wantErr {
			if !errors.Is(err, errNoMutations) { t.Errorf("%q: want errNoMutations, got %v", c.base, err) }
			continue
		}
		if err != nil || !slices.Equal(got, c.want) { t.Errorf("%q n=%d: got %q (%v) want %q", c.base, c.count, got, err, c.want) }
	}
}
```

`loadFixture` reads `../fixtures/rotate.tsv` (path relative to the package dir, which is `go test`'s cwd), skips blank and `#` lines, splits on `\t`, `strconv.Atoi` column 1, `wantErr` when the remaining columns are exactly `["ERR"]`. Fail the test (`t.Fatalf`) if the file is missing or has fewer than 9 cases.

- [ ] **Step 2: Run to verify pass** — `cd mini/go && go test -run TestRotate_MatchesSharedFixture -v ./...` → PASS, and `-v` shows the test ran (not skipped). If any row fails, the fixture is wrong or Task 2/3 is — the fixture values were generated from the pinned algorithm, so suspect the code first.

- [ ] **Step 3: Commit (ask first)**

```bash
git add mini/go/fixture_test.go
git commit -m "Check ssbd-mini Go against shared fixture"
```

---

### Task 5: Go argument parsing

**Files:**
- Create: `mini/go/args.go`
- Create: `mini/go/args_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `const defaultCount = 5`; `const usage = ...` (text below); `type options struct { password string; fromStdin bool; count int; json bool; help bool }`; `func parseArgs(args []string) (options, error)` — `args` excludes argv[0]; error messages are the exact strings in the tests.

Usage text (stdout on `--help`, stderr after a usage error):

```
usage: ssbd-mini <password|-> [-n|--count N] [--json]

Same Same But Different: print N same-length variants of a password
by cycling case flips and leet-speak swaps.

  <password>     the base password; use - to read it from stdin
  -n, --count N  number of variants (default 5)
  --json         print {"base":...,"variants":[...]} instead of lines
  --             end of flags (for passwords that start with -)
  -h, --help     show this help

No interactive prompt: pass the password as an argument or via stdin.
Exit codes: 0 ok, 1 fewer than N variants exist, 2 usage, 3 input error.
```

- [ ] **Step 1: Write the failing tests**

```go
func TestParseArgs(t *testing.T) {
	cases := []struct{ args []string; want options; wantErr string }{
		{[]string{"p@ss"}, options{password: "p@ss", count: 5}, ""},
		{[]string{"-"}, options{fromStdin: true, count: 5}, ""},
		{[]string{"p@ss", "-n", "3"}, options{password: "p@ss", count: 3}, ""},
		{[]string{"--count", "7", "p@ss"}, options{password: "p@ss", count: 7}, ""},
		{[]string{"--count=2", "--json", "p@ss"}, options{password: "p@ss", count: 2, json: true}, ""},
		{[]string{"--", "-secret"}, options{password: "-secret", count: 5}, ""},
		{[]string{"-h"}, options{help: true, count: 5}, ""},
		{[]string{}, options{}, "missing password (pass it as an argument or - for stdin)"},
		{[]string{"-secret"}, options{}, "unknown flag: -secret"},
		{[]string{"p@ss", "extra"}, options{}, "unexpected extra argument: extra"},
		{[]string{"p@ss", "-n"}, options{}, "--count requires a number"},
		{[]string{"p@ss", "-n", "abc"}, options{}, "--count requires a number"},
		{[]string{"p@ss", "--count=0"}, options{}, "count must be at least 1"},
	}
	for _, c := range cases {
		got, err := parseArgs(c.args)
		if c.wantErr != "" {
			if err == nil || err.Error() != c.wantErr { t.Errorf("%v: err %v want %q", c.args, err, c.wantErr) }
			continue
		}
		if err != nil || got != c.want { t.Errorf("%v: got %+v, %v want %+v", c.args, got, err, c.want) }
	}
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/go && go test -run TestParseArgs ./...` → FAIL `undefined: parseArgs`.

- [ ] **Step 3: Implement `parseArgs` in `mini/go/args.go`**

Start from `options{count: defaultCount}` (so `-h` alone still reports `count: 5`). A single index loop over `args`: once `--` is seen every later token is positional; `-h`/`--help` sets `help` and returns immediately (so `-h` alone is not a "missing password"); `-n`/`--count` take the next token, `--count=N` splits on `=`; any other token starting with `-` and longer than 1 char is `unknown flag: <tok>`; a bare `-` or non-dash token is the password (second positional → `unexpected extra argument`). Parse N with `strconv.Atoi`; failure → `--count requires a number`; `< 1` → `count must be at least 1`. Missing password is checked last, after `help`.

- [ ] **Step 4: Run to verify pass** — `cd mini/go && go test ./... && go vet ./...` → `ok`.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/go/args.go mini/go/args_test.go
git commit -m "Add hand-rolled arg parsing to ssbd-mini Go"
```

---

### Task 6: Go password input

**Files:**
- Create: `mini/go/input.go`
- Create: `mini/go/input_test.go`

**Interfaces:**
- Consumes: `options` (Task 5).
- Produces: `func readPassword(opts options, stdin io.Reader) (string, error)` — returns `opts.password` when `!opts.fromStdin`; otherwise `io.ReadAll(stdin)`, `strings.TrimSpace`; empty result (either path) → `errEmptyBase` (Task 3); read failure → `fmt.Errorf("reading stdin: %w", err)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestReadPassword(t *testing.T) {
	if got, _ := readPassword(options{password: "p@ss"}, strings.NewReader("ignored")); got != "p@ss" { t.Errorf("arg: %q", got) }
	if got, _ := readPassword(options{fromStdin: true}, strings.NewReader("  p@sSwor4\r\n")); got != "p@sSwor4" { t.Errorf("stdin trim: %q", got) }
	if _, err := readPassword(options{fromStdin: true}, strings.NewReader("\n")); !errors.Is(err, errEmptyBase) { t.Errorf("blank stdin: %v", err) }
	if _, err := readPassword(options{fromStdin: true}, iotest.ErrReader(io.ErrUnexpectedEOF)); err == nil || !strings.HasPrefix(err.Error(), "reading stdin: ") { t.Errorf("read error: %v", err) }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/go && go test -run TestReadPassword ./...` → FAIL `undefined: readPassword`.

- [ ] **Step 3: Implement `readPassword` in `mini/go/input.go`** per the Interfaces block.

- [ ] **Step 4: Run to verify pass** — `cd mini/go && go test ./... && go vet ./...` → `ok`.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/go/input.go mini/go/input_test.go
git commit -m "Add stdin/arg password input to ssbd-mini Go"
```

---

### Task 7: Go output (plain + JSON)

**Files:**
- Create: `mini/go/output.go`
- Create: `mini/go/output_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `func writePlain(w io.Writer, variants []string) error` (lines `i+1: v`); `func writeJSON(w io.Writer, base string, variants []string) error` (shape pinned in Global Constraints; implemented with `json.NewEncoder(w)` + `enc.SetEscapeHTML(false)`, no indent; `variants == nil` is written as `[]`).

- [ ] **Step 1: Write the failing tests**

```go
func TestWritePlain(t *testing.T) {
	var b bytes.Buffer
	writePlain(&b, []string{"A", "@"})
	if b.String() != "1: A\n2: @\n" { t.Errorf("got %q", b.String()) }
}

func TestWriteJSON(t *testing.T) {
	var b bytes.Buffer
	writeJSON(&b, `p"a\s<`, []string{"P\"a\\s<"})
	if b.String() != `{"base":"p\"a\\s<","variants":["P\"a\\s<"]}`+"\n" { t.Errorf("got %s", b.String()) }
	b.Reset()
	writeJSON(&b, "x", nil)
	if b.String() != `{"base":"x","variants":[]}`+"\n" { t.Errorf("nil variants: %s", b.String()) }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/go && go test -run 'TestWritePlain|TestWriteJSON' ./...` → FAIL, undefined.

- [ ] **Step 3: Implement `mini/go/output.go`** with a private `type jsonDoc struct { Base string `json:"base"`; Variants []string `json:"variants"` }`; substitute `[]string{}` when `variants` is nil.

- [ ] **Step 4: Run to verify pass** — `cd mini/go && go test ./... && go vet ./...` → `ok`.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/go/output.go mini/go/output_test.go
git commit -m "Add plain and JSON output to ssbd-mini Go"
```

---

### Task 8: Go `run`, exit codes, `main`

**Files:**
- Create: `mini/go/main.go`
- Create: `mini/go/main_test.go`

**Interfaces:**
- Consumes: `parseArgs`, `usage` (Task 5), `readPassword` (Task 6), `rotate` + sentinels (Task 3), `writePlain`, `writeJSON` (Task 7), `loadFixture` (Task 4).
- Produces: `const ( exitOK = 0; exitPartial = 1; exitUsage = 2; exitInput = 3 )`; `func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int`; `func main()` = `os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))`. Binary name `ssbd-mini` (`go build -o ssbd-mini .`).

- [ ] **Step 1: Write the failing tests**

```go
func runCLI(t *testing.T, stdin string, args ...string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = run(args, strings.NewReader(stdin), &o, &e)
	return code, o.String(), e.String()
}

func TestRun_FixtureRowsEndToEnd(t *testing.T) {
	for _, c := range loadFixture(t) {
		code, out, errOut := runCLI(t, "", c.base, "-n", strconv.Itoa(c.count))
		switch {
		case c.wantErr:
			if code != exitInput || out != "" || errOut != "error: "+errNoMutations.Error()+"\n" { t.Errorf("%q: code %d out %q err %q", c.base, code, out, errOut) }
		case len(c.want) < c.count:
			if code != exitPartial || errOut != fmt.Sprintf("warning: only %d of %d variants possible\n", len(c.want), c.count) { t.Errorf("%q: code %d err %q", c.base, code, errOut) }
		default:
			if code != exitOK || errOut != "" { t.Errorf("%q: code %d err %q", c.base, code, errOut) }
		}
		if !c.wantErr {
			var want strings.Builder
			for i, v := range c.want { fmt.Fprintf(&want, "%d: %s\n", i+1, v) }
			if out != want.String() { t.Errorf("%q: out %q want %q", c.base, out, want.String()) }
		}
	}
}

func TestRun_StdinAndJSON(t *testing.T) {
	code, out, _ := runCLI(t, "p@sSwor4\n", "-", "-n", "2", "--json")
	if code != exitOK || out != `{"base":"p@sSwor4","variants":["P@sSwor4","pasSwor4"]}`+"\n" { t.Errorf("code %d out %q", code, out) }
}

func TestRun_UsageAndHelp(t *testing.T) {
	if code, _, errOut := runCLI(t, ""); code != exitUsage || !strings.HasPrefix(errOut, "error: missing password") || !strings.Contains(errOut, "usage: ssbd-mini") { t.Errorf("no args: %d %q", code, errOut) }
	if code, out, _ := runCLI(t, "", "--help"); code != exitOK || out != usage { t.Errorf("help: %d %q", code, out) }
	if code, _, errOut := runCLI(t, "", "-", "-n", "0"); code != exitUsage || !strings.HasPrefix(errOut, "error: count must be at least 1\n") { t.Errorf("count 0: %d %q", code, errOut) }
	if code, _, errOut := runCLI(t, "   \n", "-"); code != exitInput || errOut != "error: password is empty\n" { t.Errorf("blank stdin: %d %q", code, errOut) }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/go && go test -run TestRun ./...` → FAIL `undefined: run`.

- [ ] **Step 3: Implement `run` and `main` in `mini/go/main.go`**

Order inside `run`: `parseArgs` (error → `error: <msg>\n` + usage on stderr, `exitUsage`; `help` → usage on stdout, `exitOK`) → `readPassword` (error → `error: <msg>\n`, `exitInput`) → `rotate` (error → `error: <msg>\n`, `exitInput`; `rotate` cannot return `errBadCount` here because `parseArgs` already rejected it) → write (`--json` or plain) → if `len(variants) < opts.count` write the warning and return `exitPartial`, else `exitOK`. Write failures to stdout are ignored (nothing sensible to do).

- [ ] **Step 4: Run to verify pass** — `cd mini/go && go test ./... && go vet ./... && go build -o ssbd-mini . && ./ssbd-mini p@sSwor4` → tests `ok`, binary prints the five fixture variants, `echo $?` is `0`. Also `./ssbd-mini a -n 5; echo $?` → three lines, warning on stderr, `1`.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/go/main.go mini/go/main_test.go
git commit -m "Wire ssbd-mini Go CLI with exit codes"
```

---

### Task 9: Rust scaffold and leet table (mirrors Task 1)

**Files:**
- Create: `mini/rust/Cargo.toml`
- Create: `mini/rust/src/lib.rs` (module declarations only for now)
- Create: `mini/rust/src/main.rs` (placeholder `fn main() {}` until Task 16)
- Create: `mini/rust/src/leet.rs`

**Interfaces:**
- Consumes: nothing.
- Produces: `pub const LEET_TABLE: &[(char, char)]` (16 `(leet, plain)` pairs, same order as Go), `pub fn leet_to_plain(c: char) -> Option<char>`, `pub fn plain_to_leet(plain: char) -> Vec<char>`.

- [ ] **Step 1: Write `Cargo.toml`**

```toml
[package]
name = "ssbd-mini"
version = "0.1.0"
edition = "2024"

[dependencies]
```

`src/lib.rs`: `pub mod leet;` (later tasks append `pub mod mutate; pub mod rotate; pub mod args; pub mod input; pub mod output;`). The lib crate is `ssbd_mini`; the bin is `ssbd-mini`.

- [ ] **Step 2: Write the failing tests** at the bottom of `src/leet.rs`

```rust
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn leet_to_plain_cases() {
        assert_eq!(leet_to_plain('@'), Some('a'));
        assert_eq!(leet_to_plain('4'), Some('a'));
        assert_eq!(leet_to_plain('|'), Some('i'));
        assert_eq!(leet_to_plain('x'), None);
        assert_eq!(leet_to_plain('9'), None);
    }
    #[test]
    fn plain_to_leet_preserves_table_order() {
        for (plain, want) in [('a', "@4"), ('i', "1!|"), ('s', "$5"), ('t', "7+"), ('o', "0"), ('x', "")] {
            assert_eq!(plain_to_leet(plain).into_iter().collect::<String>(), want, "{plain}");
        }
    }
    #[test]
    fn table_has_16_entries() { assert_eq!(LEET_TABLE.len(), 16); }
}
```

- [ ] **Step 3: Run to verify failure** — `cd mini/rust && cargo test` → compile error, `leet_to_plain` not found.

- [ ] **Step 4: Implement `src/leet.rs`** — slice constant in the pinned order; both lookups are `iter().find` / `filter` over the slice.

- [ ] **Step 5: Run to verify pass** — `cd mini/rust && cargo test && cargo clippy 2>/dev/null || true` → `test result: ok. 3 passed`. (`clippy` is optional; stdlib-only is enforced by the empty `[dependencies]` — verify with `grep -c '^name' Cargo.lock` = `1`.)

- [ ] **Step 6: Commit (ask first)**

```bash
git add mini/rust/Cargo.toml mini/rust/Cargo.lock mini/rust/src/lib.rs mini/rust/src/main.rs mini/rust/src/leet.rs
git commit -m "Add ssbd-mini Rust scaffold and leet table"
```

---

### Task 10: Rust mutation-point discovery (mirrors Task 2)

**Files:**
- Create: `mini/rust/src/mutate.rs`
- Modify: `mini/rust/src/lib.rs` (add `pub mod mutate;`)

**Interfaces:**
- Consumes: `leet_to_plain`, `plain_to_leet` (Task 9).
- Produces: `pub struct Mutation { pub pos: usize, pub original: char, pub alternates: Vec<char> }`; `pub fn find_mutations(chars: &[char]) -> Vec<Mutation>`; private `fn single_case(mapped: impl Iterator<Item = char>) -> Option<char>` returning `Some` only when the mapping yields exactly one char.

- [ ] **Step 1: Write the failing tests**

```rust
#[cfg(test)]
mod tests {
    use super::*;
    fn alts(m: &Mutation) -> String { m.alternates.iter().collect() }
    #[test]
    fn password_fixture_positions() {
        let muts = find_mutations(&"p@sSwor4".chars().collect::<Vec<_>>());
        let want = [(0, "P"), (1, "aA"), (2, "S$5"), (3, "s$5"), (4, "W"), (5, "O0"), (6, "R"), (7, "aA")];
        assert_eq!(muts.len(), want.len());
        for (m, (pos, a)) in muts.iter().zip(want) { assert_eq!((m.pos, alts(m).as_str()), (pos, a)); }
    }
    #[test]
    fn leet_char_offers_both_cases() {
        let muts = find_mutations(&"Zz2".chars().collect::<Vec<_>>());
        assert_eq!(alts(&muts[0]), "z2");
        assert_eq!(alts(&muts[2]), "zZ");
    }
    #[test]
    fn none_for_digits_and_eszett() {
        for s in ["999", "ß", "", "-_."] { assert!(find_mutations(&s.chars().collect::<Vec<_>>()).is_empty(), "{s}"); }
    }
    #[test]
    fn multi_char_case_mapping_is_skipped() {
        assert_eq!(single_case('ß'.to_uppercase()), None);
        assert_eq!(single_case('é'.to_uppercase()), Some('É'));
    }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/rust && cargo test mutate` → compile error.

- [ ] **Step 3: Implement `src/mutate.rs`**

Same order as Go: if `c.is_alphabetic()`, push `single_case(c.to_lowercase())` when `c.is_uppercase()` else `single_case(c.to_uppercase())` (skip on `None`), then `plain_to_leet(lower)` where `lower = single_case(c.to_lowercase()).unwrap_or(c)`; if `leet_to_plain(c)` is `Some(p)`, push `p` and `single_case(p.to_uppercase())`; dedup in first-seen order excluding `c`. Add a doc comment on `find_mutations` recording the accepted divergence from Go: `İ` (U+0130) lowercases to two chars in Rust, so it gets no alternates here but four in Go; the fixture avoids it.

- [ ] **Step 4: Run to verify pass** — `cd mini/rust && cargo test` → all pass.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/rust/src/mutate.rs mini/rust/src/lib.rs
git commit -m "Add mutation-point discovery to ssbd-mini Rust"
```

---

### Task 11: Rust mixed-radix enumeration and `rotate` (mirrors Task 3)

**Files:**
- Create: `mini/rust/src/rotate.rs`
- Modify: `mini/rust/src/lib.rs` (add `pub mod rotate;`)

**Interfaces:**
- Consumes: `Mutation`, `find_mutations` (Task 10).
- Produces: `pub fn apply_cycle(base: &[char], muts: &[Mutation], cycle: u64) -> Vec<char>`; `pub fn variant_space(muts: &[Mutation]) -> u64` (`saturating_mul`); `#[derive(Debug, PartialEq)] pub enum RotateError { EmptyBase, BadCount, NoMutations }` with `impl Display` producing exactly the Go sentinel strings (`password is empty`, `count must be at least 1`, `password has no positions that can be varied (need letters or leet-speak characters)`) and `impl std::error::Error`; `pub fn rotate(base: &str, count: usize) -> Result<Vec<String>, RotateError>` with the same partial semantics as Go.

- [ ] **Step 1: Write the failing tests**

```rust
#[cfg(test)]
mod tests {
    use super::*;
    use crate::mutate::find_mutations;
    fn chars(s: &str) -> Vec<char> { s.chars().collect() }
    #[test]
    fn first_cycles_of_password_fixture() {
        let base = chars("p@sSwor4");
        let muts = find_mutations(&base);
        for (c, want) in ["P@sSwor4", "pasSwor4", "PasSwor4", "pAsSwor4", "PAsSwor4"].iter().enumerate() {
            assert_eq!(apply_cycle(&base, &muts, c as u64).iter().collect::<String>(), *want);
        }
    }
    #[test]
    fn variant_space_counts_and_saturates() {
        assert_eq!(variant_space(&find_mutations(&chars("aB"))), 12);
        assert_eq!(variant_space(&find_mutations(&chars(&"a".repeat(40)))), u64::MAX);
    }
    #[test]
    fn partial_when_space_exhausted() { assert_eq!(rotate("a", 5).unwrap(), ["A", "@", "4"]); }
    #[test]
    fn long_password_does_not_overflow() {
        let got = rotate(&"a".repeat(40), 3).unwrap();
        assert_eq!(got.len(), 3);
        assert_eq!(got[0], format!("A{}", "a".repeat(39)));
    }
    #[test]
    fn errors() {
        assert_eq!(rotate("", 1), Err(RotateError::EmptyBase));
        assert_eq!(rotate("abc", 0), Err(RotateError::BadCount));
        assert_eq!(rotate("999", 1), Err(RotateError::NoMutations));
        assert_eq!(RotateError::NoMutations.to_string(), "password has no positions that can be varied (need letters or leet-speak characters)");
    }
    #[test]
    fn unique_same_length_differs_from_base() {
        let got = rotate("p@sSwor4", 50).unwrap();
        let mut seen = std::collections::HashSet::from(["p@sSwor4".to_string()]);
        for v in got { assert_eq!(v.chars().count(), 8); assert!(seen.insert(v)); }
    }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/rust && cargo test rotate` → compile error.

- [ ] **Step 3: Implement `src/rotate.rs`** — same algorithm as Task 3 Step 3; `base.chars().collect::<Vec<char>>()` is the rune slice; loop `while cycle < space - 1 && out.len() < count`.

- [ ] **Step 4: Run to verify pass** — `cd mini/rust && cargo test` → all pass.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/rust/src/rotate.rs mini/rust/src/lib.rs
git commit -m "Add mixed-radix rotate to ssbd-mini Rust"
```

---

### Task 12: Rust fixture-driven test (mirrors Task 4)

**Files:**
- Create: `mini/rust/tests/fixture.rs`

**Interfaces:**
- Consumes: `ssbd_mini::rotate::{rotate, RotateError}` (Task 11), `mini/fixtures/rotate.tsv`.
- Produces: `pub struct FixtureCase { pub base: String, pub count: usize, pub want: Vec<String>, pub want_err: bool }` and `pub fn load_fixture() -> Vec<FixtureCase>` (reused by Task 16 via `mod fixture;` — so put the loader in `tests/common/mod.rs` and have `tests/fixture.rs` declare `mod common;`).

- [ ] **Step 1: Write the test**

`tests/common/mod.rs`: `load_fixture()` reads `concat!(env!("CARGO_MANIFEST_DIR"), "/../fixtures/rotate.tsv")` with `std::fs::read_to_string`, skips blank and `#` lines, splits on `'\t'`, parses column 1 with `parse::<usize>()`, `want_err` when the remaining columns are exactly `["ERR"]`; panics if fewer than 9 cases.

`tests/fixture.rs`:

```rust
mod common;
use ssbd_mini::rotate::{rotate, RotateError};

#[test]
fn rotate_matches_shared_fixture() {
    for c in common::load_fixture() {
        let got = rotate(&c.base, c.count);
        if c.want_err { assert_eq!(got, Err(RotateError::NoMutations), "{}", c.base); continue; }
        assert_eq!(got.unwrap(), c.want, "{} n={}", c.base, c.count);
    }
}
```

- [ ] **Step 2: Run to verify pass** — `cd mini/rust && cargo test --test fixture` → `1 passed`.

- [ ] **Step 3: Commit (ask first)**

```bash
git add mini/rust/tests/common/mod.rs mini/rust/tests/fixture.rs
git commit -m "Check ssbd-mini Rust against shared fixture"
```

---

### Task 13: Rust argument parsing (mirrors Task 5)

**Files:**
- Create: `mini/rust/src/args.rs`
- Modify: `mini/rust/src/lib.rs` (add `pub mod args;`)

**Interfaces:**
- Consumes: nothing.
- Produces: `pub const DEFAULT_COUNT: usize = 5`; `pub const USAGE: &str` (byte-identical to the Go `usage` text in Task 5); `#[derive(Debug, Default, PartialEq)] pub struct Options { pub password: Option<String>, pub from_stdin: bool, pub count: usize, pub json: bool, pub help: bool }`; `pub fn parse_args(args: &[String]) -> Result<Options, String>` (args exclude argv[0]; `Err` carries the exact Go message strings).

- [ ] **Step 1: Write the failing tests** — port the Task 5 table one-to-one; representative rows:

```rust
#[cfg(test)]
mod tests {
    use super::*;
    fn a(xs: &[&str]) -> Vec<String> { xs.iter().map(|s| s.to_string()).collect() }
    fn opt(pw: Option<&str>, count: usize) -> Options { Options { password: pw.map(String::from), count, ..Default::default() } }
    #[test]
    fn accepted_forms() {
        assert_eq!(parse_args(&a(&["p@ss"])), Ok(opt(Some("p@ss"), 5)));
        assert_eq!(parse_args(&a(&["-"])), Ok(Options { from_stdin: true, count: 5, ..Default::default() }));
        assert_eq!(parse_args(&a(&["p@ss", "-n", "3"])), Ok(opt(Some("p@ss"), 3)));
        assert_eq!(parse_args(&a(&["--count", "7", "p@ss"])), Ok(opt(Some("p@ss"), 7)));
        assert_eq!(parse_args(&a(&["--count=2", "--json", "p@ss"])), Ok(Options { json: true, ..opt(Some("p@ss"), 2) }));
        assert_eq!(parse_args(&a(&["--", "-secret"])), Ok(opt(Some("-secret"), 5)));
        assert_eq!(parse_args(&a(&["-h"])), Ok(Options { help: true, count: 5, ..Default::default() }));
    }
    #[test]
    fn rejected_forms() {
        assert_eq!(parse_args(&a(&[])), Err("missing password (pass it as an argument or - for stdin)".into()));
        assert_eq!(parse_args(&a(&["-secret"])), Err("unknown flag: -secret".into()));
        assert_eq!(parse_args(&a(&["p@ss", "extra"])), Err("unexpected extra argument: extra".into()));
        assert_eq!(parse_args(&a(&["p@ss", "-n"])), Err("--count requires a number".into()));
        assert_eq!(parse_args(&a(&["p@ss", "-n", "abc"])), Err("--count requires a number".into()));
        assert_eq!(parse_args(&a(&["p@ss", "--count=0"])), Err("count must be at least 1".into()));
    }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/rust && cargo test args` → compile error.

- [ ] **Step 3: Implement `src/args.rs`** — same index loop as Task 5 Step 3 (`let mut i = 0; while i < args.len()`), starting from `Options { count: DEFAULT_COUNT, ..Default::default() }`, `str::parse::<usize>()` for N (note `"-1".parse::<usize>()` fails → "requires a number", which is acceptable; `0` → "at least 1").

- [ ] **Step 4: Run to verify pass** — `cd mini/rust && cargo test` → all pass.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/rust/src/args.rs mini/rust/src/lib.rs
git commit -m "Add hand-rolled arg parsing to ssbd-mini Rust"
```

---

### Task 14: Rust password input (mirrors Task 6)

**Files:**
- Create: `mini/rust/src/input.rs`
- Modify: `mini/rust/src/lib.rs` (add `pub mod input;`)

**Interfaces:**
- Consumes: `Options` (Task 13), `RotateError::EmptyBase` (Task 11).
- Produces: `pub fn read_password(opts: &Options, stdin: &mut dyn std::io::Read) -> Result<String, String>` — `Err` strings: `password is empty` (= `RotateError::EmptyBase.to_string()`), `reading stdin: <io error>`.

- [ ] **Step 1: Write the failing tests**

```rust
#[cfg(test)]
mod tests {
    use super::*;
    use crate::args::Options;
    struct FailRead;
    impl std::io::Read for FailRead {
        fn read(&mut self, _: &mut [u8]) -> std::io::Result<usize> { Err(std::io::Error::other("boom")) }
    }
    #[test]
    fn from_arg_ignores_stdin() {
        let o = Options { password: Some("p@ss".into()), count: 5, ..Default::default() };
        assert_eq!(read_password(&o, &mut "ignored".as_bytes()), Ok("p@ss".into()));
    }
    #[test]
    fn stdin_is_trimmed() {
        let o = Options { from_stdin: true, count: 5, ..Default::default() };
        assert_eq!(read_password(&o, &mut "  p@sSwor4\r\n".as_bytes()), Ok("p@sSwor4".into()));
        assert_eq!(read_password(&o, &mut "\n".as_bytes()), Err("password is empty".into()));
        assert_eq!(read_password(&o, &mut FailRead), Err("reading stdin: boom".into()));
    }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/rust && cargo test input` → compile error.

- [ ] **Step 3: Implement `src/input.rs`** — `std::io::read_to_string(stdin)`, `.trim()`.

- [ ] **Step 4: Run to verify pass** — `cd mini/rust && cargo test` → all pass.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/rust/src/input.rs mini/rust/src/lib.rs
git commit -m "Add stdin/arg password input to ssbd-mini Rust"
```

---

### Task 15: Rust output, hand-rolled JSON (mirrors Task 7)

**Files:**
- Create: `mini/rust/src/output.rs`
- Modify: `mini/rust/src/lib.rs` (add `pub mod output;`)

**Interfaces:**
- Consumes: nothing.
- Produces: `pub fn write_plain(w: &mut dyn Write, variants: &[String]) -> io::Result<()>`; `pub fn write_json(w: &mut dyn Write, base: &str, variants: &[String]) -> io::Result<()>`; private `fn escape_json(s: &str) -> String` — escapes `"` → `\"`, `\` → `\\`, `\n` `\r` `\t` → `\n` `\r` `\t`, other chars `< 0x20` → `\u00XX` (lowercase hex, matching Go's `encoding/json`); everything else, including non-ASCII and `<>&`, is passed through unescaped.

- [ ] **Step 1: Write the failing tests**

```rust
#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn plain_lines() {
        let mut b = Vec::new();
        write_plain(&mut b, &["A".to_string(), "@".to_string()]).unwrap();
        assert_eq!(String::from_utf8(b).unwrap(), "1: A\n2: @\n");
    }
    #[test]
    fn json_shape_and_escaping() {
        let mut b = Vec::new();
        write_json(&mut b, "p\"a\\s<", &["P\"a\\s<".to_string()]).unwrap();
        assert_eq!(String::from_utf8(b).unwrap(), "{\"base\":\"p\\\"a\\\\s<\",\"variants\":[\"P\\\"a\\\\s<\"]}\n");
        let mut b = Vec::new();
        write_json(&mut b, "x", &[]).unwrap();
        assert_eq!(String::from_utf8(b).unwrap(), "{\"base\":\"x\",\"variants\":[]}\n");
        assert_eq!(escape_json("a\u{1}b\té"), "a\\u0001b\\té");
    }
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/rust && cargo test output` → compile error.

- [ ] **Step 3: Implement `src/output.rs`** — build the JSON with `write!` and `join(",")` over escaped, quoted variants.

- [ ] **Step 4: Run to verify pass** — `cd mini/rust && cargo test` → all pass.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/rust/src/output.rs mini/rust/src/lib.rs
git commit -m "Add plain and hand-rolled JSON output to ssbd-mini Rust"
```

---

### Task 16: Rust `run`, exit codes, `main` (mirrors Task 8)

**Files:**
- Modify: `mini/rust/src/lib.rs` (add `pub fn run` + exit constants)
- Modify: `mini/rust/src/main.rs`
- Create: `mini/rust/tests/cli.rs`

**Interfaces:**
- Consumes: `args::{parse_args, USAGE}`, `input::read_password`, `rotate::rotate`, `output::{write_plain, write_json}`, `tests/common/mod.rs::load_fixture`.
- Produces: `pub const EXIT_OK: i32 = 0; EXIT_PARTIAL = 1; EXIT_USAGE = 2; EXIT_INPUT = 3`; `pub fn run(args: &[String], stdin: &mut dyn Read, stdout: &mut dyn Write, stderr: &mut dyn Write) -> i32`; `main.rs`: collect `std::env::args().skip(1)`, lock stdin/stdout/stderr, `std::process::exit(ssbd_mini::run(..))`.

- [ ] **Step 1: Write the failing tests** in `tests/cli.rs` (in-process, same assertions as Task 8):

```rust
mod common;
use ssbd_mini::{run, EXIT_INPUT, EXIT_OK, EXIT_PARTIAL, EXIT_USAGE};
use ssbd_mini::args::USAGE;

fn run_cli(stdin: &str, args: &[&str]) -> (i32, String, String) {
    let args: Vec<String> = args.iter().map(|s| s.to_string()).collect();
    let (mut out, mut err) = (Vec::new(), Vec::new());
    let code = run(&args, &mut stdin.as_bytes(), &mut out, &mut err);
    (code, String::from_utf8(out).unwrap(), String::from_utf8(err).unwrap())
}

#[test]
fn fixture_rows_end_to_end() {
    for c in common::load_fixture() {
        let n = c.count.to_string();
        let (code, out, err) = run_cli("", &[c.base.as_str(), "-n", n.as_str()]);
        if c.want_err {
            assert_eq!((code, out.as_str(), err.as_str()), (EXIT_INPUT, "", "error: password has no positions that can be varied (need letters or leet-speak characters)\n"), "{}", c.base);
            continue;
        }
        let want: String = c.want.iter().enumerate().map(|(i, v)| format!("{}: {}\n", i + 1, v)).collect();
        assert_eq!(out, want, "{}", c.base);
        if c.want.len() < c.count {
            assert_eq!((code, err), (EXIT_PARTIAL, format!("warning: only {} of {} variants possible\n", c.want.len(), c.count)), "{}", c.base);
        } else {
            assert_eq!((code, err.as_str()), (EXIT_OK, ""), "{}", c.base);
        }
    }
}

#[test]
fn stdin_and_json() {
    let (code, out, _) = run_cli("p@sSwor4\n", &["-", "-n", "2", "--json"]);
    assert_eq!((code, out.as_str()), (EXIT_OK, "{\"base\":\"p@sSwor4\",\"variants\":[\"P@sSwor4\",\"pasSwor4\"]}\n"));
}

#[test]
fn usage_and_help() {
    let (code, _, err) = run_cli("", &[]);
    assert_eq!(code, EXIT_USAGE);
    assert!(err.starts_with("error: missing password") && err.contains("usage: ssbd-mini"));
    assert_eq!(run_cli("", &["--help"]), (EXIT_OK, USAGE.to_string(), String::new()));
    let (code, _, err) = run_cli("", &["-", "-n", "0"]);
    assert!(code == EXIT_USAGE && err.starts_with("error: count must be at least 1\n"));
    assert_eq!(run_cli("   \n", &["-"]), (EXIT_INPUT, String::new(), "error: password is empty\n".to_string()));
}
```

- [ ] **Step 2: Run to verify failure** — `cd mini/rust && cargo test --test cli` → compile error, `run` not found.

- [ ] **Step 3: Implement `run` in `src/lib.rs` and the real `main.rs`** — same ordering as Task 8 Step 3. `USAGE` must end with a trailing newline so `--help` output equals the Go binary's byte for byte.

- [ ] **Step 4: Run to verify pass** — `cd mini/rust && cargo test && cargo build --release && ./target/release/ssbd-mini p@sSwor4; echo $?` → all tests pass; five fixture variants; `0`.

- [ ] **Step 5: Commit (ask first)**

```bash
git add mini/rust/src/lib.rs mini/rust/src/main.rs mini/rust/tests/cli.rs
git commit -m "Wire ssbd-mini Rust CLI with exit codes"
```

---

### Task 17: Cross-check Go vs Rust binaries

**Files:**
- Create: `mini/crosscheck.sh`

**Interfaces:**
- Consumes: both binaries (Tasks 8, 16), `mini/fixtures/rotate.tsv`.
- Produces: a script that exits 0 only when stdout, stderr and exit code agree for every probe.

- [ ] **Step 1: Write `mini/crosscheck.sh`** (`#!/usr/bin/env bash`, `set -u`, cd to its own dir). It builds `go/ssbd-mini` (`cd go && go build -o ssbd-mini .`) and `rust/target/release/ssbd-mini` (`cargo build --release --manifest-path rust/Cargo.toml`), then for each probe runs both and compares `stdout`, `stderr` and `$?` (capture to files in a `mktemp -d`, `diff`); prints `PASS <probe>` / `FAIL <probe>` and a final count; exits 1 on any FAIL. Probes:
  - every non-comment fixture row as `<base> -n <count>` and as `<base> -n <count> --json` (read columns 1–2 with `cut -f1,2`; `while IFS=$'\t' read -r base count`);
  - `printf '  p@sSwor4\r\n' | bin - -n 3`;
  - `bin -- -secret -n 4 --json` (password `-secret`: `s`,`e`,`c`,`r`,`e`,`t` mutable);
  - `bin 'p"a\s<' -n 2 --json`;
  - `bin --help`; `bin` (no args); `bin x -n 0`; `bin -secret`;
  - `bin "$(printf 'a%.0s' {1..40})" -n 3`.

- [ ] **Step 2: Run it** — `bash mini/crosscheck.sh` → every line `PASS`, final `all N probes agree`, exit 0. Any FAIL is a real divergence: fix the implementation that disagrees with the pinned Global Constraints (not the script), re-run the affected language's tests, re-run the script.

- [ ] **Step 3: Full verification** — `cd mini/go && go vet ./... && go test ./...` and `cd mini/rust && cargo test` and `cd /Users/nick/Projects/Github/passforge && go vet ./... && go test ./...` (root suite must be untouched by the nested module) → all green.

- [ ] **Step 4: Commit (ask first)**

```bash
git add mini/crosscheck.sh
git commit -m "Add Go vs Rust cross-check for ssbd-mini"
```
