package core

import (
	"errors"
	"strings"
	"testing"
	"unicode"
)

// improveClassCount is how many character classes addMissingClasses checks,
// and so the most characters it can add.
const improveClassCount = 4

// unreachableBase scores too low for ImproveMaxAdded random characters to
// bring it to ScoreMax.
const unreachableBase = "12345678901234567890"

var improveBases = []string{"summer2024", "password", "p@sSwor4", "12345678", "SUMMER", "straße", "abc", "qwerty", "aaaaaaaa", "a1234567", "A1234567"}

func TestImprove_ReachesTarget(t *testing.T) {
	for _, base := range improveBases {
		for level := MinRotateIntensity; level <= MaxRotateIntensity; level++ {
			cfg := DefaultImproveConfig()
			cfg.Intensity = level
			for run := 0; run < 20; run++ {
				got, err := Improve(base, cfg)
				if err != nil {
					t.Fatalf("%q level %d run %d: unexpected error: %v", base, level, run, err)
				}
				if got.Password == base {
					t.Errorf("%q level %d: password unchanged", base, level)
				}
				if got.ScoreAfter < cfg.MinScore {
					t.Errorf("%q level %d: %q scores %d, below target %d", base, level, got.Password, got.ScoreAfter, cfg.MinScore)
				}
				if want := Score(got.Password); got.ScoreAfter != want.Score || got.Label != want.Label {
					t.Errorf("%q level %d: result reports %d %q, Score() says %d %q", base, level, got.ScoreAfter, got.Label, want.Score, want.Label)
				}
				if got.ScoreBefore != Score(base).Score {
					t.Errorf("%q: ScoreBefore %d, want %d", base, got.ScoreBefore, Score(base).Score)
				}
				if grown := len([]rune(got.Password)) - len([]rune(base)); grown < cfg.MinAdded || grown > ImproveMaxAdded+improveClassCount {
					t.Errorf("%q level %d: %q grew by %d, want %d..%d", base, level, got.Password, grown, cfg.MinAdded, ImproveMaxAdded+improveClassCount)
				}
			}
		}
	}
}

func TestImprove_AddsMissingClasses(t *testing.T) {
	for _, base := range improveBases {
		got, err := Improve(base, DefaultImproveConfig())
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", base, err)
		}
		if got.Password == base {
			t.Fatalf("test premise: %q already meets the target, nothing was added", base)
		}
		var upper, lower, digit, symbol bool
		for _, r := range got.Password {
			switch {
			case unicode.IsUpper(r):
				upper = true
			case unicode.IsLower(r):
				lower = true
			case unicode.IsDigit(r):
				digit = true
			default:
				symbol = true
			}
		}
		if !upper || !lower || !digit || !symbol {
			t.Errorf("%q -> %q: upper=%v lower=%v digit=%v symbol=%v, want all", base, got.Password, upper, lower, digit, symbol)
		}
	}
}

// At the lowest intensity the original characters change only in case, so the
// result still starts with the password the user knows.
func TestImprove_LowestIntensityKeepsTheBase(t *testing.T) {
	for _, base := range []string{"summer2024", "password", "p@sSwor4"} {
		for run := 0; run < 20; run++ {
			got, err := Improve(base, DefaultImproveConfig())
			if err != nil {
				t.Fatalf("%q: unexpected error: %v", base, err)
			}
			prefix := string([]rune(got.Password)[:len([]rune(base))])
			if !strings.EqualFold(prefix, base) {
				t.Errorf("%q -> %q: base no longer recognisable at the start", base, got.Password)
			}
		}
	}
}

// Only with MinAdded 0 may a password that already meets the target come back unchanged.
func TestImprove_AlreadyAtTarget_NoMinAdded(t *testing.T) {
	base := "Tr0ub4dor&3-Horse-Battery"
	cfg := DefaultImproveConfig()
	cfg.MinAdded = 0
	if got := Score(base).Score; got < cfg.MinScore {
		t.Fatalf("test premise: base scores %d, want at least %d", got, cfg.MinScore)
	}
	got, err := Improve(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Password != base || got.ScoreAfter != got.ScoreBefore || got.RandomAdded != 0 || got.Changed {
		t.Errorf("want base returned unchanged, got %+v", got)
	}
}

// These score Strong on length and variety but are easy to guess. The score
// must not excuse them from the random characters MinAdded promises.
func TestImprove_GuessableBaseAtTargetStillGetsRandomCharacters(t *testing.T) {
	cfg := DefaultImproveConfig()
	for _, base := range []string{"Password2024!", "Summer2024!!", "P@ssw0rd2024!"} {
		if got := Score(base).Score; got < cfg.MinScore {
			t.Fatalf("test premise: %q scores %d, want at least %d", base, got, cfg.MinScore)
		}
		got, err := Improve(base, cfg)
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", base, err)
		}
		if got.RandomAdded != cfg.MinAdded {
			t.Errorf("%q -> %q: %d random characters added, want %d", base, got.Password, got.RandomAdded, cfg.MinAdded)
		}
		if !strings.HasPrefix(got.Password, base) || len(got.Password) != len(base)+cfg.MinAdded {
			t.Errorf("%q -> %q: want the base followed by %d characters", base, got.Password, cfg.MinAdded)
		}
	}
}

