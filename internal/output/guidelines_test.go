package output

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheGuidelinesCloseTheReportBeforeWhatWasNotLookedAt(t *testing.T) {
	for _, project := range []*coupling.Project{shop(), coupling.NewProject(module)} {
		expect(t, Report{Summary: Summary{Project: project}}, backquoted(`
## Balance Guidelines

The goal is **balanced coupling**, not zero coupling. Strong is Functional or Intrusive, far is Different, and volatile is High; a volatility that is not known weighs as High.

### Ideal Patterns ✅

| Pattern | Example | Why It Works |
|---|---|---|
| Strong + close | A package and the helpers in its own 'internal/', whose state it sets | Cohesion: what changes together is together |
| Weak + far | A package that uses an interface that a distant package offers | Loose coupling: a change stays on its side of the boundary |

### Patterns to Review

| Pattern | Effect | Review Question |
|---|---|---|
| Strong + far + volatile | Global complexity, the Pain Zone | Can a narrower contract or a closer boundary contain the changes? |
| Weak + close + volatile | Local complexity | Can responsibilities that are not related evolve separately? |
| Strong + far or weak + close, with low or medium volatility | Less pressure to change | What would make the target more volatile? |

## Not Analyzed (blind spots)
`))
	}
}
