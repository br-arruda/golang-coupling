package analysis_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
)

const (
	byItsType     = "(high volatility of example.com/x/dep, which has the type S that the write depends on, Core subdomain; nothing tells every type that the write goes through, so the two packages weigh it)."
	inTwoPlaces   = "; the project puts example.com/x/dep in more than one place (./xa/dep and ./xb/dep), and nothing says which of them this is, so the most volatile of them counts)."
	byThePackages = "(low volatility neutralizes the distance; nothing tells every type that the write goes through, so the two packages weigh it)."
)

// Two modules of the project put another one in different directories, and none has the package there. The directory decides what
// the configuration declares for it. Each project is there many times, as an order that is not kept shows only in some of them.
func TestAPackageThatWasNotReadIsWhereTheModuleThatImportsItPutsItsModule(t *testing.T) {
	t.Parallel()
	const replaces = "\nrequire example.com/x v1.0.0\n\nreplace example.com/x => "
	const variable = "package hub\n\nimport \"example.com/x/dep\"\n\nvar X dep.S\n"
	writer := func(hub string) string {
		return "package w\n\nimport \"" + hub + "\"\n\nfunc F() { hub.X.B = 2 }\n"
	}
	// The types of the two have one name, so there is one package for both.
	twoHubs := map[string]string{"two/hub/hub.go": variable, "two/w/w.go": writer("example.com/two/hub")}
	modules := map[string]string{"xa/go.mod": "module example.com/x\n", "xb/go.mod": "module example.com/x\n"}
	tests := map[string]struct {
		files map[string]string
		core  string // the directory that is so declared, while the others are generic
		is    balance.Severity
		says  string
	}{
		"its own replace":                             {nil, "xa", balance.High, byItsType},
		"not the replace of another":                  {nil, "xb", balance.Low, byThePackages},
		"its own replace, of a module that is there":  {modules, "xa", balance.High, byItsType},
		"not the one of another, which is there also": {modules, "xb", balance.Low, byThePackages},
		"that of its go.work before its own": {map[string]string{"one/go.work": "use .\n\nreplace example.com/x => ../xc\n"},
			"xc", balance.High, byItsType},
		"not that of a go.work that does not use it": {map[string]string{"two/go.work": "use .\n\nreplace example.com/x => ../xc\n"},
			"xa", balance.High, byItsType},
		"that of another when it has none": {map[string]string{"one/go.mod": "module example.com/one\n\nrequire example.com/x v1.0.0\n"},
			"xb", balance.High, byItsType},
		"that of the package with the type on the way, when the one of the variable does not import it": {map[string]string{
			"two/two.go": "package two\n", "three/go.mod": "module example.com/three\n" + replaces + "../xb\n",
			"three/hub/hub.go": "package hub\n\nimport on \"example.com/one/hub\"\n\nvar X on.T\n",
			"one/hub/hub.go":   "package hub\n\nimport \"example.com/x/dep\"\n\ntype T struct{ In dep.S }\n",
			"one/w/w.go":       "package w\n\nimport \"example.com/three/hub\"\n\nfunc F() { hub.X.In.B = 2 }\n",
		}, "xa", balance.High, byItsType},
		"in the two places when two that are written through it do not agree, by the most volatile": {twoHubs, "xa", balance.High, strings.TrimSuffix(byItsType, ").") + inTwoPlaces},
		"in the two places, by the other one":                                                       {twoHubs, "xb", balance.High, strings.TrimSuffix(byItsType, ").") + inTwoPlaces},
		"in the two places, when none is volatile":                                                  {twoHubs, "xc", balance.Low, strings.TrimSuffix(byThePackages, ").") + inTwoPlaces},
	}
	in, core, project := map[string][]string{}, []string{}, map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(tests)) {
		test, times := tests[name], 10
		if test.core == "xa" && strings.HasSuffix(test.says, inTwoPlaces) {
			times = 100
		}
		files := together(map[string]string{
			"one/go.mod": "module example.com/one\n" + replaces + "../xa\n", "one/hub/hub.go": variable, "one/w/w.go": writer("example.com/one/hub"),
			"two/go.mod": "module example.com/two\n" + replaces + "../xb\n", "two/two.go": "package two\n\nimport \"example.com/x/dep\"\n\nvar _ dep.S\n",
		}, test.files)
		for range times {
			directory := fmt.Sprintf("case%03d", len(core)+1)
			in[name], core = append(in[name], directory), append(core, "'"+directory+"/"+test.core+"/**'")
			maps.Copy(project, below(directory, files))
		}
	}
	project[".coupling.toml"] = "[subdomains]\ncore = [" + strings.Join(core, ", ") + "]\ngeneric = ['**']\n"
	got := run(t, analysis.Options{Path: directoryOf(t, project), AllIssues: true, WithoutHistory: true})

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			for _, directory := range in[name] {
				if wantOfWriteIn(t, got, directory, test.is, test.says); t.Failed() {
					return
				}
			}
		})
	}
}

