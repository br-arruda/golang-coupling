package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

const module = "example.com/shop"

func TestAPackageIsDescribedWithWhatIsDeclaredAndWithItsCommits(t *testing.T) {
	root := directoryWith(t, ".coupling.toml", `
[analysis]
prelude_packages = ["log"]
[subdomains]
core = ["pricing"]
[volatility]
medium = ["log"]
high = ["pricing"]
`)
	project := projectIn(t, root, ".", "pricing", "log")
	history := churn.History{Root: root, DirectoryCommits: map[string]int{".": 7, "pricing": 3, "other": 9},
		DirectoryDays: map[string]int{".": 5, "pricing": 2, "other": 8}}

	analysis.DescribeVolatility(project, load(t, root), history, nil)

	wantTraits(t, project, root, ".", false, coupling.VolatilityEvidence{HistoryRead: true, Commits: 7, Days: 5})
	wantTraits(t, project, root, "pricing", false, coupling.VolatilityEvidence{
		Subdomain: coupling.Core, Override: coupling.HighVolatility, HistoryRead: true, Commits: 3, Days: 2,
	})
	wantTraits(t, project, root, "log", true, coupling.VolatilityEvidence{Override: coupling.MediumVolatility, HistoryRead: true})
}

func TestAPackageWithNoKnownDirectoryIsLeftAsItIs(t *testing.T) {
	root := directoryWith(t, ".coupling.toml", "[subdomains]\ncore = ['**']\n")
	project := projectIn(t, root)
	described, undescribed := packageOf("described"), packageOf("undescribed")
	want := coupling.Traits{Functions: 12, Volatility: coupling.VolatilityEvidence{Override: coupling.LowVolatility}}
	project.AddPackage(described)
	project.AddPackage(undescribed)
	project.Describe(described, want)

	analysis.DescribeVolatility(project, load(t, root), churn.History{Root: root}, nil)

	if got, _ := project.Traits(described); !reflect.DeepEqual(got, want) {
		t.Errorf("of a package with no directory the project knows %+v, want %+v", got, want)
	}
	if got, known := project.Traits(undescribed); known {
		t.Errorf("a package that was not described is now %+v", got)
	}
}

func TestTheCommitsOfAPackageThatTheHistoryDoesNotCoverAreNotKnown(t *testing.T) {
	root := directoryWith(t, "go.mod", "module "+module+"\n")
	repository := filepath.Join(root, "repository")
	project := projectIn(t, root, "repository", "repository/covered", "outside", "repository/nested/store", "repository/removed")
	// A submodule has a file with this name, and a clone a directory.
	write(t, filepath.Join(repository, "nested", ".git"), "gitdir: elsewhere\n")
	if err := os.Remove(filepath.Join(repository, "removed")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repository, ".git"), "gitdir: elsewhere\n")

	analysis.DescribeVolatility(project, load(t, root), churn.History{Root: repository}, nil)

	for _, covered := range []string{"repository", "repository/covered"} {
		wantTraits(t, project, root, covered, false, coupling.VolatilityEvidence{HistoryRead: true})
	}
	for _, notCovered := range []string{"outside", "repository/nested/store", "repository/removed"} {
		wantTraits(t, project, root, notCovered, false, coupling.VolatilityEvidence{})
	}
}

func TestWithNoHistoryOnlyADeclaredVolatilityIsKnown(t *testing.T) {
	for _, reason := range []error{churn.ErrNoRepository, churn.ErrNoGit, fmt.Errorf("%w: the words of git", churn.ErrGitFailed)} {
		root := directoryWith(t, ".coupling.toml", "[subdomains]\ncore = ['pricing']\n")
		project := projectIn(t, root, "pricing", "store")

		analysis.DescribeVolatility(project, load(t, root), churn.History{Root: root}, reason)

		wantTraits(t, project, root, "pricing", false, coupling.VolatilityEvidence{Subdomain: coupling.Core})
		wantTraits(t, project, root, "store", false, coupling.VolatilityEvidence{})
		if traits, _ := project.Traits(packageOf("store")); traits.Volatility.Volatility() != coupling.UnknownVolatility {
			t.Errorf("a package with no evidence is %s, want Unknown", traits.Volatility.Volatility())
		}
	}
}

func TestTheCommitsOfAShallowCloneAreALowerBound(t *testing.T) {
	root := directoryWith(t, ".coupling.toml", "")
	project := projectIn(t, root, "busy", "store")
	history := churn.History{Root: root, Edges: 2, DirectoryCommits: map[string]int{"busy": 26, "store": 25}}

	analysis.DescribeVolatility(project, load(t, root), history, nil)

	wantTraits(t, project, root, "busy", false, coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 26})
	wantTraits(t, project, root, "store", false, coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 25})
	for directory, want := range map[string]coupling.Volatility{"busy": coupling.HighVolatility, "store": coupling.UnknownVolatility} {
		if traits, _ := project.Traits(packageOf(directory)); traits.Volatility.Volatility() != want {
			t.Errorf("%s is %s, want %s", directory, traits.Volatility.Volatility(), want)
		}
	}
}

