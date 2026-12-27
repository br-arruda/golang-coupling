package analysis_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestWhatTheReadingLeftOutIsToldByItsReason(t *testing.T) {
	root := directoryOf(t, map[string]string{
		".coupling.toml": `
[analysis]
exclude = ["one/skipped/**"]
[subdomains]
core = ["one/gone/**", "one/a"]
generic = ["one/mixed", "one/system", "one/skipped", "one/broken"]
[volatility]
low = ["old"]
`,
		"loose.go":                "package loose\n",
		"one/go.mod":              "module example.com/one\n",
		"one/a/a.go":              "package a\n",
		"one/a/a_test.go":         "package a\n",
		"one/broken/broken.go":    "no clause\n",
		"one/mixed/a.go":          "package a\n",
		"one/mixed/b.go":          "package b\n",
		"one/system/x_windows.go": "package system\n",
		"one/system/pro.go":       "//go:build pro && extra\n\npackage system\n",
		"one/system/free.go":      "//go:build free\n\npackage system\n",
		"one/system/more.go":      "//go:build free\n\npackage system\n",
		"one/skipped/skipped.go":  "package skipped\n",
	})

	got := run(t, analysis.Options{Path: root, WithoutHistory: true})

	// A pattern that selects a package that could not be read is no mistake, so it is not told.
	wantFacts(t, got, manifest.Facts{
		NoHistory:      manifest.TurnedOff,
		NotBuilt:       []string{"one/system/x_windows.go"},
		BehindTags:     []string{"one/system/free.go", "one/system/more.go", "one/system/pro.go"},
		Tags:           []string{"extra", "free", "pro"},
		Excluded:       []string{"one/skipped/skipped.go"},
		Unreadable:     []string{"one/broken/broken.go"},
		Mixed:          []string{"one/mixed"},
		OutsideModules: []string{"loose.go"},
		Unmatched:      []string{"subdomains.core: one/gone/**", "volatility.low: old"},
	})
}

// What would be test support is told when a file whose imports nobody knows may be of the product.
func TestAPackageThatMayBeTestSupportIsToldAndCounts(t *testing.T) {
	root := directoryOf(t, map[string]string{
		"go.mod":         "module example.com/shop\n",
		"core/core.go":   "package core\n",
		"tests/tests.go": "package tests\n\nimport \"testing\"\n\nfunc Open(testing.TB) {}\n",
		"use/broken.go":  "packag use\n\nimport \"example.com/shop/tests\"\n",
	})

	got := run(t, analysis.Options{Path: root, WithoutHistory: true})

	wantFacts(t, got, manifest.Facts{NoHistory: manifest.TurnedOff, MayBeTestSupport: []string{"./tests"}, Unreadable: []string{"use/broken.go"},
		OutsideNotRead: true, UnknownVolatility: []string{"./core", "./tests"}})
	if packages := got.Project.Packages(); len(packages) != 2 {
		t.Errorf("the packages are %v, want core and tests", packages)
	}
}

// Test support has no volatility to be told as unknown, and a pattern that selects it selects something.
func TestThePackagesReadAsTestsAreTold(t *testing.T) {
	const support = "\n\nimport \"testing\"\n\nfunc Open(testing.TB) {}\n"
	root := directoryOf(t, map[string]string{
		".coupling.toml": "[subdomains]\ncore = ['core']\ngeneric = ['tests/**']\n",
		"go.mod":         "module example.com/shop\n",
		"core/core.go":   "package core\n",
		"tests/tests.go": "package tests" + support,
		"tests/kit/k.go": "package kit" + support,
	})

	got := run(t, analysis.Options{Path: root, WithoutHistory: true})

	wantFacts(t, got, manifest.Facts{NoHistory: manifest.TurnedOff, TestSupport: []string{"./tests", "./tests/kit"}})
	if packages := got.Project.Packages(); len(packages) != 1 || got.Files != 1 {
		t.Errorf("the packages are %v with %d files, want core with 1", packages, got.Files)
	}
}

