package coupling

import "math"

// Score is the balance of the coupling, from 0 to 1, the best: strength and distance make up for each other, and a
// stable target makes up for both.
func (c Coupling) Score() float64 {
	return max(math.Abs(c.Strength.Value()-c.Distance.Value()), 1-c.Volatility.Value())
}
