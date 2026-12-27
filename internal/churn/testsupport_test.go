package churn_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The packages of test support start programs and write files as no part of the command may, so no file of the command
// imports one of them: only a test does, or another of them.
func TestNoFileOfTheCommandImportsTestSupport(t *testing.T) {
	const internal = "github.com/br-arruda/golang-coupling/internal/"
	support := []string{"gittest", "nametest", "projecttest"}
	isSupport := func(name string) bool {
		for _, each := range support {
			if name == each || strings.HasPrefix(name, each+"/") {
				return true
			}
		}
		return false
	}

	read := 0
	for _, directory := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(filepath.FromSlash(directory), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
				return err
			}
			place := filepath.ToSlash(path)
			if isSupport(strings.TrimPrefix(place, "../../internal/")) {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			read++
			for _, each := range file.Imports {
				imported, err := strconv.Unquote(each.Path.Value)
				if err != nil {
					return err
				}
				if name, ok := strings.CutPrefix(imported, internal); ok && isSupport(name) {
					t.Errorf("%s imports %s, which is test support: only a test may", place, imported)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if read == 0 {
		t.Error("no file of the command was read, so nothing was held")
	}
}