// A target of zero is met by everything; MinAdded still applies.
func TestImprove_ZeroTargetStillAddsMinAdded(t *testing.T) {
	cfg := DefaultImproveConfig()
	cfg.MinScore = ScoreMin
	got, err := Improve("abc", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.RandomAdded != cfg.MinAdded {
		t.Errorf("%q: %d random characters added, want %d", got.Password, got.RandomAdded, cfg.MinAdded)
	}
}

func TestImprove_IsRandom(t *testing.T) {
	seen := make(map[string]bool)
	for run := 0; run < 20; run++ {
		got, err := Improve("summer2024", DefaultImproveConfig())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		seen[got.Password] = true
	}
	if len(seen) < 2 {
		t.Errorf("20 runs gave %d distinct result(s), want more than one", len(seen))
	}
}

// 24 random characters cannot lift a long digit run to the top score.
func TestImprove_TargetOutOfReach(t *testing.T) {
	cfg := DefaultImproveConfig()
	cfg.MinScore = ScoreMax
	got, err := Improve(unreachableBase, cfg)
	if !errors.Is(err, ErrTargetUnreached) {
		t.Fatalf("want ErrTargetUnreached, got %v (%+v)", err, got)
	}
	if got.ScoreAfter >= ScoreMax || got.ScoreAfter != Score(got.Password).Score {
		t.Errorf("want the attempt reported, got %+v", got)
	}
	if got.RandomAdded != ImproveMaxAdded {
		t.Errorf("added %d random characters before giving up, want %d", got.RandomAdded, ImproveMaxAdded)
	}
	if strings.Contains(err.Error(), "--") {
		t.Errorf("core error names a CLI flag: %v", err)
	}
}

// The default 12 characters leave "abc" short of the top score; Improve must
// keep adding beyond MinAdded until the target is met.
func TestImprove_AddsBeyondMinAddedToReachTarget(t *testing.T) {
	cfg := DefaultImproveConfig()
	cfg.MinScore = ScoreMax
	for run := 0; run < 20; run++ {
		got, err := Improve("abc", cfg)
		// Random characters can repeat and draw a penalty, so the top score is
		// likely, not certain. Either way the growth must go past MinAdded.
		if err != nil && !errors.Is(err, ErrTargetUnreached) {
			t.Fatalf("unexpected error: %v (%+v)", err, got)
		}
		if got.RandomAdded <= cfg.MinAdded {
			t.Errorf("got %+v, want more than %d random characters", got, cfg.MinAdded)
		}
		if err == nil && got.ScoreAfter < ScoreMax {
			t.Errorf("got %+v without an error, want the top score", got)
		}
	}
}

func TestImprove_ValidatesConfig(t *testing.T) {
	if _, err := Improve("abc", ImproveConfig{}); !errors.Is(err, ErrInvalidConfig) {
		t.Errorf("zero config: want ErrInvalidConfig, got %v", err)
	}
}

func TestImprove_RejectsInvalidUTF8(t *testing.T) {
	if _, err := Improve("\xff\xfepass", DefaultImproveConfig()); !errors.Is(err, ErrInvalidConstraint) {
		t.Errorf("want ErrInvalidConstraint, got %v", err)
	}
}

// A missing letter case is fixed by flipping one letter, and which one must
// not be predictable.
func TestAddMissingClasses_FlipsARandomLetter(t *testing.T) {
	const base = "password"
	flipped := make(map[int]bool)
	for run := 0; run < 200; run++ {
		got, err := addMissingClasses([]rune(base))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		prefix := string(got[:len(base)])
		changed := changedPositions(t, base, prefix)
		if len(changed) != 1 || !strings.EqualFold(prefix, base) {
			t.Fatalf("%q -> %q: want exactly one letter to change case", base, string(got))
		}
		flipped[changed[0]] = true
	}
	if len(flipped) < 2 {
		t.Errorf("200 runs always flipped position %v, want it to vary", flipped)
	}
}

// Score counts a letter with no case as a symbol, so none needs adding.
func TestAddMissingClasses_AgreesWithScoreOnSymbols(t *testing.T) {
	const base = "密码密码"
	got, err := addMissingClasses([]rune(base))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if added := len(got) - len([]rune(base)); added != 3 {
		t.Errorf("%q -> %q: added %d characters, want 3 (upper, lower, digit)", base, string(got), added)
	}
}

// Above the lowest intensity the original itself is mutated, not only extended.
func TestImprove_HigherIntensityChangesTheBase(t *testing.T) {
	const base = "Summer2024!horse"
	runes := []rune(base)
	want := changesForIntensity(MaxRotateIntensity, len(findMutations(runes)))
	cfg := ImproveConfig{Intensity: MaxRotateIntensity, MinScore: ScoreMax, MinAdded: ImproveRecommendedAdded}
	for run := 0; run < 20; run++ {
		got, err := Improve(base, cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		prefix := string([]rune(got.Password)[:len(runes)])
		// A class the mutation removed is restored by one more flip.
		if n := len(changedPositions(t, base, prefix)); n < want-1 {
			t.Fatalf("%q -> %q changed %d positions of the base, want about %d", base, got.Password, n, want)
		}
	}
}

// With every class present, the lowest intensity leaves the base untouched.
func TestImprove_LowestIntensityLeavesACompleteBaseExact(t *testing.T) {
	const base = "Summer2024!"
	for run := 0; run < 20; run++ {
		got, err := Improve(base, DefaultImproveConfig())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasPrefix(got.Password, base) {
			t.Fatalf("%q -> %q: base changed", base, got.Password)
		}
		if !got.Changed {
			t.Errorf("%q -> %q: Changed is false", base, got.Password)
		}
	}
}

func TestImprove_EmptyPassword(t *testing.T) {
	_, err := Improve("", DefaultImproveConfig())
	if !errors.Is(err, ErrInvalidConstraint) {
		t.Fatalf("want ErrInvalidConstraint, got %v", err)
	}
	if strings.Contains(err.Error(), "rotation") {
		t.Errorf("improve error talks about rotation: %v", err)
	}
}

func TestImproveConfig_Validate(t *testing.T) {
	bad := []ImproveConfig{
		{Intensity: MinRotateIntensity - 1, MinScore: StrongThreshold},
		{Intensity: MaxRotateIntensity + 1, MinScore: StrongThreshold},
		{Intensity: DefaultRotateIntensity, MinScore: ScoreMin - 1},
		{Intensity: DefaultRotateIntensity, MinScore: ScoreMax + 1},
		{Intensity: DefaultRotateIntensity, MinScore: StrongThreshold, MinAdded: -1},
		{Intensity: DefaultRotateIntensity, MinScore: StrongThreshold, MinAdded: ImproveMaxAdded + 1},
	}
	for _, cfg := range bad {
		if err := cfg.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("%+v: want ErrInvalidConfig, got %v", cfg, err)
		}
	}
	cfg := DefaultImproveConfig()
	if err := cfg.Validate(); err != nil {
		t.Errorf("defaults: unexpected error %v", err)
	}
}

// Tested directly because Improve's random filler can supply a missing class
// by chance and hide a fault here.
func TestAddMissingClasses(t *testing.T) {
	for _, base := range []string{"12345678", "a1234567", "A1234567", "abc", "ABC", "aB", "ß1", "!!!!", "日本語"} {
		got, err := addMissingClasses([]rune(base))
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", base, err)
		}
		if c := classify(string(got)); !c.upper || !c.lower || !c.digit || !c.symbol {
			t.Errorf("%q -> %q: %+v, want every class", base, string(got), c)
		}
	}
}

