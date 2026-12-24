package churn_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// pointerOf is what Git LFS commits in the place of a content.
func pointerOf(content string) string {
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%x\nsize %d\n", sha256.Sum256([]byte(content)), len(content))
}

// Each file here is one that git has to compare, for it has another date than the index says.
func TestAFileBehindAFilterIsToldAsChangedOnlyWhenThatIsKnownWithoutTheFilter(t *testing.T) {
	r := newRepository(t)
	r.git("config", "filter.lfs.process", "exit 1")
	r.git("config", "filter.lfs.required", "true")
	r.git("config", "filter.secret.clean", "tr a-z A-Z")
	r.write(".gitattributes", "*.lfs filter=lfs\n*.secret filter=secret\n*.none filter=other\nmine.secret -filter\n")
	r.write("since.secret", "since\n")
	r.git("add", ".gitattributes", "since.secret")
	for file, committed := range map[string]string{
		"touched.lfs": pointerOf("large\n"), "changed.lfs": pointerOf("large\n"), "extended.lfs": strings.Replace(pointerOf("large\n"), "oid", "ext-0-foo sha256:1\noid", 1),
		"pointer.lfs": pointerOf("not fetched\n"), "touched.secret": "WORD\n", "changed.secret": "WORD\n", "plain.secret": "WORD\n",
		"touched.none": "word\n", "changed.none": "word\n", "mine.secret": "WORD\n",
	} {
		r.write("content", committed)
		r.git("update-index", "--add", "--cacheinfo", "100644,"+r.git("hash-object", "-w", "--no-filters", "content")+","+file)
	}
	if err := os.Remove(filepath.Join(r.dir, "content")); err != nil {
		t.Fatal(err)
	}
	r.git("commit", "--quiet", "--message", "files behind filters")
	r.git("tag", "v1")
	for file, content := range map[string]string{
		"touched.lfs": "large\n", "changed.lfs": "other\n", "extended.lfs": "large\n", "pointer.lfs": pointerOf("not fetched\n"),
		"touched.secret": "word\n", "changed.secret": "changed\n", "plain.secret": "WORD\n", "touched.none": "word\n", "changed.none": "changed\n",
		"mine.secret": "word\n",
	} {
		r.write(file, content)
	}
	// What the index knows of this one is that it is as it was committed later, so that it is not as it was before.
	r.write("since.secret", "later\n")
	if err := os.Chtimes(filepath.Join(r.dir, "since.secret"), present, present); err != nil {
		t.Fatal(err)
	}
	r.git("add", "since.secret")

	want := []string{
		"changed.lfs is is", "changed.none is is", "changed.secret is is or the same", "extended.lfs is is or the same", "mine.secret is is",
		"since.secret is is", "touched.secret is is or the same",
	}
	if got := differences(t, r, "v1"); !slices.Equal(got, want) {
		t.Errorf("the working tree differs in\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Git reads "-c filter.a=b.clean=" as the setting "filter.a".
func TestAFilterThatCannotBeTurnedOffIsAnErrorAndIsNotStarted(t *testing.T) {
	r := newRepository(t)
	started := filepath.Join(t.TempDir(), "started")
	r.write(".gitattributes", "*.go filter=a=b\n")
	r.commitChange(daysAgo(9), "a.go")
	r.git("config", "filter.a=b.clean", "echo started >>'"+filepath.ToSlash(started)+"'; cat")
	r.change("a.go")

	_, noDifference := revisionOf(t, r.dir, "HEAD").Differences()
	_, noStatus := churn.Uncommitted(r.dir, ".")

	const want = `the filter "a=b" of the configuration of git cannot be turned off, for the "=" in its name`
	for _, err := range []error{noDifference, noStatus} {
		if err == nil || err.Error() != want {
			t.Errorf("the error is %v, want %s", err, want)
		}
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the filter was started (error %v)", err)
	}
	if r.git("hash-object", "a.go"); filesIn(t, filepath.Dir(started))["started"] == "" {
		t.Error("git does not start the filter, so this test shows nothing")
	}
}
