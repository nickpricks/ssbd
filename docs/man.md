# PassForge — Detailed Internal Reference (man)

A file-by-file walkthrough of the source, written against the working tree of the `main` branch on
2026-12-30.

Sections are keyed by **symbol name, not line number**. Line numbers went stale every time the code
moved; a symbol name is found with `grep -n "func Name" internal/core/`. When this file and the
source disagree, the source is right.

> **Same Same But Different** — PassForge's rotation engine. One base password, many recognisable
> variants. Output is random, so the example below is illustrative and will not repeat:
> `p@sSwor4 → P@sSwor4 → p@sSw0r4 → pasSwor4 → p@$Swor4`

---

## Table of Contents

**Part 1 — Source reference**

- [`internal/core/config.go`](#internalcoreconfiggo)
- [`internal/core/errors.go`](#internalcoreerrorsgo)
- [`internal/core/generator.go`](#internalcoregeneratorgo)
- [`internal/core/scorer.go`](#internalcorescorergo)
- [`internal/core/dictionary.go`](#internalcoredictionarygo)
- [`internal/core/improve.go`](#internalcoreimprovego)
- [`internal/core/suggester.go`](#internalcoresuggestergo)
- [`internal/core/hibp.go`](#internalcorehibpgo)
- [`internal/core/wordlist.go`](#internalcorewordlistgo)
- [`internal/core/rotator.go`](#internalcorerotatorgo)
- [`cmd/passforge/main.go`](#cmdpassforgemaingo)

**Part 2 — [Memory](#part-2--memory)**

**Part 3 — [AI Knowledge Base](#part-3--ai-knowledge-base)**

---

# Part 1 — Source reference

## `internal/core/config.go`

Data types and tunable constants. The only logic is the three `Validate()` methods and
`LabelForScore()`.

### Constants

| Group | Constant | Value | Meaning |
|---|---|---|---|
| Generator | `DefaultPasswordLength` | 16 | `generate` and `bulk` default length |
| | `DefaultBulkCount` | 1 | `bulk --count` default |
| Passphrase | `DefaultPassphraseWords` | 4 | |
| | `DefaultPassphraseSeparator` | `"-"` | |
| Rotation | `DefaultRotateCount` | 1 | |
| | `MaxLengthDelta` | 3 | variants may grow or shrink by at most this many characters |
| | `MinRotateIntensity` | 1 | one character changes per variant |
| | `MaxRotateIntensity` | 5 | two thirds of the mutable characters change |
| | `DefaultRotateIntensity` | 1 | equals `MinRotateIntensity` |
| | `RotateRandomAttempts` | 8 | random draws tried per requested variant before enumeration takes over |
| Thresholds | `ScoreMin` / `ScoreMax` | 0 / 100 | clamp range |
| | `WeakThreshold` | 40 | below this is "Weak"; `check` exits 1 |
| | `StrongThreshold` | 60 | |
| | `VeryStrongThreshold` | 80 | |
| | `BreachScoreCap` | 10 | a breached password scores at most this |
| Penalties | `DictionaryPenalty` | 40 | exact match in the common list |
| | `LeetDictionaryPenalty` | 30 | match after leet normalisation |
| | `SequencePenaltySmall` / `Large` | 8 / 15 | run of 3 / run of 4+ |
| | `RepeatPenaltySmall` / `Large` | 10 / 20 | run of 3 / run of 4+ |
| | `KeyboardPenaltySmall` / `Large` | 10 / 20 | walk of 4–5 / walk of 6+ |
| Bonus | `LengthBonusThreshold` | 12 | bonus starts above this length |
| | `LengthBonusMultiplier` | 2 | points per extra character |
| | `LengthBonusMax` | 15 | bonus cap |
| Entropy | `EntropyMultiplier` | 0.78 | entropy bits → base score |

### `GeneratorConfig`

| Field | Type | Meaning |
|---|---|---|
| `Length` | `int` | password length |
| `Uppercase`, `Lowercase`, `Digits`, `Symbols` | `bool` | enabled character classes |
| `ExcludeChars` | `string` | characters removed from every class |

`DefaultGeneratorConfig()` returns length 16 with all four classes on.

`Validate()` rejects `Length < 1` and "no class enabled", both wrapped in `ErrInvalidConfig`. It
does not check that `ExcludeChars` leaves anything; `Generate()` catches that.

### `PassphraseConfig`

| Field | Type | Meaning |
|---|---|---|
| `Words` | `int` | number of words |
| `Separator` | `string` | joiner between words |
| `Capitalize` | `bool` | upper-case the first letter of each word |
| `AddNumber` | `bool` | append one random digit to one random word |

`DefaultPassphraseConfig()` returns 4 words, `-` separator, capitalised, no number. `Validate()`
rejects `Words < 1`.

### `RotateConfig`

| Field | Type | Meaning |
|---|---|---|
| `Count` | `int` | number of variants |
| `MinLength` | `int` | minimum variant length; 0 means "same as base" |
| `MaxLength` | `int` | maximum variant length; 0 means "same as base" |
| `StrictLength` | `bool` | force same-length variants and ignore the bounds |
| `Intensity` | `int` | how much each variant changes, 1–5 |
| `MinScore` | `int` | variants scoring below this are discarded, 0–100; 0 means no gate |

`DefaultRotateConfig()` returns `Count: 1, Intensity: 1` (`MinScore` 0).

`Validate()` rejects `Count < 1`, an intensity outside 1–5 and a min score outside 0–100.

**Inconsistency to know about:** the field comment says `0 = default`, and `RotateWithConfig()`
does treat 0 as level 1, but `Validate()` rejects 0. Code that builds a `RotateConfig{}` literal and
calls `Validate()` fails; code that skips `Validate()` works. The CLI is unaffected because the flag
default is 1.

### `ScoreResult`

| Field | JSON | Meaning |
|---|---|---|
| `Score` | `score` | 0–100 |
| `Label` | `label` | `Weak`, `Fair`, `Strong`, `Very Strong`, or `Breached` |
| `Entropy` | `entropy` | bits |
| `Penalties` | `penalties` | reasons for deductions |
| `Suggestions` | `suggestions` | improvement tips |
| `Breached` | `breached` | set by `MarkBreached()` |

`MarkBreached()` is defined in `scorer.go`.

### `LabelForScore()`

| Score | Label |
|---|---|
| ≥ 80 | Very Strong |
| ≥ 60 | Strong |
| ≥ 40 | Fair |
| below 40 | Weak |

---

## `internal/core/errors.go`

Every error string in the project lives here.

### Sentinel errors

| Sentinel | Raised by | CLI exit code |
|---|---|---|
| `ErrWeak` | `check`, when score < 40 | 1 |
| `ErrBreached` | `check --breach`, when found | 2 |
| `ErrInvalidConfig` | the three `Validate()` methods | 3 |
| `ErrInvalidConstraint` | rotator: bad count, empty base, bad bounds, nothing to vary, cannot shrink | 3 |
| `ErrRandFailure` | rotator, when `crypto/rand` fails | 3 |
| `ErrNoVariants` | rotator, when fewer unique variants exist than requested | 3 |

### `Msg*` format strings

Grouped by area: config, generator, HIBP, rotator, CLI. Those beginning `%w:` take a sentinel as
their first argument, so callers can test with `errors.Is`.

**Not every error wraps a sentinel.** The generator messages (`MsgErrPasswordLength1`,
`MsgErrLengthTooShort`, `MsgErrNoCharset`, `MsgErrPassphraseWords1`, `MsgErrEmptyWordlist`) and the
rotator's internal ones (`MsgErrCannotShrinkMore`, `MsgErrVariantBounds`, `MsgErrNoCharPool`,
`MsgErrUnsupportedGrowth`, `MsgErrNoRepeatRuns`) are plain `fmt.Errorf` strings. They still exit 3
through the CLI's catch-all, but `errors.Is` cannot classify them.

---

## `internal/core/generator.go`

### Character class constants

| Constant | Contents | Length |
|---|---|---|
| `uppercaseChars` | `A`–`Z` | 26 |
| `lowercaseChars` | `a`–`z` | 26 |
| `digitChars` | `0`–`9` | 10 |
| `symbolChars` | ``!@#$%^&*()-_=+[]{}|;:',.<>?/`~`` | 30 |

### `Generate(cfg)`

1. Reject `Length < 1`.
2. Count the classes that are enabled **and** still non-empty after `ExcludeChars`. Reject a length
   smaller than that count, since every such class must appear once.
3. Build the full charset; reject it if empty.
4. Pick one distinct random position per class (`randomPermutation`) and put a random character of
   that class there. Mark those positions reserved.
5. Fill every unreserved position from the full charset.

Step 4 is what guarantees each enabled class appears. Reserving positions first means a later fill
cannot overwrite a guaranteed character.

### `GeneratePassphrase(cfg)`

1. Reject `Words < 1`; load the wordlist; reject an empty list.
2. Pick `Words` words independently at random, so repeats are possible.
3. If `Capitalize`, upper-case the first byte of each word.
4. If `AddNumber`, append one random digit to one randomly chosen word.
5. Join with `Separator`.

**Quirk:** the wordlist contains hyphenated words (`yo-yo`, `t-shirt`, `drop-down`, `felt-tip`).
With the default `-` separator a passphrase can look one word longer than it is, and only the first
part is capitalised (`Yo-yo`). `TestGeneratePassphrase_Capitalize` splits on `-` and so fails on
the rare run that draws one of them.

### Helpers

| Function | Role |
|---|---|
| `buildCharset(cfg)` | concatenates the enabled classes, then drops `ExcludeChars` |
| `enabledClassChars(cfg)` | one string per enabled class after exclusion; empty classes are omitted |
| `filterExcluded(chars, exclude)` | removes `exclude` runes from `chars` |
| `countEnabledClasses(cfg)` | `len(enabledClassChars(cfg))` |
| `randomPermutation(total, n)` | `n` distinct random indices from `[0, total)` by a partial Fisher-Yates shuffle |
| `cryptoRandInt(max)` | uniform integer in `[0, max)` from `crypto/rand` |

`cryptoRandInt` **panics if `max <= 0`** (that is `crypto/rand.Int`'s behaviour). Every caller must
guarantee a positive bound. The rotator's `findMutations()` exists partly to keep that promise.

`randomPermutation` and `cryptoRandInt` are also used by `rotator.go`.

---

## `internal/core/scorer.go`

### `leetMap`

Leet character → plain letter. 16 entries covering 11 letters:

| Letter | Leet forms | Letter | Leet forms |
|---|---|---|---|
| a | `@` `4` | i | `1` `!` `\|` |
| b | `8` | o | `0` |
| c | `(` | s | `$` `5` |
| e | `3` | t | `7` `+` |
| g | `6` | z | `2` |
| h | `#` | | |

`rotator.go` builds the inverse of this map. Change one and the other changes with it.

### `keyboardRows`

`qwertyuiop`, `asdfghjkl`, `zxcvbnm`, `1234567890`.

### `Score(password)`

1. Empty password → score 0, `Weak`, penalty `empty password`. Returns immediately, with no
   suggestions.
2. Entropy → base score.
3. Subtract pattern penalties: sequence, repeat, keyboard walk.
4. Subtract the dictionary penalty: 40 for an exact match, otherwise 30 if the leet-normalised form
   matches. Never both.
5. Add the length bonus: `min((runes − 12) × 2, 15)` when longer than 12.
6. Clamp to 0–100, set the label, then call `Suggest()`.

### `calculateEntropy()` and `characterPoolSize()`

Entropy is `rune count × log2(pool size)`. The source comment calls it Shannon entropy; it is the
simpler pool-size estimate, which assumes every character was chosen uniformly.

| Class present | Adds to pool |
|---|---|
| lowercase | 26 |
| uppercase | 26 |
| digit | 10 |
| anything else | 31 |

"Anything else" includes spaces and letters with no case (CJK, Devanagari), so those count as
symbols. The literal `31` does not match `symbolChars`, which has 30 characters.

### `entropyToBaseScore()`

`int(entropy × 0.78)`, capped at 100. Roughly: 28 bits → 21, 50 bits → 39, 128 bits → 99.

### Pattern penalties

| Function | Detects | Small | Large |
|---|---|---|---|
| `sequencePenalty()` | neighbours whose code points differ by exactly 1, case-insensitive | run of 3 → 8 | run of 4+ → 15 |
| `repeatPenalty()` | identical neighbours, case-sensitive | run of 3 → 10 | run of 4+ → 20 |
| `keyboardWalkPenalty()` | a substring of a keyboard row, forwards or reversed, case-insensitive | 4–5 keys → 10 | 6+ keys → 20 |

Two behaviours worth knowing:

- **Direction is not tracked in sequences.** A step of +1 and a step of −1 both extend the same
  run, so `aba` counts as a run of 3.
- **Keyboard rows are checked in order and the first hit returns.** A 4-key walk on the top row
  returns the small penalty even if a 6-key walk on the digit row follows. `qwer123456` gets 10,
  not 20 (from reading the loop; not separately measured).

### `normalizeLeet()` and `reverseString()`

`normalizeLeet()` maps leet characters to letters and lower-cases everything else. It is used only
for the dictionary lookup. `reverseString()` reverses by rune, for reversed keyboard walks.

### `(*ScoreResult).MarkBreached()`

Sets `Breached`, caps the score at 10, sets the label to **`Breached`**, and appends one penalty
and one suggestion. It checks for duplicates first, so calling it twice is safe.

---

## `internal/core/dictionary.go`

| Symbol | Role |
|---|---|
| `commonPasswordsList` | 195 common passwords as a string slice |
| `commonPasswordsSet` | the same, lower-cased, as `map[string]struct{}` |
| `commonPasswordsOnce` | `sync.Once` guarding the build |
| `loadCommonPasswords()` | builds the set on first use |
| `isCommonPassword(pw)` | lower-cases `pw` and looks it up |

The source comment says "~200"; the slice holds 195. Expanding it from SecLists is planned.

---

## `internal/core/improve.go`

### `Improve(password, cfg)`

Returns an `ImproveResult` (`Password`, `ScoreBefore`, `ScoreAfter`, `Label`, `RandomAdded`). Output is random.

1. Score the password. At or above `cfg.MinScore`, return it unchanged.
2. Above intensity 1, apply `randomVariant` over `findMutations`, with `changesForIntensity`
   deciding how many positions change. At intensity 1 this step is skipped.
3. `addMissingClasses`: make sure there is an uppercase letter, a lowercase letter, a digit and
   a symbol. A missing case is fixed by flipping an existing letter only when a second letter of
   the other case stays behind; otherwise a letter is appended. Digits and symbols are appended.
4. Append one random character at a time and rescore. Always append `cfg.MinAdded`; keep going
   past that, up to `ImproveMaxAdded` (12), while the score is below the target.
5. Below the target, return the best attempt with `ErrTargetUnreached`.

At intensity 1 the original characters change only in case, so the result starts with the
password the user typed. `Improve` does not remove sequences, repeats or keyboard walks; it
adds enough characters to outweigh their penalty.

**Why `MinAdded` exists.** `Score()` rates length and character variety. It does not notice a
guessable password inside a longer one, so `summer2024` plus two random characters scores
Strong while adding about 11 bits. The appended random characters are the only part an attacker
cannot derive from the original, so 12 are added by default (`ImproveRecommendedAdded`, about
78 bits). A lower `MinAdded` is allowed; the CLI then prints `MsgWarnLowMinAdded` on stderr.

`ImproveConfig.Validate()` rejects an intensity outside 1–5, a min score outside 0–100 and a
min added outside 0–12. `DefaultImproveConfig()` returns `Intensity: 1, MinScore: 60, MinAdded: 12`.

## `internal/core/suggester.go`

### `Suggest(password, result)`

| Condition | Suggestion |
|---|---|
| fewer than 12 runes | Increase length to at least 12 characters |
| 12–15 runes | Consider increasing length to 16+ characters |
| no uppercase / lowercase / digit | Add uppercase letters / lowercase letters / numbers |
| no symbol | Add special characters |
| penalty contains `sequential` | Avoid sequential characters |
| penalty contains `repeated` | Avoid repeated characters |
| penalty contains `keyboard walk` | Avoid keyboard patterns |
| penalty contains `common password` | This is a commonly used password |
| `result.Breached` | This password appeared in a data breach |
| nothing above and score < 80 | Consider a randomly generated password or passphrase |

**Unreachable case:** the `switch` also has a branch for penalties containing `leet-speak`
("Simple letter substitutions don't add real security"). The leet penalty text is
`leet-speak variant of common password`, which also contains `common password`, and that branch
comes first. So a leet variant gets the generic common-password tip and the leet tip is never
shown.

### `hasCharClass()` and `hasSymbols()`

`hasCharClass` reports whether any rune satisfies a predicate. `hasSymbols` reports any rune that
is not a letter, digit or space. Note the difference from the scorer, which counts a space as a
symbol.

---

## `internal/core/hibp.go`

### `BreachChecker`

```go
type BreachChecker interface {
    IsBreached(password string) (bool, error)
}
```

The only implementation in non-test code is `HIBPChecker`. `NoOpChecker` lives in `hibp_test.go`,
so only tests can use it.

### `HIBPChecker` and `NewHIBPChecker()`

Holds an `*http.Client`. The constructor sets a 5-second timeout.

### `IsBreached(password)`

1. SHA-1 the password, upper-case hex. Split into a 5-character prefix and a 35-character suffix.
2. `GET https://api.pwnedpasswords.com/range/<prefix>` with `Add-Padding: true`. Only the prefix
   leaves the machine (k-anonymity).
3. Any transport error or non-200 status returns an error.
4. Read at most 1 MiB of the body (`io.LimitReader`).
5. Scan lines of `SUFFIX:COUNT`; a case-insensitive suffix match means breached.

The count is discarded. No test exercises this type.

---

## `internal/core/wordlist.go`

| Symbol | Role |
|---|---|
| `embeddedFS` | `//go:embed wordlist/eff_large.txt`, the EFF Large Wordlist |
| `wordlist`, `wordlistOnce` | cached slice and its `sync.Once` |
| `LoadWordlist()` | parses on first call, returns the cache afterwards |

Each line is `dice-number<TAB>word`; the loader keeps the word. It **panics** if the embedded file
is missing or parses to fewer than 7000 words. The file has 7776.

---

## `internal/core/rotator.go`

The "Same Same But Different" engine. Variants are **random and not reproducible**: two runs on the
same password give different output.

### Vocabulary

| Term | Meaning |
|---|---|
| mutation point | a position that has at least one alternate character |
| alternate | a replacement for that position: the other case, a leet form, or the plain letter |
| changes | how many mutation points one variant alters; derived from intensity |
| length mutation | an operation that adds or removes one character |

### `reverseLeet` and `buildReverseLeet()`

The inverse of `leetMap`: plain letter → its leet forms. Built once at package initialisation by
ranging over `leetMap`. Go map iteration order is random, so the order of alternates inside each
entry differs between runs. That used to make output order unstable; now that selection is random
anyway it has no visible effect.

### `Rotate(base, count)`

The v1 entry point. Calls `RotateWithConfig` with the default config, the given count and
`StrictLength: true`. Always same-length, always intensity 1.

### `RotateWithConfig(base, cfg)`

1. Reject `Count < 1` and an empty base (`ErrInvalidConstraint`).
2. Decide the mode. Variable-length applies when `StrictLength` is false **and** at least one bound
   is set.
3. In variable-length mode: take the bounds, reject `min > max`, clamp both to within
   `MaxLengthDelta` of the base length.
4. If the clamped bounds both equal the base length, switch back to same-length mode. Only that
   path can reach every substitution variant.
5. Find the mutation points and compute `changes` from the intensity.
6. Dispatch to `generateVariableLengthVariants` or `generateSubstitutionVariants`. Same-length mode
   with no mutation points is an error.

Bounds more than 3 away from the base are not rejected up front. Clamping one side can leave
`min > max` (for example a 9-character base with `--max-length 5` becomes `[6, 5]`), every
candidate then fails the bounds check, and the call ends with `ErrNoVariants` and that inverted
range in the message.

### `intensityFractions` and `changesForIntensity(level, points)`

| Level | Fraction of mutation points | 24 points | 8 points |
|---|---|---|---|
| 1 | always exactly one | 1 | 1 |
| 2 | 1/6 | 4 | 1 |
| 3 | 1/3 | 8 | 3 |
| 4 | 1/2 | 12 | 4 |
| 5 | 2/3 | 16 | 5 |

The fraction is rounded to nearest and kept within `[1, points]`. A level not in the table,
including 0, behaves as level 1.

The fraction is of **mutation points**, not of password length. A password of mostly digits and
symbols with no leet meaning has few mutation points, so even level 5 changes little.

### `randomVariant(base, mutations, changes)`

Picks `changes` distinct mutation points with `randomPermutation`, and for each picks one alternate
at random. Returns a new rune slice. Any `crypto/rand` failure is wrapped in `ErrRandFailure`.

### `generateSubstitutionVariants()` — the same-length path

1. **Random phase.** Draw up to `count × RotateRandomAttempts` random variants, keeping each one
   not seen before. The base itself is pre-marked as seen.
2. **Enumeration fallback.** If still short, walk `applyMutationCycle` for up to
   `count × len(mutations) × 4` cycles, again keeping unseen results.
3. If still short, return what was found **together with** `ErrNoVariants`.

The fallback exists for short passwords. `ab` has 11 variants in total but only 5 that change a
single character, so `rotate ab -n 11` needs it. Variants produced by the fallback may change a
different number of positions than the intensity asks for.

### `generateVariableLengthVariants()` — the variable-length path

1. Find the length mutations.
2. If the maximum is below the base length and there are no repeats to drop, fail
   (`ErrInvalidConstraint`).
3. Loop up to `count × max(subMuts,1) × max(lenMuts,1) × 6` cycles, calling
   `buildVariableLengthVariant` and keeping unseen results. A candidate that fails to build is
   skipped, except that `ErrRandFailure` aborts the whole call.
4. If short: `ErrNoVariants`, with the partial list when there is one.

This path has **no enumeration fallback**. When the bounds allow shrinking but not growing, it can
report fewer variants than exist.

### `buildVariableLengthVariant()`

Builds one candidate for a given cycle number.

1. Work out how far it may grow and shrink within the bounds.
2. Use the cycle number to choose a length delta, rotating through `0, +1 … +maxGrow,
   −1 … −maxShrink`, and a starting index into the length mutations.
3. Start from a `randomVariant` of the base, or a plain copy when there are no mutation points.
4. Growing: apply `delta` growth mutations, skipping drop candidates.
5. Shrinking: call `applyDropRepeat` `−delta` times.
6. Reject the result if its length is outside the bounds.

Because drops are skipped while growing, a candidate can grow by less than `delta`. Step 6 then
discards it if it fell below the minimum.

### Length mutations

| Kind | Effect | Character pool |
|---|---|---|
| `lmInsert` | insert one character at a position | chosen by `contextualPool` |
| `lmAppend` | add one character at the end | `growPool` |
| `lmPrepend` | add one character at the start | `growPool` |
| `lmDropRepeat` | remove one character from a repeated run | none |

`growPool` is `digitChars + symbolChars`, 40 characters.

`findLengthMutations(runes)` always offers append and prepend, then up to 8 evenly spaced insert
positions, then one drop candidate per run of two or more identical characters.

`contextualPool(runes, pos)` looks at the character before the insert position: after a digit it
offers digits, after a symbol it offers symbols, otherwise lowercase letters and digits.

`applyLengthMutation(runes, lm)` performs one insert, append or prepend with a random character
from the pool.

`applyDropRepeat(runes)` removes one character from the **first** repeated run it finds, wherever
the candidate pointed. It fails when there is no repeat.

`hasDropCandidates(muts)` reports whether any drop candidate exists.

### `mutation` and `findMutations(runes)`

```go
type mutation struct {
    pos        int
    original   rune
    alternates []rune
}
```

For each position, alternates are gathered from three sources:

| Source | Applies to | Alternates |
|---|---|---|
| Case flip | any letter | the other case |
| Leet swap | a letter with leet forms | every leet form of it |
| Reverse leet | a leet character | the plain letter, lower and upper case |

The list is then de-duplicated and the original character removed. **A position is kept only if
something is left.** Letters with no case pair and no leet form (`ß`, Devanagari, CJK) therefore
are not mutation points and are never changed. This check is what stops `randomVariant` from
calling `cryptoRandInt(0)`, which would panic.

Digits that are leet characters are mutation points: `1234` can become `i234`.

### `applyMutationCycle(base, mutations, cycle)`

The enumeration used by the fallback. It treats `cycle + 1` as a mixed-radix number: each mutation
point is one digit, with `len(alternates) + 1` possible values, where 0 means "keep the original".
The leftmost mutation point is the least-significant digit, so low cycle numbers change characters
near the start of the password. The `+ 1` makes cycle 0 produce the first variant, not the base.

### `dedupRunes(alts, original)`

Removes duplicates and the original rune, preserving order.

---

## `cmd/passforge/main.go`

A thin Cobra shell. No business logic.

### `newRootCmd()` and `main()`

`newRootCmd()` builds the root command with `SilenceErrors` and `SilenceUsage`, sets `Version`
from the package variables `version`, `commit` and `date` (filled by GoReleaser through
`-ldflags -X`; `dev`, `none`, `unknown` otherwise), and registers the global `--json` flag and
the seven subcommands. Tests use the same constructor. `main()` runs it and maps the returned
error to an exit code:

| Error | Exit code |
|---|---|
| none | 0 |
| `ErrWeak` | 1 |
| `ErrBreached` | 2 |
| anything else | 3, after printing `Error: …` to stderr |

`ErrBreached` is tested first, so a password that is both weak and breached exits 2.

### `getPassword(args)`

| Input | Behaviour |
|---|---|
| one argument other than `-` | use it as the password |
| `-` or no argument, stdin is a pipe | read all of stdin and trim whitespace |
| `-` or no argument, stdin is a terminal | prompt `Enter password:` with echo off |

The result of `os.Stdin.Stat()` is used without checking its error.

### `printJSON(v)`

Encodes `v` to stdout with two-space indentation.

### Commands

Each command function takes `*bool` for the JSON flag; there is no global mutable state.

| Command | Calls | Flags | JSON keys |
|---|---|---|---|
| `generate` | `Generate` | `--length/-l`, `--no-upper`, `--no-lower`, `--no-digits`, `--no-symbols`, `--exclude` | `password` |
| `passphrase` | `GeneratePassphrase` | `--words/-w`, `--separator/-s`, `--capitalize`, `--number` | `passphrase` |
| `check [password\|-]` | `Score`, optionally `HIBPChecker.IsBreached` | `--breach`, `--breach-warn-only` | the full `ScoreResult` |
| `suggest [password\|-]` | `Score` | none | `score`, `label`, `suggestions` |
| `rotate [password\|-]` (alias `ssbd`) | `RotateWithConfig` | `--count/-n`, `--intensity/-i`, `--min-length`, `--max-length`, `--strict-length`, `--min-score` | `base`, `variants` |
| `improve [password\|-]` | `Improve` | `--intensity/-i`, `--min-score`, `--min-added` | `password`, `score_before`, `score_after`, `label`, `random_added` |
| `bulk` | `Generate` × N | `--count/-n` plus every `generate` flag | `passwords` |

Per-command notes:

- **`generate` and `bulk`** turn the `--no-*` flags into config fields, then call `Validate()`.
- **`check`** prints the score, entropy, issues and suggestions. With `--breach`, a failed lookup
  is an error (exit 3) unless `--breach-warn-only` is set, in which case it prints a warning and
  carries on. A found password is marked with `MarkBreached()`. Output is printed before the exit
  code is decided, so a weak password still shows its report.
- **`suggest`** always exits 0, even for a weak password.
- **`rotate`** calls `Validate()`, reads the password, then `RotateWithConfig`. On any error it
  returns the error and prints nothing, so partial variants returned by the core are dropped.
- **`bulk`** does not validate `--count`. Zero prints nothing and exits 0. **A negative count
  panics** (`makeslice: cap out of range`).

---

# Part 2 — Memory

All figures are for 64-bit platforms. Struct sizes come from `unsafe.Sizeof`; allocation figures
come from `go test -bench -benchmem` on the `main` working tree, 2026-12-30, on an 8-core arm64
macOS machine. Both were taken with temporary test files that are not in the repository, so
re-measure before relying on them after a change.

## Struct sizes

| Struct | Size | Layout |
|---|---|---|
| `GeneratorConfig` | 32 B | `int` 8, four `bool` 4, padding 4, `string` header 16 |
| `PassphraseConfig` | 32 B | `int` 8, `string` header 16, two `bool` 2, padding 6 |
| `RotateConfig` | 40 B | three `int` 24, `bool` 1, padding 7, `int` 8 |
| `ScoreResult` | 88 B | `int` 8, `string` 16, `float64` 8, two slice headers 48, `bool` 1, padding 7 |
| `mutation` | 40 B | `int` 8, `rune` 4, padding 4, slice header 24 |
| `lengthMutation` | 32 B | two `int` 16, `string` header 16 |
| `HIBPChecker` | 8 B | one pointer |

Moving `StrictLength` to the end of `RotateConfig` would not shrink it: the struct is still padded
to a multiple of 8.

## Package-level data

| Data | Size | When |
|---|---|---|
| Character class constants | 92 bytes of read-only data | in the binary |
| `leetMap` | 16 entries | package initialisation |
| `reverseLeet` | 11 entries, each a small rune slice | package initialisation |
| `keyboardRows` | 4 strings | package initialisation |
| `commonPasswordsList` | 195 string headers plus their text | in the binary |
| `commonPasswordsSet` | 195-entry map; too small to measure reliably | first `Score()` call |
| Embedded wordlist | 108,800 bytes | in the binary |
| Parsed wordlist | about 246 KB of heap, 7776 strings | first `GeneratePassphrase()` call |

The wordlist is the only cache of any size. It is built once and never freed. Commands that do not
generate a passphrase never load it.

## Per-call allocations

| Call | Bytes | Allocations |
|---|---|---|
| `Generate()`, 16 characters, all classes | 1,552 | 68 |
| `GeneratePassphrase()`, 4 words, wordlist already loaded | 363 | 22 |
| `Score()`, 16 characters | 104 | 7 |
| `Rotate()`, 8 characters, 5 variants | 2,275 | 80 |
| `RotateWithConfig()`, 8 characters, 5 variants, intensity 3 | 2,998 | 128 |
| `RotateWithConfig()`, 8 characters, 10 variants, length 8–11 | 6,127 | 178 |

Where the allocations come from:

- **`cryptoRandInt`** allocates on every call (a `big.Int` bound, a result, and the random bytes).
  It dominates `Generate()` and the rotator. Rotation at a higher intensity draws more random
  numbers per variant, hence more allocations.
- **`randomPermutation`** allocates an index slice of the full length each time it is called.
- **Rotation figures vary run to run**, because the number of random draws needed to find unseen
  variants is itself random.
- **`IsBreached()`** was not measured. Its cost is the HTTP response body, capped at 1 MiB.

Nothing here is retained after the call returns, apart from the two caches above.

---

# Part 3 — AI Knowledge Base

> **Audience:** AI coding assistants working on this codebase.

## Project identity

| Key | Value |
|---|---|
| Name | PassForge |
| Module path | `github.com/passforge/passforge` |
| Repository | `github.com/nickpricks/ssbd` (does not match the module path, so `go install` fails) |
| Go version | 1.26.0 (`main` branch) |
| Dependencies | `github.com/spf13/cobra` v1.10.2, `golang.org/x/term` v0.40.0 (`main` branch) |
| Randomness | `crypto/rand` only |
| Binary | `passforge` |

## Directory layout

```
passforge/
├── cmd/passforge/
│   ├── main.go              # CLI entry point (Cobra commands)
│   └── main_test.go         # CLI tests
├── internal/core/
│   ├── config.go            # Config structs, constants, Validate()
│   ├── errors.go            # Sentinel errors and Msg* strings
│   ├── generator.go         # Passwords and passphrases
│   ├── scorer.go            # Strength scoring, leetMap, MarkBreached
│   ├── dictionary.go        # Common password list
│   ├── suggester.go         # Improvement tips
│   ├── hibp.go              # Have I Been Pwned breach check
│   ├── wordlist.go          # Embedded EFF wordlist loader
│   ├── rotator.go           # Rotation engine
│   ├── wordlist/eff_large.txt
│   └── *_test.go
├── docs/
│   ├── arch.md              # Structure and setup
│   ├── help.md              # Core library explainer
│   ├── help_ext.md          # Dependency reference
│   ├── man.md               # This file
│   ├── review.md            # Review that drove v0.1.6
│   ├── plans/               # Plans, including the initial plan and roadmap
│   └── specs/               # Design specs
├── .github/workflows/       # ci.yml, release.yml (untracked as of 2026-12-30)
├── .goreleaser.yaml         # (untracked as of 2026-12-30)
├── Makefile
├── README.md
├── WORKPLAN.md
└── CLAUDE.md
```

## Dependency graph

```
cmd/passforge/main.go
  └── internal/core
        ├── config.go      ← errors.go
        ├── generator.go   ← config, wordlist, crypto/rand
        ├── scorer.go      ← config, dictionary, suggester
        ├── suggester.go   ← config (reads ScoreResult)
        ├── dictionary.go  ← standalone
        ├── wordlist.go    ← standalone (embed)
        ├── hibp.go        ← standalone (net/http, crypto/sha1)
        └── rotator.go     ← config, scorer (leetMap), generator (cryptoRandInt,
                              randomPermutation, character constants)
```

`Score()` calls `Suggest()`, and `Suggest()` reads the `ScoreResult` that `Score()` built. Both are
in the same package, so this is a call cycle between files, not an import cycle.

## Exit codes

| Code | Meaning | Which commands |
|---|---|---|
| 0 | success | all |
| 1 | score below 40 | `check` only |
| 2 | found in a breach | `check --breach` only |
| 3 | operational error or invalid input | all |

Under `go run` (and so under `make check` and the other run targets) a non-zero exit is reported
as 1 with `exit status N` on stderr. Build the binary to see the real code.

## Scoring quick reference

| Step | Rule |
|---|---|
| Base | `runes × log2(pool) × 0.78`, capped at 100 |
| Pool | lowercase 26, uppercase 26, digits 10, anything else 31; maximum 93 |
| Dictionary | −40 exact, or −30 after leet normalisation |
| Sequence | −8 for a run of 3, −15 for 4+ |
| Repeat | −10 for a run of 3, −20 for 4+ |
| Keyboard walk | −10 for 4–5 keys, −20 for 6+ |
| Length bonus | `+2` per character beyond 12, at most `+15` |
| Clamp | 0–100 |
| Breach | score capped at 10, label `Breached` |

## Rotation quick reference

| Topic | Rule |
|---|---|
| Output | random; never assert exact strings |
| Changes per variant | set by intensity 1–5, as a fraction of **mutation points** |
| Same-length mode | default, or `--strict-length`, or bounds equal to the base length |
| Variable-length mode | any other use of `--min-length` / `--max-length`; at most ±3 |
| Growing | insert, append, prepend |
| Shrinking | only by dropping one character of a repeated run |
| Short passwords | same-length mode falls back to exhaustive enumeration |
| Too few variants | `ErrNoVariants`; the core returns partial results, the CLI discards them |

## Makefile targets

```
make help          # list targets
make build         # go build -o passforge ./cmd/passforge
make test          # go test -v ./...
make bench         # go test -bench=. -benchmem ./...   (no benchmarks exist yet)
make vet           # go vet ./...
make fmt           # go fmt ./...
make cover         # go test -cover ./...
make all           # vet + test + bench
make all-clean     # clean + all
make clean         # go clean --cache && rm -f passforge

make generate   ARGS="--length 20"
make passphrase ARGS="--words 4"
make check      ARGS="MyP@ssw0rd"
make suggest    ARGS="hello123"
make rotate     ARGS="p@sSwor4 --count 5 --intensity 3"
make ssbd       ARGS="p@sSwor4 --count 5"
make bulk       ARGS="--count 10 --length 16"
```

`make` expands `$` inside `ARGS`, so a password containing `$` is mangled. Run the binary directly
for those.

## Conventions

| Convention | Detail |
|---|---|
| Randomness | everything goes through `cryptoRandInt()`; never `math/rand` |
| Constants | tunables live in the `const` block of `config.go`; no magic numbers |
| Configs | `XxxConfig` struct, `DefaultXxxConfig()` factory, `Validate()` method |
| Errors | sentinels and `Msg*` strings in `errors.go`; wrap with `%w` |
| Lazy data | `sync.Once` + package variable + loader function (`dictionary.go`, `wordlist.go`) |
| CLI | `main.go` wires flags to configs and prints; logic belongs in `internal/core` |
| Tests | same package, alongside the source; rotation tests assert properties, not strings |

## Pitfalls

1. **`cryptoRandInt(0)` panics.** Guarantee a positive bound before calling it.
2. **`leetMap` is shared.** Editing it changes both scoring and rotation.
3. **Rotation is not reproducible.** Nothing may depend on regenerating the same variant. The vault
   design spec's `RotationRef` idea relied on that and needs a redesign.
4. **Intensity is a fraction of mutation points**, not of length.
5. **`Validate()` and the core disagree on intensity 0.** See `RotateConfig` above.
6. **The wordlist loader panics** on a missing or short file. That is deliberate.
7. **`go run` flattens exit codes** to 1.
8. **`make clean` clears the Go build cache**, so the next build is slow.

## Known defects found while writing this file

None of these is fixed. All are listed in `WORKPLAN.md`.

| Defect | Where |
|---|---|
| `bulk --count` with a negative value panics | `bulkCmd` |
| The leet-speak suggestion can never be shown | `Suggest` |
| Scorer symbol pool is 31 but `symbolChars` has 30 characters | `characterPoolSize` |
| Keyboard walk returns on the first row that matches, missing a longer walk on a later row | `keyboardWalkPenalty` |
| Hyphenated wordlist entries clash with the default `-` separator | `GeneratePassphrase` |
| `getPassword` ignores the `os.Stdin.Stat()` error | `main.go` |
| Variable-length rotation can report fewer variants than exist when only shrinking is allowed | `generateVariableLengthVariants` |
| Out-of-reach length bounds produce an inverted range in the error text | `RotateWithConfig` |
| `rotate` discards partial variants on error | `rotateCmd` |

## Tests

| Source | Test file | Tests | Covers |
|---|---|---|---|
| `generator.go` | `generator_test.go` | 12 | defaults, length, class presence, exclusion, passphrases |
| `rotator.go` | `rotator_test.go` | 46 | same-length, length bounds, intensity, min score, randomness, non-Latin input, helpers |
| `scorer.go` | `scorer_test.go` | 11 | empty, common, leet, sequences, repeats, walks, bonus, labels |
| `suggester.go` | `suggester_test.go` | 5 | short, missing classes, common, strong |
| `improve.go` | `improve_test.go` | 11 | target reached at every intensity, missing classes, base kept at intensity 1, already strong, randomness, minimum random characters, target out of reach, validation |
| `wordlist.go` | `wordlist_test.go` | 2 | load, repeat load |
| `hibp.go` | `hibp_test.go` | 0 | holds only the `NoOpChecker` double |
| `main.go` | `main_test.go` | 8 | `ssbd` alias, JSON, rotate flags, rotate errors, stdin, `check` exit codes |

**80 test functions.** Statement coverage on the `main` working tree, 2026-12-30:
`internal/core` 84.7%, `cmd/passforge` 47.0%.

Not tested at all: `HIBPChecker`, the `bulk` command, the hidden terminal prompt, and any
`crypto/rand` failure path. There are no benchmarks.

## Changelog

| Date | Change |
|---|---|
| 2027-01-01 | `improve.go` and the `improve` command added: `Improve()`, `ImproveConfig`, `ImproveResult`, `ErrTargetUnreached`, `ImproveMaxAdded`. |
| 2027-01-01 | Score gate: `RotateConfig.MinScore` and `--min-score`. Both variant generators discard candidates below the gate (`meetsMinScore`); a shortfall returns `ErrNoVariants` naming the score. |
| 2026-12-30 | Rotation made random; `RotateConfig.Intensity` and `--intensity/-i` added. Fixed a panic on letters with no case pair. This file rewritten against the source, keyed by symbol, with measured memory figures. |
| 2026-03-06 | Security hardening: hidden password input, centralised errors, 1 MiB cap on the HIBP response, distinct exit codes. Go 1.25 → 1.26. |
| 2026-03-02 | Release automation files written (not yet committed or run). |
| 2026-02-22 | Variable-length rotation: `RotateConfig`, `--min-length`, `--max-length`, `--strict-length`. |
| 2026-02-21 | Makefile added. |
| — | Initial commit: generate, check, suggest, rotate, bulk, passphrase, breach check. |
