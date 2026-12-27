package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

const (
	stateOfTwin  = "package state\n\nvar V int\n"
	helperOfTwin = "package helper\n\nimport \"ex.com/m/deep/x/state\"\n\nfunc Set() { state.V = 1 }\n"
)

// twins are two modules of one path in one repository, as a copy of a module and the module are. Both have a package state, and only the
// one in the directory a is of the core and has a package that writes its variable.
func twins(more map[string]string) map[string]string {
	files := map[string]string{
		".coupling.toml": "[subdomains]\ncore = ['a/deep/x/state']\nsupporting = ['z/**', 'a/zz/**', 'c/**']\n",
		"a/go.mod":       "module ex.com/m\n", "a/deep/x/state/state.go": stateOfTwin, "a/zz/yy/helper/helper.go": helperOfTwin,
		"z/go.mod": "module ex.com/m\n", "z/deep/x/state/state.go": stateOfTwin,
	}
	maps.Copy(files, more)
	return files
}

// Each of the two is itself in every output: what ties the package of the first module to another one is told of it, and never of the one
// in z, whichever was read last.
func TestEachPackageThatSharesItsPathIsItselfInEveryOutput(t *testing.T) {
	t.Parallel()
	root := projectOf(t, twins(nil))
	const helper, state, other = "./a/zz/yy/helper", "./a/deep/x/state", "./z/deep/x/state"
	for name, test := range map[string]struct {
		args  []string
		has   []string
		lacks []string
	}{
		"the report":         {nil, []string{"🟠 D", helper + "` → `" + state}, []string{helper + "` → `" + other}},
		"the summary":        {[]string{"--summary"}, []string{"Grade: D", "Cascading Change Risk: " + helper + " → " + state}, []string{"→ " + other}},
		"for an agent":       {[]string{"--ai"}, []string{helper + " → " + state}, []string{"→ " + other}},
		"the impact":         {[]string{"--impact", state}, []string{"← " + helper + " (Functional)"}, nil},
		"the impact of both": {[]string{"--impact", other}, []string{"Total affected: 0 packages"}, []string{helper}},
		"the trace":          {[]string{"--trace", "V"}, []string{state + " (variable) - a/deep/x/state/state.go:3", other + " (variable) - z/deep/x/state/state.go:3", helper + "\n"}, nil},
		"the ranking":        {[]string{"--hotspots"}, []string{state}, []string{other}},
		"the document": {[]string{"--json"}, []string{
			`"source": "ex.com/m(a)/zz/yy/helper"`, `"target": "ex.com/m(a)/deep/x/state"`,
			"\"import_path\": \"ex.com/m(a)/deep/x/state\",\n      \"directory\": \"a/deep/x/state\"", "\"import_path\": \"ex.com/m(z)/deep/x/state\",\n      \"directory\": \"z/deep/x/state\"",
		}, []string{`"target": "ex.com/m(z)/deep/x/state"`}},
		"the document of an impact":  {[]string{"--impact", state, "--json"}, []string{`"directory": "a/zz/yy/helper"`}, []string{"z/deep"}},
		"the context of the package": {[]string{"--agent", "--focus", state}, []string{`"directory": "a/zz/yy/helper"`}, []string{"z/deep"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := succeed(t, append(test.args, root)...)
			for _, text := range test.has {
				if !strings.Contains(got, text) {
					t.Errorf("%q is not there:\n%s", text, got)
				}
			}
			for _, text := range test.lacks {
				if strings.Contains(got, text) {
					t.Errorf("%q is there:\n%s", text, got)
				}
			}
		})
	}
	t.Run("the panel", func(t *testing.T) {
		wantCouplingsOfPanel(t, panelDocument(t, root), "a/zz/yy/helper -> a/deep/x/state")
	})
}

