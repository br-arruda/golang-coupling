package config_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheNearestConfigurationFromTheAnalyzedPathUpwardApplies(t *testing.T) {
	const five, six = "[thresholds]\nmax_dependencies = 5\n", "[thresholds]\nmax_dependencies = 6\n"
	for name, test := range map[string]struct {
		files map[string]string
		want  string
	}{
		"in the analyzed directory": {map[string]string{"a/b/.coupling.toml": five, "a/.coupling.toml": six}, "a/b/.coupling.toml"},
		"in a parent directory":     {map[string]string{".coupling.toml": five}, ".coupling.toml"},
		"the hidden name first":     {map[string]string{"a/.coupling.toml": five, "a/coupling.toml": six}, "a/.coupling.toml"},
		"the plain name alone":      {map[string]string{"a/coupling.toml": five}, "a/coupling.toml"},
		"a nearer plain name":       {map[string]string{"a/coupling.toml": five, ".coupling.toml": six}, "a/coupling.toml"},
	} {
		t.Run(name, func(t *testing.T) {
			root := project(t, test.files)

			settings := load(t, filepath.Join(root, "a", "b"), "")

			if want := filepath.Join(root, filepath.FromSlash(test.want)); settings.File() != want || settings.Thresholds.MaxDependencies != 5 {
				t.Errorf("read %q with at most %d dependencies, want %q with 5", settings.File(), settings.Thresholds.MaxDependencies, want)
			}
		})
	}
}

func TestTheSearchStartsFromAPathThatIsRelativeOrThatIsAFile(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": "[thresholds]\nmax_dependents = 7\n", "a/b/b.go": "package b\n"})
	t.Chdir(filepath.Join(root, "a"))

	for _, analyzed := range []string{".", "b", filepath.Join("b", "b.go")} {
		settings := load(t, analyzed, "")

		if !filepath.IsAbs(settings.File()) || settings.Thresholds.MaxDependents != 7 {
			t.Errorf("analyzing %q read %q with at most %d dependents, want an absolute path and 7", analyzed, settings.File(), settings.Thresholds.MaxDependents)
		}
	}
}

func TestWithNoConfigurationTheDefaultsApplyAndNoFileIsSaid(t *testing.T) {
	settings := load(t, project(t, nil), "")

	if want := (config.Thresholds{MaxDependencies: 30, MaxDependents: 20}); settings.File() != "" || settings.Thresholds != want {
		t.Errorf("read %q with %+v, want no file and %+v", settings.File(), settings.Thresholds, want)
	}
}

func TestTheFileReplacesOnlyTheThresholdsItGives(t *testing.T) {
	for content, want := range map[string]config.Thresholds{
		"":                                     {MaxDependencies: 30, MaxDependents: 20},
		"[thresholds]\nmax_dependencies = 3\n": {MaxDependencies: 3, MaxDependents: 20},
		"[thresholds]\nmax_dependents = 0\n":   {MaxDependencies: 30, MaxDependents: 0},
		"[thresholds]\nmax_dependencies = 3\nmax_dependents = 100\n": {MaxDependencies: 3, MaxDependents: 100},
	} {
		if settings := configured(t, content); settings.Thresholds != want {
			t.Errorf("%q gave %+v, want %+v", content, settings.Thresholds, want)
		}
	}
}

func TestAFileNamedByTheCallerIsReadInPlaceOfTheNearest(t *testing.T) {
	root := project(t, map[string]string{
		".coupling.toml":     "[thresholds]\nmax_dependencies = 5\n",
		"settings/mine.toml": "[thresholds]\nmax_dependencies = 6\n",
	})
	named := filepath.Join(root, "settings", "mine.toml")

	settings := load(t, root, named)

	if settings.File() != named || settings.Thresholds.MaxDependencies != 6 {
		t.Errorf("read %q with at most %d dependencies, want %q with 6", settings.File(), settings.Thresholds.MaxDependencies, named)
	}
}

