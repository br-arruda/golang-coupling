package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/config"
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

	if want := (config.Thresholds{MaxDependencies: 15, MaxDependents: 20}); settings.File() != "" || settings.Thresholds != want {
		t.Errorf("read %q with %+v, want no file and %+v", settings.File(), settings.Thresholds, want)
	}
}

func TestTheFileReplacesOnlyTheThresholdsItGives(t *testing.T) {
	for content, want := range map[string]config.Thresholds{
		"":                                     {MaxDependencies: 15, MaxDependents: 20},
		"[thresholds]\nmax_dependencies = 3\n": {MaxDependencies: 3, MaxDependents: 20},
		"[thresholds]\nmax_dependents = 0\n":   {MaxDependencies: 15, MaxDependents: 0},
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

func TestAFileThatCannotBeReadIsAnErrorThatNamesIt(t *testing.T) {
	root := project(t, map[string]string{"b/.coupling.toml/a-directory": ""})
	missing := filepath.Join(root, "missing.toml")

	refused(t, root, missing, "Failed to read config file: ", missing)
	refused(t, filepath.Join(root, "b"), "", "Failed to read config file: ", filepath.Join(root, "b", ".coupling.toml"))
}

func TestAFileThatIsNotValidIsAnErrorThatNamesItAndThePlace(t *testing.T) {
	for content, place := range map[string]string{
		"invalid = [": ":1:",
		"[thresholds]\nmax_dependencies = 'ten'\n": ":2:",
		"[thresholds]\nmax_dependencies = -1\n":    ":2:",
		"[[thresholds]]\nmax_dependencies = 1\n":   ":1:",
		"thresholds = 3\n":                         ":1:",
	} {
		root := project(t, map[string]string{".coupling.toml": content})

		refused(t, root, "", "Failed to parse config file: ", filepath.Join(root, ".coupling.toml")+place)
	}
}

// refused checks that loading fails with an error that starts this way and says each of these.
func refused(t *testing.T, analyzed, file, start string, says ...string) {
	t.Helper()
	settings, err := config.Load(analyzed, file)
	if err == nil {
		t.Errorf("read %q, want an error that starts with %q", settings.File(), start)
		return
	}
	if !strings.HasPrefix(err.Error(), start) {
		t.Errorf("error %q, want it to start with %q", err, start)
	}
	for _, want := range says {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q, want it to say %q", err, want)
		}
	}
}

func TestAKeyTheToolDoesNotKnowIsAnErrorThatNamesIt(t *testing.T) {
	for content, key := range map[string]string{
		"[analysis]\nprelude_modules = ['a']\n":             "analysis.prelude_modules",
		"[analysis]\nexclude_tests = true\n":                "analysis.exclude_tests",
		"[volatility]\nignore = ['a']\n":                    "volatility.ignore",
		"[subdomain]\ncore = ['a']\n":                       "subdomain",
		"[subdomain]\n":                                     "subdomain",
		"subdomains = { core = ['a'], cores = ['b'] }\n":    "subdomains.cores",
		"[thresholds]\nmax_deps = 3\n":                      "thresholds.max_deps",
		"[Subdomains]\ncore = ['a']\n":                      "Subdomains",
		"[subdomains]\ncore = ['a']\nCore = ['b']\n":        "subdomains.Core",
		"title = 'mine'\n[analysis]\nexclude = ['a']\n":     "title",
		"[volatility]\nlow = []\nignore = []\n[zones]\n":    "volatility.ignore, zones",
		"[zones]\n[analysis]\nskip = []\nexclude_tests = 1": "analysis.exclude_tests, analysis.skip, zones",
	} {
		root := project(t, map[string]string{".coupling.toml": content})

		refused(t, root, "", "Failed to parse config file: ", filepath.Join(root, ".coupling.toml")+": unknown key "+key)
	}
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