// wantCouplingsOfPanel wants the document of the panel to have these couplings of the project and no other, by directory.
func wantCouplingsOfPanel(t *testing.T, document string, want ...string) {
	t.Helper()
	fields := fieldsOf(t, document)
	places := ofEach(fields["packages"], "path")
	var got []string
	for _, each := range fields["couplings"].([]any) {
		of := each.(map[string]any)
		if target, isOfProject := of["target"].(float64); isOfProject {
			got = append(got, places[int(of["source"].(float64))].(string)+" -> "+places[int(target)].(string))
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the panel has the couplings %q, want %q", got, want)
	}
}

func TestAnImportThatMayBeOfTwoPackagesHasTheWorstOfTheTwo(t *testing.T) {
	t.Parallel()
	files := map[string]string{"c/go.mod": "module ex.com/c\n", "c/zz/yy/use/use.go": strings.ReplaceAll(helperOfTwin, "package helper", "package use")}
	root := projectOf(t, twins(files))
	const note, use = "2 modules (./a and ./z) share their module path with another one", "./c/zz/yy/use"

	got := succeed(t, "--summary", root)

	wantSaidOnce(t, got, "Grade: D", "Cascading Change Risk: "+use+" → ./a/deep/x/state", note)

	// The go.mod of the one that imports says that it is the other one, which is not of the core.
	files["c/go.mod"] += "\nrequire ex.com/m v0.0.0\n\nreplace ex.com/m => ../z\n"
	got = succeed(t, "--summary", projectOf(t, twins(files)))
	if strings.Contains(got, use+" →") || strings.Contains(got, note) {
		t.Errorf("the import is told as one that may be of the core:\n%s", got)
	}
}

// Of two modules with one path, only a go.work above the analyzed directory says which one the build takes, and the one that it says may be
// the one that lacks the package, as where a tool writes it: the two projects have the same files here, so both get what is known of them.
func TestAnImportOfWhichOnlyOneOfTwoModulesHasThePackageIsNoBetterThanUnknown(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.work":      "go 1.27\n\nuse (\n\t./p/lib\n\t./p/app\n)\n",
		"p/lib/go.mod": "module ex.com/lib\n", "p/lib/other/o.go": "package other\n",
		"p/app/go.mod":  "module ex.com/app\n",
		"p/twin/go.mod": "module ex.com/lib\n", "p/twin/deep/x/x.go": "package x\n\nfunc Do() {}\n",
		"p/.coupling.toml": "[subdomains]\nsupporting = ['**']\n",
	}
	for each := range 11 { // with fewer couplings no project has an A
		name := fmt.Sprintf("a%d", each)
		files["p/app/"+name+"/a.go"] = "package " + name + "\n\nimport \"ex.com/lib/deep/x\"\n\nfunc Run() { x.Do() }\n"
	}
	root := repositoryOf(t, files) + "/p"

	got := succeed(t, "--summary", root)

	wantSaidOnce(t, got, "Grade: B", "1 package(s) that an import may be of are not in one of the modules that share their path: too little data",
		"2 modules (./lib and ./twin) share their module path with another one", "Couplings:  11 between packages of the project")
	if strings.Contains(got, "that the code imports was not read") {
		t.Errorf("a package that is there is asked for:\n%s", got)
	}
	for _, module := range []string{"lib", "twin"} {
		of := files["p/app/go.mod"]
		write(t, root+"/app/go.mod", of+"\nrequire ex.com/lib v0.0.0\n\nreplace ex.com/lib => ../"+module+"\n")
		if got := succeed(t, "--summary", root); strings.Contains(got, "share their module path") {
			t.Errorf("a replace does not say that the import is of %s:\n%s", module, got)
		}
	}
}

