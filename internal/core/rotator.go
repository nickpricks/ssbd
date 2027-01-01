package core

import (
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"
)

// Reverse leet map: letter -> possible substitutions.
// Used to generate variants by swapping between plain and leet forms.
var reverseLeet = buildReverseLeet()

func buildReverseLeet() map[rune][]rune {
	m := make(map[rune][]rune)
	for leet, plain := range leetMap {
		m[plain] = append(m[plain], leet)
	}
	return m
}

// Rotate generates count distinct variants of the base password by applying
// case flips and leet-speak swaps at randomly chosen positions, at the default
// intensity (one changed character per variant). Output differs between calls.
// Each variant is guaranteed to differ from the base and from all other variants.
// All variants have the same length as the base (v1 behavior).
func Rotate(base string, count int) ([]string, error) {
	cfg := DefaultRotateConfig()
	cfg.Count = count
	cfg.StrictLength = true
	return RotateWithConfig(base, cfg)
}

// RotateWithConfig generates variants with full configuration control.
// When StrictLength is true or MinLength/MaxLength are both 0, it produces
// same-length substitution-only variants (v1 behavior). When length bounds
// are set, variants can grow or shrink by up to MaxLengthDelta chars. With
// MinScore set, variants scoring below it are discarded; a shortfall returns
// the variants found together with ErrNoVariants.
func RotateWithConfig(base string, cfg RotateConfig) ([]string, error) {
	if cfg.Count < 1 {
		return nil, fmt.Errorf(MsgErrCountMin1, ErrInvalidConstraint)
	}
	if len(base) == 0 {
		return nil, fmt.Errorf(MsgErrBaseEmpty, ErrInvalidConstraint)
	}
	// Converting invalid bytes to runes would silently rewrite the password.
	if !utf8.ValidString(base) {
		return nil, fmt.Errorf(MsgErrInvalidUTF8, ErrInvalidConstraint)
	}
	if cfg.MinScore < ScoreMin || cfg.MinScore > ScoreMax {
		return nil, fmt.Errorf(MsgRotateMinScoreInvalid, ErrInvalidConfig, ScoreMin, ScoreMax)
	}

	runes := []rune(base)
	baseLen := len(runes)

	// Resolve effective length bounds.
	minLen, maxLen := baseLen, baseLen
	variableLength := !cfg.StrictLength && (cfg.MinLength > 0 || cfg.MaxLength > 0)

	if variableLength {
		if cfg.MinLength > 0 {
			minLen = cfg.MinLength
		}
		if cfg.MaxLength > 0 {
			maxLen = cfg.MaxLength
		}
		if minLen > maxLen {
			return nil, fmt.Errorf(MsgErrMinExceedsMax, ErrInvalidConstraint, minLen, maxLen)
		}
		if minLen < 1 {
			return nil, fmt.Errorf(MsgErrMinLen1, ErrInvalidConstraint)
		}
		// Clamp to ±MaxLengthDelta from base.
		if minLen < baseLen-MaxLengthDelta {
			minLen = baseLen - MaxLengthDelta
		}
		if maxLen > baseLen+MaxLengthDelta {
			maxLen = baseLen + MaxLengthDelta
		}
		// Bounds that pin the length to the base leave only substitutions, and
		// only the same-length path can reach every one of those.
		if minLen == baseLen && maxLen == baseLen {
			variableLength = false
		}
	}

	subMuts := findMutations(runes)
	changes := changesForIntensity(cfg.Intensity, len(subMuts))

	if variableLength {
		return generateVariableLengthVariants(runes, base, subMuts, minLen, maxLen, cfg.Count, changes, cfg.MinScore)
	}

	// Strict / default path: substitution-only, same length.
	if len(subMuts) == 0 {
		return nil, fmt.Errorf(MsgErrNoVaryPositions, ErrInvalidConstraint)
	}
	return generateSubstitutionVariants(runes, base, subMuts, cfg.Count, changes, cfg.MinScore)
}