func TestWhatTheReadingCouldNotReadIsTold(t *testing.T) {
	root := directoryOf(t, map[string]string{
		".coupling.toml": "[subdomains]\ngeneric = ['**']\n",
		"go.mod":         "module example.com/shop\n",
		"clause/none.go": "no clause\n",
		"cut/cut.go":     "package cut\n\nfunc Half( {\n",
		"wrong/wrong.go": "package wrong\n\nvar Size int = \"large\"\n",
		"e2e/help.go":    "package e2e\n\nfunc Help() int { return port() }\n",
		"e2e/e_test.go":  "package e2e\n\nfunc port() int { return 1 }\n",
		"tools/a.go":     "package main\n\nfunc main() {}\n",
		"tools/b.go":     "package main\n\nfunc main() {}\n",
		"one/one.go":     "package one\n\nimport \"example.com/shop/two\"\n\nconst One = two.Two\n",
		"two/two.go":     "package two\n\nimport \"example.com/shop/three\"\n\nconst Two = three.Three\n",
		"three/three.go": "package three\n\nimport \"example.com/shop/one\"\n\nconst Three = one.One\n",
	})

	wantFacts(t, run(t, analysis.Options{Path: root, WithoutHistory: true}), manifest.Facts{
		NoHistory:    manifest.TurnedOff,
		Unreadable:   []string{"clause/none.go", "cut/cut.go"},
		TypeErrors:   []string{"./wrong"},
		NeedTests:    []string{"./e2e"},
		ManyPrograms: []string{"./tools"},
		ImportCycles: []string{"./one -> ./two -> ./three -> ./one"},
	})
}

func TestThePackagesOutsideTheProjectAreToldAsNotReadOnlyWhenItUsesOne(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		".coupling.toml": "[subdomains]\ngeneric = ['**']\n", "go.mod": "module example.com/shop\n", "a/a.go": "package a\n",
	}
	alone := directoryOf(t, files)
	files["a/a.go"] = "package a\n\nimport \"fmt\"\n\nfunc A() { fmt.Println() }\n"
	uses := directoryOf(t, files)

	wantFacts(t, run(t, analysis.Options{Path: alone, WithoutHistory: true}), manifest.Facts{NoHistory: manifest.TurnedOff})
	wantFacts(t, run(t, analysis.Options{Path: uses, WithoutHistory: true}), manifest.Facts{NoHistory: manifest.TurnedOff, OutsideNotRead: true})
}

func TestTheNamesOfPackagesThatNoImportExplainsAreTold(t *testing.T) {
	const imports = "import (\n\t\"example.org/one\"\n\t\"example.org/two\"\n)\n\n"
	root := directoryOf(t, map[string]string{
		".coupling.toml": "[subdomains]\ngeneric = ['**']\n",
		"go.mod":         "module example.com/shop\n",
		"a/a.go":         "package a\n\n" + imports + "var x, y = foo.T, bar.T\n",
		"b/b.go":         "package b\n\n" + imports + "var x = foo.T\n",
	})

	wantFacts(t, run(t, analysis.Options{Path: root, WithoutHistory: true}), manifest.Facts{
		NoHistory: manifest.TurnedOff, OutsideNotRead: true, Untied: []string{"a/a.go", "b/b.go"}, UntiedNames: 3,
	})
}

func TestTheNamesThatStandAloneAndAreOfNoCertainPackageAreTold(t *testing.T) {
	root := directoryOf(t, map[string]string{
		".coupling.toml": "[subdomains]\ngeneric = ['**']\n",
		"go.mod":         "module example.com/shop\n",
		"a/a.go":         "package a\n\nimport (\n\t. \"example.org/one\"\n\t. \"example.org/two\"\n)\n\nvar x, y = New(), Limit\n",
	})

	wantFacts(t, run(t, analysis.Options{Path: root, WithoutHistory: true}), manifest.Facts{
		NoHistory: manifest.TurnedOff, OutsideNotRead: true, UntiedAlone: []string{"a/a.go"}, UntiedAloneNames: 2,
	})
}