// The version that a go.mod requires is of a path, which two modules here have: it tells no more than nothing does of the one that is meant, and
// the package that one of them lacks is in this checkout. With one module of the path, it is the published version that has the package.
func TestARequiredVersionDoesNotSayOfWhichOfTwoModulesAnImportIs(t *testing.T) {
	t.Parallel()
	const (
		published = "is not in this checkout, which has another version of its module"
		shared    = "2 modules (./ex and ./lib) share their module path with another one"
		onlyInOne = "1 package(s) that an import may be of are not in one of the modules that share their path: too little data"
	)
	projectWithout := func(lacking, replace string) string {
		files := map[string]string{
			"lib/go.mod": "module ex.com/m\n", "ex/go.mod": "module ex.com/m\n", ".coupling.toml": "[subdomains]\nsupporting = ['**']\n",
			"app/go.mod": "module ex.com/app\n\nrequire ex.com/m v1.2.0\n" + replace,
		}
		for i := range 12 {
			name := fmt.Sprintf("%02d", i)
			for _, module := range []string{"lib", "ex"} {
				files[module+"/p"+name+"/p.go"] = "package p" + name + "\n\nconst K = 1\n"
			}
			files["app/a"+name+"/a.go"] = "package a" + name + "\n\nimport \"ex.com/m/p" + name + "\"\n\nconst U = p" + name + ".K\n"
		}
		delete(files, lacking+"/p00/p.go")
		return projectOf(t, files)
	}
	for lacking, other := range map[string]string{"ex": "lib", "lib": "ex"} {
		got := succeed(t, "--summary", "--no-git", projectWithout(lacking, ""))
		wantSaidOnce(t, got, "Grade: B", onlyInOne, shared, "Couplings:  12 between packages of the project")
		if strings.Contains(got, published) {
			t.Errorf("a package that %s has is told as one that is not here:\n%s", other, got)
		}
		for module, grade := range map[string]string{lacking: "Grade: B", other: "Grade: A"} {
			got := succeed(t, "--summary", "--no-git", projectWithout(lacking, "\nreplace ex.com/m => ../"+module+"\n"))
			if !strings.Contains(got, grade) || strings.Contains(got, published) || strings.Contains(got, shared) {
				t.Errorf("without a package in %s, and with a replace by %s, want %s and nothing undecided in\n%s", lacking, module, grade, got)
			}
		}
	}
	alone := projectWithout("ex", "")
	if err := os.RemoveAll(filepath.Join(alone, "lib")); err != nil {
		t.Fatal(err)
	}
	wantSaidOnce(t, succeed(t, "--summary", "--no-git", alone), "Grade: A", "1 package (ex.com/m/p00) "+published)
}

// Where nothing decides which of two packages an import is of, it is one coupling wherever they are counted: the worse of the two.
func TestAnImportThatMayBeOfTwoPackagesIsOneCouplingInEveryOutput(t *testing.T) {
	t.Parallel()
	root := repositoryOf(t, twins(map[string]string{"c/go.mod": "module ex.com/c\n", "c/zz/yy/use/use.go": strings.ReplaceAll(helperOfTwin, "package helper", "package use")}))
	for flag, want := range map[string][]string{
		"--summary": {"Couplings:  2 between packages of the project", "Functional 100%", "Pain Zone (strong+far+volatile): 2 (100%)"},
		"":          {"| Couplings Between Packages of the Project | 2 |", "| Functional | 2 | 100% |", "Below a score of 1: 2 of 2 couplings"},
		"--history": {"  D      0.000         4          2  "},
	} {
		args := []string{root}
		if flag != "" {
			args = []string{flag, root}
		}
		wantSaidOnce(t, succeed(t, args...), want...)
	}
	for _, flag := range []string{"--json", "--history"} {
		args := []string{"--json", root}
		if flag != "--json" {
			args = []string{flag, "--json", root}
		}
		if got := succeed(t, args...); !strings.Contains(got, `"internal_couplings": 2`) {
			t.Errorf("%s does not count 2 couplings:\n%s", flag, got)
		}
	}
}

