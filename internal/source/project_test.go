package source_test

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"testing"
)

// write creates a directory with these files, whose names use "/".
func write(t *testing.T, files map[string]string) string {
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

// writeModules creates a directory with these files and with a package beside each go.mod.
func writeModules(t *testing.T, files map[string]string) string {
	t.Helper()
	all := maps.Clone(files)
	for name := range files {
		if path.Base(name) == "go.mod" {
			all[path.Join(path.Dir(name), "p.go")] = "package p\n"
		}
	}
	return write(t, all)
}

// link makes a symbolic link in the project, where the system lets the person who runs the tests make one.
func link(t *testing.T, root, name, target string) {
	t.Helper()
	if err := os.Symlink(filepath.Join(root, filepath.FromSlash(target)), filepath.Join(root, filepath.FromSlash(name))); err != nil {
		t.Skipf("this system refused to create a symbolic link: %v", err)
	}
}

// from is a path as the tests write it: from the root of the project, with "/".
func from(t *testing.T, root, path string) string {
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

// closeTo makes a file or a directory one that the person who runs the tests cannot open, where the system obeys.
func closeTo(t *testing.T, path string) {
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
