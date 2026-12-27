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
		origin.Files = append(origin.Files, coupling.ArrivedFile{Path: path.Join(to, name), Was: path.Join(directory, name), IsChanged: true, IsCounted: true})
	}
	return []coupling.Origin{origin}
}

func TestThePackageThatFilesCameToHasTheirCommitsAndIsToldWhatItWouldHaveWithoutThem(t *testing.T) {
	const name = "commits-from-elsewhere"
	for of, test := range map[string]struct {
		change  func(t *testing.T, root string)
		at, pkg string
		want    *coupling.Arrival
		without int // the commits of the package, and the days, but for theirs
		says    string
	}{
		"all the files, in no commit": {change: func(t *testing.T, root string) {
			for _, file := range []string{"a", "b", "c"} {
				put(t, root, "desk/"+file+".go", "table/"+file+".go")
			}
		}, pkg: "table", want: &coupling.Arrival{Files: 3, From: from("./desk", "table", "a.go", "b.go", "c.go")},
			says: "./table, with all its 3 files from ./desk (3 with changes), has 7 commits (Medium), and would have 0 commits (Low) without them."},
		"one file of two, staged": {change: func(t *testing.T, root string) {
			put(t, root, "desk/a.go", "lamp/a.go")
			git(t, root, "add", "--all")
		}, pkg: "lamp", without: 1, want: &coupling.Arrival{Files: 2, From: from("./desk", "lamp", "a.go")},
			says: "./lamp, with 1 of its 2 files from ./desk (1 with changes), has 7 commits (Medium), and would have 1 commit (Low) without them."},
		"one file of two, beside a test that cannot be read": {change: func(t *testing.T, root string) {
			put(t, root, "desk/a.go", "lamp/a.go")
			if err := os.Symlink("nowhere", filepath.Join(root, "lamp", "a_test.go")); err != nil {
				t.Fatal(err)
			}
		}, pkg: "lamp", without: 1, want: &coupling.Arrival{Files: 2, From: from("./desk", "lamp", "a.go")},
			says: "./lamp, with 1 of its 2 files from ./desk (1 with changes), has 7 commits (Medium), and would have 1 commit (Low) without them."},
		"a file that makes no difference": {change: func(t *testing.T, root string) { put(t, root, "desk/b.go", "lamp/b.go") }, pkg: "lamp"},
		"a declared volatility": {change: func(t *testing.T, root string) {
			put(t, root, "desk/a.go", "lamp/a.go")
			write(t, filepath.Join(root, ".coupling.toml"), "[subdomains]\ncore = [\"lamp\"]\n")
		}, pkg: "lamp"},
		"from outside of what is analyzed": {change: func(t *testing.T, root string) { put(t, root, "desk/a.go", "door/a.go") }, at: "door", pkg: "door", without: 1,
			want: &coupling.Arrival{Files: 2, From: from("../desk", ".", "a.go")},
			says: "., with 1 of its 2 files from ../desk (1 with changes), has 7 commits (Medium), and would have 1 commit (Low) without them."},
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
			test.want.WithAll = coupling.VolatilityEvidence{HistoryRead: true, Commits: 7, Days: 7}
			test.want.Without = coupling.VolatilityEvidence{HistoryRead: true, Commits: test.without, Days: test.without}
			if !reflect.DeepEqual(traits.Arrival, test.want) || traits.Volatility != test.want.WithAll {
				t.Errorf("the package has %+v and %+v, want %+v", traits.Volatility, traits.Arrival, test.want)
			}
		})
	}
}

// Without the texts nobody can tell whether a file that came with changes is the one that another directory lost. With the commits that it
// may have had there the package would be another, so how volatile it is cannot be known, and it is not taken as the stable one that it seems.
func TestInAPartialCloneAPackageThatMayHaveMovedHasNoVolatilityThatIsKnown(t *testing.T) {
	t.Parallel()
	root := busyHall(t)
	put(t, root, "desk/a.go", "lamp/a.go")
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "moves")
	git(t, root, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(realDirectory(t), "clone")
	git(t, root, "clone", "--quiet", "--no-local", "--filter=blob:none", root, clone)
	git(t, clone, "remote", "remove", "origin")

	got := run(t, analysis.Options{Path: clone, Present: present})

	traits, _ := got.Project.Traits(coupling.Package{ImportPath: "example.com/hall/lamp", ModulePath: "example.com/hall"})
	if of := traits.Volatility; of.Volatility() != coupling.UnknownVolatility || of.Commits != 2 || !of.HistoryCut || traits.Arrival != nil {
		t.Errorf("the package has %+v and %+v, want 2 commits as the least of an unknown volatility", of, traits.Arrival)
	}
	if noteNamed(got.Manifest, "files-from-elsewhere-not-compared") == "" || !strings.Contains(noteNamed(got.Manifest, "volatility-unknown"), "./lamp") {
		t.Errorf("the notes are %+v, want that files were not compared and that the volatility of ./lamp is not known", got.Manifest.Notes)
	}
}
