package discovery_test

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
)

// The code of another repository is of the project where the project is built with it, and nowhere else.
func TestAModuleOfAnotherRepositoryIsOfTheProjectOnlyWhenTheProjectIsBuiltWithIt(t *testing.T) {
	importing := func(path string) string { return "package web\n\nimport _ \"" + path + "\"\n" }
	const required = "module example.com/shop\n\nrequire example.com/lib v1.0.0\n"
	for name, test := range map[string]struct {
		files map[string]string
		// modules are the directories of those of the project, and unused of the others.
		modules, unused string
	}{
		"nothing speaks of it":                                       {nil, ".", "lib"},
		"a published version of it is required":                      {map[string]string{"go.mod": required, "web/web.go": importing("example.com/lib/in")}, ".", "lib"},
		"a go.mod replaces a module with it":                         {map[string]string{"go.mod": required + "\nreplace example.com/lib => ./lib\n"}, ". lib", ""},
		"a go.work uses it":                                          {map[string]string{"go.work": "use (\n\t.\n\t./lib\n)\n"}, ". lib", ""},
		"an import falls in it":                                      {map[string]string{"web/web.go": importing("example.com/shop/lib/in")}, ". lib", ""},
		"an import of a test falls in it":                            {map[string]string{"web/web_test.go": importing("example.com/shop/lib")}, ". lib", ""},
		"an import of a file that the caller leaves out falls in it": {map[string]string{"left/left.go": importing("example.com/shop/lib")}, ".", "lib"},
		"the module is of the same repository":                       {map[string]string{"lib/.git": "", "go.mod": required, "own/go.mod": "module example.com/lib\n", "own/o.go": "package own\n"}, ". own", "lib"},
		"only one of its modules is used":                            {map[string]string{"go.work": "use ./lib\n", "lib/tools/go.mod": "module example.com/tools\n", "lib/tools/t.go": "package tools\n"}, ". lib", "lib/tools"},
		"one of its modules needs another repository, by an import": {map[string]string{
			"go.work": "use ./lib\n", "lib/in/in.go": "package in\n\nimport _ \"example.com/lib/deep\"\n",
			"lib/deep/.git": "", "lib/deep/go.mod": "module example.com/deep\n", "lib/deep/d.go": "package deep\n"}, ". lib lib/deep", ""},
		"a replace of its own go.mod is not for the build of the project": {map[string]string{
			"go.mod": required + "\nreplace example.com/lib => ./lib\n", "lib/go.mod": "module example.com/lib\n\nreplace example.com/tools => ./tools\n",
			"lib/tools/go.mod": "module example.com/tools\n", "lib/tools/t.go": "package tools\n"}, ". lib", "lib/tools"},
		"a replace of its own go.mod is for a workspace that uses it": {map[string]string{
			"go.work": "use ./lib\n", "lib/go.mod": "module example.com/lib\n\nreplace example.com/tools => ./tools\n",
			"lib/tools/go.mod": "module example.com/tools\n", "lib/tools/t.go": "package tools\n"}, ". lib lib/tools", ""},
		"its own go.work uses it":   {map[string]string{"lib/go.work": "use .\n"}, ".", "lib"},
		"it has no package to read": {map[string]string{"lib/l.go": "//go:build windows\n\npackage lib\n", "lib/in/in.go": "//go:build windows\n\npackage in\n"}, ".", ""},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{
				".git/HEAD": "", "go.mod": "module example.com/shop\n", "a.go": "package shop\n", "web/web.go": "package web\n",
				"lib/.git": "gitdir: elsewhere\n", "lib/go.mod": "module example.com/lib\n", "lib/l.go": "package lib\n", "lib/in/in.go": "package in\n",
			}
			maps.Copy(files, test.files)
			root := write(t, files)

			found, err := discovery.Find(root, func(file string) bool { return strings.HasSuffix(file, "left.go") })
			if err != nil {
				t.Fatal(err)
			}

			var modules, unused []string
			for _, each := range found.Modules {
				modules = append(modules, from(t, root, each.Dir))
			}
			for _, each := range found.Unused {
				if each.HasPackages {
					unused = append(unused, from(t, root, each.Dir))
				}
			}
			if got := strings.Join(modules, " "); got != test.modules {
				t.Errorf("the modules of the project are in %q, want %q", got, test.modules)
			}
			if got := strings.Join(unused, " "); got != test.unused {
				t.Errorf("the modules that are not used are in %q, want %q", got, test.unused)
			}
			for _, each := range found.Unused {
				isThere := func(path string) bool { return !strings.HasPrefix(from(t, root, path), "..") && within(each.Dir, path) }
				if slices.ContainsFunc(found.Inputs, isThere) || slices.ContainsFunc(found.LeftOut, func(file discovery.LeftOut) bool { return isThere(file.Path) }) {
					t.Errorf("what there is to read and what is left out, %q and %+v, have files of %s", found.Inputs, found.LeftOut, each.Dir)
				}
			}
		})
	}
}

