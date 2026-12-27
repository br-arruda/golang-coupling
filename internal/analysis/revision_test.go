package analysis_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// shopThatChanged is a repository with a module below its root, which the tag v1 names as it was before the last commit:
// two packages changed together, one writes a variable of the other, and a third package was still there.
func shopThatChanged(t *testing.T) string {
	t.Helper()
	repository := repositoryOf(t, map[string]string{
		"services/shop/go.mod":                "module example.com/shop\n",
		"services/shop/internal/web/web.go":   writesAVariable["internal/web/web.go"],
		"services/shop/internal/rates/now.go": writesAVariable["internal/rates/now.go"],
		"services/shop/internal/old/old.go":   "package old\n\nimport \"example.com/shop/internal/rates\"\n\nfunc Set() { rates.Current = 1 }\n",
		"services/shop/internal/bill/bill.go": "package bill\n",
		"services/tax/go.mod":                 "module example.com/tax\n",
		"services/tax/tax.go":                 "package tax\n",
	})
	in := func(file string) string {
		return filepath.Join(repository, "services", "shop", "internal", filepath.FromSlash(file))
	}
	commitChanges(t, repository, 2, in("bill/bill.go"), in("web/web.go"))
	git(t, repository, "tag", "v1")
	git(t, repository, "rm", "--quiet", "-r", "services/shop/internal/old")
	write(t, in("rates/now.go"), "package rates\n\nvar Current, Next int\n")
	commitChange(t, repository, in("web/web.go"), in("new/new.go"))
	return repository
}

// runIn analyzes the revision from a copy of its files in this directory.
func runIn(options analysis.Options, revision, directory string) (*analysis.Analysis, error) {
	found, err := analysis.RevisionOf(options, revision)
	if err != nil {
		return nil, err
	}
	return found.Run(directory, nil)
}

