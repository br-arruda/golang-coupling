package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// otherPaths make another path to a directory, or skip the test with the reason why this machine does not.
var otherPaths = []struct {
	name     string
	isMadeIn func(system string) bool
	make     func(t *testing.T, directory string) string
	isOfGit  bool // it is made from what git says
}{
	{"a link", isAny, linkTo, false},
	{"a way through a link", isAny, func(t *testing.T, directory string) string {
		return filepath.Join(linkTo(t, filepath.Dir(directory)), filepath.Base(directory))
	}, false},
	{"a junction", isWindows, junctionTo, false},
	{"a way through a junction", isWindows, func(t *testing.T, directory string) string {
		return filepath.Join(junctionTo(t, filepath.Dir(directory)), filepath.Base(directory))
	}, false},
	{"a drive", isWindows, func(t *testing.T, directory string) string {
		for letter := 'Z'; letter > 'F'; letter-- {
			drive := string(letter) + ":"
			if _, err := os.Stat(drive + `\`); err == nil {
				continue
			}
			if said, err := exec.Command("subst", drive, directory).CombinedOutput(); err != nil {
				t.Skipf("this Windows does not let the tests make the drive %s: %v: %s", drive, err, said)
			}
			t.Cleanup(func() { _ = exec.Command("subst", drive, "/D").Run() })
			return drive + `\`
		}
		t.Skip("each letter from G to Z has a drive")
		return ""
	}, false},
	// What Windows may do behind the two above, for a system without them.
	{"the path itself, with a git that tells another", func(system string) bool { return !isWindows(system) }, func(t *testing.T, directory string) string {
		real, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		root := strings.TrimSuffix(git(t, directory, "rev-parse", "--show-toplevel"), "\n")
		tools := t.TempDir()
		other := filepath.Join(tools, "other")
		if err := os.Symlink(root, other); err != nil {
			t.Skipf("this system does not let the tests make a link: %v", err)
		}
		script := fmt.Sprintf(`#!/bin/sh
case "$*" in
*--show-toplevel*) told=$('%[1]s' "$@") || exit; printf '%%s\n' "$told" | sed '1s|.*|%[2]s|' ;;
*) exec '%[1]s' "$@" ;;
esac
`, real, other)
		if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
		return directory
	}, true},
}

func isAny(string) bool { return true }

func isWindows(system string) bool { return system == "windows" }

func linkTo(t *testing.T, directory string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(directory, link); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	return link
}

func junctionTo(t *testing.T, directory string) string {
	t.Helper()
	junction := filepath.Join(t.TempDir(), "junction")
	if said, err := exec.Command("cmd", "/c", "mklink", "/J", junction, directory).CombinedOutput(); err != nil {
		t.Skipf("this Windows does not let the tests make a junction: %v: %s", err, said)
	}
	t.Cleanup(func() { _ = os.Remove(junction) }) // and not what it leads to
	return junction
}

// tellNames writes in the output of the test, also of one that passes, how this system and git name the directory: they may
// differ, and only a machine with that system tells. It says whether git finds a repository there.
func tellNames(t *testing.T, path string) (found bool) {
	t.Helper()
	resolved := func(path string) string {
		name, err := filepath.EvalSymlinks(path)
		return fmt.Sprintf("Go resolves %s to %q (error %v)", path, name, err)
	}
	told := []string{resolved(path)}
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range entries { // what is below it may be out of reach when the directory itself is not
		if each.IsDir() && each.Name() != ".git" {
			told = append(told, resolved(filepath.Join(path, each.Name())))
			break
		}
	}
	for _, asked := range []string{"--show-toplevel", "--show-prefix"} {
		command := exec.Command("git", "rev-parse", asked)
		command.Dir = path
		said, err := command.CombinedOutput()
		found = err == nil
		told = append(told, fmt.Sprintf("git rev-parse %s, there, says %q (error %v)", asked, said, err))
	}
	t.Log(strings.Join(told, "\n"))
	return found
}

func TestAProjectIsAnalyzedTheSameByEachPathOfItsDirectory(t *testing.T) {
	repository, binary := changedShop(t), built(t)
	asks := [][]string{{"--json"}, {"--baseline", "v1", "--json"}, {"--changed-since", "v1"}, {"--history=2", "--git-months", "600"}} // each reads what no other does
	for _, inside := range []string{".", "internal"} {
		directory := filepath.Join(repository, inside)
		var want []string
		for _, flags := range asks {
			printed, err := printedOn(t, binary, flags, directory)
			if err != nil {
				t.Fatalf("golang-coupling %v %s: %v\n%s", flags, directory, err, printed)
			}
			want = append(want, printed)
		}
		for _, other := range otherPaths {
			if !other.isMadeIn(runtime.GOOS) {
				continue
			}
			t.Run(other.name+" to "+inside, func(t *testing.T) {
				path := other.make(t, directory)
				if !tellNames(t, path) && inside != "." { // git goes up from the path, and not from where it leads to
					printed, err := printedOn(t, binary, asks[1], path)
					if err == nil || !strings.Contains(printed, "is not inside a git repository") {
						t.Errorf("golang-coupling %v %s printed %q (error %v), want it to say that there is no repository", asks[1], path, printed, err)
					}
					t.Logf("git finds no repository, and the command says: %s", printed)
					return
				}
				for i, flags := range asks {
					if got, err := printedOn(t, binary, flags, path); err != nil || got != want[i] {
						t.Errorf("golang-coupling %v %s (error %v) differs from what it prints for %s: %s", flags, path, err, directory, differences(got, want[i]))
					}
				}
				if !t.Failed() {
					t.Logf("passed: by %s, each of the %d outputs is that of %s", other.name, len(asks), directory)
				}
			})
		}
	}
}

// A directory that is in no repository has no other name that git could give.
func TestAProjectInNoRepositoryIsAnalyzedTheSameByEachPathOfItsDirectory(t *testing.T) {
	directory, binary, flags := projectOf(t, shop), built(t), []string{"--no-git", "--json"}
	want, err := printedOn(t, binary, flags, directory)
	if err != nil {
		t.Fatalf("%v\n%s", err, want)
	}
	for _, other := range otherPaths {
		if !other.isMadeIn(runtime.GOOS) || other.isOfGit {
			continue
		}
		t.Run(other.name, func(t *testing.T) {
			path := other.make(t, directory)
			if got, err := printedOn(t, binary, flags, path); err != nil || got != want {
				t.Errorf("golang-coupling %v %s (error %v) differs from what it prints for %s: %s", flags, path, err, directory, differences(got, want))
			}
		})
	}
}

// The panel looks for a file again when its lines are asked for, by the path that the analysis gave for the directory.
func TestThePanelGivesTheLinesOfItsEvidenceByEachPathOfTheDirectory(t *testing.T) {
	directory := projectOf(t, shop)
	for _, other := range otherPaths {
		if !other.isMadeIn(runtime.GOOS) || other.isOfGit {
			continue
		}
		t.Run(other.name, func(t *testing.T) {
			path := other.make(t, directory)
			tellNames(t, path)
			served := serving(t, exec.Command(built(t), "--no-git", "--max-dependents", "1", "--max-deps", "1", "--web", "--no-open", "--port", freePort(t), path))
			place := placesIn(t, served)[0]
			answer, err := http.Get(strings.TrimSuffix(served.address, "/") + place.asked())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = answer.Body.Close() }()
			said, err := io.ReadAll(answer.Body)
			t.Logf("%s answers %d: %s", place.asked(), answer.StatusCode, said)
			if err != nil || answer.StatusCode != http.StatusOK || !strings.Contains(string(said), fmt.Sprintf(`{"number":%d,`, place.Line)) {
				t.Errorf("by %s, the panel does not give the line %d of %s (error %v)", path, place.Line, place.File, err)
			}
		})
	}
}

// printedOn gives all that the command says of a directory, without the path by which it was given.
func printedOn(t *testing.T, binary string, flags []string, directory string) (string, error) {
	t.Helper()
	printed, failed := exec.Command(binary, append(slices.Clone(flags), directory)...).CombinedOutput()
	inDocument, err := json.Marshal(directory)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer(strings.Trim(string(inDocument), `"`), "PATH", directory, "PATH", filepath.ToSlash(directory), "PATH").Replace(string(printed)), failed
}

// differences are the first lines that only one of the two has.
func differences(got, want string) string {
	only := func(in, other string) string {
		others := strings.Split(other, "\n")
		lines := slices.DeleteFunc(strings.Split(in, "\n"), func(line string) bool { return slices.Contains(others, line) })
		return strings.Join(lines[:min(len(lines), 8)], "\n\t")
	}
	return fmt.Sprintf("only the first has\n\t%s\nand only the second\n\t%s", only(got, want), only(want, got))
}
