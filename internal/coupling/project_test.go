package coupling

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

const app, tools = "example.com/app", "example.com/app/tools"

func TestTheDistanceBetweenTwoPackagesOfAModuleIsThatOfTheirDirectories(t *testing.T) {
	project := NewProject(app)
	for _, test := range []struct {
		one, other string
		want       Distance
	}{
		{"internal/store/sql", "internal/store/mem", AdjacentPackage},
		{"internal/store/sql", "internal/store", AdjacentPackage},
		{"internal/store/sql/driver", "internal/store", AdjacentPackage},
		{"cmd/server", "internal/server", AdjacentPackage},
		{"cmd/server", "pkg/server/http", AdjacentPackage},
		{"store/internal/sql", "store/mem", AdjacentPackage},
		{"", "", AdjacentPackage},
		{"internal", "internal", AdjacentPackage},
		{"", "store", DifferentPackage},
		{"", "internal/store/sql", DifferentPackage},
		{"", "internal", DifferentPackage},
		{"internal", "internal/a", DifferentPackage},
		{"cmd", "internal", DifferentPackage},
		{"internal/a", "internal/b", DifferentPackage},
		{"a", "b", DifferentPackage},
		{"cmd/a", "pkg/b", DifferentPackage},
		{"internal/store", "internal/storage", DifferentPackage},
		{"internal/store/sql", "internal/cache/sql", DifferentPackage},
		{"internal/store/sql/driver", "internal/store/mem", DifferentPackage},
	} {
		one, other := packageIn(app, test.one), packageIn(app, test.other)
		if got := project.Distance(one, other); got != test.want {
			t.Errorf("the distance from %q to %q is %s, want %s", test.one, test.other, got, test.want)
		}
		if got := project.Distance(other, one); got != test.want {
			t.Errorf("the distance from %q to %q is %s, want %s", test.other, test.one, got, test.want)
		}
	}
}

func TestTwoPackagesOfDifferentModulesOfAWorkspaceAreDifferentPackages(t *testing.T) {
	workspace := NewProject(app, tools)

	got := workspace.Distance(packageIn(app, "internal/store/sql"), packageIn(tools, "internal/store/sql"))

	if got != DifferentPackage {
		t.Errorf("the distance is %s, want %s", got, DifferentPackage)
	}
}

func TestAPackageOutsideTheProjectIsAtTheDistanceOfAnExternalModule(t *testing.T) {
	project := NewProject(app)
	for _, target := range []Package{
		{ImportPath: "net/http"},
		packageIn("example.com/other", "internal/store/sql"),
		packageIn(tools, "internal/store/sql"),
	} {
		if got := project.Distance(packageIn(app, "internal/store/sql"), target); got != ExternalModule {
			t.Errorf("the distance to %s is %s, want %s", target.ImportPath, got, ExternalModule)
		}
	}
}

func packageIn(module, directory string) Package {
	if directory == "" {
		return Package{ImportPath: module, ModulePath: module}
	}
	return Package{ImportPath: module + "/" + directory, ModulePath: module}
}

func TestAPersonReadsAPackageOfTheProjectAsItsDirectoryFromTheAnalyzedOne(t *testing.T) {
	workspace := NewProject(app, tools)
	workspace.SetRoot(filepath.FromSlash("/src/app"))
	for _, test := range []struct {
		pkg       Package
		directory string
		want      string
	}{
		{packageIn(app, ""), "/src/app", "."},
		{packageIn(app, "internal/store"), "/src/app/internal/store", "./internal/store"},
		{packageIn(tools, ""), "/src/app/build/tools", "./build/tools"},
		{packageIn(tools, "internal/store"), "/src/app/build/tools/internal/store", "./build/tools/internal/store"},
		{packageIn(app, "..odd"), "/src/app/..odd", "./..odd"},

		{packageIn(app, "above"), "/src", "example.com/app/above"},
		{packageIn(app, "beside"), "/src/application", "example.com/app/beside"},
		{packageIn(app, "unknown"), "", "example.com/app/unknown"},
		{packageIn("example.com/other", "store"), "/src/app/store", "example.com/other/store"},
		{Package{ImportPath: "net/http"}, "/src/app/http", "net/http"},
	} {
		workspace.Describe(test.pkg, Traits{Directory: filepath.FromSlash(test.directory)})
		if got := workspace.DisplayName(test.pkg); got != test.want {
			t.Errorf("%s in %q is shown as %q, want %q", test.pkg.ImportPath, test.directory, got, test.want)
		}
	}
	if got, want := workspace.DisplayName(packageIn(app, "cmd")), "example.com/app/cmd"; got != want {
		t.Errorf("a package that was not described is shown as %q, want %q", got, want)
	}
}

