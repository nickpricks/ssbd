# PassForge — Internal Process Overview

How the core library works, explained simply.

> **Same Same But Different** — PassForge's signature rotation engine. One strong base, many unique variants.
> `p@sSwor4 → P@sSwor4 → p@sSw0r4 → pasSwor4 → p@$Swor4`

---

## Data Flow

```
User Input → CLI (cobra) → Core Library → Output (text/JSON)
                              │
                              ├── generator.go   → random password or passphrase
                              ├── scorer.go      → strength score 0-100
                              ├── suggester.go   → improvement suggestions
                              ├── hibp.go        → breach check (optional)
                              ├── dictionary.go  → common password lookup
                              ├── wordlist.go    → EFF wordlist for passphrases
                              ├── rotator.go     → "Same Same But Different" variants
                              └── errors.go      → Centralized messaging and typed errors
```

---

## Password Generation (`generator.go`)

1. Build a character set from enabled classes (uppercase, lowercase, digits, symbols)
2. Remove any excluded characters
3. Reserve one distinct random position per enabled class and place a random character of that class there — this guarantees every class appears
4. Fill the remaining positions with random characters from the full charset using `crypto/rand`
5. Return the password string

**Passphrase generation** picks N random words from the EFF wordlist (7776 words), optionally capitalizes them and appends a random digit.

---

## Strength Scoring (`scorer.go`)

Scoring happens in stages, starting from an entropy-based base score and applying penalties/bonuses:

1. **Calculate entropy** — `length * log2(pool_size)` where pool size is determined by which character classes are present (26 lower + 26 upper + 10 digits + 31 symbols)
2. **Convert entropy to base score** — multiply by 0.78, cap at 100
3. **Apply penalties:**
   - Sequential characters (abc, 321) → -8 or -15 points
   - Repeated characters (aaa, 1111) → -10 or -20 points
   - Keyboard walks (qwerty, asdf) → -10 or -20 points
   - Found in common password list → -40 points
   - Leet-speak variant of common password → -30 points
4. **Apply length bonus** — passwords longer than 12 chars get up to +15 points
5. **Clamp** the score to 0-100
6. **Map score to label:** 0-39 = Weak, 40-59 = Fair, 60-79 = Strong, 80-100 = Very Strong

---

## Dictionary Check (`dictionary.go`)

- ~200 most common passwords are embedded in the binary as a Go string slice
- On first access, they're loaded into a `map[string]struct{}` for O(1) lookups
- `sync.Once` ensures this happens exactly once (thread-safe)
- All comparisons are case-insensitive

---

## Leet-Speak Normalization (`scorer.go`)

Before dictionary checking, passwords are normalized:
- `@` → `a`, `$` → `s`, `0` → `o`, `3` → `e`, `1` → `i`, etc.
- So `p@$$w0rd` becomes `password` and gets caught by the dictionary

---

## Suggestion Engine (`suggester.go`)

Looks at the password and the score result, then generates human-readable advice:
- Missing character classes → "Add uppercase letters"
- Too short → "Increase length to at least 12 characters"
- Detected patterns → "Avoid sequential characters"
- Common password → "This is a commonly used password"
- Breached → "This password appeared in a data breach"

---

## Breach Check (`hibp.go`)

Uses the Have I Been Pwned Pwned Passwords API with k-anonymity:

1. SHA-1 hash the password
2. Send only the first 5 characters of the hash to `api.pwnedpasswords.com`
3. API returns all hash suffixes that match that prefix
4. Check if our full hash suffix appears in the response
5. The full password (or full hash) **never leaves the machine**

This is optional — enabled via `--breach` flag. If the API is unreachable the command exits with code 3; pass `--breach-warn-only` to continue with a warning instead. Uses an `io.LimitReader` (1 MiB) to prevent memory-exhaustion attacks from malicious or oversized responses.

---

## Wordlist (`wordlist.go`)

- The EFF Large Wordlist (7776 words) is embedded at compile time via `//go:embed`
- Parsed once on first access: each line is `"11111\tword"` format, we extract just the word
- Cached in a package-level slice behind `sync.Once`
- Used only for passphrase generation

---

## Rotation Variants — "Same Same But Different" (`rotator.go`)

Generates unique password variants for forced rotation policies. You keep one strong base password; PassForge produces variants that look different but share the same muscle memory.

### Substitution mutations (v1 — same length)

1. **Find mutation points** — scan the base password for positions that can be varied:
   - Letters can be case-flipped (`a` ↔ `A`)
   - Letters can be leet-substituted (`a` → `@`, `s` → `$`)
   - Leet characters can be reversed (`@` → `a`, `$` → `s`). This includes digits: `1` → `i`, `4` → `a`
   - A character with no alternate is skipped and never changes: plain symbols, digits with no leet meaning, and letters with no case pair (`ß`, Devanagari, CJK). A password made only of these cannot be rotated at the same length
