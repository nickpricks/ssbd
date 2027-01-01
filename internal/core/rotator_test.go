package core

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestRotate_BasicVariants(t *testing.T) {
	variants, err := Rotate("p@sSwor4", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) != 5 {
		t.Fatalf("expected 5 variants, got %d", len(variants))
	}

	// All variants must differ from the base.
	for i, v := range variants {
		if v == "p@sSwor4" {
			t.Errorf("variant %d is identical to base: %s", i, v)
		}
	}

	// All variants must be unique.
	seen := make(map[string]bool)
	for i, v := range variants {
		if seen[v] {
			t.Errorf("variant %d is a duplicate: %s", i, v)
		}
		seen[v] = true
	}
}

func TestRotate_SameLength(t *testing.T) {
	base := "p@sSwor4"
	variants, err := Rotate(base, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, v := range variants {
		if len([]rune(v)) != len([]rune(base)) {
			t.Errorf("variant %d has different length: base=%d variant=%d (%s)", i, len([]rune(base)), len([]rune(v)), v)
		}
	}
}

func TestRotate_PreservesStructure(t *testing.T) {
	// Variants should normalize to the same base word.
	base := "p@sSwor4"
	baseNorm := normalizeBase(base)
	variants, err := Rotate(base, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, v := range variants {
		vNorm := normalizeBase(v)
		if vNorm != baseNorm {
			t.Errorf("variant %d normalized form differs: base=%q variant=%q (from %q)", i, baseNorm, vNorm, v)
		}
	}
}

func TestRotate_EmptyPassword(t *testing.T) {
	_, err := Rotate("", 5)
	if err == nil {
		t.Error("expected error for empty password")
	}
}

func TestRotate_ZeroCount(t *testing.T) {
	_, err := Rotate("p@ssword", 0)
	if err == nil {
		t.Error("expected error for zero count")
	}
}

func TestRotate_SimplePassword(t *testing.T) {
	// A password with only letters can still be rotated via case flips.
	variants, err := Rotate("password", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) != 3 {
		t.Fatalf("expected 3 variants, got %d", len(variants))
	}
	for i, v := range variants {
		if v == "password" {
			t.Errorf("variant %d is identical to base", i)
		}
	}
}

func TestRotate_AllDigitsNoMutations(t *testing.T) {
	// "999" has no mutable positions (no letters, no leet chars).
	_, err := Rotate("999", 1)
	if err == nil {
		t.Error("expected error for password with no mutable positions")
	}
}

func TestRotate_SingleChar(t *testing.T) {
	variants, err := Rotate("a", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) != 1 {
		t.Fatalf("expected 1 variant, got %d", len(variants))
	}
	if variants[0] == "a" {
		t.Error("variant is identical to base")
	}
}

// --- SSBD v2 tests ---

func TestRotateWithConfig_DefaultMatchesV1(t *testing.T) {
	// Zero-value MinLength/MaxLength should produce same-length variants.
	base := "p@sSwor4"
	cfg := DefaultRotateConfig()
	cfg.Count = 5
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	baseLen := len([]rune(base))
	for i, v := range variants {
		if len([]rune(v)) != baseLen {
			t.Errorf("variant %d length %d != base %d: %s", i, len([]rune(v)), baseLen, v)
		}
	}
}

func TestRotateWithConfig_VariableLengthGrow(t *testing.T) {
	base := "p@ssword"
	baseLen := len([]rune(base))
	cfg := RotateConfig{Count: 10, MinLength: baseLen, MaxLength: baseLen + 3}
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) != 10 {
		t.Fatalf("expected 10 variants, got %d", len(variants))
	}

	hasLonger := false
	for i, v := range variants {
		vLen := len([]rune(v))
		if vLen < baseLen || vLen > baseLen+3 {
			t.Errorf("variant %d length %d outside [%d, %d]: %s", i, vLen, baseLen, baseLen+3, v)
		}
		if vLen > baseLen {
			hasLonger = true
		}
	}
	if !hasLonger {
		t.Error("expected at least one variant longer than base")
	}
}

func TestRotateWithConfig_VariableLengthShrink(t *testing.T) {
	// Base with repeat runs that can be dropped.
	base := "p@@sswword"
	baseLen := len([]rune(base))
	cfg := RotateConfig{Count: 10, MinLength: baseLen - 3, MaxLength: baseLen}
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	hasShorter := false
	for i, v := range variants {
		vLen := len([]rune(v))
		if vLen < baseLen-3 || vLen > baseLen {
			t.Errorf("variant %d length %d outside [%d, %d]: %s", i, vLen, baseLen-3, baseLen, v)
		}
		if vLen < baseLen {
			hasShorter = true
		}
	}
	if !hasShorter {
		t.Error("expected at least one variant shorter than base")
	}
}

func TestRotateWithConfig_StrictLengthOverrides(t *testing.T) {
	base := "p@sSwor4"
	baseLen := len([]rune(base))
	cfg := RotateConfig{Count: 5, MinLength: 4, MaxLength: 20, StrictLength: true}
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, v := range variants {
		if len([]rune(v)) != baseLen {
			t.Errorf("variant %d length %d != base %d with StrictLength: %s", i, len([]rune(v)), baseLen, v)
		}
	}
}

func TestRotateWithConfig_BoundsValidation(t *testing.T) {
	// min > max should error.
	_, err := RotateWithConfig("password", RotateConfig{Count: 1, MinLength: 20, MaxLength: 10})
	if err == nil {
		t.Error("expected error when MinLength > MaxLength")
	}
}

func TestRotateWithConfig_NoRepeatsCannotShrink(t *testing.T) {
	// "abcdef" has no repeat runs, so shrinking should fail.
	base := "abcdef"
	baseLen := len([]rune(base))
	_, err := RotateWithConfig(base, RotateConfig{Count: 1, MinLength: 1, MaxLength: baseLen - 1})
	if err == nil {
		t.Error("expected error when shrinking a password with no repeat runs")
	}
}

func TestRotateWithConfig_LargeCount(t *testing.T) {
	base := "p@sSwor4"
	baseLen := len([]rune(base))
	cfg := RotateConfig{Count: 30, MinLength: baseLen, MaxLength: baseLen + 3}
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) != 30 {
		t.Fatalf("expected 30 variants, got %d", len(variants))
	}

	seen := make(map[string]bool)
	for i, v := range variants {
		if seen[v] {
			t.Errorf("duplicate variant %d: %s", i, v)
		}
		seen[v] = true
		vLen := len([]rune(v))
		if vLen < baseLen || vLen > baseLen+3 {
			t.Errorf("variant %d length %d outside bounds: %s", i, vLen, v)
		}
	}
}

