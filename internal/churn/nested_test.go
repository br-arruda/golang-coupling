package churn_test

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestARepositoryInsideTheOneThatGitWouldAddIsToldAsASubmoduleIs(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go", ".gitignore")
	r.write(".gitignore", "ignored/\n")
	r.commit(daysAgo(8))
	for _, name := range []string{"lib", "ignored/lib"} {
		inner := repository{t, filepath.Join(r.dir, filepath.FromSlash(name))}
		inner.write("lib.go", "package lib\n")
		inner.git("init", "--quiet")
		inner.git("add", "--all")
		inner.commit(daysAgo(7))
	}

	if got, want := differences(t, r, "HEAD"), []string{"lib - is submodule"}; !slices.Equal(got, want) {
		t.Errorf("the working tree differs in %q, want %q", got, want)
	}
}
