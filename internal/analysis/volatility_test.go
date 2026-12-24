package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	history := churn.History{Root: root, DirectoryCommits: map[string]int{".": 7, "pricing": 3, "other": 9}}

	analysis.DescribeVolatility(project, load(t, root), history, nil)

	wantTraits(t, project, root, ".", false, coupling.VolatilityEvidence{HistoryRead: true, Commits: 7})
	wantTraits(t, project, root, "pricing", false, coupling.VolatilityEvidence{
		Subdomain: coupling.Core, Override: coupling.HighVolatility, HistoryRead: true, Commits: 3,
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

	if got, _ := project.Traits(described); got != want {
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

func TestWithNoHistoryOnlyADeclaredVolatilityIsKnownAndTheReasonIsTold(t *testing.T) {
	for _, reason := range []error{churn.ErrNoRepository, churn.ErrNoGit, fmt.Errorf("%w: the words of git", churn.ErrGitFailed)} {
		root := directoryWith(t, ".coupling.toml", "[subdomains]\ncore = ['pricing']\n")
		project := projectIn(t, root, "pricing", "store")

		sources := analysis.DescribeVolatility(project, load(t, root), churn.History{Root: root}, reason)

		if sources.NoHistory != reason {
			t.Errorf("the reason told is %v, want %v", sources.NoHistory, reason)
		}
		wantTraits(t, project, root, "pricing", false, coupling.VolatilityEvidence{Subdomain: coupling.Core})
		wantTraits(t, project, root, "store", false, coupling.VolatilityEvidence{})
		if traits, _ := project.Traits(packageOf("store")); traits.Volatility.Volatility() != coupling.UnknownVolatility {
			t.Errorf("a package with no evidence is %s, want Unknown", traits.Volatility.Volatility())
		}
	}
}

func TestTheCommitsOfAShallowCloneAreALowerBoundAndItsEdgeIsTold(t *testing.T) {
	root := directoryWith(t, ".coupling.toml", "")
	project := projectIn(t, root, "busy", "store")
	history := churn.History{Root: root, Edges: 2, DirectoryCommits: map[string]int{"busy": 26, "store": 25}}

	sources := analysis.DescribeVolatility(project, load(t, root), history, nil)

	if sources.Edges != 2 {
		t.Errorf("the answer tells %d commits at the edge, want 2", sources.Edges)
	}
	wantTraits(t, project, root, "busy", false, coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 26})
	wantTraits(t, project, root, "store", false, coupling.VolatilityEvidence{HistoryRead: true, HistoryCut: true, Commits: 25})
	for directory, want := range map[string]coupling.Volatility{"busy": coupling.HighVolatility, "store": coupling.UnknownVolatility} {
		if traits, _ := project.Traits(packageOf(directory)); traits.Volatility.Volatility() != want {
			t.Errorf("%s is %s, want %s", directory, traits.Volatility.Volatility(), want)
		}
	}
}

func TestThePatternsThatSelectNoPackageOfTheProjectAreTold(t *testing.T) {
	root := directoryWith(t, ".coupling.toml", "[subdomains]\ncore = ['pricing', 'gone']\n[volatility]\nlow = ['store', 'old/**']\n")
	project := projectIn(t, root, "pricing", "store")

	sources := analysis.DescribeVolatility(project, load(t, root), churn.History{}, churn.ErrNoRepository)

	want := []config.Pattern{{Key: "subdomains.core", Pattern: "gone"}, {Key: "volatility.low", Pattern: "old/**"}}
	if !slices.Equal(sources.Unmatched, want) {
		t.Errorf("the patterns told are %v, want %v", sources.Unmatched, want)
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
	if got, _ := project.Traits(packageOf(directory)); got != want {
		t.Errorf("of the package in %q the project knows\n%+v, want\n%+v", directory, got, want)
	}
}