func TestRotateWithConfig_AllDigitsCanGrow(t *testing.T) {
	// "999" has no substitution mutations but should work with variable length.
	base := "999"
	baseLen := len([]rune(base))
	cfg := RotateConfig{Count: 3, MinLength: baseLen, MaxLength: baseLen + 3}
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) < 1 {
		t.Fatal("expected at least 1 variant")
	}
	for i, v := range variants {
		if v == base {
			t.Errorf("variant %d identical to base", i)
		}
	}
}

func TestRotateWithConfig_UniqueVariants(t *testing.T) {
	base := "p@sSwor4"
	baseLen := len([]rune(base))
	cfg := RotateConfig{Count: 15, MinLength: baseLen - 1, MaxLength: baseLen + 2}
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen := make(map[string]bool)
	for i, v := range variants {
		if seen[v] {
			t.Errorf("duplicate variant %d: %s", i, v)
		}
		seen[v] = true
		if v == base {
			t.Errorf("variant %d is identical to base", i)
		}
	}
}

func TestFindLengthMutations_RepeatDetection(t *testing.T) {
	runes := []rune("aabbcc")
	muts := findLengthMutations(runes)
	dropCount := 0
	for _, m := range muts {
		if m.kind == lmDropRepeat {
			dropCount++
		}
	}
	if dropCount != 3 {
		t.Errorf("expected 3 drop candidates for 'aabbcc', got %d", dropCount)
	}
}

func TestFindLengthMutations_NoRepeats(t *testing.T) {
	runes := []rune("abcdef")
	muts := findLengthMutations(runes)
	for _, m := range muts {
		if m.kind == lmDropRepeat {
			t.Error("unexpected drop candidate for 'abcdef'")
		}
	}
}