func TestTheNamesThatThePackagesOfTheProjectLackAreTold(t *testing.T) {
	root := directoryOf(t, map[string]string{
		".coupling.toml": "[analysis]\nexclude = ['b/gone.go']\n[subdomains]\ngeneric = ['**']\n",
		"go.mod":         "module example.com/shop\n",
		"a/a.go":         "package a\n\nimport \"example.com/shop/b\"\n\nvar x, y = b.New(), b.Limit\n",
		"b/b.go":         "package b\n",
		"b/gone.go":      "package b\n\nconst Limit = 1\n\nfunc New() int { return 1 }\n",
	})

	wantFacts(t, run(t, analysis.Options{Path: root, WithoutHistory: true}), manifest.Facts{
		NoHistory: manifest.TurnedOff, Excluded: []string{"b/gone.go"}, Missing: []string{"a/a.go"}, MissingNames: 2,
	})
}

func TestADirectoryOrAGoModThatCannotBeReadIsToldAndItsPatternIsNoMistake(t *testing.T) {
	t.Parallel()
	for closed, want := range map[string]manifest.Facts{
		"data/db":        {NoHistory: manifest.TurnedOff, Closed: []string{"data/db"}},
		"data/db/go.mod": {NoHistory: manifest.TurnedOff, NotParsedUnused: []string{"data/db/go.mod"}},
	} {
		t.Run(closed, func(t *testing.T) {
			root := directoryOf(t, map[string]string{
				".coupling.toml": "[subdomains]\ngeneric = ['a']\nsupporting = ['data/db']\n",
				"go.mod":         "module example.com/shop\n",
				"a/a.go":         "package a\n",
				"data/db/go.mod": "module example.com/db\n",
				"data/db/db.go":  "package db\n",
			})
			closeTo(t, filepath.Join(root, filepath.FromSlash(closed)), 0)

			wantFacts(t, run(t, analysis.Options{Path: root, WithoutHistory: true}), want)
		})
	}
}

func TestAPreludeAndAnExclusionThatSelectNothingAreToldWithTheOtherPatterns(t *testing.T) {
	root := directoryOf(t, map[string]string{
		".coupling.toml": `
[subdomains]
generic = ["**", "gone"]
[analysis]
prelude_packages = ["a", "lgo", "mixed", "broken", "system", "skipped"]
exclude = ["skipped/**", "mixed/c.go", "**/*_gne.go", "**/*_test.go"]
`,
		"go.mod":              "module example.com/shop\n",
		"a/a.go":              "package a\n",
		"a/a_test.go":         "package a\n",
		"broken/broken.go":    "no clause\n",
		"mixed/a.go":          "package a\n",
		"mixed/b.go":          "package b\n",
		"mixed/c.go":          "package c\n",
		"system/x_windows.go": "package system\n",
		"skipped/skipped.go":  "package skipped\n",
	})

	got := run(t, analysis.Options{Path: root, WithoutHistory: true})

	// Test files are never read, so a pattern for them has no effect.
	wantFacts(t, got, manifest.Facts{
		NoHistory:  manifest.TurnedOff,
		NotBuilt:   []string{"system/x_windows.go"},
		Excluded:   []string{"mixed/c.go", "skipped/skipped.go"},
		Unreadable: []string{"broken/broken.go"},
		Mixed:      []string{"mixed"},
		Unmatched: []string{
			"analysis.exclude: **/*_gne.go", "analysis.exclude: **/*_test.go", "analysis.prelude_packages: lgo", "subdomains.generic: gone",
		},
	})
}

func TestAnExclusionOfFilesInNoModuleIsToldBecauseTheyAreNotReadAnyway(t *testing.T) {
	root := directoryOf(t, map[string]string{
		".coupling.toml":   "[analysis]\nexclude = ['scripts/**', 'one/pb/**']\n[subdomains]\ngeneric = ['one/**']\n",
		"scripts/build.go": "package main\n",
		"one/go.mod":       "module example.com/one\n",
		"one/a/a.go":       "package a\n",
		"one/pb/pb.go":     "package pb\n",
	})

	got := run(t, analysis.Options{Path: root, WithoutHistory: true})

	wantFacts(t, got, manifest.Facts{
		NoHistory:      manifest.TurnedOff,
		Excluded:       []string{"one/pb/pb.go"},
		OutsideModules: []string{"scripts/build.go"},
		Unmatched:      []string{"analysis.exclude: scripts/**"},
	})
}

