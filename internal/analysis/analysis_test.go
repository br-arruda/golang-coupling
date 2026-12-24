package analysis_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// writesAVariable is a project where a package writes a variable of a distant one, which is a strong coupling.
var writesAVariable = map[string]string{
	"go.mod":                "module example.com/shop\n",
	"internal/web/web.go":   "package web\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Reset() { rates.Current = 0 }\n",
	"internal/rates/now.go": "package rates\n\nvar Current int\n",
}

func TestADirectoryGivesItsProjectAndItsReport(t *testing.T) {
	root := directoryOf(t, writesAVariable)

	got := run(t, analysis.Options{Path: root, WithoutHistory: true})

	if packages := got.Project.Packages(); len(packages) != 2 {
		t.Errorf("the project has the packages %v, want web and rates", packages)
	}
	if got.Report.InternalCouplings != 1 || got.Report.Grade != balance.GradeD {
		t.Errorf("the report has %d internal couplings and the grade %s, want 1 and D", got.Report.InternalCouplings, got.Report.Grade)
	}
	wantIssues(t, got, "High Global Complexity: example.com/shop/internal/web -> example.com/shop/internal/rates")
}

func TestTheFilesOfAnAnalysisAreThoseOfItsPackages(t *testing.T) {
	root := directoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "shop.go": "package shop\n", "price/price.go": "package price\n",
		"price/tax.go": "package price\n", "price/tax_test.go": "package price\n", "price/tax_windows.go": "package price\n",
		"mixed/a.go": "package a\n", "mixed/b.go": "package b\n",
	})

	if got := run(t, analysis.Options{Path: root, WithoutHistory: true}); got.Files != 3 {
		t.Errorf("the analysis read %d files, want 3: shop.go, price.go and tax.go", got.Files)
	}
}

func TestTheProjectIsNamedByTheImportPathOfTheDirectoryAndElseByItsName(t *testing.T) {
	held := directoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", "shop.go": "package shop\n", "pkg/cmd/cmd.go": "package cmd\n",
		"tools/go.mod": "module example.com/tools\n", "tools/gen/gen.go": "package gen\n",
	})
	inNoModule := directoryOf(t, map[string]string{"a/go.mod": "module example.com/a\n", "a/a.go": "package a\n"})
	for path, want := range map[string]string{
		held:                                "example.com/shop",
		filepath.Join(held, "pkg"):          "example.com/shop/pkg",
		filepath.Join(held, "pkg", "cmd"):   "example.com/shop/pkg/cmd",
		filepath.Join(held, "tools", "gen"): "example.com/tools/gen",
		inNoModule:                          filepath.Base(inNoModule),
	} {
		if got := run(t, analysis.Options{Path: path, WithoutHistory: true}); got.Name != want {
			t.Errorf("the project in %s is named %q, want %q", path, got.Name, want)
		}
	}
}

func TestTheModuleThatHoldsTheDirectoryNamesItAlsoWithNoPackageOfItsOwn(t *testing.T) {
	root := directoryOf(t, map[string]string{
		"ws/go.mod": "module example.com/root\n", "ws/a/go.mod": "module example.com/a\n", "ws/a/a.go": "package a\n",
		"sub/go.mod": "module example.com/shop\n", "sub/docs/tool/go.mod": "module example.com/tool\n", "sub/docs/tool/t.go": "package tool\n",
	})
	for directory, want := range map[string]string{
		"ws": "example.com/root", "sub/docs": "example.com/shop/docs",
	} {
		path := filepath.Join(root, filepath.FromSlash(directory))
		if got := run(t, analysis.Options{Path: path, WithoutHistory: true}); got.Name != want {
			t.Errorf("the project in %s is named %q, want %q", directory, got.Name, want)
		}
	}
}