func TestFindLengthMutations_AlwaysHasAppendPrepend(t *testing.T) {
	runes := []rune("x")
	muts := findLengthMutations(runes)
	hasAppend, hasPrepend := false, false
	for _, m := range muts {
		if m.kind == lmAppend {
			hasAppend = true
		}
		if m.kind == lmPrepend {
			hasPrepend = true
		}
	}
	if !hasAppend {
		t.Error("expected append candidate")
	}
	if !hasPrepend {
		t.Error("expected prepend candidate")
	}
}

func TestApplyLengthMutation_Insert(t *testing.T) {
	runes := []rune("abcd")
	lm := lengthMutation{kind: lmInsert, pos: 2, charPool: "xyz"}
	result, err := applyLengthMutation(runes, lm)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 5 {
		t.Errorf("expected length 5, got %d: %s", len(result), string(result))
	}
	// First two chars preserved.
	if string(result[:2]) != "ab" {
		t.Errorf("expected prefix 'ab', got %s", string(result[:2]))
	}
	// Inserted char from pool.
	if !strings.ContainsRune("xyz", result[2]) {
		t.Errorf("inserted char %c not from pool 'xyz'", result[2])
	}
}

func TestApplyLengthMutation_Append(t *testing.T) {
	runes := []rune("abc")
	lm := lengthMutation{kind: lmAppend, pos: 3, charPool: growPool}
	result, err := applyLengthMutation(runes, lm)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 4 {
		t.Errorf("expected length 4, got %d", len(result))
	}
	if string(result[:3]) != "abc" {
		t.Errorf("expected prefix 'abc', got %s", string(result[:3]))
	}
	// Appended char should be digit or symbol.
	ch := result[3]
	if !unicode.IsDigit(ch) && !strings.ContainsRune(symbolChars, ch) {
		t.Errorf("appended char %c not from growPool", ch)
	}
}

func TestApplyDropRepeat(t *testing.T) {
	runes := []rune("aabb")
	result, err := applyDropRepeat(runes)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 3 {
		t.Errorf("expected length 3, got %d: %s", len(result), string(result))
	}
}

func TestApplyDropRepeat_NoRepeats(t *testing.T) {
	runes := []rune("abcd")
	_, err := applyDropRepeat(runes)
	if err == nil {
		t.Error("expected error when no repeat runs exist")
	}
}

// normalizeBase converts a password to its plain lowercase form for analysis.
func normalizeBase(password string) string {
	var sb strings.Builder
	for _, r := range password {
		if plain, ok := leetMap[r]; ok {
			sb.WriteRune(plain)
		} else {
			sb.WriteRune(unicode.ToLower(r))
		}
	}
	return sb.String()
}

// changedPositions returns the rune indices where variant differs from base.
// Both must have the same rune length.
func changedPositions(t *testing.T, base, variant string) []int {
	t.Helper()
	b, v := []rune(base), []rune(variant)
	if len(b) != len(v) {
		t.Fatalf("length mismatch: base %d, variant %d (%q)", len(b), len(v), variant)
	}
	var changed []int
	for i := range b {
		if b[i] != v[i] {
			changed = append(changed, i)
		}
	}
	return changed
}