func TestTheNotesNameThePackagesOfEveryModuleByTheirDirectories(t *testing.T) {
	root := directoryOf(t, map[string]string{
		"go.mod":              "module example.com/shop\n",
		"internal/a/a.go":     "package a\n",
		"tools/go.mod":        "module example.com/tools\n",
		"tools/internal/a.go": "package a\n\nvar Size int = \"large\"\n",
	})

	wantFacts(t, run(t, analysis.Options{Path: root, WithoutHistory: true}), manifest.Facts{
		NoHistory:         manifest.TurnedOff,
		TypeErrors:        []string{"./tools/internal"},
		UnknownVolatility: []string{"./internal/a", "./tools/internal"},
	})
}

func TestADirectoryInsideAModuleTellsWhatIsAboveIt(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": "module example.com/shop\n", "internal/a/a.go": "package a\n", "internal/.coupling.toml": ""}
	root := directoryOf(t, files)
	inside := filepath.Join(root, "internal")

	wantFacts(t, run(t, analysis.Options{Path: inside, WithoutHistory: true}), manifest.Facts{
		NoHistory: manifest.TurnedOff, PartialModule: "example.com/shop", UnknownVolatility: []string{"./a"},
	})

	named := filepath.Join(root, "other.toml")
	write(t, named, "")
	wantFacts(t, run(t, analysis.Options{Path: inside, ConfigurationFile: named, WithoutHistory: true}), manifest.Facts{
		NoHistory: manifest.TurnedOff, PartialModule: "example.com/shop", UnknownVolatility: []string{"./a"},
		ConfigurationOutside: "../other.toml",
	})
}

func TestTheReasonWhyThereIsNoHistoryIsTold(t *testing.T) {
	unknown := []string{"./internal/rates", "./internal/web"}
	outside := directoryOf(t, writesAVariable)
	wantFacts(t, run(t, analysis.Options{Path: outside}), manifest.Facts{NoHistory: manifest.NoRepository, UnknownVolatility: unknown})

	repository := repositoryOf(t, writesAVariable)
	wantFacts(t, run(t, analysis.Options{Path: repository}), manifest.Facts{})

	git(t, repository, "config", "core.repositoryFormatVersion", "99")
	notes := run(t, analysis.Options{Path: repository}).Manifest.Notes
	if len(notes) == 0 || !strings.HasPrefix(notes[0].Text, "The history was not read because git failed (exit status ") {
		t.Errorf("the notes %v do not start with the words of git", notes)
	}

	t.Setenv("PATH", t.TempDir())
	wantFacts(t, run(t, analysis.Options{Path: repository}), manifest.Facts{NoHistory: manifest.NoGit, UnknownVolatility: unknown})
}

func TestTheEdgeOfAShallowCloneIsTold(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, writesAVariable)
	commitChange(t, repository, filepath.Join(repository, "internal", "web", "web.go"))
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, repository, "clone", "--quiet", "--no-local", "--depth=1", repository, clone)

	got := run(t, analysis.Options{Path: clone})

	wantFacts(t, got, manifest.Facts{Edges: 1, UnknownVolatility: []string{"./internal/rates", "./internal/web"}})
	wantSettledBy(t, got, "the whole history or declared subdomains")
	if want := (balance.History{Read: true, Months: 6, Cut: true}); got.History != want {
		t.Errorf("the history is %+v, want %+v", got.History, want)
	}
}

