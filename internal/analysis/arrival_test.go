package analysis_test

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

// busyHall is hall with six commits more of desk, which make its volatility Medium.
func busyHall(t *testing.T) string {
	t.Helper()
	root := realDirectory(t)
	gittest.Init(t, root)
	commits := []gittest.Commit{{At: present.AddDate(0, -2, 0), Files: hall}}
	for day := range 6 {
		commits = append(commits, gittest.Commit{At: present.AddDate(0, 0, day-30), Files: map[string]string{
			"desk/a.go": fmt.Sprintf("package desk\n\n// A is the version %d.\nfunc A() {}\n", day)}})
	}
	gittest.Import(t, root, commits...)
	gittest.CheckOut(t, root)
	return root
}

// from is a directory with the files that came from it to another one, with another package clause.
func from(directory, to string, names ...string) []coupling.Origin {
	origin := coupling.Origin{Directory: directory}
	for _, name := range names {
		origin.Files = append(origin.Files, coupling.ArrivedFile{Path: path.Join(to, name), Was: path.Join(directory, name), IsChanged: true})
	}
	return []coupling.Origin{origin}
}

func TestAPackageIsToldTheVolatilityThatItWouldHaveWithWhatItsFilesDidWhereTheyCameFrom(t *testing.T) {
	const name = "files-from-elsewhere"
	for of, test := range map[string]struct {
		change  func(t *testing.T, root string)
		at, pkg string
		want    *coupling.Arrival
		says    string
	}{
		"all the files, in no commit": {change: func(t *testing.T, root string) {
			for _, file := range []string{"a", "b", "c"} {
				put(t, root, "desk/"+file+".go", "table/"+file+".go")
			}
		}, pkg: "table", want: &coupling.Arrival{Files: 3, From: from("./desk", "table", "a.go", "b.go", "c.go")},
			says: "./table, with all its 3 files from ./desk (3 with changes), has 0 commits (Low), and would have 7 commits (Medium)."},
		"one file of two, staged": {change: func(t *testing.T, root string) {
			put(t, root, "desk/a.go", "lamp/a.go")
			git(t, root, "add", "--all")
		}, pkg: "lamp", want: &coupling.Arrival{Files: 2, From: from("./desk", "lamp", "a.go")},
			says: "./lamp, with 1 of its 2 files from ./desk (1 with changes), has 1 commit (Low), and would have 7 commits (Medium)."},
		"one file of two, beside a test that cannot be read": {change: func(t *testing.T, root string) {
			put(t, root, "desk/a.go", "lamp/a.go")
			if err := os.Symlink("nowhere", filepath.Join(root, "lamp", "a_test.go")); err != nil {
				t.Fatal(err)
			}
		}, pkg: "lamp", want: &coupling.Arrival{Files: 2, From: from("./desk", "lamp", "a.go")},
			says: "./lamp, with 1 of its 2 files from ./desk (1 with changes), has 1 commit (Low), and would have 7 commits (Medium)."},
		"a file that makes no difference": {change: func(t *testing.T, root string) { put(t, root, "desk/b.go", "lamp/b.go") }, pkg: "lamp"},
		"a declared volatility": {change: func(t *testing.T, root string) {
			put(t, root, "desk/a.go", "lamp/a.go")
			write(t, filepath.Join(root, ".coupling.toml"), "[subdomains]\ncore = [\"lamp\"]\n")
		}, pkg: "lamp"},
		"from outside of what is analyzed": {change: func(t *testing.T, root string) { put(t, root, "desk/a.go", "door/a.go") }, at: "door", pkg: "door",
			want: &coupling.Arrival{Files: 2, From: from("../desk", ".", "a.go")},
			says: "., with 1 of its 2 files from ../desk (1 with changes), has 1 commit (Low), and would have 7 commits (Medium)."},
	} {
		t.Run(of, func(t *testing.T) {
			root := busyHall(t)
			test.change(t, root)

			got, err := analysis.Run(analysis.Options{Path: filepath.Join(root, test.at), Present: present})

			if err != nil {
				t.Fatal(err)
			}
			traits, _ := got.Project.Traits(coupling.Package{ImportPath: "example.com/hall/" + test.pkg, ModulePath: "example.com/hall"})
			if note := noteNamed(got.Manifest, name); test.want == nil {
				if traits.Arrival != nil || note != "" {
					t.Errorf("the package has %+v and the note is %q, want nothing", traits.Arrival, note)
				}
				return
			} else if !strings.Contains(note, test.says) {
				t.Errorf("the note is\n%s\nwant in it\n%s", note, test.says)
			}
			test.want.Volatility = traits.Volatility
			test.want.Volatility.Commits, test.want.Volatility.Days = 7, 7
			if !reflect.DeepEqual(traits.Arrival, test.want) {
				t.Errorf("the package has %+v, want %+v", traits.Arrival, test.want)
			}
		})
	}
}
