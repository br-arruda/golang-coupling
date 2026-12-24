package churn_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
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

// sparseClone is a clone of a repository made with these options, whose checkout has the directory a and the files at the root.
func sparseClone(t *testing.T, options ...string) repository {
	t.Helper()
	r := newRepository(t)
	r.git("config", "uploadpack.allowFilter", "true")
	r.commitChange(daysAgo(9), "go.mod", "a/a.go", "b/b.go", "b/deep/é.go", "c/c.go")
	clone := r.clone(append([]string{"--sparse"}, options...)...)
	clone.git("sparse-checkout", "set", "a")
	return clone
}

func TestTheFilesThatASparseCheckoutLeavesOutAreListed(t *testing.T) {
	for name, options := range map[string][]string{
		"a clone": nil, "a partial clone": {"--filter=blob:none"}, "an index that has only the directories": {"-c", "index.sparse=true"},
	} {
		t.Run(name, func(t *testing.T) {
			clone := sparseClone(t, options...)
			clone.put(map[string]string{"c/c.go": "package here\n"}) // a file that is there is read, whatever the patterns say
			before := filesIn(t, clone.dir)
			for directory, want := range map[string][]string{".": {"b/b.go", "b/deep/é.go"}, "a": nil} {
				root, absent, err := churn.NotCheckedOut(filepath.Join(clone.dir, directory))

				got := absent.Files
				if same, _ := os.Stat(root); err != nil || !slices.Equal(got, want) || len(absent.Submodules) != 0 || !os.SameFile(same, stat(t, clone.dir)) {
					t.Errorf("below %s, the checkout of %s lacks %q (error %v), want %q in %s", directory, root, got, err, want, clone.dir)
				}
			}
			if after := filesIn(t, clone.dir); !maps.Equal(after, before) {
				t.Errorf("there are %d files in the clone, and there were %d: want each as it was", len(after), len(before))
			}
		})
	}
}

func TestACheckoutThatIsNotSparseLeavesOutNothing(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/a.go", "b/b.go")
	r.git("rm", "--quiet", "--cached", "a/a.go")
	if err := os.Remove(filepath.Join(r.dir, "b", "b.go")); err != nil {
		t.Fatal(err)
	}

	if _, got, err := churn.NotCheckedOut(r.dir); err != nil || len(got.Files)+len(got.Submodules) != 0 {
		t.Errorf("the checkout lacks %q (error %v), want nothing: a file that the person removed is a change", got, err)
	}
}

// A clone has the place of each submodule, and what is in it only when that was asked for.
func TestTheSubmodulesThatAreNotCheckedOutAreListedAlsoBelowAnother(t *testing.T) {
	deep, middle, r := newRepository(t), newRepository(t), newRepository(t)
	deep.commitChange(daysAgo(9), "d.go")
	middle.commitChange(daysAgo(9), "m.go")
	r.commitChange(daysAgo(9), "go.mod", "in/a.go")
	add := func(to repository, from, place string) {
		to.git("-c", "protocol.file.allow=always", "submodule", "--quiet", "add", from, place)
		to.git("commit", "--quiet", "--message", "a submodule")
	}
	add(middle, deep.dir, "deep")
	add(r, middle.dir, "in/lib")
	add(r, deep.dir, "ui")
	update := func(clone repository, options ...string) {
		clone.git(append([]string{"-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init"}, options...)...)
	}
	clone := r.clone()
	want := func(directory string, places ...string) {
		t.Helper()
		before := filesIn(t, clone.dir)
		if _, got, err := churn.NotCheckedOut(filepath.Join(clone.dir, directory)); err != nil || !slices.Equal(got.Submodules, places) || len(got.Files) != 0 {
			t.Errorf("below %s, the checkout lacks %+v (error %v), want the submodules %q", directory, got, err, places)
		}
		if after := filesIn(t, clone.dir); !maps.Equal(after, before) {
			t.Errorf("there are %d files in the clone, and there were %d: want each as it was", len(after), len(before))
		}
	}

	want(".", "in/lib", "ui")
	want("in", "in/lib")
	update(clone, "in/lib")
	want(".", "in/lib/deep", "ui")
	update(clone, "--recursive")
	want(".")
	clone.git("submodule", "--quiet", "deinit", "--force", "ui")
	want(".", "ui")
	// Where only the mark of the repository is left, nothing is there to read.
	if err := os.Remove(filepath.Join(clone.dir, "in", "lib", "deep", "d.go")); err != nil {
		t.Fatal(err)
	}
	want(".", "in/lib/deep", "ui")
	// A place that is no repository but has files is read as any directory is.
	clone.put(map[string]string{"ui/ui.go": "package ui\n"})
	want(".", "in/lib/deep")
}

func stat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// What the checkout leaves out of a directory is left out also where the revision has other files in it than now.
func TestTheCopyForASparseCheckoutHasNoneOfWhatTheCheckoutLeavesOut(t *testing.T) {
	for name, options := range map[string][]string{"a clone": nil, "a partial clone": {"--filter=blob:none"}} {
		t.Run(name, func(t *testing.T) {
			r := newRepository(t)
			r.git("config", "uploadpack.allowFilter", "true")
			r.commitChange(daysAgo(9), "go.mod", "a/a.go", "a/gone/x.go", "b/b.go", "b/old/o.go", "b/text")
			r.git("update-index", "--add", "--cacheinfo", "120000,"+r.git("hash-object", "-w", "--stdin")+",b/link.go")
			r.git("update-index", "--add", "--cacheinfo", "160000,"+r.git("rev-parse", "HEAD")+",b/sub")
			r.git("commit", "--quiet", "--message", "a link and a submodule")
			first := r.git("rev-parse", "HEAD")
			r.git("rm", "--quiet", "--cached", "-r", "a/gone", "b/old")
			r.git("commit", "--quiet", "--message", "gone")
			clone := r.clone(append([]string{"--sparse"}, options...)...)
			clone.git("sparse-checkout", "set", "a")
			revision, to := churn.Revision{Root: clone.dir, Commit: first}, t.TempDir()
			before := filesIn(t, clone.dir)

			passedOver, err := revision.CopyAsCheckedOut(".", to)

			// The checkout has the directory a, so what was removed from it is a change, which the copy has to show.
			missing := options != nil
			if missing {
				if _, isPartial := errors.AsType[churn.Partial](err); !isPartial || !strings.Contains(err.Error(), "files to read (1 of 3)") {
					t.Errorf("the error is %v, want that the clone lacks the file that was removed from a", err)
				}
			} else if want := (churn.PassedOver{Submodules: []string{"b/sub"}, NotCheckedOut: []string{"b/b.go", "b/link.go", "b/old/o.go"}}); err != nil || !reflect.DeepEqual(passedOver, want) {
				t.Errorf("the copy passed over %+v (error %v), want %+v", passedOver, err, want)
			} else if got := slices.Sorted(maps.Keys(filesIn(t, to))); !slices.Equal(got, []string{"a/a.go", "a/gone/x.go", "go.mod"}) {
				t.Errorf("the copy has %q, want what the checkout would have", got)
			}
			if after := filesIn(t, clone.dir); !maps.Equal(after, before) {
				t.Errorf("there are %d files in the clone, and there were %d: want each as it was", len(after), len(before))
			}
		})
	}
}
