package source_test

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// usesByDirectory lists what the packages of a project refer to in the others, each package by its directory.
func usesByDirectory(t *testing.T, reading *source.Reading) []string {
	t.Helper()
	var all []string
	for _, each := range reading.Project.Couplings() {
		for _, reference := range each.References {
			all = append(all, strings.TrimSpace(reading.Project.DisplayName(each.Source)+" -> "+reading.Project.DisplayName(each.Target)+" "+reference.Name))
		}
	}
	slices.Sort(all)
	return all
}

// Two modules of one project may have one path, as a copy of a module has. In Go a package is known by its import path only inside one
// build, so an import is of the module of the package that imports and, from another module, of the one that the build takes.
func TestAnImportIsOfTheModuleThatTheBuildTakes(t *testing.T) {
	const module, use = "module ex.com/m\n", "package use\n\nimport \"ex.com/m/state\"\n\nfunc Set() { state.V = 1 }\n"
	state := func(names string) string { return "package state\n\nvar " + names + " int\n" }
	for name, test := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"in its own module": {
			map[string]string{"b/use/use.go": use},
			[]string{"./b/use -> ./b/state V"},
		},
		"in its own module, with what that one lacks": {
			map[string]string{"a/state/state.go": "", "a/use/use.go": use},
			[]string{"./a/use -> ex.com/m(a)/state V"},
		},
		"by a replace": {
			map[string]string{"c/go.mod": "module ex.com/c\n\nrequire ex.com/m v1.0.0\n\nreplace ex.com/m => ../b\n", "c/use/use.go": use},
			[]string{"./c/use -> ./b/state V"},
		},
		"by a go.work": {
			map[string]string{"c/go.mod": "module ex.com/c\n", "c/use/use.go": use, "c/go.work": "use (\n\t.\n\t../b\n)\n"},
			[]string{"./c/use -> ./b/state V"},
		},
		"by a replace of the go.work, before that of the go.mod": {
			map[string]string{"c/go.mod": "module ex.com/c\n\nrequire ex.com/m v1.0.0\n\nreplace ex.com/m => ../a\n", "c/use/use.go": use,
				"c/go.work": "use .\n\nreplace ex.com/m => ../b\n"},
			[]string{"./c/use -> ./b/state V"},
		},
		"by a replace of what is not required, which Go names as what is lacking": {
			map[string]string{"c/go.mod": "module ex.com/c\n\nreplace ex.com/m => ../b\n", "c/use/use.go": use},
			[]string{"./c/use -> ./b/state V"},
		},
		"by a replace of the go.work of what is not required, before that of the go.mod": {
			map[string]string{"c/go.mod": "module ex.com/c\n\nreplace ex.com/m => ../a\n", "c/use/use.go": use, "c/go.work": "use .\n\nreplace ex.com/m => ../b\n"},
			[]string{"./c/use -> ./b/state V"},
		},
		"by a replace, with what that one lacks": {
			map[string]string{"b/state/state.go": "", "b/b.go": "package b\n", "c/go.mod": "module ex.com/c\n\nrequire ex.com/m v1.0.0\n\nreplace ex.com/m => ../b\n", "c/use/use.go": use},
			[]string{"./c/use -> ex.com/m(b)/state V"},
		},
		"by the only module that is required, of two with the package": {
			map[string]string{"b/go.mod": "module ex.com/m/state\n", "b/state/state.go": "", "b/state.go": state("V"), "c/go.mod": "module ex.com/c\n\nrequire ex.com/m/state v1.0.0\n", "c/use/use.go": use},
			[]string{"./c/use -> ./b V"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"a/go.mod": module, "a/state/state.go": state("V"), "b/go.mod": module, "b/state/state.go": state("V")}
			maps.Copy(files, test.files)
			maps.DeleteFunc(files, func(_, text string) bool { return text == "" })

			if got := usesByDirectory(t, source.Read(find(t, write(t, files)))); !slices.Equal(got, test.want) {
				t.Errorf("the project refers to %q, want %q", got, test.want)
			}
		})
	}
}