func TestAProjectThatWasNotToldItsDirectoryShowsItsPackagesByTheirImportPaths(t *testing.T) {
	project := NewProject(app)
	store, cache := packageIn(app, "store"), packageIn(app, "cache")
	project.Describe(store, Traits{Directory: filepath.FromSlash("/src/app/store")})

	for _, pkg := range []Package{store, cache} {
		if got := project.DisplayName(pkg); got != pkg.ImportPath {
			t.Errorf("%s is shown as %q, want its import path", pkg.ImportPath, got)
		}
	}
}

func TestThePackagesAreListedInOneOrderWhateverTheOrderTheyWereAddedIn(t *testing.T) {
	want := []Package{packageIn(app, ""), packageIn(app, "a"), packageIn(app, "b"), packageIn(tools, "a")}
	for _, order := range [][]int{{0, 1, 2, 3}, {3, 2, 1, 0}, {2, 0, 3, 1, 2}} {
		workspace := NewProject(app, tools)
		for _, i := range order {
			workspace.AddPackage(want[i])
		}

		if got := workspace.Packages(); !slices.Equal(got, want) {
			t.Errorf("added in the order %v, the packages are %v, want %v", order, got, want)
		}
	}
}

func TestAPairOfPackagesIsOneCouplingWithTheStrongestOfItsReferences(t *testing.T) {
	project := NewProject(app)
	server, store, sql := packageIn(app, "server"), packageIn(app, "store"), packageIn(app, "store/sql")
	http := Package{ImportPath: "net/http"}
	call := Reference{Kind: Call, File: "a.go", Line: 1, Name: "Open"}
	read := Reference{Kind: FieldRead, File: "a.go", Line: 3, Name: "Item.ID"}
	write := Reference{Kind: VariableWrite, File: "a.go", Line: 2, Name: "Limit"}

	project.AddReference(server, store, call)
	project.AddReference(server, store, write)
	project.AddReference(server, store, read)
	project.AddReference(store, server, read)
	project.AddReference(store, sql, call)
	project.AddReference(server, http, read)
	project.AddReference(server, server, write)

	want := []Coupling{
		{server, store, Functional, DifferentPackage, UnknownVolatility, []Reference{call, write, read}},
		{server, http, Model, ExternalModule, UnknownVolatility, []Reference{read}},
		{store, server, Model, DifferentPackage, UnknownVolatility, []Reference{read}},
		{store, sql, Contract, AdjacentPackage, UnknownVolatility, []Reference{call}},
	}
	if got := project.Couplings(); !reflect.DeepEqual(got, want) {
		t.Errorf("the couplings are\n%v, want\n%v", got, want)
	}
}

