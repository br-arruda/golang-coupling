package relocated_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/relocated"
)

// side has these files, by their paths from its root, read as one of the two forms of a project. A path with "gen" is of a file that a tool
// wrote.
func side(t *testing.T, files map[string]string) relocated.Side {
	t.Helper()
	root := t.TempDir()
	packages := map[string]*discovery.Package{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("package p\n\n"+files[name]), 0o600); err != nil {
			t.Fatal(err)
		}
		pkg := packages[filepath.Dir(file)]
		if pkg == nil {
			pkg = &discovery.Package{Dir: filepath.Dir(file)}
			packages[pkg.Dir] = pkg
		}
		pkg.Files = append(pkg.Files, discovery.File{Path: file, Generated: filepath.Base(name) == "gen.go"})
	}
	found := &discovery.Discovery{Root: root}
	for _, each := range packages {
		found.Packages = append(found.Packages, *each)
	}
	return relocated.Side{Found: found, Root: root}
}

// told is how a test writes the moves: "now < was", and with a plus for one that is joined with others.
func told(moves coupling.InferredMoves) []string {
	var all []string
	for _, each := range moves.Packages {
		all = append(all, each.Now+" < "+each.Was)
	}
	for _, each := range moves.Joined {
		all = append(all, each.Now+" + "+each.Was)
	}
	return all
}

// functions are as many as the names, each with its own words in its body.
func functions(names ...string) string {
	text := ""
	for _, each := range names {
		text += fmt.Sprintf("func %s() { %s1(%s2) }\n\n", each, each, each)
	}
	return text
}