// The gate says of such an import what it says when a replace names the worse of the two modules, and no more: one issue and one coupling.
func TestAnImportThatMayBeOfTwoPackagesIsNoWorseThanTheWorstOfThem(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		".coupling.toml": "[subdomains]\ncore = ['a/**', 'z/**']\nsupporting = ['c/**']\n", "c/go.mod": "module ex.com/c\n",
		"c/w/w.go": "package w\n\nimport \"ex.com/m/p00\"\n\nfunc Set() { p00.V = 1 }\n",
	}
	for i := range 25 {
		name := fmt.Sprintf("p%02d", i)
		for _, module := range []string{"a", "z"} {
			files[module+"/go.mod"], files[module+"/"+name+"/x.go"] = "module ex.com/m\n", "package "+name+"\n\nvar V int\n\nconst C = 1\n"
		}
		files["c/"+name+"/x.go"] = "package " + name + "\n\nimport m \"ex.com/m/" + name + "\"\n\nvar X = m.C\n"
	}
	decided := files["c/go.mod"] + "\nrequire ex.com/m v0.0.0\n\nreplace ex.com/m => ../"
	for name, goMod := range map[string]string{"undecided": files["c/go.mod"], "a": decided + "a\n", "z": decided + "z\n"} {
		files["c/go.mod"] = goMod
		root := projectOf(t, files)

		wantSaidOnce(t, succeed(t, "--check", root), "Grade: C  ✅ PASSED", "High issues: 1\n")
		if got := succeed(t, "--hotspots", root); !strings.Contains(got, "./c/w (weight of its issues: 4; ") {
			t.Errorf("%s: the package that writes does not weigh as one High issue:\n%s", name, got)
		}
		var stdout, stderr strings.Builder
		status, listed := run([]string{"--check", "--fail-on", "high", root}, present, &stdout, &stderr), strings.Count(stdout.String(), "Cascading Change Risk: ./c/w → ./")
		if want := map[bool]int{true: 2, false: 1}[name == "undecided"]; status != 1 || listed != want || !strings.Contains(stdout.String(), "- 1 issue at High severity or higher\n") {
			t.Errorf("%s: the gate exits with %d for one issue and lists %d, want %d:\n%s%s", name, status, listed, want, stdout.String(), stderr.String())
		}

	}
}

// A second module with the path of the first one makes nothing of the first new, resolved nor worse, and what the first one gets with it is
// new for the gate.
func TestAModuleThatTakesThePathOfAnotherChangesNothingOfIt(t *testing.T) {
	t.Parallel()
	files := twins(nil)
	first := maps.Clone(files)
	maps.DeleteFunc(first, func(name, _ string) bool { return strings.HasPrefix(name, "z/") })
	for name, sides := range map[string][2]map[string]string{"comes": {first, files}, "goes": {files, first}} {
		t.Run(name, func(t *testing.T) {
			root := repositoryOf(t, sides[0])
			git(t, root, "rm", "--quiet", "-r", ".")
			for name, text := range sides[1] {
				write(t, root+"/"+name, text)
			}

			got := succeed(t, "--check", "--fail-on", "high", "--baseline", "HEAD", root)

			if !strings.Contains(got, "PASSED") {
				t.Errorf("the gate says\n%s", got)
			}
			told := succeed(t, "--baseline", "HEAD", root)
			wantSaidOnce(t, told, "Grade: D -> D", "  New: 0\n", "  Resolved: 0\n")
			if strings.Contains(told, "module path") || strings.Contains(told, "another directory") {
				t.Errorf("a module is told as another one:\n%s", told)
			}

			write(t, root+"/a/zz/yy/more/more.go", strings.ReplaceAll(helperOfTwin, "package helper", "package more"))
			var stdout, stderr strings.Builder
			if status := run([]string{"--check", "--baseline", "HEAD", root}, present, &stdout, &stderr); status != 1 || !strings.Contains(stdout.String(), "./a/zz/yy/more → ./a/deep/x/state") {
				t.Errorf("with a new coupling the gate exited %d with\n%s%s", status, stdout.String(), stderr.String())
			}
		})
	}
}

