package churn_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The packages of test support start programs and write files as no part of the command may, so no file of the command
// imports one of them: only a test does, or another of them. Such a package is one with a file that is no test and imports
// "testing", whatever its name: a new one is held as the others are, and "testing" is in no build of the command.
func TestNoFileOfTheCommandImportsTestSupport(t *testing.T) {
	const module = "github.com/br-arruda/golang-coupling/"
	imports := map[string]map[string][]string{} // by the directory of a package, from the root, and by its file
	for _, directory := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(filepath.FromSlash(directory), func(place string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(place) != ".go" || strings.HasSuffix(place, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), place, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			name := strings.TrimPrefix(filepath.ToSlash(place), "../../")
			if imports[path.Dir(name)] == nil {
				imports[path.Dir(name)] = map[string][]string{}
			}
			imports[path.Dir(name)][name] = []string{}
			for _, each := range file.Imports {
				imported, err := strconv.Unquote(each.Path.Value)
				if err != nil {
					return err
				}
				imports[path.Dir(name)][name] = append(imports[path.Dir(name)][name], imported)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	support := map[string]bool{}
	for directory, files := range imports {
		for _, imported := range files {
			for _, each := range imported {
				support[directory] = support[directory] || each == "testing"
			}
		}
	}
	if len(support) == 0 || len(support) == len(imports) {
		t.Fatalf("%d of the %d packages are test support, so nothing was held", len(support), len(imports))
	}
	for directory, files := range imports {
		if support[directory] {
			continue
		}
		for name, imported := range files {
			for _, each := range imported {
				if of, ok := strings.CutPrefix(each, module); ok && support[of] {
					t.Errorf("%s imports %s, which is test support: only a test may", name, each)
				}
			}
		}
	}
}