// What is known of only one of the two places lowers nothing. The history of the other tells how much it changes, also in the wide
// commits, as each may have changed the type.
func TestAPackageThatIsInOneOfTwoPlacesIsAsVolatileAsTheMostVolatileOfThem(t *testing.T) {
	t.Parallel()
	files := func(commit int) map[string]string {
		return map[string]string{"xb/dep/dep.go": fmt.Sprintf("package dep\n\ntype S struct{ B int; A [%d]int }\n", commit+2)}
	}
	for name, test := range map[string]struct {
		settings       string
		withoutHistory bool
		is             balance.Severity
		says           string
	}{
		"declared generic, beside one of which nothing is known": {"[subdomains]\ngeneric = ['xa/**', 'one/**']\n", true, balance.High,
			"its volatility is not known, and what is not known is not taken as stable, so the severity is not lowered; nothing tells every type that the write goes through, so the two packages weigh it" + inTwoPlaces},
		"declared generic, beside one that commits change": {"[subdomains]\ngeneric = ['xa/**', 'one/**']\n", false, balance.High,
			"(high volatility of example.com/x/dep, which has the type S that the write depends on, commits in the window of the history: 30; nothing tells every type that the write goes through, so the two packages weigh it" + inTwoPlaces},
		"declared generic, beside one below testdata that commits change": {"[subdomains]\ngeneric = ['xa/**', 'one/**']\n", false, balance.High,
			"(high volatility of example.com/x/dep, which has the type S that the write depends on, commits in the window of the history: 30; nothing tells every type that the write goes through, so the two packages weigh it" + strings.Replace(inTwoPlaces, "./xa/dep and ./xb/dep", "./testdata/xb/dep and ./xa/dep", 1)},
		"declared generic, both of them": {"[subdomains]\ngeneric = ['x*/**', 'one/**']\n", false, balance.Low, strings.TrimSuffix(byThePackages, ").") + inTwoPlaces},
	} {
		t.Run(name, func(t *testing.T) {
			hub := func(module string) map[string]string {
				at := filepath.Base(module)
				return map[string]string{
					at + "/go.mod":     "module " + module + "\n\nrequire example.com/x v1.0.0\n\nreplace example.com/x => ../" + map[string]string{"one": "xa", "two": "xb"}[at] + "\n",
					at + "/hub/hub.go": "package hub\n\nimport \"example.com/x/dep\"\n\nvar X dep.S\n",
					at + "/w/w.go":     "package w\n\nimport \"" + module + "/hub\"\n\nfunc F() { hub.X.B = 2 }\n",
				}
			}
			change := files
			if strings.Contains(name, "testdata") {
				change = func(commit int) map[string]string {
					return map[string]string{"testdata/xb/dep/dep.go": files(commit)["xb/dep/dep.go"]}
				}
			}
			project := together(hub("example.com/one"), hub("example.com/two"))
			project[".coupling.toml"] = test.settings + "[analysis]\nexclude = ['x*/**']\n"
			if strings.Contains(name, "testdata") {
				project["two/go.mod"] = strings.Replace(project["two/go.mod"], "../xb", "../testdata/xb", 1)
			}
			repository := repositoryThatChanged(t, project, change)

			wantOfWrite(t, run(t, analysis.Options{Path: repository, AllIssues: true, WithoutHistory: test.withoutHistory}), test.is, test.says)
		})
	}
}

func TestThePlaceOfAPackageThatIsNotThereIsTheOneOfTheModuleThatImportsIt(t *testing.T) {
	t.Parallel()
	const module = "module example.com/x\n"
	told := func(names string) string {
		if strings.Contains(names, " and ") {
			return "2 packages of the project (" + names + ") that the code imports were not read, "
		}
		return "1 package of the project (" + names + ") that the code imports was not read, "
	}
	for name, test := range map[string]struct {
		one, two string // what each puts in the place of the module, nothing when empty
		xa, xb   string // a file beside the go.mod of each
		work     string
		more     string // what the go.mod of both requires too
		note     string
	}{
		"both in the second":                                    {"xb", "xb", "a.go", "a.go", "", "", told("./xb/dep")},
		"both in the first":                                     {"xa", "xa", "a.go", "a.go", "", "", told("./xa/dep")},
		"each in its own":                                       {"xa", "xb", "a.go", "a.go", "", "", told("./xa/dep and ./xb/dep")},
		"none says it":                                          {"", "", "a.go", "a.go", "", "", told("./xa/dep and ./xb/dep")},
		"in a module with nothing but its name":                 {"xb", "xb", "a.go", "", "", "", told("./xb/dep")},
		"in the only one, with nothing in it":                   {"xa", "xa", "", "none", "", "", told("./xa/dep")},
		"by a go.work":                                          {"xa", "xa", "a.go", "a.go", "use (\n\t./one\n\t./two\n)\n\nreplace example.com/x => ./xb\n", "", told("./xb/dep")},
		"in a module that is not there":                         {"xc", "xc", "a.go", "a.go", "", "", ""},
		"in a module of its own that is no part of the project": {"xa", "xa", "a.go", "a.go", "", "\nrequire example.com/x/dep v1.0.0\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{}
			for at, place := range map[string]string{"one": test.one, "two": test.two} {
				files[at+"/go.mod"], files[at+"/a.go"] = "module example.com/"+at+"\n", "package "+at+"\n\nimport \"example.com/x/dep\"\n\nvar _ dep.S\n"
				if place != "" {
					files[at+"/go.mod"] += "\nrequire example.com/x v1.0.0\n\nreplace example.com/x => ../" + place + "\n" + test.more
				}
			}
			for at, beside := range map[string]string{"xa": test.xa, "xb": test.xb} {
				if beside != "none" {
					files[at+"/go.mod"] = module
				}
				if strings.HasSuffix(beside, ".go") {
					files[at+"/in"+at+"/"+beside] = "package in\n"
				}
			}
			if test.work != "" {
				files["go.work"] = test.work
			}
			got := run(t, analysis.Options{Path: directoryOf(t, files), WithoutHistory: true})

			if note := noteNamed(got.Manifest, "packages-not-read"); !strings.HasPrefix(note, test.note) || (note == "") != (test.note == "") {
				t.Errorf("the note is %q, want one that starts with %q", note, test.note)
			}
		})
	}
}
