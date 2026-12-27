package coupling

import (
	"reflect"
	"slices"
	"testing"
)

func TestAWriteCountsEachCommitThatChangedTheVariableOrATypeThatItGoesThroughOnce(t *testing.T) {
	source, target, far := packageIn(app, "a"), packageIn(app, "m"), packageIn(app, "b")
	item, order, shape := WrittenType{Package: target, Name: "Item"}, WrittenType{Package: target, Name: "Order"}, WrittenType{Package: far, Name: "Shape"}
	changes := map[Package][]UseChange{
		target: {{Commit: 1, Altered: []string{"Limit"}}, {Commit: 2, Altered: []string{"Item"}}, {Commit: 3, Altered: []string{"Other"}, Doubtful: []string{"Item"}, Unparsed: true}, {Commit: 6, Unparsed: true}},
		far:    {{Commit: 1, Altered: []string{"Shape"}}, {Commit: 2, Altered: []string{"Any"}}, {Commit: 3, Altered: []string{"Shape"}}, {Commit: 4, Doubtful: []string{"Shape"}}, {Commit: 5, Doubtful: []string{"Shape"}, Unparsed: true}},
	}
	project := NewProject(app)
	project.AddReference(source, target, Reference{Kind: VariableWrite, Name: "Limit"})
	project.AddWrittenTypes(source, target, shape, order)
	project.AddWrittenTypes(source, target, item, shape)
	for pkg, made := range changes {
		project.Describe(pkg, Traits{Volatility: VolatilityEvidence{HistoryRead: true}, Used: UseEvidence{Read: true, Changes: made}})
	}
	c := project.Couplings()[0]

	want := Writes{
		Target: target, Variables: []string{"Limit"}, Types: []WrittenType{item, order, shape},
		Altered: 3, MayAlter: 2, MayAlterUnparsed: 1, AlteredVariable: true, AlteredTypes: []WrittenType{item, shape},
	}
	for range 20 { // in whatever order the packages come
		if got := project.Writes(c); !reflect.DeepEqual(got, want) {
			t.Fatalf("the writes are\n%+v, want\n%+v", got, want)
		}
	}
	if evidence := project.Evidence(c); evidence.Variables.Commits != 5 || evidence.Types != nil {
		t.Errorf("the evidence is %+v, want 5 commits of the variables and no other package", evidence)
	}
}

func TestAPackageWhoseCommitsDoNotTellOfItsTypesGivesAWriteItsOwnVolatility(t *testing.T) {
	source, target, far := packageIn(app, "a"), packageIn(app, "b"), packageIn(app, "c")
	quiet := VolatilityEvidence{HistoryRead: true, Commits: 1}
	altered := []UseChange{{Commit: 1, Altered: []string{"Shape"}}}
	for name, test := range map[string]struct {
		far  Traits
		want Volatility
	}{
		"declared volatile":         {Traits{Volatility: VolatilityEvidence{Subdomain: Core, HistoryRead: true}, Used: UseEvidence{Read: true, Changes: altered}}, HighVolatility},
		"declared stable":           {Traits{Volatility: VolatilityEvidence{Override: LowVolatility, HistoryRead: true}, Used: UseEvidence{Read: true, Changes: slices.Repeat(altered, 30)}}, LowVolatility},
		"whose commits nobody saw":  {Traits{Volatility: quiet}, UnknownVolatility},
		"of which nothing is known": {Traits{}, UnknownVolatility},
	} {
		project := NewProject(app)
		project.AddReference(source, target, Reference{Kind: VariableWrite, Name: "Limit"})
		project.AddWrittenTypes(source, target, WrittenType{Package: far, Name: "Shape"}, WrittenType{Package: far, Name: "Zone"})
		project.Describe(source, Traits{Volatility: quiet})
		project.Describe(target, Traits{Volatility: quiet, Used: UseEvidence{Read: true}})
		project.Describe(far, test.far)
		c := project.Couplings()[0]

		if c.Volatility != test.want {
			t.Errorf("a write through a type of a package %s has the volatility %s, want %s", name, c.Volatility, test.want)
		}
		if got := project.Evidence(c).Types; len(got) != 1 || got[0].Name != "Shape" {
			t.Errorf("the evidence of a package %s is %+v, want one, for the type Shape", name, got)
		}
		if got := project.Writes(c); len(got.Types) != 0 || got.Altered != 0 {
			t.Errorf("of a package %s the writes count %+v, want nothing", name, got)
		}
	}
}

