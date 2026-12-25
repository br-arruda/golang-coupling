package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// shared is a directory for what takes long to make and is the same for many tests, which only read it. The names are those
// of what was made there. No test of this package runs beside another.
var shared struct {
	directory string
	made      map[string]string
}

func TestMain(m *testing.M) {
	directory, err := os.MkdirTemp("", "tests-of-golang-coupling-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	shared.directory, shared.made = directory, map[string]string{}
	status := m.Run()
	if err := os.RemoveAll(directory); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(status)
}

// built is the path of the command, built once with these options.
func built(t *testing.T, options ...string) string {
	t.Helper()
	name := "built " + strings.Join(options, " ")
	if binary, isMade := shared.made[name]; isMade {
		return binary
	}
	binary := filepath.Join(shared.directory, fmt.Sprintf("command%d", len(shared.made)), "golang-coupling")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	arguments := append(append([]string{"build"}, options...), "-o", binary, ".")
	command := exec.Command("go", arguments...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("building the command: %v\n%s", err, output)
	}
	shared.made[name] = binary
	return binary
}

// copyOfOne gives a new copy of the repository of this name, which the function makes the first time. A copy of the files costs
// less than the many commands of git that made them, and on Windows, where a program starts slowly, far less.
func copyOfOne(t *testing.T, name string, make func() string) string {
	t.Helper()
	kept, isMade := shared.made[name]
	if !isMade {
		first := make() // it may keep others here
		kept = filepath.Join(shared.directory, fmt.Sprintf("repository%d", len(shared.made)))
		copyTree(t, first, kept)
		shared.made[name] = kept
	}
	copied := filepath.Join(t.TempDir(), "copy")
	copyTree(t, kept, copied)
	git(t, copied, "status", "--porcelain") // it writes in the index that the files are other ones with the same content
	return copied
}

// copyTree copies the files with their dates and permissions.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		inside, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, inside)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, content, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(target, info.ModTime(), info.ModTime())
	})
	if err != nil {
		t.Fatal(err)
	}
}