// project creates a directory with these files, whose names use "/".
func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func load(t *testing.T, analyzed, file string) *config.Config {
	t.Helper()
	settings, err := config.Load(analyzed, file)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

// configured loads a project whose configuration file has this content.
func configured(t *testing.T, content string) *config.Config {
	t.Helper()
	return load(t, project(t, map[string]string{".coupling.toml": content}), "")
}

func TestAFileThatCannotBeReadIsToldInPlainWords(t *testing.T) {
	root := project(t, map[string]string{"b/.coupling.toml/a-directory": ""})

	missing := filepath.Join(root, "missing.toml")
	refused(t, root, missing, "does not exist")
	if _, err := config.Load(root, missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a caller cannot tell the error %v from another", err)
	}

	directory := filepath.Join(root, "b", ".coupling.toml")
	_, err := config.Load(filepath.Join(root, "b"), "")
	// What follows is the reason in the words of the system, which are not the same in each one.
	said, ok := strings.CutPrefix(fmt.Sprint(err), "the configuration file "+directory+" cannot be read: ")
	if !ok || said == "" || strings.Contains(said, directory) {
		t.Errorf("error %q, want it to say once that %s cannot be read, and why", err, directory)
	}
}

func TestAFileThatDoesNotParseIsToldWithThePlace(t *testing.T) {
	for content, says := range map[string]string{
		"invalid = [": "line 1, column 11: array is incomplete",
		"[subdomains]\ncore = ['a']\ncore = ['b']\n": "line 3, column 1: key core is already defined",
		"[thresholds\n": "line 1, column 12: expected ']' to close table name",
	} {
		root := project(t, map[string]string{".coupling.toml": content})

		refused(t, root, "", "does not parse: "+says)
	}
}

func TestAValueThatItsKeyDoesNotTakeIsToldWithWhatItTakes(t *testing.T) {
	const pattern, patterns = "takes a list of patterns", "takes a list of patterns in each of its keys"
	const number, numbers = "takes a whole number that is not negative", "takes a whole number that is not negative in each of its keys"
	for content, says := range map[string]string{
		"[thresholds]\nmax_dependents = 'ten'\n": "line 2, column 18: thresholds.max_dependents " + number,
		"[thresholds]\nmax_dependencies = -1\n":  "line 2, column 20: thresholds.max_dependencies " + number,
		"[[thresholds]]\nmax_dependents = 1\n":   "line 1, column 3: thresholds " + numbers,
		"thresholds = 3\n":                       "line 1, column 14: thresholds " + numbers,
		"analysis = 3\n":                         "line 1, column 12: analysis " + patterns,
		"[[subdomains]]\ncore = ['a']\n":         "line 1, column 3: subdomains " + patterns,
		"[subdomains]\ncore = 'a'\n":             "line 2, column 8: subdomains.core " + pattern,
		"subdomains.core = 'a'\n":                "line 1, column 19: subdomains.core " + pattern,
		"[subdomains.core]\n":                    "line 1, column 2: subdomains.core " + pattern,
		"[[subdomains.core]]\npath = 'a'\n":      "line 1, column 3: subdomains.core " + pattern,
		"[volatility]\nlow = ['a', 1]\n":         "line 2, column 13: volatility.low " + pattern,
	} {
		root := project(t, map[string]string{".coupling.toml": content})

		refused(t, root, "", "has a value that is not valid: "+says)
	}
}

// refused checks that loading fails with a sentence that says this of the named file or, when none is named, of the one in
// the analyzed directory.
func refused(t *testing.T, analyzed, file, says string) {
	t.Helper()
	_, err := config.Load(analyzed, file)
	if file == "" {
		file = filepath.Join(analyzed, ".coupling.toml")
	}
	if want := "the configuration file " + file + " " + says; fmt.Sprint(err) != want {
		t.Errorf("error %q, want %q", fmt.Sprint(err), want)
	}
}

func TestAKeyTheToolDoesNotKnowIsAnErrorThatNamesIt(t *testing.T) {
	for content, key := range map[string]string{
		"[analysis]\nprelude_modules = ['a']\n":          "analysis.prelude_modules",
		"[analysis]\nexclude_tests = true\n":             "analysis.exclude_tests",
		"[volatility]\nignore = ['a']\n":                 "volatility.ignore",
		"[subdomain]\ncore = ['a']\n":                    "subdomain",
		"[subdomain]\n":                                  "subdomain",
		"subdomains = { core = ['a'], cores = ['b'] }\n": "subdomains.cores",
		"[thresholds]\nmax_deps = 3\n":                   "thresholds.max_deps",
		"[Subdomains]\ncore = ['a']\n":                   "Subdomains",
		"[subdomains]\ncore = ['a']\nCore = ['b']\n":     "subdomains.Core",
		"[subdomains.core]\npath = 'a'\n":                "subdomains.core.path",
		"[thresholds.max_dependents.a]\nb = 1\n":         "thresholds.max_dependents.a",
		"'subdomains.core' = ['a']\n":                    "subdomains.core",
		"title = 'mine'\n[analysis]\nexclude = ['a']\n":  "title",
	} {
		root := project(t, map[string]string{".coupling.toml": content})

		refused(t, root, "", "has the unknown key "+key)
	}
}

func TestSeveralKeysTheToolDoesNotKnowAreToldAtOnce(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": "[zones]\n[analysis]\nskip = []\nexclude_tests = 1\n"})

	refused(t, root, "", "has the unknown keys analysis.exclude_tests, analysis.skip, zones")
}

func TestEveryKeyOfTheConfigurationIsKnown(t *testing.T) {
	configured(t, `
[analysis]
exclude = ["generated/**"]
prelude_packages = ["internal/log"]
[subdomains]
core = ["internal/pricing"]
supporting = ["internal/report"]
generic = ["internal/web"]
[volatility]
high = ["internal/beta"]
medium = ["internal/api"]
low = ["internal/legacy"]
[thresholds]
max_dependencies = 10
max_dependents = 30
`)
}

func TestAPackageGetsTheSubdomainOfTheFirstListThatSelectsIt(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": `
[subdomains]
generic = ["**"]
supporting = ["internal/report", "internal/pricing"]
core = ["internal/billing", "internal/pricing"]
`})
	settings := load(t, root, "")

	for directory, want := range map[string]coupling.Subdomain{
		"internal/billing": coupling.Core,
		"internal/pricing": coupling.Core,
		"internal/report":  coupling.Supporting,
		"internal/web":     coupling.Generic,
	} {
		if got, ok := settings.Subdomain(filepath.Join(root, directory)); got != want || !ok {
			t.Errorf("subdomain of %s: %q, %t; want %q", directory, got, ok, want)
		}
	}
}

func TestAPackageThatNoPatternSelectsHasNoSubdomain(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": "[subdomains]\ncore = ['internal/billing']\n"})

	for _, settings := range []*config.Config{load(t, root, ""), load(t, project(t, nil), "")} {
		if got, ok := settings.Subdomain(filepath.Join(root, "internal", "web")); got != "" || ok {
			t.Errorf("with the file %q the subdomain is %q, %t; want none", settings.File(), got, ok)
		}
	}
}

func TestAPatternSelectsDirectoriesFromTheOneOfTheConfigurationFile(t *testing.T) {
	for _, test := range []struct {
		pattern  string
		selects  []string
		leavesIn []string
	}{
		{"internal/store", []string{"internal/store"}, []string{"internal/store/sql", "store", "other/internal/store", "."}},
		{"*", []string{".", "internal", "cmd"}, []string{"internal/store", ".."}},
		{"internal/*", []string{"internal/store", "internal/web"}, []string{"internal", "internal/store/sql"}},
		{"internal/st*", []string{"internal/store", "internal/st"}, []string{"internal/web", "internal/store/sql"}},
		{"internal/store/**", []string{"internal/store", "internal/store/sql", "internal/store/sql/lite"}, []string{"internal", "internal/stores"}},
		{"internal/**/sql", []string{"internal/sql", "internal/store/sql", "internal/a/b/sql"}, []string{"sql", "internal/store"}},
		{"**/sql", []string{"sql", "internal/store/sql"}, []string{"internal/mysql"}},
		{"**", []string{".", "internal", "internal/store/sql"}, []string{"..", "../internal", "../../internal"}},
		{".", []string{"."}, []string{"internal"}},
		{"./", []string{"."}, []string{"internal"}},
		{"./internal/store/**", []string{"internal/store", "internal/store/sql"}, []string{"internal", "."}},
		{"./**", []string{".", "internal/store"}, nil},
		{"??/sql", []string{"v1/sql"}, []string{"../sql"}},
		{"../**", []string{"..", "../other", "../other/sql"}, []string{".", "internal", "../..", "../../other"}},
		{"./../other", []string{"../other"}, []string{"other"}},
		{"v?", []string{"v1", "v2"}, []string{"v", "v10"}},
		{"v[12]", []string{"v1", "v2"}, []string{"v3"}},
		{"v[!12]", []string{"v3"}, []string{"v1"}},
		{"internal/{store,web}/api", []string{"internal/store/api", "internal/web/api"}, []string{"internal/cli/api"}},
	} {
		root := project(t, map[string]string{".coupling.toml": "[subdomains]\ncore = ['" + test.pattern + "']\n"})
		settings := load(t, filepath.Join(root, "a", "b"), "")

		for _, directory := range test.selects {
			if _, ok := settings.Subdomain(filepath.Join(root, directory)); !ok {
				t.Errorf("%q does not select %q", test.pattern, directory)
			}
		}
		for _, directory := range test.leavesIn {
			if _, ok := settings.Subdomain(filepath.Join(root, directory)); ok {
				t.Errorf("%q selects %q", test.pattern, directory)
			}
		}
	}
}

func TestAPackageOutsideTheDirectoryOfTheFileIsSelectedOnlyByAPatternThatClimbsToIt(t *testing.T) {
	for pattern, want := range map[string]bool{
		"../proj/internal/web": true, "../*/internal/web": true, "../proj/**": true, "../**/web": true,
		"internal/web": false, "proj/internal/web": false, "**/web": false, "**": false, "*/proj/internal/web": false, "/**": false,
		"../../**": false, "../../*/proj/internal/web": false,
	} {
		root := project(t, map[string]string{"w/shared/c.toml": "[subdomains]\ncore = ['" + pattern + "']\n"})
		settings := load(t, filepath.Join(root, "w", "proj"), filepath.Join(root, "w", "shared", "c.toml"))

		if _, got := settings.Subdomain(filepath.Join(root, "w", "proj", "internal", "web")); got != want {
			t.Errorf("%q selects ../proj/internal/web: %t, want %t", pattern, got, want)
		}
	}
}

func TestWhereAProjectIsOnTheMachineDoesNotChangeWhatItsPatternsSelect(t *testing.T) {
	const content = `
[subdomains]
core = ["internal/web"]
generic = ["**/build/**"]
[analysis]
exclude = ["**/build/**"]
prelude_packages = ["**/build/**"]
[volatility]
high = ["**/build/**"]
`
	root := project(t, map[string]string{"w/shared/c.toml": content, "w/build/inside/shared/c.toml": content})
	besides := filepath.Join(root, "w", "shared", "c.toml")
	fromTheTop := filepath.Join(filepath.VolumeName(root)+string(filepath.Separator), "build", "someone", "proj")

	for checkout, file := range map[string]string{
		filepath.Join(root, "w", "build", "proj"):         besides,
		filepath.Join(root, "w", "other", "proj"):         besides,
		filepath.Join(root, "w", "build", "deep", "proj"): besides,
		filepath.Join(root, "w", "build"):                 besides,
		filepath.Join(root, "w", "build", "inside"):       filepath.Join(root, "w", "build", "inside", "shared", "c.toml"),
		fromTheTop: besides,
	} {
		settings := load(t, checkout, file)
		web := filepath.Join(checkout, "internal", "web")

		subdomain, classified := settings.Subdomain(web)
		_, overridden := settings.VolatilityOverride(web)
		prelude, excluded := settings.IsPrelude(web), settings.Excludes(filepath.Join(web, "web.go"))
		if classified || overridden || prelude || excluded {
			t.Errorf("in %s with %s: subdomain %q, override %t, prelude %t, left out %t; want none of them",
				checkout, file, subdomain, overridden, prelude, excluded)
		}
	}
}

func TestAPatternThatIsNotValidIsAnErrorThatNamesTheFileAndThePattern(t *testing.T) {
	for _, key := range []string{
		"analysis.exclude", "analysis.prelude_packages", "subdomains.core", "subdomains.supporting", "subdomains.generic",
		"volatility.high", "volatility.medium", "volatility.low",
	} {
		root := project(t, map[string]string{".coupling.toml": key + " = ['internal/**', 'internal/[store']\n"})

		refused(t, root, "", "has a pattern that is not valid: "+key+": internal/[store")
	}
}

func TestAnOverrideOfVolatilityIsTheFirstLevelThatSelectsThePackage(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": `
[volatility]
low = ["internal/**"]
medium = ["internal/api", "internal/beta"]
high = ["internal/beta"]
[subdomains]
core = ["cmd"]
`})
	settings := load(t, root, "")

	for directory, want := range map[string]coupling.Volatility{
		"internal/beta": coupling.HighVolatility,
		"internal/api":  coupling.MediumVolatility,
		"internal/web":  coupling.LowVolatility,
		"cmd":           "",
	} {
		if got, ok := settings.VolatilityOverride(filepath.Join(root, directory)); got != want || ok != (want != "") {
			t.Errorf("override of %s: %q, %t; want %q", directory, got, ok, want)
		}
	}
}

func TestTheFileSaysWhichPackagesAreAPreludeAndWhichFilesAreLeftOut(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": `
[analysis]
prelude_packages = ["internal/log", "internal/errs/**"]
exclude = ["internal/pb/**", "**/*_gen.go"]
`})
	settings := load(t, root, "")

	for directory, want := range map[string]bool{"internal/log": true, "internal/errs/code": true, "internal/pb": false, "internal/web": false} {
		if got := settings.IsPrelude(filepath.Join(root, directory)); got != want {
			t.Errorf("%s is a prelude: %t, want %t", directory, got, want)
		}
	}
	for file, want := range map[string]bool{
		"internal/pb/v1/order.go": true, "internal/web/routes_gen.go": true, "main_gen.go": true,
		"internal/web/routes.go": false, "internal/log/log.go": false,
	} {
		if got := settings.Excludes(filepath.Join(root, file)); got != want {
			t.Errorf("%s is left out: %t, want %t", file, got, want)
		}
	}
}

func TestAPatternOfAnyListMayBeWrittenAsTheReportsShowAPackage(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": `
[analysis]
prelude_packages = ["./internal/log"]
exclude = ["./internal/pb/**"]
[subdomains]
core = ["./internal/log", "./internal/gone"]
[volatility]
high = ["./internal/log", "./internal/old/**"]
`})
	settings := load(t, root, "")
	log := filepath.Join(root, "internal", "log")

	subdomain, _ := settings.Subdomain(log)
	level, _ := settings.VolatilityOverride(log)
	if subdomain != coupling.Core || level != coupling.HighVolatility || !settings.IsPrelude(log) {
		t.Errorf("subdomain %q, override %q, prelude %t; want Core, High and true", subdomain, level, settings.IsPrelude(log))
	}
	file := filepath.Join(root, "internal", "pb", "v1", "order.go")
	if !settings.Excludes(file) {
		t.Errorf("%s is not left out", file)
	}
	want := []config.Pattern{{Key: "subdomains.core", Pattern: "./internal/gone"}, {Key: "volatility.high", Pattern: "./internal/old/**"}}
	if got := settings.Unmatched([]string{log}, []string{file}); !slices.Equal(got, want) {
		t.Errorf("patterns that select nothing: %v, want them as written, %v", got, want)
	}
}

func TestThePatternsThatSelectNoPackageAreToldInTheOrderOfTheKeys(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": `
[analysis]
prelude_packages = ["internal/gone"]
[volatility]
low = ["internal/old", "internal/web"]
medium = ["internal/{x,y}"]
high = ["internal/*"]
[subdomains]
generic = ["internal/w*", "internal/web/gone"]
supporting = ["**/web", "cmd/**"]
core = ["internal/web", "internal/pricing"]
`})
	settings := load(t, root, "")

	got := settings.Unmatched([]string{root, filepath.Join(root, "internal", "web")}, nil)

	// "internal/w*" and "**/web" select a package that an earlier list already took: they are not mistakes.
	want := []config.Pattern{
		{Key: "analysis.prelude_packages", Pattern: "internal/gone"},
		{Key: "subdomains.core", Pattern: "internal/pricing"},
		{Key: "subdomains.supporting", Pattern: "cmd/**"},
		{Key: "subdomains.generic", Pattern: "internal/web/gone"},
		{Key: "volatility.medium", Pattern: "internal/{x,y}"},
		{Key: "volatility.low", Pattern: "internal/old"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("patterns that select nothing: %v, want %v", got, want)
	}
}

func TestThePatternsOfThePreludesThatSelectNoPackageAreTold(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": `
[subdomains]
core = ["internal/lgo"]
[analysis]
prelude_packages = ["internal/log", "./internal/erros", "**/log", "../other/log"]
`})
	settings := load(t, root, "")

	got := settings.Unmatched([]string{root, filepath.Join(root, "internal", "log")}, nil)

	want := []config.Pattern{{Key: "analysis.prelude_packages", Pattern: "./internal/erros"}, {Key: "subdomains.core", Pattern: "internal/lgo"}}
	if !slices.Equal(got, want) {
		t.Errorf("patterns that select nothing: %v, want %v", got, want)
	}
}

func TestThePatternsOfExcludeThatLeaveNoFileOutAreTold(t *testing.T) {
	root := project(t, map[string]string{".coupling.toml": `
[analysis]
prelude_packages = ["internal/gone"]
exclude = ["internal/pb/**", "**/*_gne.go", "**/v1/*.go", "internal/web", "../other/**"]
`})
	settings := load(t, root, "")
	web, excluded := filepath.Join(root, "internal", "web"), filepath.Join(root, "internal", "pb", "v1", "order.go")

	want := []config.Pattern{
		{Key: "analysis.exclude", Pattern: "**/*_gne.go"},
		{Key: "analysis.exclude", Pattern: "internal/web"}, // it selects a package, and no file of it
		{Key: "analysis.prelude_packages", Pattern: "internal/gone"},
	}
	for range 2 {
		if got := settings.Unmatched([]string{web}, []string{excluded}); !slices.Equal(got, want) {
			t.Errorf("patterns that select nothing: %v, want %v", got, want)
		}
	}
}

func TestAPatternThatStartsOutsideTheAnalyzedPathIsNotTold(t *testing.T) {
	const content = "[subdomains]\ncore = ['.', '**', 'a', 'a/b*', 'a/{b,c}', 'a/b', 'a/b/**', 'a/b/c/*', 'a/bc/d', 'other/**']\n"
	root := project(t, map[string]string{".coupling.toml": content, "a/b/coupling.toml": "[subdomains]\ncore = ['gone', '.']\n"})
	all := []string{".", "**", "a", "a/b*", "a/{b,c}", "a/b", "a/b/**", "a/b/c/*", "a/bc/d", "other/**"}

	for _, test := range []struct {
		analyzed, file string
		want           []string
	}{
		{".", ".coupling.toml", all},
		{"a", ".coupling.toml", []string{"a", "a/b*", "a/{b,c}", "a/b", "a/b/**", "a/b/c/*", "a/bc/d"}},
		{"a/b", ".coupling.toml", []string{"a/b", "a/b/**", "a/b/c/*"}},
		{"a", "a/b/coupling.toml", []string{"gone", "."}},
		{"elsewhere", "a/b/coupling.toml", nil},
	} {
		settings := load(t, filepath.Join(root, test.analyzed), filepath.Join(root, test.file))

		var got []string
		for _, pattern := range settings.Unmatched(nil, nil) {
			got = append(got, pattern.Pattern)
		}

		if !slices.Equal(got, test.want) {
			t.Errorf("analyzing %s with %s: %q select nothing, want %q", test.analyzed, test.file, got, test.want)
		}
	}
}

func TestAPatternThatClimbsIsToldOnlyWhenItStartsInsideTheAnalyzedPath(t *testing.T) {
	const content = "[volatility]\nhigh = ['../proj/web', '../proj/gone', '../proj/old/**', '../other/gone', '../*/gone', 'gone', '**/gone/**']\n"
	root := project(t, map[string]string{"shared/mine.toml": content})
	settings := load(t, filepath.Join(root, "proj"), filepath.Join(root, "shared", "mine.toml"))

	got := settings.Unmatched([]string{filepath.Join(root, "proj", "web")}, nil)

	want := []config.Pattern{{Key: "volatility.high", Pattern: "../proj/gone"}, {Key: "volatility.high", Pattern: "../proj/old/**"}}
	if !slices.Equal(got, want) {
		t.Errorf("patterns that select nothing: %v, want %v", got, want)
	}
}

func TestAnAbsolutePatternSelectsNothingAndIsToldWhenItStartsInsideTheAnalyzedPath(t *testing.T) {
	root := project(t, nil)
	web := filepath.Join(root, "a", "web")
	inside, outside := filepath.ToSlash(web), filepath.ToSlash(root)+"/other"
	content := "[subdomains]\ncore = ['" + inside + "', '" + outside + "']\n"
	if err := os.WriteFile(filepath.Join(root, ".coupling.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := load(t, filepath.Join(root, "a"), "")

	got := settings.Unmatched([]string{web}, nil)

	if want := []config.Pattern{{Key: "subdomains.core", Pattern: inside}}; !slices.Equal(got, want) {
		t.Errorf("patterns that select nothing: %v, want %v", got, want)
	}
}

func TestWithNoConfigurationNoPatternIsTold(t *testing.T) {
	if got := load(t, project(t, nil), "").Unmatched(nil, nil); len(got) != 0 {
		t.Errorf("patterns that select nothing: %v, want none", got)
	}
}