// The path of each is the one that it is written by, with the directory of its module in it, so that no two are the same. The others
// have theirs as it is.
func TestTwoPackagesOfOnePathAreTwo(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod": "module ex.com/m\n", "m.go": "package m\n", "x/x.go": "package x\n", "b (1)/go.mod": "module ex.com/m\n", "b (1)/x/x.go": "package x\n",
		"c/go.mod": "module ex.com/c\n", "c/c.go": "package c\n",
	})
	want := map[string]string{
		".": "ex.com/m(.)", "./x": "ex.com/m(.)/x", "./b (1)/x": "ex.com/m(b %281%29)/x", "./c": "ex.com/c",
	}

	found := find(t, root)
	got := map[string]string{}
	project := source.Read(found).Project
	for _, each := range project.Packages() {
		got[project.DisplayName(each)] = each.ImportPath
		if !strings.HasPrefix(each.ImportPath, each.ModulePath) {
			t.Errorf("%s is said to be of the module %s", each.ImportPath, each.ModulePath)
		}
	}

	if !maps.Equal(got, want) {
		t.Errorf("the packages are %q, want %q", got, want)
	}
	for _, each := range found.Modules {
		if inside, _ := filepath.Rel(root, each.Dir); inside != "c" && each.Declared() != "ex.com/m" {
			t.Errorf("the module in %s declares %s, want ex.com/m", inside, each.Declared())
		}
	}
}

// Where nothing tells which of two packages a third module imports, it is coupled with both. A module that has the path and not the package
// may be the one, too: a tool may write the package there, and only a go.work above the analyzed directory may say that it is.
func TestAnImportThatMayBeOfTwoPackagesIsOfBoth(t *testing.T) {
	files := map[string]string{
		"a/go.mod": "module ex.com/m\n", "a/state/state.go": "package state\n\ntype T struct{ N int }\n\nvar V T\n",
		"b/go.mod": "module ex.com/m\n", "b/state/state.go": "package state\n\ntype T struct{ M int }\n\nvar V, W T\n",
		"c/go.mod": "module ex.com/c\n", "c/use/use.go": "package use\n\nimport \"ex.com/m/state\"\n\nfunc F() any { return state.V.N }\n",
	}
	for name, test := range map[string]struct {
		lacking string
		want    []string
		unread  []string
	}{
		"both there":         {"", []string{"./c/use -> ./a/state T.N", "./c/use -> ./a/state V", "./c/use -> ./b/state V"}, nil},
		"the first lacks it": {"a/state/state.go", []string{"./c/use -> ./b/state V", "./c/use -> ex.com/m(a)/state V"}, []string{"a/state"}},
		"the other lacks it": {"b/state/state.go", []string{"./c/use -> ./a/state T.N", "./c/use -> ./a/state V", "./c/use -> ex.com/m(b)/state V"}, []string{"b/state"}},
	} {
		t.Run(name, func(t *testing.T) {
			there := maps.Clone(files)
			delete(there, test.lacking)
			there["a/a.go"], there["b/b.go"] = "package a\n", "package b\n"
			root := write(t, there)
			inside := func(directory string) string {
				name, _ := filepath.Rel(root, directory)
				return filepath.ToSlash(name)
			}

			reading := source.Read(find(t, root))

			if got := usesByDirectory(t, reading); !slices.Equal(got, test.want) {
				t.Errorf("the project refers to %q, want %q", got, test.want)
			}
			var modules, unread []string
			for _, each := range reading.Undecided {
				modules = append(modules, inside(each))
			}
			for _, each := range reading.Unread {
				if unread = append(unread, inside(each.Directory)); each.Why != discovery.MayBeOfAnother {
					t.Errorf("%s was not read for the reason %d, want that another module may be the one", inside(each.Directory), each.Why)
				}
			}
			if want := []string{"a", "b"}; !slices.Equal(modules, want) || !slices.Equal(unread, test.unread) {
				t.Errorf("the import may be of the modules %q and %q was not read, want %q and %q", modules, unread, want, test.unread)
			}
		})
	}
}
