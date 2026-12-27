package churn_test

import (
	"crypto/sha1"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

func revisionOf(t *testing.T, path, name string) churn.Revision {
	t.Helper()
	return revisionIn(t, located(t, path), name)
}

// revisionIn is the revision of a place that was found, which starts no program to find it again.
func revisionIn(t *testing.T, place *churn.Place, name string) churn.Revision {
	t.Helper()
	revision, err := place.RevisionOf(name)
	if err != nil {
		t.Fatal(err)
	}
	return revision
}

func TestTheHistoryOfARevisionIsThatOfItsCommitsAlone(t *testing.T) {
	r := newRepository(t)
	names := r.imports(on(daysAgo(200), "old.go"), on(daysAgo(30), "a/a.go"), on(daysAgo(20), "a/a.go", "b/b.go"), on(daysAgo(10), "a/a.go", "c.go"))
	r.checkOut()
	commit := names[2]
	r.git("tag", "--annotate", "--message", "a version", "v1", names[1])
	r.git("branch", "before", commit)
	root, place := read(t, r.dir, 6).Root, located(t, filepath.Join(r.dir, "a"))
	for name, want := range map[string]map[string]int{
		"v1": {"a/a.go": 1}, "before": {"a/a.go": 2, "b/b.go": 1}, commit: {"a/a.go": 2, "b/b.go": 1}, commit[:12]: {"a/a.go": 2, "b/b.go": 1},
		"HEAD~2": {"a/a.go": 1}, "HEAD": {"a/a.go": 3, "b/b.go": 1, "c.go": 1},
	} {
		history, err := revisionIn(t, place, name).Read(6, present, churn.History{}, everything)

		if err != nil {
			t.Fatal(err)
		}
		wantCommits(t, history, want)
		if history.Root != root {
			t.Errorf("the root of the history of %s is %s, want %s", name, history.Root, root)
		}
	}
}

func TestARevisionThatDoesNotExistIsSaidSo(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(1), "a.go")
	place := located(t, r.dir)
	for _, name := range []string{"mian", "", "HEAD~5", "a.go", "0123456789012345678901234567890123456789", "0123", "012"} {
		got, err := place.RevisionOf(name)

		want := "the revision " + name + " does not exist in the repository"
		if !errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
			t.Errorf("the revision %q is %+v with the error %v, want %q", name, got, err, want)
		}
	}
	if _, err := located(t, t.TempDir()).RevisionOf("HEAD"); !errors.Is(err, churn.ErrNoRepository) {
		t.Errorf("the error of a directory in no repository is %v, want %v", err, churn.ErrNoRepository)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := located(t, r.dir).RevisionOf("HEAD"); !errors.Is(err, churn.ErrNoGit) {
		t.Errorf("the error with no git is %v, want %v", err, churn.ErrNoGit)
	}
}

func TestANameOfSomethingElseThanACommitIsRefused(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(1), "a.go")
	place := located(t, r.dir)
	for _, name := range []string{"^HEAD", "--all", "-q", "HEAD..HEAD", "HEAD...HEAD", "HEAD:a.go", ":a.go", r.git("rev-parse", "HEAD^{tree}")} {
		got, err := place.RevisionOf(name)

		want := "the revision " + name + " is not that of a commit: give the name of one, of a branch or of a tag"
		if !errors.Is(err, churn.ErrNoCommitName) || err.Error() != want {
			t.Errorf("the revision %q is %+v with the error %v, want %q", name, got, err, want)
		}
	}
}

// Git finds a commit by its message in two forms, and takes all that follows the first for the message.
func TestACommitNamedByItsMessageIsToldTheFormThatIsTaken(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(1), "a.go")
	r.git("commit", "--quiet", "--allow-empty", "--message", "the rates of now")
	for _, text := range []string{"the rates", "none has it"} {
		_, err := located(t, r.dir).RevisionOf(":/" + text)

		want := "the revision :/" + text + " has a form that is not taken: give HEAD^{/" + text + "} in its place"
		if !errors.Is(err, churn.ErrOtherForm) || err.Error() != want {
			t.Errorf("the error of :/%s is %v, want %q", text, err, want)
		}
	}
	if got, err := located(t, r.dir).RevisionOf("HEAD^{/the rates}"); err != nil || got.Commit != r.git("rev-parse", "HEAD") {
		t.Errorf("the form that is given in its place gives %+v (error %v), want the last commit", got, err)
	}
}

