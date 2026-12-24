package output

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestTheDirectoriesOfThePanelHoldThePackagesAndTheDirectoriesBelowThem(t *testing.T) {
	for _, test := range []struct {
		name     string
		packages []string
		want     []string
	}{
		{"a directory with one package below is that package",
			[]string{"cmd/shop", "internal/order", "internal/web"},
			[]string{"(3): cmd/shop=cmd/shop internal=internal/", "internal(2): order=internal/order web=internal/web"}},
		{"a directory with a package and others below has its own package first",
			[]string{"store", "store/memory", "web"},
			[]string{"(3): store=store/ web=web", "store(2): .=store memory=store/memory"}},
		{"a directory that only leads to another is told with it",
			[]string{"a/b/c/one", "a/b/c/two", "z"},
			[]string{"(3): a/b/c=a/b/c/ z=z", "a/b/c(2): one=a/b/c/one two=a/b/c/two"}},
		{"what leads to every package is told from the first page",
			[]string{"internal/order", "internal/web"},
			[]string{"(2): internal/order=internal/order internal/web=internal/web"}},
		{"the package of the analyzed directory", []string{"", "order"}, []string{"(2): .=. order=order"}},
		{"only the package of the analyzed directory", []string{""}, []string{"(1): .=."}},
		{"no package", nil, []string{"(0):"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := directoriesTold(t, projectWith(test.packages...)); !slices.Equal(got, test.want) {
				t.Errorf("the directories are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(test.want, "\n"))
			}
		})
	}
}

// A directory and what it depends on are told from where their paths part, which is a row that the person sees in the same
// table as the directory. Its numbers are of packages, each counted once.
func TestADirectoryOfThePanelSaysOnWhatItDependsAndWhatDependsOnIt(t *testing.T) {
	project := projectWith("cmd/shop", "internal/order", "internal/order/tax", "internal/store", "internal/store/sql", "internal/web")
	for _, tied := range [][2]string{
		{"cmd/shop", "internal/web"}, {"cmd/shop", "internal/order"},
		{"internal/order", "internal/order/tax"}, // inside the directory
		{"internal/order", "internal/store"}, {"internal/order/tax", "internal/store"}, {"internal/order", "internal/store/sql"},
		{"internal/order", "internal/web"},
		{"internal/web", "internal/order"},
	} {
		refer(project, in(tied[0]), in(tied[1]), coupling.Call)
	}

	got := directoriesOf(t, project)

	for path, want := range map[string]string{
		"":               "out 0: / in 0:",
		"internal":       "out 0: / in 1: cmd/shop=1",
		"internal/order": "out 3: internal/store/=2 internal/web=1 / in 2: cmd/shop=1 internal/web=1",
		"internal/store": "out 0: / in 2: internal/order/=2",
	} {
		if told := got.tied(path); told != want {
			t.Errorf("of %q the couplings are %q, want %q", path, told, want)
		}
	}
}

func TestAPackageThatWasNotReadIsInItsDirectoryAndNotInItsCount(t *testing.T) {
	project := projectWith("internal/order", "internal/web")
	refer(project, in("internal/order"), in("internal/store"), coupling.Call)
	project.Describe(in("internal/store"), coupling.Traits{Directory: directoryOf(in("internal/store"))})

	want := []string{"(2): internal/order=internal/order internal/store=internal/store internal/web=internal/web"}
	if got := directoriesTold(t, project); !slices.Equal(got, want) {
		t.Errorf("the directories are %q, want %q", got, want)
	}
	if told := directoriesOf(t, project).Directories[0].NotRead; told != 1 {
		t.Errorf("%d packages are told as not read, want 1", told)
	}
}

func TestTheDocumentOfThePanelIsTheSameOnEveryRun(t *testing.T) {
	want := written(t, panelOf(shop()))
	for range 20 {
		if got := written(t, panelOf(shop())); got != want {
			t.Fatalf("the document is\n%s\nand it was\n%s", got, want)
		}
	}
}

// projectWith is a project that has the packages of these directories.
func projectWith(directories ...string) *coupling.Project {
	project := analyzed(module)
	for _, directory := range directories {
		pkg := in(directory)
		if directory == "" {
			pkg.ImportPath = module
		}
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg)})
	}
	return project
}

type toldPlace struct {
	Label     string `json:"label"`
	Package   *int   `json:"package"`
	Directory *int   `json:"directory"`
	Packages  int    `json:"packages"`
}

type toldPanel struct {
	Packages []struct {
		Path string `json:"path"`
	} `json:"packages"`
	Directories []struct {
		Path       string      `json:"path"`
		Packages   int         `json:"packages"`
		NotRead    int         `json:"not_read"`
		Entries    []toldPlace `json:"entries"`
		Out        int         `json:"couplings_out"`
		In         int         `json:"couplings_in"`
		DependsOn  []toldPlace `json:"depends_on"`
		Dependents []toldPlace `json:"depended_on_by"`
	} `json:"directories"`
}

func directoriesOf(t *testing.T, project *coupling.Project) toldPanel {
	t.Helper()
	var panel toldPanel
	if err := json.Unmarshal([]byte(written(t, panelOf(project))), &panel); err != nil {
		t.Fatal(err)
	}
	return panel
}

// path is the one of the place, with a "/" at the end when it is a directory of the list.
func (p toldPanel) path(at toldPlace) string {
	if at.Package != nil {
		return p.Packages[*at.Package].Path
	}
	return p.Directories[*at.Directory].Path + "/"
}

func directoriesTold(t *testing.T, project *coupling.Project) []string {
	t.Helper()
	panel := directoriesOf(t, project)
	var told []string
	for _, each := range panel.Directories {
		line := fmt.Sprintf("%s(%d):", each.Path, each.Packages)
		for _, entry := range each.Entries {
			line += " " + entry.Label + "=" + panel.path(entry)
		}
		told = append(told, line)
	}
	return told
}

func (p toldPanel) tied(path string) string {
	for _, each := range p.Directories {
		if each.Path == path {
			list := func(places []toldPlace) (text string) {
				for _, at := range places {
					text += fmt.Sprintf(" %s=%d", p.path(at), at.Packages)
				}
				return text
			}
			return fmt.Sprintf("out %d:%s / in %d:%s", each.Out, list(each.DependsOn), each.In, list(each.Dependents))
		}
	}
	return "no such directory"
}
