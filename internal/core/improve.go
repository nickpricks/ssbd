package core

import (
	"fmt"
	"unicode"
)

// improveClassCount is how many character classes addMissingClasses checks,
// and so the most characters it can append.
const improveClassCount = 4

// improveGrowPool is what Improve appends from once every class is present.
const improveGrowPool = lowercaseChars + uppercaseChars + digitChars + symbolChars

// Improve returns a stronger password built from the given one. It adds the
// character classes that are missing, then appends random characters: always
// cfg.MinAdded of them, and more, up to ImproveMaxAdded, until the score
// reaches cfg.MinScore. The score rates length and variety, not how guessable
// the original is, so MinAdded is what makes the result hard to derive from
// it. Above the lowest intensity Improve first swaps case and leet-speak forms
// at random positions, as Rotate does. Output differs between calls. A password already at the target is returned unchanged. If
// the target is out of reach, the best attempt is returned with ErrTargetUnreached.
func Improve(password string, cfg ImproveConfig) (ImproveResult, error) {
	if len(password) == 0 {
		return ImproveResult{}, fmt.Errorf(MsgErrBaseEmpty, ErrInvalidConstraint)
	}

	before := Score(password)
	result := ImproveResult{
		Password:    password,
		ScoreBefore: before.Score,
		ScoreAfter:  before.Score,
		Label:       before.Label,
	}
	if before.Score >= cfg.MinScore {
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
	if after.Score < cfg.MinScore {
		return result, fmt.Errorf(MsgErrTargetUnreached, ErrTargetUnreached, after.Score, cfg.MinScore)
	}
	return result, nil
}

// addMissingClasses makes sure the password has an uppercase letter, a
// lowercase letter, a digit and a symbol. A missing letter case is fixed in
// place where two or more existing letters can change case, and appended
// otherwise. A missing digit or symbol is appended.
func addMissingClasses(runes []rune) ([]rune, error) {
	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, r := range runes {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		case !unicode.IsLetter(r):
			hasSymbol = true
		}
	}

	// A case flip is used only when a second letter of the other case stays
	// behind; flipping the only one would trade one missing class for another.
	var err error
	if !hasUpper {
		if countChanged(runes, unicode.ToUpper) < 2 || !flipFirst(runes, unicode.ToUpper) {
			if runes, err = appendRandom(runes, uppercaseChars); err != nil {
				return nil, err
			}
		}
	}
	if !hasLower {
		if countChanged(runes, unicode.ToLower) < 2 || !flipLast(runes, unicode.ToLower) {
			if runes, err = appendRandom(runes, lowercaseChars); err != nil {
				return nil, err
			}
		}
	}
	if !hasDigit {
		if runes, err = appendRandom(runes, digitChars); err != nil {
			return nil, err
		}
	}
	if !hasSymbol {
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

// flipFirst applies convert to the first rune it changes and reports whether
// it changed one. Letters with no case pair (ß, CJK) are skipped.
func flipFirst(runes []rune, convert func(rune) rune) bool {
	for i, r := range runes {
		if c := convert(r); c != r {
			runes[i] = c
			return true
		}
	}
	return false
}

// flipLast is flipFirst from the end, so that fixing a missing lowercase
// letter does not undo an uppercase first letter.
func flipLast(runes []rune, convert func(rune) rune) bool {
	for i := len(runes) - 1; i >= 0; i-- {
		if c := convert(runes[i]); c != runes[i] {
			runes[i] = c
			return true
		}
	}
	return false
}

// appendRandom appends one random character from pool.
func appendRandom(runes []rune, pool string) ([]rune, error) {
	idx, err := cryptoRandInt(len(pool))
	if err != nil {
		return nil, fmt.Errorf(MsgErrRandFailWrapped, ErrRandFailure, err)
	}
	return append(runes, rune(pool[idx])), nil
}