func TestAPackageIsTheOneWithWhichItSharesMostOfWhatTheSmallerDeclares(t *testing.T) {
	const five = "func A(x, y T) { %[1]s() }\nfunc B(x, y T) { %[1]s() }\nfunc C(x, y T) { %[1]s() }\nfunc D(x, y T) { %[1]s() }\n"
	for name, test := range map[string]struct {
		was, is map[string]string
		want    []string
	}{
		"whole": {map[string]string{"a/a.go": functions("A", "B")}, map[string]string{"b/b.go": functions("A", "B")}, []string{"b < a"}},
		"with another name for what it imports, other comments and another layout": {
			map[string]string{"a/a.go": "import \"x/shop\"\n\n// A pays.\nfunc A() { shop.Pay(1, 2) }\n"},
			map[string]string{"b/b.go": "import s \"x/shop\"\n\nfunc A() {\n\t// it pays\n\ts.Pay(1,\n\t\t2,\n\t)\n}\n"}, []string{"b < a"},
		},
		"that grew":            {map[string]string{"a/a.go": functions("A")}, map[string]string{"b/b.go": functions("A", "B", "C", "D")}, []string{"b < a"}},
		"one of half":          {map[string]string{"a/a.go": functions("A", "B")}, map[string]string{"b/b.go": functions("A", "C")}, nil},
		"one of a little more": {map[string]string{"a/a.go": functions("A", "B", "C")}, map[string]string{"b/b.go": functions("A", "B", "D")}, []string{"b < a"}},
		"another with the same names": {
			map[string]string{"a/a.go": "func Run() { x := One; y(x) }\n"}, map[string]string{"b/a.go": "func Run() { x := Two; y(x) }\n"}, nil,
		},
		"changed in each of four": {map[string]string{"a/a.go": fmt.Sprintf(five, "one")}, map[string]string{"b/a.go": fmt.Sprintf(five, "two")}, nil},
		"changed in each of five": {
			map[string]string{"a/a.go": fmt.Sprintf(five, "one") + "type E struct{ X T }"},
			map[string]string{"b/a.go": fmt.Sprintf(five, "two") + "type E struct{ X U }"}, []string{"b < a"},
		},
		"with five names and nothing else": {
			map[string]string{"a/a.go": functions("A", "B", "C", "D", "E")},
			map[string]string{"b/a.go": "func A() { a(b, c) }\nfunc B() { d(e, f) }\nfunc C() { g(h, i) }\nfunc D() { j(k, l) }\nfunc E() { m(n, o) }\n"}, nil,
		},
		"with another kind":    {map[string]string{"a/a.go": "type A int\n"}, map[string]string{"b/a.go": "const A int\n"}, nil},
		"by what a tool wrote": {map[string]string{"a/gen.go": functions("A", "B")}, map[string]string{"b/gen.go": functions("A", "B")}, nil},
		"by the name of what each gives from another": {
			map[string]string{"a/a.go": "import \"x/shop\"\n\nvar New = shop.New\n"}, map[string]string{"b/a.go": "import \"x/post\"\n\nvar New = post.New\n"}, nil,
		},
		"copied": {
			map[string]string{"a/a.go": functions("A", "B"), "a/c.go": functions("C")}, map[string]string{"a/a.go": functions("A", "B"), "b/a.go": functions("A", "B")}, nil,
		},
		"out of one that stays": {
			map[string]string{"a/a.go": functions("A", "B"), "a/c.go": functions("C")}, map[string]string{"a/a.go": functions("A", "B"), "b/c.go": functions("C")},
			[]string{"b < a"},
		},
		"with another in its place": {
			map[string]string{"a/a.go": functions("A", "B", "New")}, map[string]string{"b/a.go": functions("A", "B", "New"), "a/x.go": functions("X", "Y")}, []string{"b < a"},
		},
		"each in the place of the other": {
			map[string]string{"a/a.go": functions("A", "B"), "b/b.go": functions("C", "D")}, map[string]string{"b/a.go": functions("A", "B"), "a/b.go": functions("C", "D")},
			[]string{"a < b", "b < a"},
		},
		"split": {
			map[string]string{"a/a.go": functions("A", "B", "C")}, map[string]string{"b/a.go": functions("A", "B"), "c/c.go": functions("C")}, []string{"b < a", "c < a"},
		},
		"joined": {
			map[string]string{"a/a.go": functions("A", "B"), "b/b.go": functions("C")}, map[string]string{"c/a.go": functions("A", "B", "C")}, []string{"c < a", "c + b"},
		},
		"joined with one that was there": {
			map[string]string{"a/a.go": functions("A", "B"), "b/b.go": functions("C")}, map[string]string{"b/b.go": functions("C"), "b/a.go": functions("A", "B")},
			[]string{"b + a"},
		},
		"like one that was there and got a file": {
			map[string]string{"a/a.go": functions("A", "B"), "b/b.go": functions("A", "B")},
			map[string]string{"b/b.go": functions("A", "B"), "b/c.go": functions("C")}, nil,
		},
		"each of three that are alike": {
			map[string]string{"p/x/a.go": functions("A"), "p/y/a.go": functions("A"), "p/z/a.go": functions("A")},
			map[string]string{"q/x/a.go": functions("A"), "q/w/a.go": functions("A"), "q/z/a.go": functions("A")}, []string{"q/w < p/y", "q/x < p/x", "q/z < p/z"},
		},
		"of a family that has something of its own": {
			map[string]string{"p/a.go": functions("A", "B", "Pay"), "q/a.go": functions("A", "B", "Send")},
			map[string]string{"r/a.go": functions("A", "B", "Sort", "Find"), "s/a.go": functions("A", "Send")}, []string{"s < q"},
		},
		"of a family of which another member stays": {
			map[string]string{"p/a.go": functions("A", "B", "Pay"), "q/a.go": functions("A", "B", "Send")},
			map[string]string{"q/a.go": functions("A", "B", "Send"), "r/a.go": functions("A", "B", "Sort")}, nil,
		},
		"of a family of which another member stays, with all that the one that is gone had and more": {
			map[string]string{"p/a.go": functions("A", "B"), "q/a.go": functions("A", "B", "Send")},
			map[string]string{"q/a.go": functions("A", "B", "Send"), "r/a.go": functions("A", "B", "Sort")}, nil,
		},
		"of a family of which another member stays, moved with something of its own": {
			map[string]string{"p/a.go": functions("A", "Pay", "Bill", "Tax"), "q/a.go": functions("A", "Send")},
			map[string]string{"q/a.go": functions("A", "Send"), "r/a.go": functions("A", "Pay", "Bill", "Tax", "Sum")}, []string{"r < p"},
		},
		"whole, and as one that stays": {
			map[string]string{"p/a.go": functions("A", "B"), "q/a.go": functions("A", "B")},
			map[string]string{"q/a.go": functions("A", "B"), "r/a.go": functions("A", "B")}, []string{"r < p"},
		},
		"with an error of syntax": {map[string]string{"a/a.go": "func A() {"}, map[string]string{"b/a.go": "func A() {"}, nil},
	} {
		if got := told(relocated.Between(side(t, test.was), side(t, test.is))); !slices.Equal(got, test.want) {
			t.Errorf("%s: the moves are %q, want %q", name, got, test.want)
		}
	}
}

func TestAMoveHasWhatItRestsOn(t *testing.T) {
	was := map[string]string{"a/a.go": functions("A", "B", "C") + "type T struct{ X int }\n\nfunc (t *T) M() {}\n\nfunc (l L[K]) M() {}\n", "a/gen.go": functions("G")}
	is := map[string]string{"b/a.go": functions("A", "B") + "func C() { other() }\n\ntype T struct{ X int }\n\nfunc (t *T) M() {}\n"}

	got := relocated.Between(side(t, was), side(t, is))

	want := coupling.InferredMove{PackageMove: coupling.PackageMove{Was: "a", Now: "b"}, Resemblance: coupling.Resemblance{Had: 6, Has: 5, Both: 5, Same: 4}}
	if len(got.Packages) != 1 || got.Packages[0] != want {
		t.Errorf("the moves are %+v, want %+v", got, want)
	}
}