func TestTheCommitsThatWereTooWideAreTold(t *testing.T) {
	t.Parallel()
	files := maps.Clone(writesAVariable)
	for i := range 9 {
		files[fmt.Sprintf("internal/p%d/a.go", i)] = "package a\n"
	}
	repository := repositoryOf(t, files)
	commitChange(t, repository, filepath.Join(repository, "internal", "web", "web.go"))

	got := run(t, analysis.Options{Path: repository})

	wantFacts(t, got, manifest.Facts{WideCommits: 1, CountedCommits: 1, MaxPackages: 8})
	if want := (balance.History{Read: true, Months: 6, Counted: 1, Wide: 1}); got.History != want {
		t.Errorf("the history is %+v, want %+v", got.History, want)
	}
}

func TestAProjectWhoseCommitsAreMostlyWideIsNotReadAsStable(t *testing.T) {
	t.Parallel()
	files := maps.Clone(writesAVariable)
	wide := []string{}
	for i := range 9 {
		file := fmt.Sprintf("internal/p%d/a.go", i)
		files[file] = "package a\n"
		wide = append(wide, file)
	}
	repository := repositoryOf(t, files)
	full := func(file string) string { return filepath.Join(repository, filepath.FromSlash(file)) }
	for i, file := range wide {
		wide[i] = full(file)
	}
	commitChanges(t, repository, 3, full("internal/web/web.go"), full("internal/p0/a.go")) // two that would be tied
	commitChange(t, repository, full("internal/p1/a.go"))
	commitChanges(t, repository, 3, wide...)
	options := analysis.Options{Path: repository, AllIssues: true}

	// With the first one, 4 of 8 commits are wide: half of them, and the history is still evidence.
	half := run(t, options)
	wantFacts(t, half, manifest.Facts{WideCommits: 4, CountedCommits: 4, MaxPackages: 8})
	wantIssues(t, half,
		"Medium Hidden Coupling: example.com/shop/internal/p0 -> example.com/shop/internal/web",
		"Low Global Complexity: example.com/shop/internal/web -> example.com/shop/internal/rates")
	if len(half.CoChanges) != 1 {
		t.Errorf("the files that changed together are %+v, want one pair", half.CoChanges)
	}

	commitChanges(t, repository, 2, wide...)

	most := run(t, options)
	unknown := []string{"./internal/rates", "./internal/web"}
	for i := range 9 {
		unknown = append(unknown, fmt.Sprintf("./internal/p%d", i))
	}
	wantFacts(t, most, manifest.Facts{WideCommits: 6, CountedCommits: 4, MaxPackages: 8, MostlyWide: true, UnknownVolatility: unknown})
	wantIssues(t, most, "High Global Complexity: example.com/shop/internal/web -> example.com/shop/internal/rates")
	if len(most.CoChanges) != 0 {
		t.Errorf("the files that changed together are %+v, want none of a history that is no evidence", most.CoChanges)
	}
	wantSettledBy(t, half, "")
	wantSettledBy(t, most, "declared subdomains")

	options.WithoutHistory = true
	without := run(t, options)
	wantSettledBy(t, without, "the history or declared subdomains")
	without.Report.Reason = most.Report.Reason // which says why the volatility is not known
	if !reflect.DeepEqual(most.Report, without.Report) {
		t.Errorf("the report is\n%+v\nwant that of a history that was not read\n%+v", most.Report, without.Report)
	}
}

// wantSettledBy looks at what would show that an issue is milder, empty when none is at its worst case.
func wantSettledBy(t *testing.T, got *analysis.Analysis, what string) {
	t.Helper()
	const before, after = "for a volatility that is not known: ", " would settle this."
	_, settles, _ := strings.Cut(got.Report.Reason.WorstCaseNote, before)
	if settles != "" && what == "" || what != "" && settles != what+after {
		t.Errorf("what would settle the worst case is %q, want %q", settles, what)
	}
}

// wantFacts compares the manifest with the one of these facts, to which it adds the platform of every analysis.
func wantFacts(t *testing.T, got *analysis.Analysis, facts manifest.Facts) {
	t.Helper()
	facts.Platform = "linux/amd64 with cgo"
	if want := manifest.New(facts); !reflect.DeepEqual(got.Manifest, want) {
		t.Errorf("the manifest is\n%+v\nwant\n%+v", got.Manifest, want)
	}
}
