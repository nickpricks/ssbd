package core

import (
	"fmt"
)

// Default configuration values. Change these to adjust global behavior.
const (
	// Generator defaults
	DefaultPasswordLength = 16
	DefaultBulkCount      = 1

	// Passphrase defaults
	DefaultPassphraseWords     = 4
	DefaultPassphraseSeparator = "-"

	// Rotation defaults
	DefaultRotateCount     = 1
	MaxLengthDelta         = 3 // variants can grow or shrink by at most this many chars
	MinRotateIntensity     = 1 // one character changes per variant
	MaxRotateIntensity     = 5 // two thirds of the mutable characters change
	DefaultRotateIntensity = MinRotateIntensity
	// RotateRandomAttempts is how many candidates one call may examine per
	// requested variant, on top of RotateCandidateBudget.
	RotateRandomAttempts = 8
	// RotateCandidateBudget is how many candidates one call may examine whatever
	// the count. It bounds the time a score gate that few variants pass can take.
	RotateCandidateBudget = 10000
	// RotateStallLimit is how many random draws in a row may repeat earlier
	// candidates before a change count is treated as used up.
	RotateStallLimit = 200
	// RotateLengthAttempts scales the attempts of the variable-length path by
	// the number of substitution and length mutations.
	RotateLengthAttempts = 6
	// RotateMaxInserts is the most insert positions offered for length changes.
	RotateMaxInserts = 8

	// ImproveMaxAdded is the most random characters Improve appends from the
	// full character set. Filling missing classes can add up to four more.
	ImproveMaxAdded = 24
	// ImproveRecommendedAdded is the default for ImproveConfig.MinAdded. Fewer
	// leaves the result about as guessable as the original password.
	ImproveRecommendedAdded = 12

	// Scoring thresholds
	ScoreMax            = 100
	ScoreMin            = 0
	WeakThreshold       = 40 // scores below this are "Weak"
	StrongThreshold     = 60 // scores at or above this are "Strong"
	VeryStrongThreshold = 80 // scores at or above this are "Very Strong"
	BreachScoreCap      = 10 // breached passwords are capped at this score

	// Scoring penalties
	DictionaryPenalty     = 40
	LeetDictionaryPenalty = 30
	SequencePenaltySmall  = 8
	SequencePenaltyLarge  = 15
	RepeatPenaltySmall    = 10
	RepeatPenaltyLarge    = 20
	KeyboardPenaltySmall  = 10
	KeyboardPenaltyLarge  = 20

	// Scoring bonuses
	LengthBonusThreshold  = 12 // passwords longer than this get a bonus
	LengthBonusMax        = 15
	LengthBonusMultiplier = 2

	// Entropy scaling
	EntropyMultiplier = 0.78
)

// GeneratorConfig controls password generation behavior.
type GeneratorConfig struct {
	Length       int
	Uppercase    bool
	Lowercase    bool
	Digits       bool
	Symbols      bool
	ExcludeChars string // characters to exclude from generation
}

// DefaultGeneratorConfig returns sensible defaults for password generation.
func DefaultGeneratorConfig() GeneratorConfig {
	return GeneratorConfig{
		Length:    DefaultPasswordLength,
		Uppercase: true,
		Lowercase: true,
		Digits:    true,
		Symbols:   true,
	}
}

// Validate ensures the generator configuration is valid.
func (c *GeneratorConfig) Validate() error {
	if c.Length < 1 {
		return fmt.Errorf(MsgGenLengthTooShort, ErrInvalidConfig)
	}
	if !c.Uppercase && !c.Lowercase && !c.Digits && !c.Symbols {
		return fmt.Errorf(MsgGenNoCharClass, ErrInvalidConfig)
	}
	return nil
}

// PassphraseConfig controls passphrase generation behavior.
type PassphraseConfig struct {
	Words      int
	Separator  string
	Capitalize bool // capitalize first letter of each word
	AddNumber  bool // append a random digit to a random word
}

// DefaultPassphraseConfig returns sensible defaults for passphrase generation.
func DefaultPassphraseConfig() PassphraseConfig {
	return PassphraseConfig{
		Words:      DefaultPassphraseWords,
		Separator:  DefaultPassphraseSeparator,
		Capitalize: true,
		AddNumber:  false,
	}
}

// Validate ensures the passphrase configuration is valid.
func (c *PassphraseConfig) Validate() error {
	if c.Words < 1 {
		return fmt.Errorf(MsgPassphraseNoWords, ErrInvalidConfig)
	}
	return nil
}