func TestAHistoryMadeMostlyOfWideCommitsGivesNoVolatility(t *testing.T) {
	for _, test := range []struct {
		wide, counted int
		isEvidence    bool
	}{{0, 0, true}, {5, 5, true}, {6, 5, false}, {6, 4, false}, {10, 0, false}} {
		root := directoryWith(t, ".coupling.toml", "[subdomains]\ncore = ['pricing']\n[volatility]\nlow = ['log']\n")
		project := projectIn(t, root, "pricing", "log", "store")
		history := churn.History{Root: root, Wide: test.wide, Counted: test.counted, DirectoryCommits: map[string]int{"pricing": 3, "store": 4}}

		analysis.DescribeVolatility(project, load(t, root), history, nil)

		pricing, log, store := coupling.VolatilityEvidence{Subdomain: coupling.Core}, coupling.VolatilityEvidence{Override: coupling.LowVolatility}, coupling.VolatilityEvidence{}
		if test.isEvidence {
			pricing.HistoryRead, log.HistoryRead, store.HistoryRead = true, true, true
			pricing.Commits, store.Commits = 3, 4
		}
		wantTraits(t, project, root, "pricing", false, pricing)
		wantTraits(t, project, root, "log", false, log)
		wantTraits(t, project, root, "store", false, store)
	}
}

// directoryWith makes a temporary directory with one file, and gives its path.
func directoryWith(t *testing.T, file, content string) string {
	t.Helper()
	return directoryOf(t, map[string]string{file: content})
}

// realDirectory makes a temporary directory and gives its path with no link in it, as the history of git names it.
func realDirectory(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// projectIn makes a module with a package in each of these directories, described as after the reading of the code.
func projectIn(t *testing.T, root string, directories ...string) *coupling.Project {
	t.Helper()
	project := coupling.NewProject(module)
	for _, directory := range directories {
		full := filepath.Join(root, filepath.FromSlash(directory))
		if err := os.MkdirAll(full, 0o750); err != nil {
			t.Fatal(err)
		}
		project.AddPackage(packageOf(directory))
		project.Describe(packageOf(directory), read(full))
	}
	return project
}

func packageOf(directory string) coupling.Package {
	if directory == "." {
		return coupling.Package{ImportPath: module, ModulePath: module}
	}
	return coupling.Package{ImportPath: module + "/" + directory, ModulePath: module}
}

// read is what the reading of the code learned of the package in a directory.
func read(directory string) coupling.Traits {
	return coupling.Traits{Directory: directory, Command: true, Functions: 12, Types: 3}
}

func load(t *testing.T, analyzed string) *config.Config {
	t.Helper()
	settings, err := config.Load(analyzed, "")
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func wantTraits(t *testing.T, project *coupling.Project, root, directory string, prelude bool, evidence coupling.VolatilityEvidence) {
	t.Helper()
	want := read(filepath.Join(root, filepath.FromSlash(directory)))
	want.Prelude, want.Volatility = prelude, evidence
	if got, _ := project.Traits(packageOf(directory)); !reflect.DeepEqual(got, want) {
		t.Errorf("of the package in %q the project knows\n%+v, want\n%+v", directory, got, want)
	}
}

// Nothing tells what a commit changed in a directory that was not read, so the wide ones are of its evidence as well.
func TestTheEvidenceOfAPackageWithTwoCandidatesIsTheOneOfTheMostVolatileWithItsWideCommits(t *testing.T) {
	root := directoryWith(t, ".coupling.toml", "[subdomains]\ngeneric = ['xa']\n")
	dep := packageOf("dep")
	for wide, want := range map[int]coupling.VolatilityEvidence{
		6: {HistoryRead: true, Commits: 9, Days: 2},
		7: {}, // most of the commits are wide, so the history is no evidence, and nothing is known of the second
	} {
		project := projectIn(t, root)
		project.DescribeNotRead(dep, coupling.Traits{Candidates: []string{filepath.Join(root, "xa"), filepath.Join(root, "xb")}})
		history := churn.History{Root: root, Wide: wide, Counted: 6, DirectoryCommits: map[string]int{"xb": 3}, DirectoryDays: map[string]int{"xb": 2},
			WideDirectoryCommits: map[string]int{"xb": 6}}

		analysis.DescribeVolatility(project, load(t, root), history, nil)

		if got, _ := project.Traits(dep); got.Volatility != want {
			t.Errorf("with %d wide commits the evidence is %+v, want %+v", wide, got.Volatility, want)
		}
	}
}