func TestWhatIsDeclaredOfAPackageStandsForTheCommitsOfThatPackageOnly(t *testing.T) {
	source, target, far := packageIn(app, "a"), packageIn(app, "b"), packageIn(app, "c")
	declared := func(as Volatility) VolatilityEvidence {
		return VolatilityEvidence{Override: as, HistoryRead: true, Commits: 1}
	}
	changes := func(name string, count int) UseEvidence {
		return UseEvidence{Read: true, Changes: slices.Repeat([]UseChange{{Altered: []string{name}}}, count)}
	}
	for name, test := range map[string]struct {
		ofTarget, ofFar VolatilityEvidence
		changesOfFar    int
		want            Volatility
	}{
		"a stable target, and commits that changed the type":          {declared(LowVolatility), VolatilityEvidence{HistoryRead: true, Commits: 30}, 30, HighVolatility},
		"a stable target, and no commit that changed the type":        {declared(LowVolatility), VolatilityEvidence{HistoryRead: true, Commits: 30}, 0, LowVolatility},
		"a volatile target, and no commit that changed the type":      {declared(HighVolatility), VolatilityEvidence{HistoryRead: true, Commits: 30}, 0, HighVolatility},
		"a stable target and a volatile package of the type":          {declared(LowVolatility), declared(HighVolatility), 0, HighVolatility},
		"a stable target and a stable package of a type that changed": {declared(LowVolatility), declared(LowVolatility), 30, LowVolatility},
	} {
		project := NewProject(app)
		project.AddReference(source, target, Reference{Kind: VariableWrite, Name: "Limit"})
		project.AddWrittenTypes(source, target, WrittenType{Package: far, Name: "Shape"})
		project.Describe(source, Traits{Volatility: VolatilityEvidence{HistoryRead: true, Commits: 1}})
		project.Describe(target, Traits{Volatility: test.ofTarget, Used: changes("Limit", 30)})
		project.Describe(far, Traits{Volatility: test.ofFar, Used: changes("Shape", test.changesOfFar)})

		if got := project.Couplings()[0].Volatility; got != test.want {
			t.Errorf("a write with %s has the volatility %s, want %s", name, got, test.want)
		}
	}
}

func TestWhatWasNotFoundOnTheWayOfAWriteLowersNothingAndItsCommitsMayRaise(t *testing.T) {
	source, target, far := packageIn(app, "a"), packageIn(app, "b"), packageIn(app, "c")
	quiet, busy := VolatilityEvidence{HistoryRead: true, Commits: 1}, VolatilityEvidence{HistoryRead: true, Commits: 30}
	stable := VolatilityEvidence{Override: LowVolatility, HistoryRead: true, Commits: 30}
	for name, test := range map[string]struct {
		ofSource, ofTarget, ofFar VolatilityEvidence
		changes                   int // of the type
		isFound                   bool
		want                      Volatility
	}{
		"a type that was found, in a busy target":                        {quiet, busy, quiet, 0, true, LowVolatility},
		"one that was not, in a busy target":                             {quiet, busy, quiet, 0, false, HighVolatility},
		"one that was not, by a busy source":                             {busy, quiet, quiet, 0, false, HighVolatility},
		"one that was not, between quiet packages":                       {quiet, quiet, quiet, 0, false, LowVolatility},
		"one that was not and that changed, between quiet packages":      {quiet, quiet, busy, 30, false, HighVolatility},
		"one that was not, of a stable package, in a busy target":        {quiet, busy, stable, 30, false, HighVolatility},
		"one that was not, of a stable package, in a stable target":      {quiet, stable, stable, 30, false, LowVolatility},
		"one that was not, by a busy source that writes a stable target": {busy, stable, quiet, 0, false, HighVolatility},
	} {
		project := NewProject(app)
		project.AddReference(source, target, Reference{Kind: VariableWrite, Name: "Limit"})
		project.AddWrittenTypes(source, target, WrittenType{Package: far, Name: "Shape"})
		project.Describe(source, Traits{Volatility: test.ofSource})
		project.Describe(target, Traits{Volatility: test.ofTarget, Used: UseEvidence{Read: true}})
		ofFar := Traits{Volatility: test.ofFar, Used: UseEvidence{Read: true, Changes: slices.Repeat([]UseChange{{Altered: []string{"Shape"}}}, test.changes)}}
		if !test.isFound {
			ofFar.Unfound.Names = []string{"Shape"}
		}
		project.Describe(far, ofFar)

		if got := project.Couplings()[0].Volatility; got != test.want {
			t.Errorf("a write through %s has the volatility %s, want %s", name, got, test.want)
		}
	}
}