func TestRotate_DefaultIntensityChangesOneChar(t *testing.T) {
	base := strings.Repeat("a", 24)
	variants, err := Rotate(base, 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for i, v := range variants {
		if got := len(changedPositions(t, base, v)); got != 1 {
			t.Errorf("variant %d %q: changed %d positions, want 1", i, v, got)
		}
	}
}

func TestRotate_ChangesSpreadAcrossPositions(t *testing.T) {
	base := strings.Repeat("a", 40)
	variants, err := Rotate(base, 30)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	touched := make(map[int]bool)
	for _, v := range variants {
		for _, p := range changedPositions(t, base, v) {
			touched[p] = true
		}
	}
	// A left-to-right enumeration touches at most 3 positions in 30 variants.
	if len(touched) < 8 {
		t.Errorf("30 variants touched only %d distinct positions, want at least 8", len(touched))
	}
}

func TestChangesForIntensity(t *testing.T) {
	tests := []struct {
		level, points, want int
	}{
		{1, 24, 1},
		{2, 24, 4},
		{3, 24, 8},
		{4, 24, 12},
		{5, 24, 16},
		{3, 8, 3},  // 2.67 rounds up
		{2, 8, 1},  // 1.33 rounds down
		{3, 1, 1},  // never below one
		{5, 2, 1},  // 1.33 rounds down
		{0, 24, 1}, // zero value means default
		{9, 24, 1}, // unknown level falls back to default
	}
	for _, tt := range tests {
		if got := changesForIntensity(tt.level, tt.points); got != tt.want {
			t.Errorf("changesForIntensity(%d, %d) = %d, want %d", tt.level, tt.points, got, tt.want)
		}
	}
}

func TestRotateWithConfig_IntensityChangesFraction(t *testing.T) {
	base := strings.Repeat("a", 24)
	want := map[int]int{1: 1, 2: 4, 3: 8, 4: 12, 5: 16}
	for level, changes := range want {
		variants, err := RotateWithConfig(base, RotateConfig{Count: 5, Intensity: level})
		if err != nil {
			t.Fatalf("intensity %d: unexpected error: %v", level, err)
		}
		for _, v := range variants {
			if got := len(changedPositions(t, base, v)); got != changes {
				t.Errorf("intensity %d variant %q: changed %d positions, want %d", level, v, got, changes)
			}
		}
	}
}

func TestRotate_SmallSpaceFallsBackToEnumeration(t *testing.T) {
	// "ab" has 11 variants in total but only 5 that change a single character.
	variants, err := Rotate("ab", 11)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen := map[string]bool{"ab": true}
	for _, v := range variants {
		if seen[v] {
			t.Errorf("duplicate or base variant %q", v)
		}
		seen[v] = true
	}
	if len(variants) != 11 {
		t.Errorf("got %d variants, want 11", len(variants))
	}

	partial, err := Rotate("ab", 12)
	if !errors.Is(err, ErrNoVariants) {
		t.Errorf("want ErrNoVariants for 12 of 11, got %v", err)
	}
	if len(partial) != 11 {
		t.Errorf("got %d partial variants, want 11", len(partial))
	}
}

func TestRotateConfig_ValidateIntensity(t *testing.T) {
	for _, level := range []int{0, -1, 6} {
		cfg := RotateConfig{Count: 1, Intensity: level}
		if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("intensity %d: want ErrInvalidConfig, got %v", level, err)
		}
	}
	for level := MinRotateIntensity; level <= MaxRotateIntensity; level++ {
		cfg := RotateConfig{Count: 1, Intensity: level}
		if err := cfg.Validate(); err != nil {
			t.Errorf("intensity %d: unexpected error: %v", level, err)
		}
	}
}

func TestFindMutations_NoEmptyAlternates(t *testing.T) {
	// Letters with no case pair and no leet form must not become mutation points.
	for _, base := range []string{"पासवर्ड", "straße", "密码", "aß"} {
		for _, m := range findMutations([]rune(base)) {
			if len(m.alternates) == 0 {
				t.Errorf("%q: position %d (%q) has no alternates", base, m.pos, m.original)
			}
		}
	}
}