// variantSet collects distinct variants that pass the score gate, and counts
// the work done so that a search is bounded and a shortfall can be explained.
type variantSet struct {
	seen     map[string]bool
	variants []string
	count    int // variants wanted
	minScore int // gate; ScoreMin accepts everything without scoring
	examined int // candidates offered, repeats included
	budget   int // most candidates that may be examined
	rejected int // distinct candidates the gate discarded
}

func newVariantSet(base string, count, minScore int) *variantSet {
	return &variantSet{
		seen:     map[string]bool{base: true},
		count:    count,
		minScore: minScore,
		budget:   count*RotateRandomAttempts + RotateCandidateBudget,
	}
}

// searching reports whether more candidates are both wanted and affordable.
func (s *variantSet) searching() bool {
	return len(s.variants) < s.count && s.examined < s.budget
}

// offer examines a candidate, keeps it if it is new and passes the gate, and
// reports whether it was new.
func (s *variantSet) offer(candidate string) bool {
	s.examined++
	if s.seen[candidate] {
		return false
	}
	s.seen[candidate] = true
	if s.minScore > ScoreMin && Score(candidate).Score < s.minScore {
		s.rejected++
		return true
	}
	s.variants = append(s.variants, candidate)
	return true
}

// changeLevels lists the change counts to try: the requested one, then the
// nearest larger ones, then the smaller ones.
func changeLevels(changes, points int) []int {
	levels := []int{changes}
	for c := changes + 1; c <= points; c++ {
		levels = append(levels, c)
	}
	for c := changes - 1; c >= 1; c-- {
		levels = append(levels, c)
	}
	return levels
}

// mutationSpace returns how many strings the mutations can produce, the base
// included, capped at limit.
func mutationSpace(mutations []mutation, limit int) int {
	space := 1
	for _, m := range mutations {
		space *= len(m.alternates) + 1
		if space >= limit {
			return limit
		}
	}
	return space
}

// intensityFractions maps an intensity level to the fraction {numerator,
// denominator} of mutable positions each variant changes. MinRotateIntensity
// is absent: it always changes exactly one position.
var intensityFractions = map[int][2]int{
	2: {1, 6},
	3: {1, 3},
	4: {1, 2},
	5: {2, 3},
}

// changesForIntensity returns how many of the given mutable positions a variant
// changes at an intensity level. The fraction is rounded to nearest and kept
// within [1, points]. Levels outside the known range fall back to the default.
func changesForIntensity(level, points int) int {
	frac, ok := intensityFractions[level]
	if !ok || points < 1 {
		return 1
	}
	changes := (points*frac[0]*2 + frac[1]) / (frac[1] * 2)
	return min(max(changes, 1), points)
}

// randomVariant changes exactly `changes` randomly chosen mutation points of
// base, each to a randomly chosen alternate.
func randomVariant(base []rune, mutations []mutation, changes int) ([]rune, error) {
	result := make([]rune, len(base))
	copy(result, base)

	picked, err := randomPermutation(len(mutations), changes)
	if err != nil {
		return nil, fmt.Errorf(MsgErrRandFailWrapped, ErrRandFailure, err)
	}
	for _, idx := range picked {
		m := mutations[idx]
		alt, err := cryptoRandInt(len(m.alternates))
		if err != nil {
			return nil, fmt.Errorf(MsgErrRandFailWrapped, ErrRandFailure, err)
		}
		result[m.pos] = m.alternates[alt]
	}
	return result, nil
}

// generateSubstitutionVariants is the same-length path. It draws random
// variants that each change `changes` positions. When that change count is used
// up, or none of its variants passes minScore, it moves to the nearest other
// change counts. Enumeration then fills any gap random draws left in a small
// mutation space, so a short password yields every variant it has.
func generateSubstitutionVariants(runes []rune, base string, mutations []mutation, count, changes, minScore int) ([]string, error) {
	set := newVariantSet(base, count, minScore)

	for _, level := range changeLevels(changes, len(mutations)) {
		for stall := 0; set.searching() && stall < RotateStallLimit; {
			variant, err := randomVariant(runes, mutations, level)
			if err != nil {
				return nil, err
			}
			if set.offer(string(variant)) {
				stall = 0
			} else {
				stall++
			}
		}
	}

	// Cycle c produces mixed-radix number c+1, so space-1 cycles cover every
	// variant but the base.
	cycles := mutationSpace(mutations, set.budget) - 1
	for cycle := 0; set.searching() && cycle < cycles; cycle++ {
		set.offer(string(applyMutationCycle(runes, mutations, cycle)))
	}

	if len(set.variants) < count {
		if set.rejected > 0 {
			return set.variants, fmt.Errorf(MsgErrMinScoreShortfall, ErrNoVariants, len(set.variants), count, minScore, set.rejected)
		}
		return set.variants, fmt.Errorf(MsgErrLimitedMutations, ErrNoVariants, len(set.variants))
	}
	return set.variants, nil
}

