package source_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// What is in a submodule that is not checked out is known only by what the rest of the project says of it.
func TestASubmoduleHasCodeOfTheProjectWhenTheProjectIsBuiltWithWhatIsThere(t *testing.T) {
	importing := func(path string) string { return "package web\n\nimport _ \"" + path + "\"\n" }
	for name, test := range map[string]struct {
		files map[string]string
		want  int
	}{
		"nothing speaks of it":                                        {nil, 0},
		"an import names a package in it by its directory":            {map[string]string{"web/web.go": importing("example.com/shop/lib/in")}, 1},
		"an import names its directory":                               {map[string]string{"web/web.go": importing("example.com/shop/lib")}, 1},
		"a test imports a package in it":                              {map[string]string{"web/web_test.go": importing("example.com/shop/lib")}, 1},
		"an import names the directory beside it":                     {map[string]string{"web/web.go": importing("example.com/shop/library")}, 0},
		"a go.mod replaces a module with it":                          {map[string]string{"go.mod": "module example.com/shop\n\nreplace example.com/lib => ./lib\n"}, 1},
		"a go.mod replaces a version with a directory in it":          {map[string]string{"go.mod": "module example.com/shop\n\nreplace (\n\texample.com/lib v1.0.0 => ./lib/in\n)\n"}, 1},
		"the go.mod of another module replaces a module with it":      {map[string]string{"web/go.mod": "module example.com/web\n\nreplace example.com/lib => ../lib\n"}, 1},
		"a go.mod replaces a module with another one":                 {map[string]string{"go.mod": "module example.com/shop\n\nreplace example.com/lib => example.com/lib v1.0.1\n"}, 0},
		"a go.work uses it":                                           {map[string]string{"go.work": "use (\n\t.\n\t./lib\n)\n"}, 1},
		"a go.work replaces a module with it":                         {map[string]string{"go.work": "use .\n\nreplace example.com/lib => ./lib\n"}, 1},
		"a go.work uses the others":                                   {map[string]string{"go.work": "use .\n"}, 0},
		"an import names one that the caller leaves out":              {map[string]string{"web/web.go": importing("example.com/shop/left")}, 0},
		"both submodules are used":                                    {map[string]string{"go.work": "use ./lib\n", "web/web.go": importing("example.com/shop/ui")}, 2},
		"one is used in more than one way":                            {map[string]string{"go.work": "use ./lib\n", "web/web.go": importing("example.com/shop/lib")}, 1},
		"a version of it that was published is required and imported": {map[string]string{"go.mod": "module example.com/shop\n\nrequire example.com/lib v1.0.0\n", "web/web.go": importing("example.com/lib/in")}, 0},
		"a version is required of a module with the path of its directory": {map[string]string{
			"go.mod": "module example.com/shop\n\nrequire example.com/shop/lib v1.0.0\n", "web/web.go": importing("example.com/shop/lib/in")}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"go.mod": "module example.com/shop\n", "a.go": "package shop\n", "web/web.go": "package web\n"}
			maps.Copy(files, test.files)
			root := write(t, files)
			found, err := discovery.Find(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			found.TellSubmodules([]discovery.Submodule{{Dir: filepath.Join(root, "lib")}, {Dir: filepath.Join(root, "ui"), IsGone: true}, {Dir: filepath.Join(root, "left"), IsExcluded: true}}, readsAll)

			if got := source.Read(found).Project.SubmodulesNotRead(); got != test.want {
				t.Errorf("%d submodules have code of the project, want %d", got, test.want)
			}
		})
	}
}