func runAt(t *testing.T, options analysis.Options, revision string) *analysis.Analysis {
	t.Helper()
	options.Present = present
	got, err := runIn(options, revision, realDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestARevisionIsAnalyzedAsACheckoutOfItWouldBe(t *testing.T) {
	t.Parallel()
	const declared = "[analysis]\nexclude = ['services/shop/internal/skip/**', '%s']\nprelude_packages = ['services/shop/internal/bill']\n" +
		"[subdomains]\ncore = ['services/shop/internal/rates']\n[volatility]\nlow = ['services/shop/internal/old']\n"
	repository := shopThatChanged(t)
	checkout := filepath.Join(realDirectory(t), filepath.Base(repository))
	git(t, repository, "clone", "--quiet", "--no-local", "--branch", "v1", ".", checkout)
	for name, configuration := range map[string]string{
		"none": "", "one": strings.Replace(declared, "%s", "none/**", 1), "one that leaves a file out": strings.Replace(declared, "%s", "**/old.go", 1),
	} {
		for _, directory := range []string{"services/shop", "services", ".", "services/shop/internal"} {
			for _, root := range []string{repository, checkout} {
				write(t, filepath.Join(root, ".coupling.toml"), configuration)
			}
			options := analysis.Options{Path: filepath.Join(checkout, filepath.FromSlash(directory)), AllIssues: true}
			want := run(t, options)
			options.Path = filepath.Join(repository, filepath.FromSlash(directory))

			got := runAt(t, options, "v1")

			if !reflect.DeepEqual(got.Report, want.Report) || !reflect.DeepEqual(got.CoChanges, want.CoChanges) || got.History != want.History ||
				got.Name != want.Name || got.Files != want.Files {
				t.Errorf("with the configuration %q the analysis of %s at v1 is\n%+v\nwant that of a checkout\n%+v", name, directory, got, want)
			}
			if len(got.Report.Issues) == 0 || len(got.CoChanges) == 0 {
				t.Errorf("the analysis of %s at v1 has the issues %v and the pairs %v, want some of each", directory, got.Report.Issues, got.CoChanges)
			}
			for _, note := range got.Manifest.Notes {
				if note.Name == "patterns-unmatched" {
					t.Errorf("with the configuration %q the analysis of %s at v1 says %q, which is about the files of now", name, directory, note.Text)
				}
			}
		}
	}
}

func TestTheOptionsOfTheAnalysisAreThoseOfTheRevisionToo(t *testing.T) {
	t.Parallel()
	repository, outside, one := shopThatChanged(t), realDirectory(t), uint(1)
	shop := filepath.Join(repository, "services", "shop")
	inside, err := filepath.Rel(outside, shop)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(outside, "other.toml"), "[subdomains]\ngeneric = ['"+filepath.ToSlash(inside)+"/internal/*']\n")

	got := runAt(t, analysis.Options{
		Path: linkTo(t, shop), ConfigurationFile: filepath.Join(outside, "other.toml"), WithoutHistory: true, MaxDependents: &one, AllIssues: true,
	}, "v1")

	wantIssues(t, got,
		"Low High Afferent Coupling: 2 dependents -> example.com/shop/internal/rates",
		"Low Global Complexity: example.com/shop/internal/old -> example.com/shop/internal/rates",
		"Low Global Complexity: example.com/shop/internal/web -> example.com/shop/internal/rates",
	)
	if got.History.Read {
		t.Errorf("the history of the revision was read, and it was turned off")
	}
}

func TestTheAccidentalVolatilityOfARevisionCountsTheDaysOfItsOwnCommits(t *testing.T) {
	t.Parallel()
	files := maps.Clone(writesAVariable)
	files["internal/legacy/large.go"], files["internal/tax/tax.go"] = "package legacy\n", "package tax\n"
	files[".coupling.toml"] = "[subdomains]\ngeneric = ['internal/legacy']\n"
	repository := repositoryOf(t, files)
	legacy := filepath.Join(repository, "internal", "legacy", "large.go")
	commitChanges(t, repository, 11, legacy)
	git(t, repository, "tag", "one-day")
	days := daysBack(7)
	commitChangesAt(t, repository, days[:5], legacy)
	git(t, repository, "tag", "six-days")
	commitChangesAt(t, repository, days[5:], legacy)
	for revision, want := range map[string][]string{
		"one-day":  nil,
		"six-days": {"The package is Generic but changed on 6 days, in 17 commits (top-quartile threshold: 6 days)."},
		"HEAD":     {"The package is Generic but changed on 8 days, in 19 commits (top-quartile threshold: 8 days)."},
	} {
		var got []string
		for _, issue := range runAt(t, analysis.Options{Path: repository}, revision).Report.Issues {
			if issue.Kind == balance.AccidentalVolatility {
				got = append(got, issue.Description)
			}
		}

		if !slices.Equal(got, want) {
			t.Errorf("at the revision %s the accidental volatilities are %q, want %q", revision, got, want)
		}
	}
}

func TestTheAnalysisOfARevisionWritesNothingInTheRepository(t *testing.T) {
	t.Parallel()
	repository := shopThatChanged(t)
	settle(t, repository)
	before := stateOf(t, repository)

	runAt(t, analysis.Options{Path: repository}, "v1")

	if after := stateOf(t, repository); !maps.Equal(after, before) {
		t.Errorf("the files of the repository were\n%v\nand are\n%v", before, after)
	}
}

// settle gives everything at and below the directory one old time. Whatever is made there afterward, even for a moment as a
// lock is, changes the time of its directory, which the clock of the files might else not tell from the last command of the
// test. And each file has another time and the same content, which git would note in its index.
func settle(t *testing.T, root string) {
	t.Helper()
	old := present.AddDate(-1, 0, 0)
	forEach(t, root, func(path string, _ fs.FileInfo) error { return os.Chtimes(path, old, old) })
}

// stateOf says of each file and directory at and below this one what a write would change: the content, the mode and the
// time.
func stateOf(t *testing.T, root string) map[string]string {
	t.Helper()
	state := map[string]string{}
	forEach(t, root, func(path string, info fs.FileInfo) error {
		state[path] = info.Mode().String() + " " + info.ModTime().String()
		if info.IsDir() {
			return nil
		}
		content, err := os.ReadFile(path)
		state[path] += fmt.Sprintf(" %x", sha256.Sum256(content))
		return err
	})
	return state
}

func forEach(t *testing.T, root string, do func(path string, info fs.FileInfo) error) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// The entry of the walk has, on Windows, the time that the directory above shows, and the system brings that one up to
		// date late, by itself. This asks the file.
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		return do(path, info)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestARevisionThatCannotBeAnalyzedIsToldInPlainWords(t *testing.T) {
	repository := repositoryOf(t, map[string]string{"notes/a.go": "package notes\n", "docs/guide.md": "", "tool/go.mod": "", "tool/a.go": "package tool\n"})
	git(t, repository, "tag", "no-module")
	write(t, filepath.Join(repository, "go.mod"), "go 1.27\n")
	git(t, repository, "add", "go.mod")
	git(t, repository, "commit", "--quiet", "--message", "a module with no path")
	git(t, repository, "tag", "empty-module")
	write(t, filepath.Join(repository, "go.mod"), "module example.com/shop\n")
	write(t, filepath.Join(repository, "docs", "a_test.go"), "package docs\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a module")
	write(t, filepath.Join(repository, "new", "new.go"), "package fresh\n")
	write(t, filepath.Join(repository, "gen", "deep", "gen.go"), "package deep\n")
	write(t, filepath.Join(repository, ".git", "info", "exclude"), "/gen/\n")
	inNoRepository := directoryOf(t, writesAVariable)
	t.Chdir(repository)
	for _, test := range []struct {
		path, revision string
		is             error
		says           string
	}{
		{".", "mian", churn.ErrNoRevision, "the revision mian does not exist in the repository"},
		{inNoRepository, "HEAD", churn.ErrNoRepository, inNoRepository + " is not inside a git repository"},
		{"./new", "HEAD", churn.ErrNoDirectory, "at the revision HEAD, the directory ./new did not exist"},
		{"./gen", "HEAD", churn.ErrNoDirectory, "at the revision HEAD, the directory ./gen did not exist: git is told to ignore it"},
		{"gen/deep", "HEAD", churn.ErrNoDirectory, "at the revision HEAD, the directory gen/deep did not exist: git is told to ignore it"},
		{"docs", "HEAD", analysis.ErrNoPackage, "at the revision HEAD, no Go package was found in docs: 1 Go file was passed over (tests: 1)"},
		{"notes", "no-module", discovery.ErrNoModule, "at the revision no-module, the directory notes is not in a Go module"},
		{"./docs/", "no-module", discovery.ErrNoModule, "at the revision no-module, the directory ./docs/ is not in a Go module"},
		{".", "empty-module", nil, "at the revision empty-module, " + filepath.FromSlash("./go.mod") + " declares no module path"},
		{"notes", "empty-module", nil, "at the revision empty-module, " + filepath.FromSlash("./go.mod") + " declares no module path"},
	} {
		above := directoryOf(t, map[string]string{"go.mod": "module example.com/stray\n", "copy/x": ""})

		got, err := runIn(analysis.Options{Path: test.path, Present: present}, test.revision, filepath.Join(above, "copy"))

		if got != nil || test.is != nil && !errors.Is(err, test.is) || fmt.Sprint(err) != test.says {
			t.Errorf("the analysis of %s at %s gives %+v and the error %v, want only %q", test.path, test.revision, got, err, test.says)
		}
	}
	if _, err := runIn(analysis.Options{Path: ".", Months: -1}, "HEAD", t.TempDir()); err == nil || !strings.Contains(err.Error(), "-1 months") {
		t.Errorf("the error is %v, want one that names the -1 months", err)
	}
	if _, err := runIn(analysis.Options{Path: "missing"}, "HEAD", t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the error of a path that does not exist is %v, want %v", err, fs.ErrNotExist)
	}
}

// The error of a revision and the note of a history say the same of what the person has to do.
func TestAShallowCloneWithoutTheRevisionGivesTheRemedyOfTheNoteOfItsHistory(t *testing.T) {
	t.Parallel()
	repository, clone := shopThatChanged(t), filepath.Join(realDirectory(t), "clone")
	git(t, repository, "clone", "--quiet", "--no-local", "--depth=1", repository, clone)

	_, err := runIn(analysis.Options{Path: clone, Present: present}, "HEAD~1", t.TempDir())

	if !errors.Is(err, churn.ErrShallow) {
		t.Fatalf("the error is %v, want %v", err, churn.ErrShallow)
	}
	_, remedy, _ := strings.Cut(err.Error(), "; ")
	notes := run(t, analysis.Options{Path: clone}).Manifest.Notes
	if !slices.ContainsFunc(notes, func(note manifest.Note) bool {
		return note.Name == "shallow-history" && strings.HasSuffix(note.Text, "; "+remedy+".")
	}) {
		t.Errorf("the notes are %+v, want that of the history to end with %q as the error of the revision", notes, remedy)
	}
}

func TestTheLinksAndTheSubmodulesOfARevisionAreToldWithHowMany(t *testing.T) {
	t.Parallel()
	repository := repositoryOf(t, map[string]string{
		"shop/go.mod": "module example.com/shop\n", "shop/a.go": "package shop\n", ".coupling.toml": "[analysis]\nexclude = ['shop/left/**']\n",
	})
	link, commit := objectOf(t, repository, "HEAD:shop/a.go"), objectOf(t, repository, "HEAD")
	add := func(mode, object string, files ...string) {
		for _, file := range files {
			git(t, repository, "update-index", "--add", "--cacheinfo", mode+","+object+","+file)
		}
	}
	tag := func(name string) {
		git(t, repository, "commit", "--quiet", "--message", name)
		git(t, repository, "tag", name)
	}
	// None of these is read when it is a file or a directory.
	add("120000", link, "shop/left/link.go", "shop/link_test.go", "shop/testdata/link.go", "shop/_old/link.go", "other/link.go")
	add("160000", commit, "shop/vendor/lib", "shop/.tools", "shop/left/lib", "other/lib")
	tag("none")
	add("120000", link, "shop/in/link.go")
	tag("one")
	add("120000", link, "shop/b.go", "shop/c.go")
	add("160000", commit, "shop/lib")
	tag("all")
	const reads = ", so the couplings in the code there are unknown."
	for revision, want := range map[string]string{
		"none": "", "one": "Not read of the revision: 1 link to a file (in/link.go)" + reads,
		"all": "Not read of the revision: 3 links to files (b.go, c.go, in/link.go) and 1 submodule (lib)" + reads,
	} {
		var got string
		for _, note := range runAt(t, analysis.Options{Path: filepath.Join(repository, "shop")}, revision).Manifest.Notes {
			if note.Name == "links-and-submodules" {
				got = note.Text
			}
		}

		if got != want {
			t.Errorf("of the revision %s the note says %q, want %q", revision, got, want)
		}
	}
}

// objectOf is the name that git gives to what this expression selects.
func objectOf(t *testing.T, repository, expression string) string {
	t.Helper()
	found, err := exec.Command("git", "-C", repository, "rev-parse", expression).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(found))
}