// generateVariableLengthVariants produces variants that may differ in length from the base.
// Variants below minScore are discarded. Attempts are capped by the candidate budget.
func generateVariableLengthVariants(runes []rune, base string, subMuts []mutation, minLen, maxLen, count, changes, minScore int) ([]string, error) {
	baseLen := len(runes)
	lenMuts := findLengthMutations(runes)

	// Check feasibility: need shrink but no drop candidates.
	if maxLen < baseLen && !hasDropCandidates(lenMuts) {
		return nil, fmt.Errorf(MsgErrCannotShrink, ErrInvalidConstraint)
	}

	// If no substitution mutations and no length mutations, we can't do anything.
	if len(subMuts) == 0 && len(lenMuts) == 0 {
		return nil, fmt.Errorf(MsgErrNoPositions, ErrInvalidConstraint)
	}

	set := newVariantSet(base, count, minScore)

	subSpace := max(len(subMuts), 1)
	lenSpace := max(len(lenMuts), 1)
	maxAttempts := min(count*subSpace*lenSpace*RotateLengthAttempts, set.budget)

	for cycle := 0; set.searching() && cycle < maxAttempts; cycle++ {
		variant, err := buildVariableLengthVariant(runes, subMuts, lenMuts, minLen, maxLen, baseLen, cycle, changes)
		if err != nil {
			if errors.Is(err, ErrRandFailure) {
				return nil, err // a failing random source is fatal, not a retryable miss
			}
			continue
		}
		set.offer(string(variant))
	}

	if len(set.variants) < count {
		switch {
		case set.rejected > 0:
			return set.variants, fmt.Errorf(MsgErrMinScoreShortfall, ErrNoVariants, len(set.variants), count, minScore, set.rejected)
		case len(set.variants) == 0:
			return nil, fmt.Errorf(MsgErrOutsideBounds, ErrNoVariants, minLen, maxLen)
		default:
			return set.variants, fmt.Errorf(MsgErrRequestedVariants, ErrNoVariants, len(set.variants), count)
		}
	}
	return set.variants, nil
}

