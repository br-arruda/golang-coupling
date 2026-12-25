package analysis_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheConfigurationThatAppliesIsTheNearestOrTheOneTheCallerNames(t *testing.T) {
	t.Parallel()
	const core, generic = "[subdomains]\ncore = ['internal/rates']\n", "[subdomains]\ngeneric = ['internal/rates']\n"
	root := directoryOf(t, writesAVariable)
	write(t, filepath.Join(root, ".coupling.toml"), core)
	write(t, filepath.Join(root, "other.toml"), generic)
	rates := coupling.Package{ImportPath: "example.com/shop/internal/rates", ModulePath: "example.com/shop"}
	for name, want := range map[string]coupling.Subdomain{"": coupling.Core, "other.toml": coupling.Generic} {
		file := filepath.Join(root, ".coupling.toml")
		options := analysis.Options{Path: root, WithoutHistory: true}
		if name != "" {
			file = filepath.Join(root, name)
			options.ConfigurationFile = file
		}

		got := run(t, options)

		if traits, _ := got.Project.Traits(rates); traits.Volatility.Subdomain != want {
			t.Errorf("with the file %q the package is %q, want %q", name, traits.Volatility.Subdomain, want)
		}
		if got.ConfigurationFile != file {
			t.Errorf("the configuration used is %q, want %q", got.ConfigurationFile, file)
		}
	}
	if err := os.Remove(filepath.Join(root, ".coupling.toml")); err != nil {
		t.Fatal(err)
	}
	if got := run(t, analysis.Options{Path: root, WithoutHistory: true}); got.ConfigurationFile != "" {
		t.Errorf("with no file the configuration used is %q", got.ConfigurationFile)
	}
}

func TestTheConfigurationAboveADirectoryAppliesAlsoWhenALinkGivesTheDirectory(t *testing.T) {
	root := directoryOf(t, writesAVariable)
	file := filepath.Join(root, ".coupling.toml")
	write(t, file, "[subdomains]\ncore = ['internal/rates']\n")

	got := run(t, analysis.Options{Path: linkTo(t, filepath.Join(root, "internal")), WithoutHistory: true})

	if got.ConfigurationFile != file {
		t.Errorf("the configuration used is %q, want %q", got.ConfigurationFile, file)
	}
	wantIssues(t, got, "High Cascading Change Risk: example.com/shop/internal/web -> example.com/shop/internal/rates")
}

func TestAConfigurationNamedThroughALinkSelectsTheSamePackages(t *testing.T) {
	t.Parallel()
	root := directoryOf(t, writesAVariable)
	write(t, filepath.Join(root, "settings.toml"), "[subdomains]\ncore = ['internal/rates']\n")
	link := linkTo(t, root)

	got := run(t, analysis.Options{Path: link, ConfigurationFile: filepath.Join(link, "settings.toml"), WithoutHistory: true})

	wantIssues(t, got, "High Cascading Change Risk: example.com/shop/internal/web -> example.com/shop/internal/rates")
}

func TestAFileThatTheConfigurationExcludesIsNotRead(t *testing.T) {
	root := directoryOf(t, writesAVariable)
	write(t, filepath.Join(root, ".coupling.toml"), "[analysis]\nexclude = ['internal/web/**']\n")

	got := run(t, analysis.Options{Path: root, WithoutHistory: true})

	if packages := got.Project.Packages(); len(packages) != 1 || packages[0].ImportPath != "example.com/shop/internal/rates" {
		t.Errorf("the project has the packages %v, want only rates", packages)
	}
	wantIssues(t, got)
}

func TestTheLimitsOfTheCallerWinOverThoseOfTheConfiguration(t *testing.T) {
	t.Parallel()
	const efferent = "Medium High Efferent Coupling: example.com/shop/a -> 2 dependencies"
	const afferent = "Medium High Afferent Coupling: 2 dependents -> example.com/shop/c"
	root := directoryOf(t, map[string]string{
		"go.mod":         "module example.com/shop\n",
		".coupling.toml": "[thresholds]\nmax_dependencies = 1\nmax_dependents = 1\n",
		"a/a.go":         "package a\n\nimport (\n\t\"example.com/shop/b\"\n\t\"example.com/shop/c\"\n)\n\nconst A = b.B + c.C\n",
		"b/b.go":         "package b\n\nimport \"example.com/shop/c\"\n\nconst B = c.C\n",
		"c/c.go":         "package c\n\nconst C = 1\n",
	})
	one, two := uint(1), uint(2)
	for _, test := range []struct {
		dependencies, dependents *uint
		want                     []string
	}{
		{nil, nil, []string{afferent, efferent}},
		{&two, nil, []string{afferent}},
		{nil, &two, []string{efferent}},
		{&two, &two, nil},
		{&one, &one, []string{afferent, efferent}},
	} {
		got := run(t, analysis.Options{Path: root, WithoutHistory: true, MaxDependencies: test.dependencies, MaxDependents: test.dependents})

		wantIssues(t, got, test.want...)
	}
}

func TestOnlyTheIssuesThatCountAreListedUnlessAllAreAskedFor(t *testing.T) {
	t.Parallel()
	root := directoryOf(t, writesAVariable)
	write(t, filepath.Join(root, ".coupling.toml"), "[subdomains]\ngeneric = ['**']\n")

	wantIssues(t, run(t, analysis.Options{Path: root, WithoutHistory: true}))
	wantIssues(t, run(t, analysis.Options{Path: root, WithoutHistory: true, AllIssues: true}),
		"Low Global Complexity: example.com/shop/internal/web -> example.com/shop/internal/rates")
}