2. **Random selection** — each variant changes a number of randomly chosen mutation points (via `crypto/rand`), each to a random alternate. `--intensity`/`-i` sets how many: 1 = one character (default), 2 = a sixth, 3 = a third, 4 = half, 5 = two thirds of the mutable positions. Output differs on every run.
3. **Deduplication** — a `seen` map ensures no variant matches the base or any previous variant.
4. **Score gate** — with `--min-score N`, a variant scoring below N is discarded.
5. **Widening** — when the requested number of changes is used up (short passwords), or none of those variants passes the gate, variants that change more characters are tried, then fewer. Mixed-radix enumeration then fills any gap in a small variant space. One budget of candidates bounds the search, so a gate nothing can pass fails quickly.
6. **Shortfall** — if fewer than `--count` variants exist or pass, the ones found are printed and the command exits with code 3.

```
passforge rotate "Tr0ub4dor&3xyz" --count 3          # sample output, random
1: Troub4dor&3xyz
2: Tr0Ub4dor&3xyz
3: Tr0ub4dor&3xYz

passforge rotate "Tr0ub4dor&3xyz" --count 3 -i 3
1: +r0ub4doR&3xY2
2: TrOUbAdor&Exyz
3: tr0ubADor&3xyZ
```

### Length mutations (v2 — variable length)

When `--min-length` and/or `--max-length` are provided, variants can grow or shrink by up to 3 characters:

1. **Find length mutation candidates** — scan the base for:
   - **Insert positions** — up to 8 evenly-spaced gaps where a random char can be inserted (pool chosen contextually from neighbors)
   - **Append/prepend** — always available, using digits and symbols
   - **Drop-repeat** — consecutive repeated characters (`aa`, `ss`) where one can be removed
2. **Two-phase pipeline** — each variant starts from a random substitution variant (same rule and `--intensity` as above), then gets zero or more length mutations (insert, append, prepend, or drop)
3. **Bounds enforcement** — every variant's length is checked against `[min-length, max-length]`. The delta from base is clamped to ±3 characters.
4. **`--strict-length`** — forces all variants to match the base length exactly (v1 behavior). Bounds that both equal the base length do the same
5. **No enumeration fallback here** — unlike the same-length path, this one only draws at random. On a short password whose bounds allow shrinking but not growing it can report fewer variants than exist; it fails with an error (exit 3)

```
passforge rotate "p@sSwor4" --count 5 --min-length 8 --max-length 11   # sample output, random
1: p@sswor4
2: P@sSwor4}
3: 6p@5Swor4,
4: %mpAsSwor4{
5: pAsSwor4
```

---

## Password Improvement (`improve.go`)

`Improve(password, cfg)` builds a stronger password from the one given:

1. **Unchanged only on request** — a password already at `--min-score` comes back as it was only with `--min-added 0`. The score rates length and variety, so `Password2024!` scores Strong while being easy to guess.
2. **Mutation** — above `--intensity 1`, random case flips and leet swaps are applied, as in `rotate`. At 1 the original is left alone.
3. **Missing classes** — an uppercase letter, a lowercase letter, a digit and a symbol are guaranteed. A missing letter case is fixed by flipping one randomly chosen letter.
4. **Random characters** — `--min-added` of them are always appended (12 by default), then more, up to 24 in all, while the score is below `--min-score` (60 by default). These are the only part an attacker cannot derive from the original; fewer than 12 prints a warning.
5. **Out of reach** — if 24 characters leave the score below the target, the password reached is printed and the command exits with code 3.

```
passforge improve "summer2024"                 # sample output, random
Improved: Summer2024]OhIp9P3?~98?
Score: 40/100 → 100/100 — Very Strong
```

## CLI Layer (`cmd/passforge/main.go`)

Thin wrapper that maps cobra subcommands to core library calls:

| Command | Core function | Description |
|---|---|---|
| `generate` | `core.Generate(cfg)` | Random password |
| `passphrase` | `core.GeneratePassphrase(cfg)` | EFF wordlist passphrase |
| `check` | `core.Score(pw)` + optional `HIBP` | Strength check |
| `suggest` | `core.Score(pw)` (includes suggestions) | Improvement tips |
| `rotate` / `ssbd` | `core.RotateWithConfig(pw, cfg)` | Rotation variants (Same Same But Different) |
| `improve` | `core.Improve(pw, cfg)` | A stronger password built from the given one |
| `bulk` | `core.Generate(cfg)` in a loop | Multiple passwords |

Security feature: Passwords can be passed via stdin (e.g. `echo "pass" | passforge check`) or interactively typed into a hidden prompt inside the terminal, ensuring they don't leak to `ps`/`top` outputs or `.bash_history`.

Exit codes: `0` = acceptable (score ≥ 40), `1` = weak (score < 40, from `check` and from `improve` when the result is still weak), `2` = breached, `3` = operational/input error.

All commands support `--json` for machine-readable output.
