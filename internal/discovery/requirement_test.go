package discovery_test

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// requiredBy is what the go.mod files of these projects ask for of the module that has an import path, for a package of
// the module example.com/a.
func requiredBy(t *testing.T, files map[string]string, importPath string) (required coupling.Requirement, own bool) {
	t.Helper()
	from := coupling.Package{ImportPath: "example.com/a/web", ModulePath: "example.com/a"}
	return find(t, writeModules(t, files)).Requirements().For(from, importPath)
}

func TestARequirementIsReadInEveryFormThatAGoModAllows(t *testing.T) {
	const start = "module example.com/a\n\ngo 1.27.0\n"
	want := coupling.Requirement{Path: "x.io/log", Version: "v1.2.3"}
	for name, text := range map[string]string{
		"alone":                  "require x.io/log v1.2.3\n",
		"alone, indirect":        "require x.io/log v1.2.3 // indirect\n",
		"with no last newline":   "require\tx.io/log  v1.2.3",
		"with Windows lines":     "require (\r\n\tx.io/log v1.2.3\r\n)\r\n",
		"in a block":             "require (\n\tx.io/other v1.0.0\n\n\tx.io/log v1.2.3\n)\n",
		"in a block, indirect":   "require (\n\tx.io/log v1.2.3 // indirect; for a tool\n)\n",
		"in a block, no space":   "require(\n\tx.io/log v1.2.3\n)\n",
		"in the second block":    "require (\n\tx.io/other v1.0.0\n)\n\nrequire (\n\tx.io/log v1.2.3\n)\n",
		"after a block":          "require (\n\tx.io/other v1.0.0\n)\nrequire x.io/log v1.2.3\n",
		"after a comment":        "// require x.io/log v0.0.1\nrequire (\n\t// x.io/log v0.0.2\n\tx.io/log v1.2.3\n)\n",
		"after a comment on it":  "require ( // direct\n\tx.io/log v1.2.3\n) // the end\n",
		"after an empty block":   "require ()\n\nrequire x.io/log v1.2.3\n",
		"in one after an empty":  "require( ) // none\nrequire (\n\tx.io/log v1.2.3\n)\n",
		"quoted":                 "require \"x.io/log\" \"v1.2.3\"\n",
		"beside other blocks":    "exclude (\n\tx.io/log v1.2.4\n)\nretract (\n\tv0.1.0\n\t[v0.2.0, v0.3.0]\n)\ntool x.io/log\nrequire x.io/log v1.2.3\nexclude x.io/log v1.2.5\n",
		"replaced for a version": "require x.io/log v1.2.3\nreplace x.io/log v1.0.0 => ../log\n",
	} {
		if got, _ := requiredBy(t, map[string]string{"go.mod": start + text}, "x.io/log"); got != want {
			t.Errorf("%s, it is read as %+v, want %+v", name, got, want)
		}
	}
	for name, text := range map[string]string{
		"nothing": "", "only a comment": "// require x.io/log v1.2.3\n", "another block": "exclude (\n\tx.io/log v1.2.3\n)\n",
		"half of one": "require x.io/log\n", "a word too many": "require x.io/log v1.2.3 v1.2.4\n", "a broken quote": "require \"x.io/log v1.2.3\n",
		"words that are missing": "require\nreplace\nreplace x.io/log\n", "a word like it beside": "requires x.io/log v9.0.0\nrequire x.io/log v1.2.3\n",
		"half of a replace beside": "require x.io/log v1.2.3\nreplace x.io/log =>\n",
	} {
		if got, own := requiredBy(t, map[string]string{"go.mod": start + text}, "x.io/log"); got != (coupling.Requirement{}) || own {
			t.Errorf("with %s, it is read as %+v (of the project: %t), want nothing", name, got, own)
		}
	}
}

func TestARequirementThatAReplaceChangesIsMarkedAndKeepsItsNameAndItsVersion(t *testing.T) {
	want := coupling.Requirement{Path: "x.io/log", Version: "v1.2.3", Replaced: true}
	for _, text := range []string{
		"replace x.io/log => ../log\n",
		"replace x.io/log => x.io/fork v1.9.0 // for a fix\n",
		"replace x.io/log v1.2.3 => x.io/log v1.2.4\n",
		"replace (\n\tx.io/other => ../other\n\tx.io/log => ../log\n)\n",
		"replace \"x.io/log\" => \"../log\"\n",
	} {
		goMod := "module example.com/a\n" + text + "require x.io/log v1.2.3\n"
		if got, _ := requiredBy(t, map[string]string{"go.mod": goMod}, "x.io/log/deep"); got != want {
			t.Errorf("with %q, it is read as %+v, want %+v", text, got, want)
		}
	}
}

