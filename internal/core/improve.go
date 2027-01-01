package core

import (
	"fmt"
	"unicode"
	"unicode/utf8"
)

// improveGrowPool is what Improve appends from once every class is present.
const improveGrowPool = lowercaseChars + uppercaseChars + digitChars + symbolChars

// Improve returns a stronger password built from the given one. It adds the
// character classes that are missing, then appends random characters: always
// cfg.MinAdded of them, then more, up to ImproveMaxAdded in all, while the score
// is below cfg.MinScore. The score rates length and variety, not how guessable
// the original is, so MinAdded is what makes the result hard to derive from
// it. Above the lowest intensity Improve first swaps case and leet-speak forms
// at random positions, as Rotate does. Output differs between calls. A password
// already at the target is returned unchanged only when cfg.MinAdded is 0. If
// the target is still out of reach after ImproveMaxAdded characters, the result
// is returned together with ErrTargetUnreached.
func Improve(password string, cfg ImproveConfig) (ImproveResult, error) {
	if err := cfg.Validate(); err != nil {
		return ImproveResult{}, err
	}
	if len(password) == 0 {
		return ImproveResult{}, fmt.Errorf(MsgErrBaseEmpty, ErrInvalidConstraint)
	}
	if !utf8.ValidString(password) {
		return ImproveResult{}, fmt.Errorf(MsgErrInvalidUTF8, ErrInvalidConstraint)
	}

	before := Score(password)
	result := ImproveResult{
		Password:    password,
		ScoreBefore: before.Score,
		ScoreAfter:  before.Score,
		Label:       before.Label,
	}
	// The score cannot tell a guessable password from a strong one, so it only
	// excuses a password from changes when no random characters were asked for.
	if before.Score >= cfg.MinScore && cfg.MinAdded == 0 {
		return result, nil
	}

	runes := []rune(password)

	if cfg.Intensity > MinRotateIntensity {
		if mutations := findMutations(runes); len(mutations) > 0 {
			mutated, err := randomVariant(runes, mutations, changesForIntensity(cfg.Intensity, len(mutations)))
			if err != nil {
				return ImproveResult{}, err
			}
			runes = mutated
		}
	}

	runes, err := addMissingClasses(runes)
	if err != nil {
		return ImproveResult{}, err
	}

	after := Score(string(runes))
	added := 0
	for added < cfg.MinAdded || (after.Score < cfg.MinScore && added < ImproveMaxAdded) {
		if runes, err = appendRandom(runes, improveGrowPool); err != nil {
			return ImproveResult{}, err
		}
		added++
		after = Score(string(runes))
	}

	result.Password = string(runes)
	result.RandomAdded = added
	result.ScoreAfter = after.Score
	result.Label = after.Label
	result.Changed = result.Password != password
	if after.Score < cfg.MinScore {
		return result, fmt.Errorf(MsgErrTargetUnreached, ErrTargetUnreached, after.Score, cfg.MinScore)
	}
	return result, nil
}

// addMissingClasses makes sure the password has an uppercase letter, a
// lowercase letter, a digit and a symbol, as classify counts them. A missing
// letter case is fixed by flipping one randomly chosen letter when two or more
// can change case, and by appending a letter otherwise. A missing digit or
// symbol is appended.
func addMissingClasses(runes []rune) ([]rune, error) {
	have := classify(string(runes))

	// A flip is used only when a second letter of the other case stays behind;
	// flipping the only one would trade one missing class for another.
	fixCase := func(missing bool, convert func(rune) rune, pool string) error {
		if !missing {
			return nil
		}
		if countChanged(runes, convert) >= 2 {
			return flipRandom(runes, convert)
		}
		var err error
		runes, err = appendRandom(runes, pool)
		return err
	}
	if err := fixCase(!have.upper, unicode.ToUpper, uppercaseChars); err != nil {
		return nil, err
	}
	if err := fixCase(!have.lower, unicode.ToLower, lowercaseChars); err != nil {
		return nil, err
	}

	var err error
	if !have.digit {
		if runes, err = appendRandom(runes, digitChars); err != nil {
			return nil, err
		}
	}
	if !have.symbol {
		if runes, err = appendRandom(runes, symbolChars); err != nil {
			return nil, err
		}
	}
	return runes, nil
}

// countChanged returns how many runes convert would change.
func countChanged(runes []rune, convert func(rune) rune) int {
	n := 0
	for _, r := range runes {
		if convert(r) != r {
			n++
		}
	}
	return n
}

// flipRandom applies convert to one randomly chosen rune among those it
// changes. Letters with no case pair (ß, CJK) are never chosen.
func flipRandom(runes []rune, convert func(rune) rune) error {
	var eligible []int
	for i, r := range runes {
		if convert(r) != r {
			eligible = append(eligible, i)
		}
	}
	if len(eligible) == 0 {
		return nil
	}
	pick, err := cryptoRandInt(len(eligible))
	if err != nil {
		return fmt.Errorf(MsgErrRandFailWrapped, ErrRandFailure, err)
	}
	runes[eligible[pick]] = convert(runes[eligible[pick]])
	return nil
}

// appendRandom appends one random character from pool.
func appendRandom(runes []rune, pool string) ([]rune, error) {
	idx, err := cryptoRandInt(len(pool))
	if err != nil {
		return nil, fmt.Errorf(MsgErrRandFailWrapped, ErrRandFailure, err)
	}
	return append(runes, rune(pool[idx])), nil
}
