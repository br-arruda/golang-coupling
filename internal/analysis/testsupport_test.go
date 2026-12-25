package analysis_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
)

// kitOfShop is a package that sets up tests, which those of web use.
const kitOfShop = "package kit\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/store\"\n)\n\nfunc Open(testing.TB) *store.Store { return store.Open() }\n"

func shopWithTestSupport() map[string]string {
	return map[string]string{
		"go.mod":            goModOfShop,
		"store/store.go":    storeOfShop,
		"web/web.go":        webOfShop + "func Serve(s *store.Store) { s.Close() }\n",
		"web/web_test.go":   "package web\n\nimport _ \"example.com/shop/kit\"\n\n" + aTest,
		"kit/kit.go":        kitOfShop,
		"kit/own/own.go":    "package own\n\nimport \"testing\"\n\nvar T testing.TB\n",
		"kit/own/o_test.go": "package own\n\n" + aTest,
	}
}

// Test support that changed is told as such, and makes candidates of the packages whose tests import it. A package that is test
// support on one side alone is compared on none, and is one whose code changed.
func TestTheReviewOfAChangeOfTestSupport(t *testing.T) {
	t.Parallel()
	const product = "package kit\n\nfunc New() {}\n"
	for name, test := range map[string]struct {
		before, after                map[string]string
		notCompared, tests, packages string
		changed                      []string
	}{
		"that is as it was": {
			after:       map[string]string{"kit/kit.go": kitOfShop + "\nfunc New() {}\n"},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\n",
		},
		"with tests of its own": {
			after:       map[string]string{"kit/own/own.go": "package own\n\nimport \"testing\"\n\nvar New testing.TB\n"},
			notCompared: "test-support: kit/own/own.go\n", tests: "kit/own example.com/shop/kit/own from .: changed\n",
		},
		"that is gone": {
			after:       map[string]string{"kit/kit.go": ""},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\n",
		},
		"that is of the product now": {
			after:       map[string]string{"kit/kit.go": product},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\nwithout kit example.com/shop/kit\n", changed: []string{"kit"},
		},
		"that was of the product": {
			before:      map[string]string{"kit/kit.go": product},
			after:       map[string]string{"kit/kit.go": kitOfShop},
			notCompared: "test-support: kit/kit.go\n", tests: "web example.com/shop/web from .: imports kit\n", changed: []string{"kit"},
		},
		"by a name that it uses alone": {
			after:    map[string]string{"store/store.go": "package store\n\ntype Store struct{ name string }\n\nfunc Open(string) *Store { return nil }\n\nfunc (*Store) Close() {}\n\nfunc clean() {}\n"},
			tests:    "without store example.com/shop/store\n",
			packages: "store", changed: []string{"store"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := shopWithTestSupport()
			maps.Copy(files, test.before)

			got, _ := usesAfter(t, files, test.after)

			if told := notComparedIn(got); told != test.notCompared {
				t.Errorf("not compared are\n%s\nwant\n%s", told, test.notCompared)
			}
			wantTests(t, got, test.tests)
			if !slices.Equal(got.Changed, test.changed) {
				t.Errorf("the code changed in %q, want %q", got.Changed, test.changed)
			}
			packages := ""
			for _, each := range got.Packages {
				packages += each.Directory
				for _, declaration := range each.Declarations {
					if declaration.Uses != nil && len(declaration.Uses.Found) != 0 {
						t.Errorf("%s is used by %+v, want by nobody that is told", declaration.Name, declaration.Uses.Found)
					}
				}
			}
			if packages != test.packages {
				t.Errorf("the packages are %q, want %q", packages, test.packages)
			}
		})
	}
}

// The packages that test support depends on count for no issue of it, nor it for one of a package that others depend on. One file
// with no import of testing makes it code of the product, with every issue that it then has.
func TestTestSupportMakesNoIssueOfItsOwnNorOfWhatItUses(t *testing.T) {
	t.Parallel()
	one := uint(1)
	files := shopWithTestSupport()
	files["kit/more.go"] = "package kit\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/web\"\n)\n\nfunc Serve(testing.TB) { web.Serve(nil) }\n"
	issues := func() []string {
		got := run(t, analysis.Options{Path: directoryOf(t, files), WithoutHistory: true, MaxDependencies: &one, MaxDependents: &one, AllIssues: true})
		var all []string
		for _, each := range got.Report.Issues {
			all = append(all, string(each.Kind)+" "+each.Source)
		}
		return all
	}

	if got := issues(); len(got) != 0 {
		t.Errorf("the issues are %q, want none", got)
	}
	files["kit/product.go"] = "package kit\n"
	if got, want := issues(), []string{"High Afferent Coupling 2 dependents", "High Efferent Coupling example.com/shop/kit"}; !slices.Equal(got, want) {
		t.Errorf("the issues of a package of the product are %q, want %q", got, want)
	}
}