func TestAnImportPathIsOfTheRequirementWithTheLongestPathThatFits(t *testing.T) {
	goMod := "module example.com/a\n\nrequire (\n\tx.io/log v1.0.0\n\tx.io/log/zap v1.2.0\n\tx.io/log/v3 v3.0.0\n\texample.com/a/api v1.1.0\n)\n"
	for importPath, want := range map[string]string{
		"x.io/log": "x.io/log", "x.io/log/text": "x.io/log", "x.io/log/zap": "x.io/log/zap", "x.io/log/zap/core/deep": "x.io/log/zap",
		"x.io/log/zapper": "x.io/log", "x.io/log/v3/text": "x.io/log/v3", "example.com/a/api/types": "example.com/a/api",
		"x.io/logs": "", "x.io": "", "fmt": "", "example.com/ab": "", "/x.io/log": "", "../x.io/log": "",
	} {
		if got, own := requiredBy(t, map[string]string{"go.mod": goMod}, importPath); got.Path != want || own {
			t.Errorf("%s is of the module %q (of the project: %t), want %q", importPath, got.Path, own, want)
		}
	}
}

func TestAnImportPathOfAModuleOfTheProjectIsOfNoRequirement(t *testing.T) {
	files := map[string]string{
		"go.mod":     "module example.com/a\n\nrequire (\n\texample.com/a/api v1.1.0\n\texample.com v1.0.0\n)\n",
		"api/go.mod": "module example.com/a/api\n",
	}
	for _, importPath := range []string{"example.com/a", "example.com/a/gone", "example.com/a/api", "example.com/a/api/types"} {
		if got, own := requiredBy(t, files, importPath); got != (coupling.Requirement{}) || !own {
			t.Errorf("%s is of the project: %t, and required as %+v, want it of the project and of no requirement", importPath, own, got)
		}
	}
}

func TestAMajorVersionOfAModuleIsAnotherModule(t *testing.T) {
	files := map[string]string{
		"go.mod":       "module example.com/a\n",
		"v3/api/x.txt": "a directory of the module, which has no package that was read",
		"api/go.mod":   "module example.com/a/api/v2\n",
	}
	for importPath, want := range map[string]bool{
		"example.com/a/v2": false, "example.com/a/v2/web": false, "example.com/a/v10/web": false, "example.com/ab": false, "example.com/ab/web": false,
		"example.com/a/v3/api": true, "example.com/a/v3/gone": true, "example.com/a/v2beta/web": true, "example.com/a/v1/web": true, "example.com/a/v0": true,
		"example.com/a/v02/web": true, "example.com/a/v/web": true, "example.com/a/web/v2": true, "example.com/a/api/v2/v3/web": true,
		"example.com/a/api/v2/web": true, "example.com/a/api/v3/web": true,
	} {
		if got, own := requiredBy(t, files, importPath); got != (coupling.Requirement{}) || own != want {
			t.Errorf("%s is of the project: %t, and required as %+v, want %t and nothing", importPath, own, got, want)
		}
	}
}

func TestEachModuleOfAProjectIsReadForItsOwnPackagesAndThenTheOthers(t *testing.T) {
	requirements := find(t, writeModules(t, map[string]string{
		"go.mod":       "module example.com/a\n\nrequire x.io/log v1.0.0\n",
		"b/go.mod":     "module example.com/b\n\nrequire (\n\tx.io/log v1.5.0\n\tx.io/sql v0.1.0\n)\n",
		"c/go.mod":     "module example.com/c\n\nrequire (\n\tx.io/sql v0.2.0\n\tx.io/sql/lite v0.3.0\n)\n",
		"notes/go.mod": "module example.com/notes\n",
	})).Requirements()

	for _, test := range []struct{ from, importPath, path, version string }{
		{"example.com/a", "x.io/log", "x.io/log", "v1.0.0"},
		{"example.com/b", "x.io/log", "x.io/log", "v1.5.0"},
		{"example.com/notes", "x.io/log/text", "x.io/log", "v1.0.0"},
		{"example.com/a", "x.io/sql", "x.io/sql", "v0.1.0"},
		{"example.com/a", "x.io/sql/lite", "x.io/sql/lite", "v0.3.0"},
		{"example.com/b", "x.io/sql/lite", "x.io/sql", "v0.1.0"},
	} {
		got, _ := requirements.For(coupling.Package{ImportPath: test.from + "/web", ModulePath: test.from}, test.importPath)

		if got.Path != test.path || got.Version != test.version {
			t.Errorf("for a package of %s, %s is of %s %s, want %s %s", test.from, test.importPath, got.Path, got.Version, test.path, test.version)
		}
	}
}
