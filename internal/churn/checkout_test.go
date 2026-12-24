package churn_test

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

func TestTheCopyForACheckoutThatHasNoLinksHasTheTextOfEachAsTheCheckoutDoes(t *testing.T) {
	r := newRepository(t)
	r.put(map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n", "to-a": "a.go", "outside": "../../a.go"})
	r.git("add", "--all")
	for link, to := range map[string]string{"b.go": "to-a", "c.go": "outside", "gone.go": "to-a"} {
		r.git("update-index", "--add", "--cacheinfo", "120000,"+r.git("hash-object", "-w", to)+","+link)
	}
	r.git("commit", "--quiet", "--message", "links")
	before := revisionOf(t, r.dir, "HEAD")
	clone := r.clone("-c", "core.symlinks=false")
	clone.git("rm", "--quiet", "gone.go")
	revision := churn.Revision{Root: clone.dir, Commit: before.Commit}
	written := map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n", "b.go": "a.go", "c.go": "../../a.go", "gone.go": "a.go"}

	to := t.TempDir()
	passedOver, err := revision.CopyAsCheckedOut(".", to)

	if err != nil || !reflect.DeepEqual(passedOver, churn.PassedOver{}) {
		t.Errorf("the copy passed over %+v (error %v), want nothing", passedOver, err)
	}
	if got := filesIn(t, to); !maps.Equal(got, written) {
		t.Errorf("the copy has %q, want %q", got, written)
	}
	if got := filesIn(t, clone.dir)["b.go"]; got != written["b.go"] {
		t.Errorf("the checkout has %q, want what the copy has", got)
	}
}

// The setting may be of after the checkout: a link that is there is one.
func TestTheCopyForACheckoutFollowsALinkThatIsThereWhateverTheSettingSays(t *testing.T) {
	r := newRepository(t)
	r.put(map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n"})
	if err := os.Symlink("a.go", filepath.Join(r.dir, "b.go")); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	r.commit(daysAgo(9))
	for _, setting := range []string{"true", "false"} {
		r.git("config", "core.symlinks", setting)
		to := t.TempDir()

		_, err := revisionOf(t, r.dir, "HEAD").CopyAsCheckedOut(".", to)

		if got := filesIn(t, to)["b.go"]; err != nil || got != "package a\n" {
			t.Errorf("with core.symlinks=%s the copy has %q (error %v), want the file that the link leads to", setting, got, err)
		}
	}
}