// RotateConfig controls password rotation behavior.
type RotateConfig struct {
	Count        int  // number of variants to produce
	MinLength    int  // minimum variant length (0 = same as base)
	MaxLength    int  // maximum variant length (0 = same as base)
	StrictLength bool // when true, all variants match base length exactly (v1 behavior)
	Intensity    int  // how much each variant changes, MinRotateIntensity..MaxRotateIntensity (0 = default)
	MinScore     int  // variants scoring below this are discarded, ScoreMin..ScoreMax (ScoreMin = no gate)
}

// DefaultRotateConfig returns sensible defaults for password rotation.
func DefaultRotateConfig() RotateConfig {
	return RotateConfig{
		Count:     DefaultRotateCount,
		Intensity: DefaultRotateIntensity,
	}
}

// Validate ensures the rotation configuration is valid.
func (c *RotateConfig) Validate() error {
	if c.Count < 1 {
		return fmt.Errorf(MsgRotateCountInvalid, ErrInvalidConfig)
	}
	if c.Intensity < MinRotateIntensity || c.Intensity > MaxRotateIntensity {
		return fmt.Errorf(MsgRotateIntensityInvalid, ErrInvalidConfig, MinRotateIntensity, MaxRotateIntensity)
	}
	if c.MinScore < ScoreMin || c.MinScore > ScoreMax {
		return fmt.Errorf(MsgRotateMinScoreInvalid, ErrInvalidConfig, ScoreMin, ScoreMax)
	}
	return nil
}

// ImproveConfig controls password improvement behavior.
type ImproveConfig struct {
	Intensity int // how much of the original changes, MinRotateIntensity..MaxRotateIntensity
	MinScore  int // score the improved password must reach, ScoreMin..ScoreMax
	MinAdded  int // random characters always appended, whatever the score, 0..ImproveMaxAdded; more follow while the score is below MinScore
}

// DefaultImproveConfig returns sensible defaults for password improvement.
func DefaultImproveConfig() ImproveConfig {
	return ImproveConfig{
		Intensity: DefaultRotateIntensity,
		MinScore:  StrongThreshold,
		MinAdded:  ImproveRecommendedAdded,
	}
}

// Validate ensures the improvement configuration is valid.
func (c *ImproveConfig) Validate() error {
	if c.Intensity < MinRotateIntensity || c.Intensity > MaxRotateIntensity {
		return fmt.Errorf(MsgImproveIntensityInvalid, ErrInvalidConfig, MinRotateIntensity, MaxRotateIntensity)
	}
	if c.MinScore < ScoreMin || c.MinScore > ScoreMax {
		return fmt.Errorf(MsgImproveMinScoreInvalid, ErrInvalidConfig, ScoreMin, ScoreMax)
	}
	if c.MinAdded < 0 || c.MinAdded > ImproveMaxAdded {
		return fmt.Errorf(MsgImproveMinAddedInvalid, ErrInvalidConfig, ImproveMaxAdded)
	}
	return nil
}

// ImproveResult holds the output of a password improvement.
type ImproveResult struct {
	Password    string `json:"password"`     // the improved password
	ScoreBefore int    `json:"score_before"` // score of the original
	ScoreAfter  int    `json:"score_after"`  // score of Password
	Label       string `json:"label"`        // label for ScoreAfter
	RandomAdded int    `json:"random_added"` // random characters appended; the part of Password an attacker cannot derive from the original. Characters added to fill a missing class are not counted
	Changed     bool   `json:"changed"`      // false when Password is the original, returned as it was
}

// ScoreResult holds the output of a password strength check.
type ScoreResult struct {
	Score       int      `json:"score"`       // 0-100
	Label       string   `json:"label"`       // Weak, Fair, Strong, Very Strong
	Entropy     float64  `json:"entropy"`     // bits of entropy
	Penalties   []string `json:"penalties"`   // reasons for deductions
	Suggestions []string `json:"suggestions"` // how to improve
	Breached    bool     `json:"breached"`    // found in HIBP
}

// LabelForScore returns a human-readable label for a numeric score.
func LabelForScore(score int) string {
	switch {
	case score >= VeryStrongThreshold:
		return "Very Strong"
	case score >= StrongThreshold:
		return "Strong"
	case score >= WeakThreshold:
		return "Fair"
	default:
		return "Weak"
	}
}