func TestTheCouplingsAndTheirReferencesAreListedInOneOrderWhateverTheOrderTheyWereAddedIn(t *testing.T) {
	a, b, c := packageIn(app, "a"), packageIn(app, "b"), packageIn(app, "c")
	type reference struct {
		source, target Package
		Reference
	}
	want := []reference{
		{a, b, Reference{Call, "a/x.go", 9, "F", ""}},
		{a, b, Reference{Call, "a/x.go", 10, "E", ""}},
		{a, b, Reference{Call, "a/x.go", 10, "F", ""}},
		{a, b, Reference{Call, "a/x.go", 10, "F", "G"}},
		{a, b, Reference{TypeUse, "a/x.go", 10, "A", ""}},
		{a, b, Reference{Call, "a/y.go", 1, "F", ""}},
		{a, c, Reference{Call, "a/x.go", 1, "F", ""}},
		{b, a, Reference{Call, "a/x.go", 1, "F", ""}},
	}
	for first := range want {
		project := NewProject(app)
		for i := range want {
			added := want[(first+len(want)-i)%len(want)]
			project.AddReference(added.source, added.target, added.Reference)
		}

		var got []reference
		for _, coupling := range project.Couplings() {
			for _, each := range coupling.References {
				got = append(got, reference{coupling.Source, coupling.Target, each})
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("added backwards from %d, the references are\n%v, want\n%v", first, got, want)
		}
	}
}

func TestTheNeighboursOfAPackageAreTheOtherPackagesOfTheProjectListedOnce(t *testing.T) {
	project := NewProject(app)
	server, store, cache := packageIn(app, "server"), packageIn(app, "store"), packageIn(app, "cache")
	http := Package{ImportPath: "net/http"}
	project.AddReference(server, server, Reference{Line: 1})
	project.AddReference(server, http, Reference{Line: 2})
	for line := range 10 {
		project.AddReference(server, store, Reference{Line: line})
	}
	project.AddReference(server, cache, Reference{Line: 1})
	project.AddReference(cache, store, Reference{Line: 1})

	for _, test := range []struct {
		pkg                      Package
		dependencies, dependents []Package
	}{
		{server, []Package{cache, store}, nil},
		{cache, []Package{store}, []Package{server}},
		{store, nil, []Package{cache, server}},
		{http, nil, nil},
	} {
		if got := project.Dependencies(test.pkg); !slices.Equal(got, test.dependencies) {
			t.Errorf("%s depends on %v, want %v", test.pkg.ImportPath, got, test.dependencies)
		}
		if got := project.Dependents(test.pkg); !slices.Equal(got, test.dependents) {
			t.Errorf("the packages that depend on %s are %v, want %v", test.pkg.ImportPath, got, test.dependents)
		}
	}
}

func TestWhatTheTestsOfAPackageImportIsKnownAndIsNoCoupling(t *testing.T) {
	project := NewProject(app)
	server, store, cache := packageIn(app, "server"), packageIn(app, "store"), packageIn(app, "cache")
	for _, imported := range []Package{store, server, {ImportPath: "testing"}, cache, store} {
		project.AddTestImport(server, imported)
	}

	if got, want := project.TestImports(server), []Package{cache, store}; !slices.Equal(got, want) {
		t.Errorf("the tests of server import %v, want %v", got, want)
	}
	if got := project.TestImports(store); len(got) != 0 {
		t.Errorf("the tests of store import %v, want nothing", got)
	}
	if couplings, dependencies, dependents := project.Couplings(), project.Dependencies(server), project.Dependents(store); len(couplings)+len(dependencies)+len(dependents) != 0 {
		t.Errorf("an import of a test gives the couplings %v, the dependencies %v and the dependents %v, want none",
			couplings, dependencies, dependents)
	}
}

func TestTheVolatilityOfACouplingIsTheOneOfItsTargetAndWithAWriteOfAVariableTheHigherOfTheTwo(t *testing.T) {
	const low, medium, high, unknown = LowVolatility, MediumVolatility, HighVolatility, UnknownVolatility
	source, target := packageIn(app, "a"), packageIn(app, "b")
	for _, test := range []struct {
		kinds            []Kind
		ofSource, target Volatility
		want             Volatility
	}{
		{[]Kind{Call}, high, low, low},
		{[]Kind{FieldRead}, low, medium, medium},
		{[]Kind{Linkname}, high, medium, medium},
		{[]Kind{Call}, high, unknown, unknown},
		{[]Kind{Call}, unknown, low, low},

		{[]Kind{VariableWrite}, high, low, high},
		{[]Kind{VariableWrite}, low, medium, medium},
		{[]Kind{VariableWrite}, medium, low, medium},
		{[]Kind{VariableWrite}, low, low, low},
		{[]Kind{VariableWrite}, unknown, low, unknown},
		{[]Kind{VariableWrite}, medium, unknown, unknown},
		{[]Kind{VariableWrite}, unknown, high, high},
		{[]Kind{VariableWrite}, high, unknown, high},

		{[]Kind{VariableWrite, Linkname}, high, low, high},
		{[]Kind{Linkname, VariableWrite, Call}, unknown, low, unknown},
		{[]Kind{Linkname, FieldWrite, FieldAddress, VariableRead}, high, low, low},
	} {
		project := NewProject(app)
		describe := func(pkg Package, volatility Volatility) {
			if volatility != unknown {
				project.Describe(pkg, Traits{Volatility: VolatilityEvidence{Override: volatility}})
			}
		}
		describe(target, test.target)
		for _, kind := range test.kinds {
			project.AddReference(source, target, Reference{Kind: kind})
		}
		describe(source, test.ofSource)

		if got := project.Couplings()[0].Volatility; got != test.want {
			t.Errorf("%v from a package with the volatility %s to one with %s makes a coupling with %s, want %s",
				test.kinds, test.ofSource, test.target, got, test.want)
		}
	}
}

// altering is the evidence of so many commits, each of which changed one of these declarations.
func altering(names ...string) UseEvidence {
	evidence := UseEvidence{Read: true}
	for _, name := range names {
		evidence.Changes = append(evidence.Changes, UseChange{Altered: []string{name}})
	}
	return evidence
}

func TestAWriteOfAVariableIsAsVolatileAsTheVariableWhereItsCommitsWereRead(t *testing.T) {
	const low, medium, high, unknown = LowVolatility, MediumVolatility, HighVolatility, UnknownVolatility
	source, target := packageIn(app, "a"), packageIn(app, "b")
	commits := func(count int) VolatilityEvidence { return VolatilityEvidence{HistoryRead: true, Commits: count} }
	cut := VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 40}
	override := func(level Volatility) VolatilityEvidence {
		return VolatilityEvidence{Override: level, HistoryRead: true, Commits: 40}
	}
	limit, rate := Reference{Kind: VariableWrite, Name: "Limit"}, Reference{Kind: VariableWrite, Name: "Rate"}
	twice := Reference{Kind: VariableWrite, Name: "Limit", Line: 9}
	changed := func(count int, name string) UseEvidence { return altering(slices.Repeat([]string{name}, count)...) }
	still := changed(30, "Limits")
	both := changed(5, "Limit")
	both.Changes = append(both.Changes, UseChange{Altered: []string{"Rate"}}, UseChange{Altered: []string{"Limit", "Rate"}})
	mayHave := changed(4, "Limit")
	mayHave.Changes = append(mayHave.Changes, UseChange{Altered: []string{"Limit"}, Unparsed: true}, UseChange{Altered: []string{"Rate"}, Unparsed: true})
	renamed := UseEvidence{Read: true, Changes: slices.Repeat([]UseChange{{Renamed: []string{"Limit"}}}, 6)}
	wide := UseEvidence{Unreadable: true, Wide: 5}
	for name, test := range map[string]struct {
		ofSource, ofTarget VolatilityEvidence
		used               UseEvidence
		references         []Reference
		want               Volatility
	}{
		"that no commit changed, of a target that changes often":     {commits(1), commits(40), still, []Reference{limit}, low},
		"that no commit changed, by a source that changes often":     {commits(40), commits(1), still, []Reference{limit}, low},
		"that 5 commits changed":                                     {commits(40), commits(40), changed(5, "Limit"), []Reference{limit}, low},
		"that 6 commits changed, of a target that few narrow did":    {commits(1), commits(1), changed(6, "Limit"), []Reference{limit}, medium},
		"that 25 commits changed":                                    {commits(1), commits(40), changed(25, "Limit"), []Reference{limit, {Kind: Call}}, medium},
		"that 26 commits changed":                                    {commits(1), commits(1), changed(26, "Limit"), []Reference{limit}, high},
		"and another, which 7 commits changed together":              {commits(1), commits(1), both, []Reference{limit, rate, twice}, medium},
		"which 6 commits of those of another changed":                {commits(1), commits(1), both, []Reference{limit}, medium},
		"and not the other, which 2 commits changed":                 {commits(1), commits(1), both, []Reference{rate}, low},
		"that 5 commits changed and 1 may have":                      {commits(1), commits(1), mayHave, []Reference{limit}, medium},
		"that only got other names":                                  {commits(40), commits(40), renamed, []Reference{limit}, low},
		"by a source of which nothing is known":                      {VolatilityEvidence{}, commits(40), still, []Reference{limit}, low},
		"in a history that is cut":                                   {commits(1), cut, changed(25, "Limit"), []Reference{limit}, unknown},
		"that 26 commits changed, in a history that is cut":          {commits(1), cut, changed(26, "Limit"), []Reference{limit}, high},
		"that no commit changed, of a target declared volatile":      {commits(1), override(high), still, []Reference{limit}, high},
		"that many commits changed, of a target declared stable":     {commits(40), override(low), changed(26, "Limit"), []Reference{limit}, low},
		"that no commit changed, by a source declared volatile":      {override(high), commits(1), still, []Reference{limit}, high},
		"that no commit changed, by a source of a Core subdomain":    {VolatilityEvidence{Subdomain: Core}, commits(1), still, []Reference{limit}, high},
		"that many commits changed, by a source declared stable":     {override(low), commits(1), changed(26, "Limit"), []Reference{limit}, high},
		"of a target that was not looked at":                         {commits(1), commits(40), UseEvidence{}, []Reference{limit}, high},
		"by a source that changes often, of one not looked at":       {commits(40), commits(1), UseEvidence{}, []Reference{limit}, high},
		"of a target whose earlier versions could not be read":       {commits(1), commits(1), wide, []Reference{limit}, medium},
		"by a source that changes often, of one that cannot be read": {commits(40), commits(1), wide, []Reference{limit}, high},
		"that no commit changed, with what is stronger":              {commits(1), commits(40), still, []Reference{limit, {Kind: Linkname}}, high},
		"by a source that changes often, with what is stronger":      {commits(40), commits(1), still, []Reference{limit, {Kind: Linkname}}, high},
		"of a target of which nothing is known":                      {commits(1), VolatilityEvidence{}, UseEvidence{}, []Reference{limit}, unknown},
		"in no write, where the commits are evidence":                {commits(1), commits(40), still, []Reference{{Kind: FieldRead, Name: "Limit"}}, high},
	} {
		project := NewProject(app)
		project.Describe(source, Traits{Volatility: test.ofSource})
		project.Describe(target, Traits{Volatility: test.ofTarget, Used: test.used})
		for _, reference := range test.references {
			project.AddReference(source, target, reference)
		}

		if got := project.Couplings()[0].Volatility; got != test.want {
			t.Errorf("a variable written %s makes a coupling of %s volatility, want %s", name, got, test.want)
		}
	}
}

func TestAnEntrypointIsACommandOrAPackageThatOnlyCommandsReferTo(t *testing.T) {
	project := NewProject(app)
	main, admin := packageIn(app, "cmd/app"), packageIn(app, "cmd/admin")
	wiring, shared, store, alone := packageIn(app, "wiring"), packageIn(app, "shared"), packageIn(app, "store"), packageIn(app, "alone")
	project.Describe(main, Traits{Command: true})
	project.Describe(admin, Traits{Command: true})
	project.Describe(wiring, Traits{})
	for _, tied := range []pair{{main, wiring}, {admin, wiring}, {main, shared}, {wiring, shared}, {wiring, store}} {
		project.AddReference(tied.source, tied.target, Reference{Kind: Call})
	}

	for _, test := range []struct {
		name string
		pkg  Package
		want bool
	}{
		{"a command", main, true},
		{"a package that only commands refer to", wiring, true},
		{"a package that a command and another package refer to", shared, false},
		{"a package that no command refers to", store, false},
		{"a package that nothing refers to", alone, false},
	} {
		if got := project.IsEntrypoint(test.pkg); got != test.want {
			t.Errorf("%s is an entrypoint: %t, want %t", test.name, got, test.want)
		}
	}
}
