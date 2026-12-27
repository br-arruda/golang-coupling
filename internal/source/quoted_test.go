package source_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// What a directory of a use or of a replace is named is what the go command itself says that the file names.
func TestADirectoryIsNamedAsGoReadsIt(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("there is no go command to compare with")
	}
	for _, path := range []string{
		"./third", "./third//x", `"./third"`, `"./a b"`, `"./a  b c"`, `"./a(b)"`, `"./a) (b"`, `"./a//b"`, `"./a, [b] {c}"`, `"./a\u0020\x62\tc"`, `"./a \"b\" c"`,
		`"./a ` + "`" + `b"`, `"./é ü"`, `"./a" // "./b"`, `"./a // b" // c`, `"./=> b"`,
	} {
		for name, text := range map[string]struct{ goWork, goMod string }{
			"a use":                          {goWork: "use " + path + "\n"},
			"a use in a block":               {goWork: "use (\n\t.\n\t" + path + "\n)\n"},
			"a replace":                      {goMod: "replace x.io/b => " + path + "\n"},
			"a replace of a version":         {goMod: `replace "x.io/b" "v1.0.0" => ` + path + "\n"},
			"a replace in a block":           {goMod: "replace (\n\tx.io/c => ./c\n\tx.io/b => " + path + "\n)\n"},
			"a replace of a go.work":         {goWork: "use .\nreplace x.io/b => " + path + "\n"},
			"a use after an empty block":     {goWork: "use ()\nuse " + path + "\n"},
			"a replace after an empty block": {goMod: "replace ( ) // none\n\nreplace x.io/b => " + path + "\n"},
			"one in a block of the two":      {goWork: "use .\nreplace (\n\tx.io/b v1.0.0 => " + path + "\n)\n"},
		} {
			files := map[string]string{"go.mod": "module example.com/a\n\ngo 1.27\n\nrequire x.io/b v1.0.0\n\n" + text.goMod, "a.go": "package a\n"}
			if text.goWork != "" {
				files["go.work"] = "go 1.27\n\n" + text.goWork
			}
			root := write(t, files)
			want := filepath.Join(root, filepath.FromSlash(directoryByGo(t, root, text.goWork != "")))

			var got []string
			for _, each := range source.Read(find(t, root)).Unread {
				if each.Why == discovery.ModuleNotFound {
					got = append(got, each.Directory)
				}
			}
			if len(got) != 1 || got[0] != want {
				t.Errorf("%s of %s names %q, want %q as go says", name, path, got, want)
			}
		}
	}
}

// directoryByGo is the last directory that the go command reads in the go.work or in the go.mod of a directory.
func directoryByGo(t *testing.T, root string, isWork bool) string {
	t.Helper()
	command := exec.Command("go", "mod", "edit", "-json")
	if isWork {
		command = exec.Command("go", "work", "edit", "-json")
	}
	command.Dir, command.Env = root, append(os.Environ(), "GOENV=off", "GOFLAGS=", "GOWORK=", "GOTOOLCHAIN=local")
	var stderr strings.Builder
	command.Stderr = &stderr
	content, err := command.Output()
	if err != nil {
		t.Fatalf("go does not read the files of the test: %v\n%s", err, stderr.String())
	}
	var file struct {
		Use     []struct{ DiskPath string }
		Replace []struct{ New struct{ Path string } }
	}
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatal(err)
	}
	if last := len(file.Replace) - 1; last >= 0 {
		return file.Replace[last].New.Path
	}
	return file.Use[len(file.Use)-1].DiskPath
}

// A module that is where a quoted path says is there, and its packages are those of the project.
func TestAModuleInADirectoryWithASpaceIsFound(t *testing.T) {
	const required = "module example.com/a\n\nrequire x.io/b v1.0.0\n"
	for name, files := range map[string]map[string]string{
		"a use":     {"go.mod": required, "go.work": "use (\n\t.\n\t\"./a b\"\n)\n"},
		"a replace": {"go.mod": required + "\nreplace x.io/b => \"./a b\"\n"},
	} {
		files["web/web.go"] = "package web\n\nimport \"x.io/b/old\"\n\nvar V old.T\n"
		files["a b/go.mod"], files["a b/b.go"] = "module x.io/b\n", "package b\n"
		if got, want := unreadOf(find(t, write(t, files)), t.TempDir()), "a b/old"; !strings.HasSuffix(got, want) || strings.Contains(got, "published") || strings.Contains(got, "module ") {
			t.Errorf("with %s, what is not read is %q, want only %q, a package that the module does not have", name, got, want)
		}
	}
}
