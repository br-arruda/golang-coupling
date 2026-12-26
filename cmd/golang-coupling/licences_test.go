package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

// The licence of each module, and that of Go, asks that its text goes with the binary, which has their code. A version of one with another
// text fails this: put the new one in the file.
func TestTheLicencesOfWhatTheBinaryIsBuiltWithGoWithIt(t *testing.T) {
	t.Parallel()
	read := func(file string) string {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(text), "\r\n", "\n")
	}
	const carried = "THIRD_PARTY_LICENSES"
	texts := map[string]string{}
	for _, section := range strings.Split(read(filepath.Join("..", "..", carried)), "\n"+strings.Repeat("-", 80)+"\n") {
		name, text, _ := strings.Cut(section, "\n")
		texts[name] = strings.TrimSpace(text)
	}
	goMod, err := modfile.Parse("go.mod", []byte(read(filepath.Join("..", "..", "go.mod"))), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(goMod.Require) == 0 {
		t.Fatal("the go.mod requires no module")
	}
	for _, each := range goMod.Require {
		directory, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", each.Mod.Path).Output()
		if err != nil {
			t.Fatal(err)
		}
		if want := read(filepath.Join(strings.TrimSpace(string(directory)), "LICENSE")); texts[each.Mod.Path] != strings.TrimSpace(want) {
			t.Errorf("%s has not %s with the text of its licence", carried, each.Mod.Path)
		}
	}
	if !strings.Contains(texts["The standard library and the runtime of Go"], "The Go Authors") {
		t.Errorf("%s does not name Go", carried)
	}
	for _, file := range []string{".goreleaser.yaml", "Dockerfile"} {
		if !strings.Contains(read(filepath.Join("..", "..", file)), carried) {
			t.Errorf("%s does not take %s", file, carried)
		}
	}
}