// An import that had a High issue has another one when a copy of the module that it is of comes, and is still one import at its worst.
func TestACopyOfAModuleMakesNoGateFailByTheImportsThatWereAsBad(t *testing.T) {
	t.Parallel()
	files := twins(map[string]string{
		".coupling.toml": "[subdomains]\ncore = ['a/deep/**', 'z/deep/**']\nsupporting = ['a/zz/**', 'c/**']\n",
		"c/go.mod":       "module ex.com/c\n", "c/zz/yy/use/use.go": strings.ReplaceAll(helperOfTwin, "package helper", "package use"),
	})
	first := maps.Clone(files)
	maps.DeleteFunc(first, func(name, _ string) bool { return strings.HasPrefix(name, "z/") })
	root := repositoryOf(t, first)
	for name, text := range files {
		write(t, root+"/"+name, text)
	}

	got := succeed(t, "--check", "--fail-on", "high", "--baseline", "HEAD", root)

	wantSaidOnce(t, got, "New issues: 1 (", "Status: ✅ PASSED",
		"New or worsened with no failure: 1 of an import that may be of more than one package, and that had an issue High or higher at the baseline.")
}

// repositoryOf is a repository with a commit of these files.
func repositoryOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := projectOf(t, files)
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a start")
	return root
}

// A module that shares its path is the same one when only its directory is another.
func TestAModuleThatSharesItsPathIsFoundInAnotherDirectory(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for name, text := range twins(nil) {
		files[strings.Replace(name, "a/", "b/", 1)] = text
	}
	files[".coupling.toml"] = "[subdomains]\ncore = ['a/deep/x/state', 'b/deep/x/state']\nsupporting = ['z/**', '*/zz/**']\n"
	was := twins(map[string]string{".coupling.toml": files[".coupling.toml"]})
	root := repositoryOf(t, was)
	git(t, root, "mv", "a", "b")

	wantSaidOnce(t, succeed(t, "--baseline", "HEAD", root), "Grade: D -> D", "  New: 0\n", "  Resolved: 0\n", "  Unchanged: 1\n", "2 packages are in other directories than at the baseline")
}

// What its own module lacks on both sides is told by the code alone, and is no other thing when the module gets another one beside it.
func TestWhatAModuleLacksOnBothSidesIsComparedWhenAnotherTakesItsPath(t *testing.T) {
	t.Parallel()
	files := twins(map[string]string{"a/zz/yy/gen/use.go": "package gen\n\nimport \"ex.com/m/made\"\n\nfunc F() { made.X = 1 }\n"})
	first := maps.Clone(files)
	maps.DeleteFunc(first, func(name, _ string) bool { return strings.HasPrefix(name, "z/") })
	root := repositoryOf(t, first)
	for name, text := range files {
		write(t, root+"/"+name, text)
	}

	if got := succeed(t, "--baseline", "HEAD", root); strings.Contains(got, "uses names that were not found there") {
		t.Errorf("what is read on no side is told as what the revision lacks:\n%s", got)
	}
}

// The review of a change knows which of the two a file names: what the first module declares is compared with the types of its own.
func TestAReviewTellsTheUsesOfThePackageThatChangedAndNotOfItsTwin(t *testing.T) {
	t.Parallel()
	const user = "package helper\n\nimport \"ex.com/m/deep/x/state\"\n\nvar Of [state.N]int\n\nfunc Set() { state.V = 1 }\n"
	files := twins(map[string]string{
		"a/deep/x/state/state.go": stateOfTwin + "\nconst N = 1\n", "z/deep/x/state/state.go": stateOfTwin + "\nconst N = 5\n",
		"a/zz/yy/helper/helper.go": user, "z/zz/yy/helper/helper.go": user,
		"a/zz/yy/helper/a_test.go": "package helper\n\nimport _ \"ex.com/m/deep/x/state\"\n", "z/zz/yy/helper/a_test.go": "package helper\n\nimport _ \"ex.com/m/deep/x/state\"\n",
	})
	root := repositoryOf(t, files)
	write(t, root+"/a/deep/x/state/state.go", "package state\n\nvar V string\n\nconst N = 2\n")

	got := succeed(t, "--changed-since", "HEAD", root)

	if strings.Contains(got, "./z/") {
		t.Errorf("the change of a package is told of its twin too:\n%s", got)
	}
	if !strings.Contains(got, "a/zz/yy/helper/helper.go:7") {
		t.Errorf("the use of the variable is not told:\n%s", got)
	}
}