// Go takes each of these for a directory and any other for the path of a module, whatever the system is (modfile.IsDirectoryPath).
func TestAReplaceNamesADirectoryInEveryFormThatGoTakesAsOneOnEverySystem(t *testing.T) {
	root := write(t, map[string]string{"web/web.go": "package web\n"})
	whole := filepath.ToSlash(root)
	for form, want := range map[string]int{
		"./lib": 1, `.\lib`: 1, `.\lib\in`: 1, "../" + filepath.Base(root) + "/lib": 1, `..\` + filepath.Base(root) + `\lib`: 1, `./web\..\lib`: 1, whole + "/lib": 1,
		".": 0, "..": 0, `..\lib`: 0, "/lib": 0, `\lib`: 0, `C:\lib`: 0, "c:/lib": 0, "C:lib": 0, "lib": 0, "lib/in": 0, ".lib": 0, "example.com/lib": 0,
	} {
		for file, content := range map[string]string{
			"go.mod":  "module example.com/shop\n\nreplace example.com/lib => " + form + "\n",
			"go.work": "use .\n\nreplace example.com/lib => " + form + "\n",
		} {
			if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/shop\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, file), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			found, err := discovery.Find(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			found.TellSubmodules([]discovery.Submodule{{Dir: filepath.Join(root, "lib")}}, readsAll)

			if got := source.Read(found).Project.SubmodulesNotRead(); got != want {
				t.Errorf("with %q in the %s, %d submodules have code of the project, want %d", form, file, got, want)
			}
			if err := os.Remove(filepath.Join(root, file)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A write through a type of a module that is replaced goes through code of the project where a directory takes its place, and through
// code from outside where another module does.
func TestAPathWithTheLetterOfADriveIsADirectoryOnEverySystem(t *testing.T) {
	for form, want := range map[string]int{`C:\lib`: 1, "c:/lib": 1, "C:lib": 1, "/lib": 1, "example.com/other v1.0.0": 0} {
		root := write(t, map[string]string{
			"go.mod":     "module example.com/shop\n\nrequire example.com/lib v1.0.0\n\nreplace example.com/lib => " + form + "\n",
			"hub/hub.go": "package hub\n\nimport \"example.com/lib\"\n\nvar X lib.T\n",
			"w/w.go":     "package w\n\nimport \"example.com/shop/hub\"\n\nfunc f() { hub.X.N = 1 }\n",
		})
		project := source.Read(find(t, root)).Project
		for _, c := range project.Couplings() {
			if c.Target.ImportPath != "example.com/shop/hub" {
				continue
			}
			if got := project.WrittenTypes(c); len(got) != want {
				t.Errorf("with %s in its place, the write goes through %v, want %d of the project", form, got, want)
			}
		}
	}
}

func TestASubmoduleBelowAPartOfAModuleIsNamedFromTheRootOfTheModule(t *testing.T) {
	root := write(t, map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": "package web\n\nimport _ \"example.com/shop/web/lib\"\n"})
	found, err := discovery.Find(filepath.Join(root, "web"), nil)
	if err != nil {
		t.Fatal(err)
	}
	found.TellSubmodules([]discovery.Submodule{{Dir: filepath.Join(root, "web", "lib")}}, readsAll)

	if got := source.Read(found).Project.SubmodulesNotRead(); got != 1 {
		t.Errorf("%d submodules have code of the project, want 1", got)
	}
}

func readsAll(string) bool { return false }

// Nobody says which of the two modules with one path is the one of an import, so what is missing of either is of the project. It is
// read many times, as an order that is not kept shows only in some of them.
func TestASubmoduleInOneOfTwoModulesWithOnePathIsOfTheProjectInEveryRun(t *testing.T) {
	root := write(t, map[string]string{
		"go.mod": "module example.com/shop\n", "web/web.go": "package web\n\nimport _ \"example.com/x/dep\"\n",
		"xa/go.mod": "module example.com/x\n", "xb/go.mod": "module example.com/x\n",
	})
	for _, module := range []string{"xa", "xb"} {
		for range 20 {
			found, err := discovery.Find(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			found.TellSubmodules([]discovery.Submodule{{Dir: filepath.Join(root, module, "dep")}}, readsAll)

			if got := source.Read(found).Project.SubmodulesNotRead(); got != 1 {
				t.Fatalf("%d submodules of %s have code of the project, want 1", got, module)
			}
		}
	}
}