func TestADirectoryWithNoPackageToReadCannotBeAnalyzed(t *testing.T) {
	root := directoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", ".coupling.toml": "[analysis]\nexclude = ['old/**']\n", "docs/guide.md": "",
		"tests/a_test.go": "package tests\n", "tests/b_test.go": "package tests\n", "windows/a_windows.go": "package windows\n",
		"old/a.go": "package old\n", "broken/a.go": "pakage broken\n", "mixed/a.go": "package a\n", "mixed/b.go": "package b\n",
		"some/a_test.go": "package some\n", "some/b_windows.go": "package some\n", "some/mixed/a.go": "package a\n", "some/mixed/b.go": "package b\n",
	})
	t.Chdir(root)
	write(t, filepath.Join(root, "apart", "go.mod"), "")
	write(t, filepath.Join(root, "apart", "a.go"), "package apart\n")
	write(t, filepath.Join(root, "apart", "inside", "go.mod"), "module example.com/inside\n")
	for path, why := range map[string]string{
		"docs":    "",
		"./tests": ": 2 Go files were passed over (tests: 2)",
		"windows": ": 1 Go file was passed over (not built for linux/amd64 with cgo: 1)",
		"old":     ": 1 Go file was passed over (left out by the configuration: 1)",
		"broken":  ": 1 Go file was passed over (with a package clause that cannot be read: 1)",
		"apart":   ": 1 Go file was passed over (in no module: 1)",
		"mixed":   "; the files of 1 directory declare more than one package",
		"some": ": 2 Go files were passed over (tests: 1, not built for linux/amd64 with cgo: 1)" +
			"; the files of 1 directory declare more than one package",
	} {
		got, err := analysis.Run(analysis.Options{Path: path, WithoutHistory: true})

		if want := "no Go package was found in " + path + why; got != nil || !errors.Is(err, analysis.ErrNoPackage) || err.Error() != want {
			t.Errorf("the analysis of %s gives %+v and the error %v, want only %q", path, got, err, want)
		}
	}
}

func TestAProjectOfOnePackageAndNoCouplingIsAnalyzed(t *testing.T) {
	root := directoryOf(t, map[string]string{"go.mod": "module example.com/shop\n", "shop.go": "package shop\n"})

	if got := run(t, analysis.Options{Path: root, WithoutHistory: true}); got.Files != 1 || got.Report.Grade != balance.GradeB {
		t.Errorf("the project has %d files and the grade %v, want 1 and B", got.Files, got.Report.Grade)
	}
}

func TestAPathThatCannotBeAnalyzedIsAnErrorThatSaysWhich(t *testing.T) {
	root := directoryOf(t, map[string]string{"notes/a.go": "package notes\n", "broken/.coupling.toml": "[subdomain]\n", "broken/go.mod": "module broken\n"})
	missing, file, noModule, broken := filepath.Join(root, "missing"), filepath.Join(root, "notes", "a.go"), filepath.Join(root, "notes"), filepath.Join(root, "broken")
	for _, test := range []struct {
		options analysis.Options
		is      error
		says    []string
	}{
		{analysis.Options{Path: missing}, fs.ErrNotExist, []string{missing}},
		{analysis.Options{Path: file}, nil, []string{file, "is not a directory"}},
		{analysis.Options{Path: noModule}, source.ErrNoModule, []string{noModule}},
		{analysis.Options{Path: broken}, nil, []string{filepath.Join(broken, ".coupling.toml"), "unknown key subdomain"}},
		{analysis.Options{Path: noModule, ConfigurationFile: missing}, fs.ErrNotExist, []string{missing}},
		{analysis.Options{Path: noModule, Months: -1}, nil, []string{"-1 months"}},
	} {
		got, err := analysis.Run(test.options)

		if got != nil || err == nil {
			t.Errorf("%+v gives %+v and the error %v, want only an error", test.options, got, err)
			continue
		}
		if test.is != nil && !errors.Is(err, test.is) {
			t.Errorf("the error %v is not %v", err, test.is)
		}
		for _, words := range test.says {
			if !strings.Contains(err.Error(), words) {
				t.Errorf("the error %q does not say %q", err, words)
			}
		}
	}
}

// directoryOf makes a temporary directory with these files, whose names use "/", and gives its path with no link in it.
func directoryOf(t *testing.T, files map[string]string) string {
	t.Helper()
	root := realDirectory(t)
	for name, content := range files {
		write(t, filepath.Join(root, filepath.FromSlash(name)), content)
	}
	return root
}

// run analyzes at the moment at which the tests read a history, unless the options give another.
func run(t *testing.T, options analysis.Options) *analysis.Analysis {
	t.Helper()
	if options.Present.IsZero() {
		options.Present = present
	}
	got, err := analysis.Run(options)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// wantIssues compares the issues of the report, each as its severity, its kind and the packages or the counts it is about.
func wantIssues(t *testing.T, got *analysis.Analysis, want ...string) {
	t.Helper()
	var issues []string
	for _, each := range got.Report.Issues {
		issues = append(issues, each.Severity.String()+" "+string(each.Kind)+": "+each.Source+" -> "+each.Target)
	}
	if text, wanted := strings.Join(issues, "\n"), strings.Join(want, "\n"); text != wanted {
		t.Errorf("the issues are\n%s\nwant\n%s", text, wanted)
	}
}