func within(directory, path string) bool {
	inside, err := filepath.Rel(directory, path)
	return err == nil && filepath.IsLocal(inside)
}

// A module with no go.mod of its own is a part of the one above it, for the go command too.
func TestCodeOfAnotherRepositoryWithNoGoModIsOfTheModuleThatHoldsIt(t *testing.T) {
	root := write(t, map[string]string{".git/HEAD": "", "go.mod": "module example.com/shop\n", "a.go": "package shop\n", "gen/.git": "", "gen/gen.go": "package gen\n"})

	found := find(t, root)

	if len(found.Packages) != 2 || found.Packages[1].ImportPath != "example.com/shop/gen" || len(found.Unused) != 0 {
		t.Errorf("the packages are %+v and the unused modules %+v, want also example.com/shop/gen and none", found.Packages, found.Unused)
	}
}

// Where the analyzed directory is in no repository, no other one is apart from it: they are what a person asked for.
func TestTheRepositoriesBelowADirectoryThatIsInNoneAreTheProject(t *testing.T) {
	root := write(t, map[string]string{"one/.git": "", "one/go.mod": "module example.com/one\n", "one/a.go": "package one\n", "two/.git": "", "two/go.mod": "module example.com/two\n", "two/a.go": "package two\n"})
	if discovery.IsInRepository(root) {
		t.Skip("the temporary directory of this machine is in a repository")
	}

	if found := find(t, root); len(found.Modules) != 2 || len(found.Unused) != 0 {
		t.Errorf("the modules are %+v and the unused ones %+v, want two and none", found.Modules, found.Unused)
	}
}

// The go command looks for a go.work upward too, and a person may analyze a part of the repository.
func TestAGoWorkAboveTheAnalyzedDirectorySaysThatAModuleBelowItIsUsed(t *testing.T) {
	files := map[string]string{
		".git/HEAD": "", "go.work": "use (\n\t./services\n\t./services/lib\n)\n",
		"services/go.mod": "module example.com/shop\n", "services/a.go": "package shop\n",
		"services/lib/.git": "", "services/lib/go.mod": "module example.com/lib\n", "services/lib/l.go": "package lib\n",
	}
	root := write(t, files)

	found := find(t, filepath.Join(root, "services"))

	if len(found.Modules) != 2 || len(found.Unused) != 0 {
		t.Errorf("the modules are %+v and the unused ones %+v, want two and none", found.Modules, found.Unused)
	}
	if !slices.Contains(found.Inputs, filepath.Join(root, "go.work")) {
		t.Errorf("the reading depends on %q, want the go.work too", found.Inputs)
	}

	files["services/.git"] = "" // the go.work is of another repository then, as one that is by chance above a clone
	if apart := find(t, filepath.Join(write(t, files), "services")); len(apart.Modules) != 1 || len(apart.Unused) != 1 {
		t.Errorf("the modules are %+v and the unused ones %+v, want one of each", apart.Modules, apart.Unused)
	}
}
