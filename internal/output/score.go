package output

import "fmt"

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
