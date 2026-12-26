package balance

import "github.com/br-arruda/golang-coupling/internal/coupling"

// Attention is how much care a change of a package asks for. It is a heuristic, and not the probability of a failure.
type Attention struct {
	// Score goes from 0 to 100.
	Score int
	Level AttentionLevel
}

// AttentionLevel is what a score of attention amounts to. Its text is the name a person reads.
type AttentionLevel string

// The levels, each from its score up.
const (
	LowAttention    AttentionLevel = "LOW"
	MediumAttention AttentionLevel = "MEDIUM"
	HighAttention   AttentionLevel = "HIGH"
)

// AttentionTo weighs what a change of the package reaches, a direct dependent as two packages reached through others, and
// how much what they use of it is expected to change, which is all that reaches them. Where nobody looked at that, it is how
// much the package is. A volatility that is not known weighs as High. When the search was cut, the
// score may be higher than this.
func AttentionTo(project *coupling.Project, changed coupling.Package, reach coupling.Reach) Attention {
	direct := len(reach.At(1))
	through := len(reach.Paths) - direct
	traits, _ := project.Traits(changed)
	score := min(100, 10*direct+5*through+int(20*traits.VolatilityForDependents().Volatility().Value()))
	switch {
	case score >= 70:
		return Attention{score, HighAttention}
	case score >= 40:
		return Attention{score, MediumAttention}
	default:
		return Attention{score, LowAttention}
	}
}
