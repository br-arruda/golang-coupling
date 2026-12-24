package source_test

import (
	"os"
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
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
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