func TestTheStartOfTheNamesOfManyCommitsIsToldAsAmbiguousWithEach(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go")
	tree := r.git("rev-parse", "HEAD^{tree}")
	// A person may have told git to check each signature that it shows, with a program that the repository may name.
	checks := t.TempDir()
	check := filepath.Join(t.TempDir(), "check")
	if err := os.WriteFile(check, []byte("#!/bin/sh\necho checked >>'"+filepath.ToSlash(checks)+"/checked'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.git("config", "log.showSignature", "true")
	r.git("config", "gpg.program", filepath.ToSlash(check))
	place := located(t, r.dir)
	started := map[string]string{} // a commit by the first four digits of its name
	for number := range 100000 {
		commit := fmt.Sprintf("tree %s\nauthor A <a@example.com> 0 +0000\ncommitter A <a@example.com> %d +0000\n"+
			"gpgsig -----BEGIN PGP SIGNATURE-----\n \n -----END PGP SIGNATURE-----\n\n%d\n", tree, daysAgo(9-number%2).Unix(), number)
		start := fmt.Sprintf("%x", sha1.Sum(fmt.Appendf(nil, "commit %d\x00%s", len(commit), commit)))[:4] // as git names it
		other, isThere := started[start]
		if started[start] = commit; !isThere {
			continue
		}
		var names []string
		for _, each := range []string{other, commit} {
			r.write("commit", each)
			names = append(names, r.git("hash-object", "-w", "-t", "commit", "commit"))
		}

		_, err := place.RevisionOf(start)

		if !errors.Is(err, churn.ErrAmbiguous) || !strings.HasPrefix(err.Error(), "the revision "+start+" is ambiguous: git has 2 commits that start so ("+start) {
			t.Errorf("the error of %s is %v, want one that says that it is ambiguous", start, err)
		}
		for _, name := range names {
			if !strings.Contains(fmt.Sprint(err), name[:5]) {
				t.Errorf("the error is %v, want it to name %s", err, name)
			}
			revisionIn(t, place, name)
		}
		if len(filesIn(t, checks)) != 0 {
			t.Error("the program that checks signatures was started")
		}
		if r.git("log", "-1", names[0]); len(filesIn(t, checks)) == 0 {
			t.Error("git starts no program to check a signature, so this test shows nothing of it")
		}
		return
	}
	t.Error("no two commits start alike, so this test shows nothing")
}

func TestARevisionThatAShallowCloneDoesNotHaveIsToldWithHowToFetchIt(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "a.go"), on(daysAgo(8), "a.go"), on(daysAgo(7), "a.go"))
	r.git("branch", "before", "HEAD~1")
	shallow := r.clone("--depth=1")
	place := located(t, shallow.dir)
	for _, name := range []string{"before", "HEAD~2"} {
		_, err := place.RevisionOf(name)

		want := "the repository is a shallow clone that does not have the revision " + name + "; fetch the whole history with " +
			"`git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a GitHub workflow"
		if !errors.Is(err, churn.ErrShallow) || errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
			t.Errorf("the error of the revision %s is %v, want %q", name, err, want)
		}
	}
	revisionIn(t, place, "HEAD")

	shallow.git("fetch", "--quiet", "--unshallow")

	revisionIn(t, place, "HEAD~2")
}

func TestARevisionThatIsNotReadAsItIsIsQuotedInWhatGivesIt(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "a.go"), on(daysAgo(8), "a.go"))
	r.git("branch", "turned\u202e")
	shallow, whole := located(t, r.clone("--depth=1").dir), located(t, r.clone().dir)
	for _, test := range []struct {
		place      *churn.Place
		name, want string
	}{
		{shallow, "gone\x1b7", "does not have the revision \"gone\\x1b7\"; fetch"},
		{whole, "gone\x1b7", "the revision \"gone\\x1b7\" does not exist"},
		{whole, "-gone\x1b7", "the revision \"-gone\\x1b7\" is not that of a commit"},
		{whole, "gone\x1b7..HEAD", "the revision \"gone\\x1b7..HEAD\" is not that of a commit"},
		{whole, ":/gone\x1b7", "the revision \":/gone\\x1b7\" has a form that is not taken: give \"HEAD^{/gone\\x1b7}\" in its place"},
		{whole, "turned\u202e", "the branch \"origin/turned\\u202e\" of a remote does: give \"origin/turned\\u202e\" in its place"},
	} {
		if _, err := test.place.RevisionOf(test.name); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("the error of the revision %q is %q, want in it %q", test.name, err, test.want)
		}
	}
}

func TestARevisionThatOnlyARemoteHasIsToldWithTheNameToGive(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "a.go"), on(daysAgo(8), "a.go"))
	r.git("branch", "team/topic")
	for _, clone := range []repository{r.clone(), r.clone("--depth=1", "--no-single-branch")} {
		clone.git("remote", "add", "fork", r.dir)
		clone.git("fetch", "--quiet", "fork", "main:refs/remotes/fork/main", "main:refs/remotes/fork/only")
		clone.git("checkout", "--quiet", "--detach")
		clone.git("branch", "--quiet", "--delete", "--force", "main")
		place := located(t, clone.dir)
		for name, remote := range map[string]string{"main": "origin/main", "team/topic": "origin/team/topic", "only": "fork/only"} {
			_, err := place.RevisionOf(name)

			want := "the revision " + name + " does not exist in the repository, but the branch " + remote + " of a remote does: give " + remote + " in its place"
			if !errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
				t.Errorf("the error of the revision %s is %v, want %q", name, err, want)
			}
			revisionIn(t, place, remote)
		}
		for _, name := range []string{"topic", "mai", "m*", "in/main"} {
			if _, err := place.RevisionOf(name); err == nil || strings.Contains(err.Error(), "remote") {
				t.Errorf("the error of the revision %s is %v, want one that names no branch of a remote", name, err)
			}
		}
	}
}
