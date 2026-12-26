package churn_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

func TestTheCopyForACheckoutThatHasNoLinksHasTheTextOfEachAsTheCheckoutDoes(t *testing.T) {
	r := newRepository(t)
	commits := gittest.Import(t, r.dir, gittest.Commit{
		At:    daysAgo(9),
		Files: map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n", "to-a": "a.go", "outside": "../../a.go"},
		Links: map[string]string{"b.go": "a.go", "c.go": "../../a.go", "gone.go": "a.go"},
	})
	clone := r.clone("-c", "core.symlinks=false")
	clone.git("rm", "--quiet", "gone.go")
	revision := churn.Revision{Root: clone.dir, Commit: commits[0]}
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

// lookOnlyIn makes the checkout sparse, with the files of these directories and those directly in the ones above them. Before
// git 2.37 that has to be asked for.
func (r repository) lookOnlyIn(directories ...string) {
	r.t.Helper()
	r.git("config", "core.sparseCheckoutCone", "true")
	r.git(append([]string{"sparse-checkout", "set"}, directories...)...)
}

// sparseClone is a clone of a repository made with these options, whose checkout has the directory a and the files at the root.
func sparseClone(t *testing.T, options ...string) repository {
	t.Helper()
	return repository{t: t, dir: filepath.Join(copyOf(t, "sparse clone "+strings.Join(options, " "), func(directory string) {
		r := newRepositoryIn(t, filepath.Join(directory, "whole"))
		r.git("config", "uploadpack.allowFilter", "true")
		r.imports(on(daysAgo(9), "go.mod", "a/a.go", "b/b.go", "b/deep/é.go", "c/c.go"))
		r.cloneBeside(append([]string{"--sparse"}, options...)...).lookOnlyIn("a")
	}), "clone")}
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

// withSubmodules is a repository with one commit, which has these files and, at these places, the last commit of the others.
func withSubmodules(t *testing.T, others map[string]repository, files ...string) repository {
	t.Helper()
	r, commit := newRepository(t), gittest.Commit{At: daysAgo(9), Files: map[string]string{}, Submodules: map[string]string{}}
	for _, file := range files {
		commit.Files[file] = oneMoreLine(file)
	}
	for place, other := range others {
		commit.Files[".gitmodules"] += fmt.Sprintf("[submodule %q]\n\tpath = %s\n\turl = %q\n", place, place, filepath.ToSlash(other.dir))
		commit.Submodules[place] = strings.TrimSpace(filesIn(t, filepath.Join(other.dir, ".git", "refs"))["heads/main"])
	}
	gittest.Import(t, r.dir, commit)
	return r
}

// A clone has the place of each submodule, and what is in it only when that was asked for.
func TestTheSubmodulesThatAreNotCheckedOutAreListedAlsoBelowAnother(t *testing.T) {
	deep := historyOf(t, on(daysAgo(9), "d.go"))
	middle := withSubmodules(t, map[string]repository{"deep": deep}, "m.go")
	r := withSubmodules(t, map[string]repository{"in/lib": middle, "ui": deep}, "go.mod", "in/a.go")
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
	// Whatever else is in the directory of a submodule is not what the commit names, with the mark of a repository or not.
	clone.put(map[string]string{"ui/ui": "", "ui/ui.go": "package ui\n", "in/lib/deep/.DS_Store": ""})
	want(".", "in/lib/deep", "ui")
	want("ui", "ui")
	clone.put(map[string]string{"ui/.git/x": ""}) // git takes it for no repository
	want(".", "in/lib/deep", "ui")
	if err := os.RemoveAll(filepath.Join(clone.dir, "ui")); err != nil {
		t.Fatal(err)
	}
	clone.put(map[string]string{"ui": "a file\n"})
	want(".", "in/lib/deep", "ui")
	if err := os.Remove(filepath.Join(clone.dir, "ui")); err != nil {
		t.Fatal(err)
	}
	deep.checkOut() // so that only the link keeps its files from being read
	if err := os.Symlink(deep.dir, filepath.Join(clone.dir, "ui")); err != nil {
		t.Skipf("this system does not let the tests make a link: %v", err)
	}
	// No directory behind a link is read.
	if _, got, err := churn.NotCheckedOut(clone.dir); err != nil || !slices.Equal(got.Submodules, []string{"in/lib/deep", "ui"}) {
		t.Errorf("with a link to a repository the checkout lacks %+v (error %v), want also the submodule ui", got, err)
	}
}

// Git leaves the mark of a repository alone when the commit of the submodule is not where it asked for it.
func TestASubmoduleIsCheckedOutWhenAFileOfItsIndexIsThere(t *testing.T) {
	deep := historyOf(t, on(daysAgo(9), "d.go"))
	middle := withSubmodules(t, map[string]repository{"deep": deep}, "m.go")
	r := withSubmodules(t, map[string]repository{"lib": middle}, "go.mod")
	withAll := func(clone repository) {
		clone.git("-c", "protocol.file.allow=always", "submodule", "--quiet", "update", "--init", "--recursive")
	}
	for name, test := range map[string]struct {
		prepare func(clone repository)
		want    []string
	}{
		"a repository with no file of its index": {func(clone repository) { clone.git("init", "--quiet", "lib") }, []string{"lib"}},
		"a repository whose index has nothing": {func(clone repository) {
			clone.git("init", "--quiet", "lib")
			clone.git("-C", "lib", "read-tree", "--empty")
		}, []string{"lib"}},
		"a repository with nothing in its index and a stray file": {func(clone repository) {
			clone.git("clone", "--quiet", "--no-checkout", middle.dir, "lib")
			clone.put(map[string]string{"lib/stray.go": "package stray\n"})
		}, []string{"lib"}},
		"only the submodule inside it has its files": {func(clone repository) {
			withAll(clone)
			for _, file := range []string{"m.go", ".gitmodules"} {
				if err := os.Remove(filepath.Join(clone.dir, "lib", file)); err != nil {
					t.Fatal(err)
				}
			}
		}, []string{"lib"}},
		"one of its files is there": {func(clone repository) {
			withAll(clone)
			if err := os.Remove(filepath.Join(clone.dir, "lib", "m.go")); err != nil {
				t.Fatal(err)
			}
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			clone := r.clone()
			test.prepare(clone)
			if _, got, err := churn.NotCheckedOut(clone.dir); err != nil || !slices.Equal(got.Submodules, test.want) || len(got.Files) != 0 {
				t.Errorf("the checkout lacks %+v (error %v), want the submodules %q", got, err, test.want)
			}
		})
	}
}

// Nobody would be right to say that what is there is missing: git refuses to look into what belongs to another person.
func TestASubmoduleOfWhichGitDoesNotTellIsCheckedOutWhenItHasFiles(t *testing.T) {
	clone := withSubmodules(t, map[string]repository{"lib": historyOf(t, on(daysAgo(9), "l.go"))}, "go.mod").clone()
	for file, want := range map[string][]string{"": {"lib"}, "lib/l.go": nil} {
		clone.put(map[string]string{"lib/.git": "gitdir: ../nowhere\n"})
		if file != "" {
			clone.put(map[string]string{file: "package lib\n"})
		}
		if _, got, err := churn.NotCheckedOut(clone.dir); err != nil || !slices.Equal(got.Submodules, want) {
			t.Errorf("with the file %q the checkout lacks %+v (error %v), want the submodules %q", file, got, err, want)
		}
		if err := os.RemoveAll(filepath.Join(clone.dir, "lib")); err != nil {
			t.Fatal(err)
		}
	}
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
			files := map[string]string{}
			for _, file := range []string{"go.mod", "a/a.go", "a/gone/x.go", "b/b.go", "b/old/o.go", "b/text"} {
				files[file] = oneMoreLine(file)
			}
			first := gittest.Import(t, r.dir,
				gittest.Commit{At: daysAgo(9), Files: files, Links: map[string]string{"b/link.go": ""}, Submodules: map[string]string{"b/sub": strings.Repeat("1", 40)}},
				gittest.Commit{At: daysAgo(8), Removed: []string{"a/gone", "b/old"}},
			)[0]
			clone := r.clone(append([]string{"--sparse"}, options...)...)
			clone.lookOnlyIn("a")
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

// Every git answers the same about the files that the revision has and the checkout has no more, for rules of both kinds, and
// none leaves anything in the repository nor starts a hook of it.
func TestWhatTheRulesOfACheckoutLeaveOutOfARevisionIsTheSameWithAnyGit(t *testing.T) {
	r := newRepository(t)
	first := r.imports(on(daysAgo(9), "root.go", "a/a.go", "a/deep/x.go", "b/b.go", "b/one.go", "b/old/é o.go", "c/d/d.go", "c/kept.go"),
		on(daysAgo(8)).without("root.go", "a/deep/x.go", "b/one.go", "b/old/é o.go", "c/d/d.go"))[0]
	cloned := gittest.TreeOf(t, r.clone().dir)
	notInA := []string{"b/b.go", "b/old/é o.go", "b/one.go", "c/d/d.go", "c/kept.go"}
	for name, test := range map[string]struct {
		makeSparse func(clone repository)
		leftOut    []string
	}{
		"a directory":             {func(clone repository) { clone.lookOnlyIn("a") }, notInA},
		"a directory in another":  {func(clone repository) { clone.lookOnlyIn("c/d") }, []string{"a/a.go", "a/deep/x.go", "b/b.go", "b/old/é o.go", "b/one.go"}},
		"an index of directories": {func(clone repository) { clone.git("config", "index.sparse", "true"); clone.lookOnlyIn("a") }, notInA},
		"patterns": {func(clone repository) {
			clone.git("config", "core.sparseCheckoutCone", "false")
			clone.git("sparse-checkout", "init", "--no-cone") // git 2.34 takes this option of "set" for a pattern
			clone.git("sparse-checkout", "set", "/*", "!/b/*", "/b/one.go", "!d.go")
		}, []string{"b/b.go", "b/old/é o.go", "c/d/d.go"}},
		"a file by hand": {func(clone repository) {
			clone.git("update-index", "--skip-worktree", "b/b.go")
			if err := os.Remove(filepath.Join(clone.dir, "b", "b.go")); err != nil {
				t.Fatal(err)
			}
		}, []string{"b/b.go"}},
	} {
		clone := repository{t: t, dir: t.TempDir()}
		cloned.Write(t, clone.dir)
		test.makeSparse(clone.knowsItsFiles())
		clone.put(map[string]string{"hooks/post-index-change": "#!/bin/sh\n: >'" + filepath.ToSlash(clone.dir) + "/ran'\n"})
		if err := os.Chmod(filepath.Join(clone.dir, "hooks", "post-index-change"), 0o700); err != nil {
			t.Fatal(err)
		}
		clone.git("config", "core.hooksPath", filepath.Join(clone.dir, "hooks"))
		if name != "an index of directories" { // git has not both
			clone.git("config", "core.splitIndex", "true")
		}
		for _, does := range []string{"", knowsNoCheckRules} {
			t.Run(name+" "+does, func(t *testing.T) {
				before, to := filesIn(t, clone.dir), t.TempDir()
				if does != "" {
					replaceGit(t, does)
				}

				passedOver, err := churn.Revision{Root: clone.dir, Commit: first}.CopyAsCheckedOut(".", to)

				if err != nil || !slices.Equal(passedOver.NotCheckedOut, test.leftOut) {
					t.Errorf("left out are %q (error %v), want %q", passedOver.NotCheckedOut, err, test.leftOut)
				}
				if got := len(filesIn(t, to)); got != 8-len(test.leftOut) {
					t.Errorf("the copy has %d files, want the other %d", got, 8-len(test.leftOut))
				}
				if after := filesIn(t, clone.dir); !maps.Equal(after, before) {
					t.Errorf("there are %d files in the clone, and there were %d: want each as it was", len(after), len(before))
				}
			})
		}
	}
}

// A file that was removed and one that the checkout never had would look the same.
func TestARevisionIsNotCopiedWhenGitDoesNotSayWhatTheRulesOfTheCheckoutLeaveOut(t *testing.T) {
	r := newRepository(t)
	first := r.imports(on(daysAgo(9), "a/a.go", "b/b.go", "b/gone.go"))[0]
	clone := r.clone()
	clone.lookOnlyIn("a")
	revision := churn.Revision{Root: clone.dir, Commit: first}
	replaceGit(t, knowsNoSparse)

	if _, err := revision.CopyAsCheckedOut(".", t.TempDir()); err != nil {
		t.Errorf("with no file that is gone the error is %v, want none: the index has the answer", err)
	}
	clone.git("rm", "--quiet", "--cached", "--sparse", "b/gone.go")
	_, err := revision.CopyAsCheckedOut(".", t.TempDir())

	const want = "which files of the revision this checkout, which is sparse, would leave out is not known: "
	if !errors.Is(err, churn.ErrGitFailed) || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("the error is %v, want one of git that starts with %q", err, want)
	}
}