func TestRotate_CaselessScriptDoesNotPanic(t *testing.T) {
	if _, err := Rotate("पासवर्ड", 3); !errors.Is(err, ErrInvalidConstraint) {
		t.Errorf("want ErrInvalidConstraint for a password with nothing to vary, got %v", err)
	}
	variants, err := RotateWithConfig("straße", RotateConfig{Count: 5, Intensity: 5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) != 5 {
		t.Errorf("got %d variants, want 5", len(variants))
	}
}

func TestRotateWithConfig_BoundsEqualToBaseUseFullSpace(t *testing.T) {
	// Bounds that pin the length to the base must reach every same-length variant.
	variants, err := RotateWithConfig("ab", RotateConfig{Count: 11, MinLength: 2, MaxLength: 2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(variants) != 11 {
		t.Errorf("got %d variants, want 11", len(variants))
	}
}

// assertVariants checks the invariants every successful rotation must hold:
// the requested count, no duplicates, no copy of the base, lengths in bounds.
func assertVariants(t *testing.T, base string, variants []string, count, minLen, maxLen int) {
	t.Helper()
	if len(variants) != count {
		t.Errorf("got %d variants, want %d", len(variants), count)
	}
	seen := map[string]bool{base: true}
	for _, v := range variants {
		if seen[v] {
			t.Errorf("duplicate or base variant %q", v)
		}
		seen[v] = true
		if n := len([]rune(v)); n < minLen || n > maxLen {
			t.Errorf("variant %q length %d outside [%d, %d]", v, n, minLen, maxLen)
		}
	}
}

func TestRotateWithConfig_ShrinkOnlyBounds(t *testing.T) {
	// Both bounds sit below the base length, so every variant must be shorter.
	base := "aabbcc"
	variants, err := RotateWithConfig(base, RotateConfig{Count: 5, MinLength: 4, MaxLength: 5})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertVariants(t, base, variants, 5, 4, 5)
}

func TestRotateWithConfig_MustGrowWithRepeats(t *testing.T) {
	// Both bounds sit above the base length. Repeat runs add drop candidates,
	// which growing must skip without producing an undersized variant.
	base := "aabb"
	variants, err := RotateWithConfig(base, RotateConfig{Count: 30, MinLength: 5, MaxLength: 7})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertVariants(t, base, variants, 30, 5, 7)
}

func TestRotateWithConfig_MaxLengthClampedToDelta(t *testing.T) {
	base := "abc"
	variants, err := RotateWithConfig(base, RotateConfig{Count: 10, MaxLength: 100})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertVariants(t, base, variants, 10, len(base), len(base)+MaxLengthDelta)
}

func TestRotateWithConfig_VariableLengthShortfall(t *testing.T) {
	// "aab" can only keep its length or drop one character, so 50 is out of reach.
	partial, err := RotateWithConfig("aab", RotateConfig{Count: 50, MinLength: 2, MaxLength: 3})
	if !errors.Is(err, ErrNoVariants) {
		t.Fatalf("want ErrNoVariants, got %v", err)
	}
	if len(partial) == 0 || len(partial) >= 50 {
		t.Errorf("got %d partial variants, want some but fewer than 50", len(partial))
	}
	assertVariants(t, "aab", partial, len(partial), 2, 3)
}

func TestRotateWithConfig_BoundsBeyondDeltaYieldNothing(t *testing.T) {
	tests := []struct {
		name string
		base string
		cfg  RotateConfig
	}{
		{"more than three below base", "aabcdefgh", RotateConfig{Count: 1, MinLength: 1, MaxLength: 5}},
		{"more than three above base", "abc", RotateConfig{Count: 1, MinLength: 50, MaxLength: 100}},
	}
	for _, tt := range tests {
		variants, err := RotateWithConfig(tt.base, tt.cfg)
		if !errors.Is(err, ErrNoVariants) {
			t.Errorf("%s: want ErrNoVariants, got %v", tt.name, err)
		}
		if len(variants) != 0 {
			t.Errorf("%s: got %d variants, want none", tt.name, len(variants))
		}
	}
}

func TestRotateWithConfig_IntensityOnVariableLength(t *testing.T) {
	base := strings.Repeat("a", 24)
	cfg := RotateConfig{Count: 12, Intensity: 3, MinLength: 24, MaxLength: 25}
	variants, err := RotateWithConfig(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	sameLength := 0
	for _, v := range variants {
		if len([]rune(v)) != len(base) {
			continue // an inserted character shifts positions, so only compare equal lengths
		}
		sameLength++
		if got := len(changedPositions(t, base, v)); got != 8 {
			t.Errorf("variant %q: changed %d positions, want 8", v, got)
		}
	}
	if sameLength == 0 {
		t.Error("expected at least one variant at the base length")
	}
}

func TestRotateWithConfig_HighIntensityOneMutablePosition(t *testing.T) {
	// Only "a" can vary, so the intensity fraction must clamp to that one position.
	base := "a999"
	variants, err := RotateWithConfig(base, RotateConfig{Count: 3, Intensity: MaxRotateIntensity})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertVariants(t, base, variants, 3, len(base), len(base))
	for _, v := range variants {
		if !strings.HasSuffix(v, "999") {
			t.Errorf("variant %q changed an immutable digit", v)
		}
	}
}

func TestRotate_LeavesCaselessLettersUntouched(t *testing.T) {
	base := "straße"
	variants, err := RotateWithConfig(base, RotateConfig{Count: 10, Intensity: MaxRotateIntensity})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, v := range variants {
		if []rune(v)[4] != 'ß' {
			t.Errorf("variant %q changed ß, which has no case pair or leet form", v)
		}
	}
}

func TestRotateConfig_ValidateCount(t *testing.T) {
	for _, count := range []int{0, -1} {
		cfg := RotateConfig{Count: count, Intensity: DefaultRotateIntensity}
		if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("count %d: want ErrInvalidConfig, got %v", count, err)
		}
	}
}

func TestRotateConfig_ValidateMinScore(t *testing.T) {
	for _, score := range []int{ScoreMin - 1, ScoreMax + 1} {
		cfg := DefaultRotateConfig()
		cfg.MinScore = score
		if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("min score %d: want ErrInvalidConfig, got %v", score, err)
		}
	}
	for _, score := range []int{ScoreMin, ScoreMax} {
		cfg := DefaultRotateConfig()
		cfg.MinScore = score
		if err := cfg.Validate(); err != nil {
			t.Errorf("min score %d: unexpected error %v", score, err)
		}
	}
}

// The base scores exactly WeakThreshold and some of its single-character
// variants score lower, so the gate has something to reject.
func TestRotate_MinScore_EveryVariantMeetsIt(t *testing.T) {
	base := "p@sSwor4"
	if got := Score(base).Score; got != WeakThreshold {
		t.Fatalf("test premise: base scores %d, want %d", got, WeakThreshold)
	}
	if got := Score("pasSwor4").Score; got >= WeakThreshold {
		t.Fatalf("test premise: variant pasSwor4 scores %d, want below %d", got, WeakThreshold)
	}

	cfg := DefaultRotateConfig()
	cfg.Count = 3
	cfg.MinScore = WeakThreshold
	for run := 0; run < 50; run++ {
		variants, err := RotateWithConfig(base, cfg)
		if err != nil {
			t.Fatalf("run %d: unexpected error: %v", run, err)
		}
		assertVariants(t, base, variants, 3, len(base), len(base))
		for _, v := range variants {
			if got := Score(v).Score; got < cfg.MinScore {
				t.Errorf("run %d: variant %q scores %d, below min score %d", run, v, got, cfg.MinScore)
			}
		}
	}
}

// The base scores WeakThreshold, so a gate above that admits only grown variants.
func TestRotate_MinScore_VariableLength(t *testing.T) {
	base := "p@sSwor4"
	cfg := DefaultRotateConfig()
	cfg.Count = 5
	cfg.MaxLength = len(base) + MaxLengthDelta
	cfg.MinScore = WeakThreshold + 5
	for run := 0; run < 20; run++ {
		variants, err := RotateWithConfig(base, cfg)
		if err != nil {
			t.Fatalf("run %d: unexpected error: %v", run, err)
		}
		assertVariants(t, base, variants, 5, len(base), cfg.MaxLength)
		for _, v := range variants {
			if got := Score(v).Score; got < cfg.MinScore {
				t.Errorf("run %d: variant %q scores %d, below min score %d", run, v, got, cfg.MinScore)
			}
		}
	}
}

// A threshold no variant can reach must end with an error, not loop.
func TestRotate_MinScore_Unreachable(t *testing.T) {
	cfg := DefaultRotateConfig()
	cfg.Count = 3
	cfg.MinScore = ScoreMax

	variants, err := RotateWithConfig("p@sSwor4", cfg)
	if !errors.Is(err, ErrNoVariants) {
		t.Fatalf("want ErrNoVariants, got %v", err)
	}
	if len(variants) != 0 {
		t.Errorf("want no variants, got %q", variants)
	}
	if !strings.Contains(err.Error(), "scored at least 100") {
		t.Errorf("error should name the min score, got %q", err)
	}

	cfg.MaxLength = len("p@sSwor4") + 1
	if _, err := RotateWithConfig("p@sSwor4", cfg); !errors.Is(err, ErrNoVariants) || !strings.Contains(err.Error(), "scored at least 100") {
		t.Errorf("variable length: want min-score ErrNoVariants, got %v", err)
	}
}

// No variant of these bases reaches the gate at one change, but most of the
// wider ones do. The gate must look further instead of reporting a failure.
func TestRotateWithConfig_MinScore_WidensWhenRequestedChangesCannotQualify(t *testing.T) {
	tests := []struct {
		base     string
		minScore int
	}{
		{"aaaaaaaa", 21},
		{"abcdefgh", 32},
		{"qwerty12", 38},
	}
	for _, tt := range tests {
		for run := 0; run < 20; run++ {
			cfg := RotateConfig{Count: 1, Intensity: MinRotateIntensity, StrictLength: true, MinScore: tt.minScore}
			got, err := RotateWithConfig(tt.base, cfg)
			if err != nil {
				t.Fatalf("%q gate %d: unexpected error: %v", tt.base, tt.minScore, err)
			}
			if s := Score(got[0]).Score; s < tt.minScore {
				t.Errorf("%q -> %q scores %d, below the gate %d", tt.base, got[0], s, tt.minScore)
			}
		}
	}
}

// Some three-change variants of this base pass the gate, so every result must
// be one of those. Only when none at the requested count can pass may the
// search widen, and then to the nearest count that can.
func TestRotateWithConfig_MinScore_KeepsRequestedChangesWhenTheyQualify(t *testing.T) {
	tests := []struct {
		base                       string
		intensity, minScore, wants int
	}{
		{"summer2024", 3, 47, 3},
		{"summer2024", 2, 51, 2},
		{"summer2024", 1, 51, 2}, // no one-change variant reaches 51
		{"aaaaaaaa", 1, 21, 2},   // no one-change variant reaches 21
	}
	for _, tt := range tests {
		for run := 0; run < 60; run++ {
			cfg := RotateConfig{Count: 1, Intensity: tt.intensity, StrictLength: true, MinScore: tt.minScore}
			got, err := RotateWithConfig(tt.base, cfg)
			if err != nil {
				t.Fatalf("%q -i %d gate %d: unexpected error: %v", tt.base, tt.intensity, tt.minScore, err)
			}
			if n := len(changedPositions(t, tt.base, got[0])); n != tt.wants {
				t.Fatalf("%q -i %d gate %d -> %q changed %d positions, want %d", tt.base, tt.intensity, tt.minScore, got[0], n, tt.wants)
			}
		}
	}
}

// Every variant of "abc" passes a gate of 1, so the shortfall is the password
// running out of variants and the error must not blame the score.
func TestRotateWithConfig_MinScore_ShortfallNamesTheCause(t *testing.T) {
	got, err := RotateWithConfig("abc", RotateConfig{Count: 50, Intensity: MinRotateIntensity, StrictLength: true, MinScore: 1})
	if !errors.Is(err, ErrNoVariants) {
		t.Fatalf("want ErrNoVariants, got %v", err)
	}
	if strings.Contains(err.Error(), "scored at least") {
		t.Errorf("no variant was discarded by the gate, yet the error blames it: %v", err)
	}
	if len(got) == 0 {
		t.Errorf("want the variants that do exist returned with the error")
	}

	_, err = RotateWithConfig("abc", RotateConfig{Count: 2, Intensity: MinRotateIntensity, StrictLength: true, MinScore: ScoreMax})
	if !errors.Is(err, ErrNoVariants) || !strings.Contains(err.Error(), "scored at least") {
		t.Errorf("want a score shortfall, got %v", err)
	}
}

// A gate no variant can pass must give up after a bounded number of
// candidates, however long the password is.
func TestRotateWithConfig_MinScore_LongInputIsBounded(t *testing.T) {
	base := strings.Repeat("a", 2000)
	start := time.Now()
	_, err := RotateWithConfig(base, RotateConfig{Count: 50, Intensity: MinRotateIntensity, StrictLength: true, MinScore: ScoreMax})
	if !errors.Is(err, ErrNoVariants) {
		t.Fatalf("want ErrNoVariants, got %v", err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v, want a bounded search", took)
	}
}

func TestRotateWithConfig_RejectsInvalidUTF8(t *testing.T) {
	if _, err := RotateWithConfig("\xff\xfepass", DefaultRotateConfig()); !errors.Is(err, ErrInvalidConstraint) {
		t.Errorf("want ErrInvalidConstraint, got %v", err)
	}
}