// A guessable base plus two random characters can score Strong, so the score
// alone must not decide how little randomness is added.
func TestImprove_AddsRecommendedRandomCharactersByDefault(t *testing.T) {
	cfg := DefaultImproveConfig()
	if cfg.MinAdded != ImproveRecommendedAdded {
		t.Fatalf("default MinAdded is %d, want %d", cfg.MinAdded, ImproveRecommendedAdded)
	}
	for _, base := range improveBases {
		got, err := Improve(base, cfg)
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", base, err)
		}
		if got.RandomAdded < ImproveRecommendedAdded {
			t.Errorf("%q -> %q: %d random characters added, want at least %d", base, got.Password, got.RandomAdded, ImproveRecommendedAdded)
		}
		if grown := len([]rune(got.Password)) - len([]rune(base)); grown < got.RandomAdded {
			t.Errorf("%q -> %q: grew by %d but reports %d random characters", base, got.Password, grown, got.RandomAdded)
		}
	}
}

func TestImprove_FewerRandomCharactersWhenAsked(t *testing.T) {
	cfg := DefaultImproveConfig()
	cfg.MinAdded = 0
	got, err := Improve("summer2024", cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.RandomAdded >= ImproveRecommendedAdded {
		t.Errorf("%q: %d random characters added with MinAdded 0, want fewer than %d", got.Password, got.RandomAdded, ImproveRecommendedAdded)
	}
	if got.ScoreAfter < cfg.MinScore {
		t.Errorf("%q scores %d, below target %d", got.Password, got.ScoreAfter, cfg.MinScore)
	}
}