// buildVariableLengthVariant produces a single candidate by combining a substitution
// cycle with a length mutation selection.
func buildVariableLengthVariant(base []rune, subMuts []mutation, lenMuts []lengthMutation, minLen, maxLen, baseLen, cycle, changes int) ([]rune, error) {
	// Decompose cycle into: how many length mutations to apply (0–MaxLengthDelta)
	// and which length mutation to use. Substitutions are drawn at random.
	maxGrow := min(MaxLengthDelta, maxLen-baseLen)
	maxShrink := min(MaxLengthDelta, baseLen-minLen)
	if maxGrow < 0 {
		maxGrow = 0
	}
	if maxShrink < 0 {
		maxShrink = 0
	}

	// deltaChoices: 0 (no change), +1..+maxGrow, -1..-maxShrink
	deltaChoices := 1 + maxGrow + maxShrink

	lenSpace := max(len(lenMuts), 1)
	deltaIdx := cycle % deltaChoices
	lenIdx := (cycle / deltaChoices) % lenSpace

	// Determine target delta from base length.
	var delta int
	if deltaIdx == 0 {
		delta = 0
	} else if deltaIdx <= maxGrow {
		delta = deltaIdx
	} else {
		delta = -(deltaIdx - maxGrow)
	}

	// Start with a substitution variant.
	var current []rune
	if len(subMuts) > 0 {
		var err error
		current, err = randomVariant(base, subMuts, changes)
		if err != nil {
			return nil, err
		}
	} else {
		current = make([]rune, len(base))
		copy(current, base)
	}

	// Apply length mutations.
	if delta > 0 && len(lenMuts) > 0 {
		for i := 0; i < delta; i++ {
			lm := lenMuts[(lenIdx+i)%len(lenMuts)]
			if lm.kind == lmDropRepeat {
				continue // skip drops when growing
			}
			applied, err := applyLengthMutation(current, lm)
			if err != nil {
				return nil, err
			}
			current = applied
		}
	} else if delta < 0 && len(lenMuts) > 0 {
		for i := 0; i < -delta; i++ {
			// Find a drop candidate that's valid for the current runes.
			dropped := false
			for j := 0; j < len(lenMuts); j++ {
				lm := lenMuts[(lenIdx+j)%len(lenMuts)]
				if lm.kind != lmDropRepeat {
					continue
				}
				applied, err := applyDropRepeat(current)
				if err == nil {
					current = applied
					dropped = true
					break
				}
			}
			if !dropped {
				return nil, fmt.Errorf(MsgErrCannotShrinkMore)
			}
		}
	}

	// Verify length bounds.
	if len(current) < minLen || len(current) > maxLen {
		return nil, fmt.Errorf(MsgErrVariantBounds, len(current), minLen, maxLen)
	}

	return current, nil
}

// lengthMutKind identifies the type of length-changing operation.
type lengthMutKind int

const (
	lmInsert     lengthMutKind = iota // insert a random char at a position
	lmAppend                          // append a symbol/digit to end
	lmPrepend                         // prepend a symbol/digit to start
	lmDropRepeat                      // remove one char from a consecutive repeat run
)

// lengthMutation describes a candidate length-changing operation.
type lengthMutation struct {
	kind     lengthMutKind
	pos      int    // rune index to act on
	charPool string // pool to draw from (empty for drop)
}

const growPool = digitChars + symbolChars

// findLengthMutations identifies candidate length-changing operations.
func findLengthMutations(runes []rune) []lengthMutation {
	var muts []lengthMutation
	n := len(runes)

	// Append and prepend are always available.
	muts = append(muts, lengthMutation{kind: lmAppend, pos: n, charPool: growPool})
	muts = append(muts, lengthMutation{kind: lmPrepend, pos: 0, charPool: growPool})

	// Insert candidates at evenly-spaced positions.
	maxInserts := RotateMaxInserts
	if n < maxInserts {
		maxInserts = n
	}
	if maxInserts > 0 {
		step := n / maxInserts
		if step < 1 {
			step = 1
		}
		for i := 1; i < n; i += step {
			pool := contextualPool(runes, i)
			muts = append(muts, lengthMutation{kind: lmInsert, pos: i, charPool: pool})
			if len(muts) >= maxInserts+2 { // +2 for append/prepend
				break
			}
		}
	}

	// Drop-repeat candidates: one per run of 2+ identical consecutive runes.
	for i := 0; i < n-1; {
		runStart := i
		for i < n-1 && runes[i] == runes[i+1] {
			i++
		}
		if i > runStart {
			muts = append(muts, lengthMutation{kind: lmDropRepeat, pos: runStart})
		}
		i++
	}

	return muts
}

// contextualPool chooses a character pool based on the neighbors of a position.
func contextualPool(runes []rune, pos int) string {
	if pos > 0 {
		r := runes[pos-1]
		if unicode.IsDigit(r) {
			return digitChars
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return symbolChars
		}
	}
	return lowercaseChars + digitChars
}

