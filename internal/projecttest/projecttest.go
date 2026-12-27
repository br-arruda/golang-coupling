// Package projecttest makes the Go projects of the tests, finds what they have, and asks the go command about them.
package projecttest

import (
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// Write creates a directory with these files, whose names use "/".
func Write(t testing.TB, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatalf("%q", err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatalf("%q", err)
		}
	}
	return root
}

// WriteModules creates a directory with these files and with a package beside each go.mod.
func WriteModules(t testing.TB, files map[string]string) string {
	t.Helper()
	all := maps.Clone(files)
	for name := range files {
		if path.Base(name) == "go.mod" {
			all[path.Join(path.Dir(name), "p.go")] = "package p\n"
		}
	}
	return Write(t, all)
}

// Link makes a symbolic link in the project, where the system lets the person who runs the tests make one.
func Link(t testing.TB, root, name, target string) {
	t.Helper()
	if err := os.Symlink(filepath.Join(root, filepath.FromSlash(target)), filepath.Join(root, filepath.FromSlash(name))); err != nil {
		t.Skipf("this system refused to create a symbolic link: %v", err)
	}
}

// From is a path as the tests write it: from the root of the project, with "/".
func From(t testing.TB, root, path string) string {
	t.Helper()
	if !filepath.IsAbs(path) {
		t.Errorf("the path %q is not absolute", path)
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(relative)
}

// CloseTo makes a file or a directory one that the person who runs the tests cannot open, where the system obeys.
func CloseTo(t testing.TB, path string) {
	t.Helper()
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) }) // so that the directory of the test can be removed
	if opened, err := os.Open(path); err == nil {
		_ = opened.Close()
		t.Skip("this system lets the person who runs the tests open anything")
	}
}

// ListedByGo is what the go command that runs the tests lists by this template for the platform of the analysis, whatever the
// machine and the person choose, with these experiments of GOEXPERIMENT.
func ListedByGo(t testing.TB, root, experiments, template, pattern string) []string {
	t.Helper()
	command := exec.Command("go", "list", "-f", template, pattern) // NOSONAR go:S4036: the go of the person who runs the tests, as internal/gittest finds git (ADR-002)
	command.Dir = root
	command.Env = append(os.Environ(), "GOENV=off", "GOFLAGS=", "GOWORK=off", "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1",
		"CGO_ENABLED=1", "GOEXPERIMENT="+experiments)
	output, err := command.Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pattern, err)
	}
	return strings.Fields(string(output))
}
