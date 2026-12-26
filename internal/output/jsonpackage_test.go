package output

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestAPackageTellsWhatIsKnownOfItAndLeavesOutWhatIsNot(t *testing.T) {
	order, tax, store := in("internal/order"), in("internal/order/tax"), in("internal/store")
	for _, test := range []struct {
		name   string
		traits coupling.Traits
		want   string
	}{
		{"a subdomain and a history that was read",
			coupling.Traits{Functions: 3, Methods: 2, Statements: 40, Volatility: coupling.VolatilityEvidence{Subdomain: coupling.Core, HistoryRead: true}},
			`"subdomain":"Core","volatility":{"level":"High","basis":"Subdomain","history":{"commits":0,"days":0,"is_cut":false}},"functions":3,"methods":2,"types":0,"statements":40`},
		{"a level that the project declared",
			coupling.Traits{Types: 2, Volatility: coupling.VolatilityEvidence{Override: coupling.LowVolatility}},
			`"volatility":{"level":"Low","basis":"Override"},"functions":0,"methods":0,"types":2,"statements":0`},
		{"a history that is cut",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 4, Days: 3}},
			`"volatility":{"level":"Unknown","basis":"History","history":{"commits":4,"days":3,"is_cut":true}},"functions":0,"methods":0,"types":0,"statements":0`},
		{"commits that changed what others use",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 9, Days: 5}, Used: usedAfter(4, 2)},
			`"volatility":{"level":"Medium","basis":"History","history":{"commits":9,"days":5,"wide_commits":2,"commits_changing_what_others_use":4,"is_cut":false}},"functions":0,"methods":0,"types":0,"statements":0`},
		{"no commit that changed what others use",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 9, Days: 5}, Used: usedAfter(0, 0)},
			`"volatility":{"level":"Medium","basis":"History","history":{"commits":9,"days":5,"wide_commits":0,"commits_changing_what_others_use":0,"is_cut":false}},"functions":0,"methods":0,"types":0,"statements":0`},
		{"wide commits of which nobody could read what they changed",
			coupling.Traits{Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 1, Days: 1}, Used: coupling.UseEvidence{Unreadable: true, Wide: 7}},
			`"volatility":{"level":"Low","basis":"History","history":{"commits":1,"days":1,"wide_commits":7,"is_cut":false}},"functions":0,"methods":0,"types":0,"statements":0`},
		{"nothing that says how volatile it is",
			coupling.Traits{}, `"volatility":{"level":"Unknown","basis":"None"},"functions":0,"methods":0,"types":0,"statements":0`},
	} {
		project := analyzed(module)
		project.AddPackage(order)
		test.traits.Directory = directoryOf(order)
		project.Describe(order, test.traits)
		project.Describe(tax, coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: coupling.HighVolatility}})
		project.Describe(store, coupling.Traits{Volatility: coupling.VolatilityEvidence{Override: coupling.HighVolatility}})
		refer(project, order, tax, coupling.Call)            // scores 1
		refer(project, order, store, coupling.VariableWrite) // scores 0
		refer(project, order, store, coupling.Call)          // the same coupling
		refer(project, store, order, coupling.Call)          // of another package
		refer(project, order, coupling.Package{ImportPath: "net/http"}, coupling.Call)

		t.Run(test.name, func(t *testing.T) {
			wantField(t, documentWith(project), "packages", `[{"import_path":"example.com/shop/internal/order","directory":"internal/order",`+
				test.want+`,"couplings_out":2,"couplings_in":1,"balance_score":0.5}]`)
		})
	}
}

func TestAPackageThatWasNotDescribedAndHasNoCouplingHasNoNumberForThem(t *testing.T) {
	project := analyzed(module)
	project.AddPackage(in("internal/order"))
	refer(project, in("internal/order"), coupling.Package{ImportPath: "net/http"}, coupling.Call)

	wantField(t, documentWith(project), "packages", `[{"import_path":"example.com/shop/internal/order",
		"volatility":{"level":"Unknown","basis":"None"},"couplings_out":0,"couplings_in":0}]`)
}

func TestThePackagesAreInTheOrderOfTheirImportPathsAndTheRootIsADot(t *testing.T) {
	project := shop()
	root := coupling.Package{ImportPath: module, ModulePath: module}
	project.AddPackage(root)
	project.Describe(root, coupling.Traits{Directory: directoryOf(root)})

	text, last := field(t, documentWith(project), "packages"), -1
	for _, pkg := range project.Packages() {
		at := strings.Index(text, `{"import_path":"`+pkg.ImportPath+`"`)
		if at <= last {
			t.Errorf("%s is at %d of the document, want it after the one before it, at %d", pkg.ImportPath, at, last)
		}
		last = at
	}
	if start := `[{"import_path":"example.com/shop","directory":".",`; !strings.HasPrefix(text, start) {
		t.Errorf("the packages are\n%s\nwant them to start with\n%s", text, start)
	}
	wantField(t, documentWith(analyzed(module)), "packages", `[]`)
}