// applyLengthMutation applies a single growth mutation (insert/append/prepend).
func applyLengthMutation(runes []rune, lm lengthMutation) ([]rune, error) {
	if lm.charPool == "" {
		return nil, fmt.Errorf(MsgErrNoCharPool)
	}
	idx, err := cryptoRandInt(len(lm.charPool))
	if err != nil {
		return nil, fmt.Errorf(MsgErrRandFailWrapped, ErrRandFailure, err)
	}
	ch := rune(lm.charPool[idx])

	switch lm.kind {
	case lmAppend:
		return append(runes, ch), nil
	case lmPrepend:
		result := make([]rune, 0, len(runes)+1)
		result = append(result, ch)
		result = append(result, runes...)
		return result, nil
	case lmInsert:
		pos := lm.pos
		if pos > len(runes) {
			pos = len(runes)
		}
		result := make([]rune, 0, len(runes)+1)
		result = append(result, runes[:pos]...)
		result = append(result, ch)
		result = append(result, runes[pos:]...)
		return result, nil
	default:
		return nil, fmt.Errorf(MsgErrUnsupportedGrowth, lm.kind)
	}
}

// applyDropRepeat finds the first consecutive repeat run in runes and removes one char.
func applyDropRepeat(runes []rune) ([]rune, error) {
	for i := 0; i < len(runes)-1; i++ {
		if runes[i] == runes[i+1] {
			result := make([]rune, 0, len(runes)-1)
			result = append(result, runes[:i]...)
			result = append(result, runes[i+1:]...)
			return result, nil
		}
	}
	return nil, fmt.Errorf(MsgErrNoRepeatRuns)
}

// hasDropCandidates returns true if any length mutation is a drop-repeat.
func hasDropCandidates(muts []lengthMutation) bool {
	for _, m := range muts {
		if m.kind == lmDropRepeat {
			return true
		}
	}
	return false
}

// mutation represents a position in the password that can be toggled.
type mutation struct {
	pos        int
	original   rune
	alternates []rune // possible replacement runes
}

// findMutations identifies every position that can be varied.
func findMutations(runes []rune) []mutation {
	var mutations []mutation
	for i, r := range runes {
		var alts []rune

		lower := unicode.ToLower(r)

		// Case flip (for letters).
		if unicode.IsLetter(r) {
			if unicode.IsUpper(r) {
				alts = append(alts, unicode.ToLower(r))
			} else {
				alts = append(alts, unicode.ToUpper(r))
			}
		}

		// Leet-speak swap: if r is a letter, offer leet forms.
		if unicode.IsLetter(r) {
			if leets, ok := reverseLeet[lower]; ok {
				for _, l := range leets {
					if l != r {
						alts = append(alts, l)
					}
				}
			}
		}

		// Reverse leet: if r is a leet char, offer the plain letter forms.
		if plain, ok := leetMap[r]; ok {
			if plain != r {
				alts = append(alts, plain)
				alts = append(alts, unicode.ToUpper(plain))
			}
		}

		// Dedup before deciding: a letter with no case pair (ß, Devanagari, CJK)
		// offers only itself, which leaves nothing to vary.
		if alts = dedupRunes(alts, r); len(alts) > 0 {
			mutations = append(mutations, mutation{
				pos:        i,
				original:   r,
				alternates: alts,
			})
		}
	}
	return mutations
}

// applyMutationCycle produces a variant by selecting which mutations to apply
// based on the cycle number. Different cycles produce different combinations.
func applyMutationCycle(base []rune, mutations []mutation, cycle int) []rune {
	result := make([]rune, len(base))
	copy(result, base)

	// Strategy: for each mutation point, decide whether to apply it and which
	// alternate to use based on the cycle number. We treat the cycle as a
	// mixed-radix number where each digit selects the state at that position.
	remaining := cycle + 1 // +1 so cycle 0 produces the first variant, not the base
	for _, m := range mutations {
		choices := len(m.alternates) + 1 // +1 for keeping the original
		pick := remaining % choices
		remaining /= choices

		if pick == 0 {
			result[m.pos] = m.original
		} else {
			result[m.pos] = m.alternates[pick-1]
		}
	}

	return result
}

// dedupRunes removes duplicates and the original rune from alts.
func dedupRunes(alts []rune, original rune) []rune {
	seen := make(map[rune]bool)
	seen[original] = true
	var result []rune
	for _, r := range alts {
		if !seen[r] {
			seen[r] = true
			result = append(result, r)
		}
	}
	return result
}
