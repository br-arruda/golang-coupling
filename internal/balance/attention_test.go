package balance

import (
	"fmt"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// reaching makes a project where a package has these direct dependents and, through the first of them, these others.
func reaching(direct, through int, evidence coupling.VolatilityEvidence) (*coupling.Project, coupling.Package) {
	project, changed := usedBy(direct), appPackage("store")
	project.Describe(changed, coupling.Traits{Volatility: evidence})
	for i := range through {
		refer(project, appPackage(fmt.Sprintf("far/%d", i)), project.Dependents(changed)[0])
	}
	return project, changed
}

func TestTheAttentionToAChangeFollowsWhatThePackageExportsWhereThatWasRead(t *testing.T) {
	busy := coupling.VolatilityEvidence{HistoryRead: true, Commits: 426}
	for _, test := range []struct {
		name string
		of   coupling.Traits
		want int
	}{
		{"few commits changed what it exports", coupling.Traits{Volatility: busy, Exports: coupling.ExportEvidence{Read: true, Commits: 4}}, 10},
		{"some did", coupling.Traits{Volatility: busy, Exports: coupling.ExportEvidence{Read: true, Commits: 12}}, 20},
		{"many did", coupling.Traits{Volatility: busy, Exports: coupling.ExportEvidence{Read: true, Commits: 40}}, 30},
		{"nobody looked", coupling.Traits{Volatility: busy}, 30},
		{"few did, of a history that is cut", coupling.Traits{Exports: coupling.ExportEvidence{Read: true, Commits: 4},
			Volatility: coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 426}}, 30},
		{"few did, and the project declared the package", coupling.Traits{Exports: coupling.ExportEvidence{Read: true, Commits: 4},
			Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 426, Subdomain: coupling.Core}}, 30},
	} {
		project, changed := reaching(1, 0, still)
		project.Describe(changed, test.of)

		if got := AttentionTo(project, changed, project.Reach(changed, 0)); got.Score != test.want {
			t.Errorf("when %s, a change with one dependent asks for %d, want %d", test.name, got.Score, test.want)
		}
	}
}

func TestTheAttentionToAChangeGrowsWithWhatItReachesAndWithTheVolatility(t *testing.T) {
	for _, test := range []struct {
		name            string
		direct, through int
		evidence        coupling.VolatilityEvidence
		want            Attention
	}{
		{"nothing, of a stable package", 0, 0, still, Attention{0, LowAttention}},
		{"a direct dependent", 1, 0, still, Attention{10, LowAttention}},
		{"a package through another", 1, 1, still, Attention{15, LowAttention}},
		{"a direct dependent, of a package that changed", 1, 0, changing, Attention{20, LowAttention}},
		{"a direct dependent, of a volatile package", 1, 0, core, Attention{30, LowAttention}},
		{"a direct dependent, of a package of which nothing is known", 1, 0, nothingKnown, Attention{30, LowAttention}},
		{"just below the middle level", 3, 1, still, Attention{35, LowAttention}},
		{"just at the middle level", 4, 0, still, Attention{40, MediumAttention}},
		{"just below the high level", 6, 1, still, Attention{65, MediumAttention}},
		{"just at the high level", 7, 0, still, Attention{70, HighAttention}},
		{"as much as the scale has", 8, 0, core, Attention{100, HighAttention}},
		{"more than the scale has", 12, 9, core, Attention{100, HighAttention}},
	} {
		project, changed := reaching(test.direct, test.through, test.evidence)

		if got := AttentionTo(project, changed, project.Reach(changed, 0)); got != test.want {
			t.Errorf("a change that reaches %s asks for %v, want %v", test.name, got, test.want)
		}
	}
}
