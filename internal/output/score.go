package output

import (
	"fmt"
	"math"
	"strings"
)

// scoreText is a score with two decimals, as every text shows it. Only a score that is at an end of the scale is shown as
// that end: 0.998 is not the best, and 0.004 is not the worst.
func scoreText(score float64) string { return scoreWith(score, 2) }

// scoreWith is scoreText with this many decimals.
func scoreWith(score float64, decimals int) string {
	return fmt.Sprintf("%.*f", decimals, offTheEnds(score, decimals))
}

// offTheEnds keeps a score that is between 0 and 1 from being rounded to either with this many decimals.
func offTheEnds(score float64, decimals int) float64 {
	if least := math.Pow10(-decimals); 0 < score && score < 1 {
		return min(max(score, least), 1-least)
	}
	return score
}

// The score and the grade measure two things, and a project with every coupling balanced can have a low grade for the size of its
// packages. Each says what it is of where a person reads the two together.
const (
	gradeOf    = " (from the issues)"
	scoreName  = "Balance Score (mean of the couplings)"
	scoreDelta = "Balance Score delta (mean of the couplings)"
)

// balanceScore is the mean of the scores of the couplings. It is not the grade, which rests on the issues.
func (s Summary) balanceScore() string { return scoreText(s.Report.Score) + "/1.00" }

// deltaText is the difference of two scores with its sign and this many decimals, or as many as it takes to show a digit
// that is not zero, for what one change does is often small. No difference has no sign.
func deltaText(delta float64, decimals int) string {
	if delta == 0 {
		return fmt.Sprintf("%.*f", decimals, delta)
	}
	for {
		text := fmt.Sprintf("%+.*f", decimals, delta)
		if strings.ContainsAny(text, "123456789") {
			return text
		}
		decimals++
	}
}

// apart gives two scores that are not the same, with two decimals or as many as it takes to tell one from the other.
func apart(first, second float64) (string, string) {
	one, other, _ := apartFrom(2, first, second)
	return one, other
}

// apartFrom does as apart from that many decimals, and tells how many it took.
func apartFrom(decimals int, first, second float64) (one, other string, took int) {
	for {
		one, other = scoreWith(first, decimals), scoreWith(second, decimals)
		if one != other {
			return one, other, decimals
		}
		decimals++
	}
}
