package output

import (
	"fmt"
	"math"
)

// scoreText is a score with two decimals, as every text shows it. Only a score that is at an end of the scale is shown as
// that end: 0.998 is not the best, and 0.004 is not the worst.
func scoreText(score float64) string {
	if 0 < score && score < 1 {
		score = min(max(score, 0.01), 0.99)
	}
	return fmt.Sprintf("%.2f", score)
}

// balanceScore is the mean of the scores of the couplings. It is not the grade, which rests on the issues.
func (s Summary) balanceScore() string { return scoreText(s.Report.Score) + "/1.00" }

// deltaText is the difference of two scores with its sign and three decimals, for what one change does is often small.
func deltaText(delta float64) string {
	if math.Abs(delta) < 0.0005 {
		delta = 0 // or a small loss would show as "-0.000"
	}
	return fmt.Sprintf("%+.3f", delta)
}

// apart gives two scores that are not the same, with two decimals or as many as it takes to tell one from the other.
func apart(first, second float64) (string, string) {
	one, other := scoreText(first), scoreText(second)
	for decimals := 3; one == other; decimals++ {
		one, other = fmt.Sprintf("%.*f", decimals, first), fmt.Sprintf("%.*f", decimals, second)
	}
	return one, other
}
