package core

import (
	"errors"
	"strings"
	"testing"
	"unicode"
)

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

func TestImprove_AlreadyAtTarget(t *testing.T) {
	base := "Tr0ub4dor&3-Horse-Battery"
	cfg := DefaultImproveConfig()
	if got := Score(base).Score; got < cfg.MinScore {
		t.Fatalf("test premise: base scores %d, want at least %d", got, cfg.MinScore)
	}
	got, err := Improve(base, cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Password != base || got.ScoreAfter != got.ScoreBefore {
		t.Errorf("want base returned unchanged, got %+v", got)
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

func TestImprove_TargetOutOfReach(t *testing.T) {
	cfg := DefaultImproveConfig()
	cfg.MinScore = ScoreMax
	cfg.MinAdded = 0
	got, err := Improve("abc", cfg)
	if !errors.Is(err, ErrTargetUnreached) {
		t.Fatalf("want ErrTargetUnreached, got %v", err)
	}
	if got.ScoreAfter >= ScoreMax || got.ScoreAfter != Score(got.Password).Score {
		t.Errorf("want the best attempt reported, got %+v", got)
	}
}

func TestImprove_EmptyPassword(t *testing.T) {
	if _, err := Improve("", DefaultImproveConfig()); !errors.Is(err, ErrInvalidConstraint) {
		t.Errorf("want ErrInvalidConstraint, got %v", err)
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
		var upper, lower, digit, symbol bool
		for _, r := range got {
			upper = upper || unicode.IsUpper(r)
			lower = lower || unicode.IsLower(r)
			digit = digit || unicode.IsDigit(r)
			symbol = symbol || (!unicode.IsLetter(r) && !unicode.IsDigit(r))
		}
		if !upper || !lower || !digit || !symbol {
			t.Errorf("%q -> %q: upper=%v lower=%v digit=%v symbol=%v, want all", base, string(got), upper, lower, digit, symbol)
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
