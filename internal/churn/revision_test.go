package churn_test

import (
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
	revision, err := located(t, path).RevisionOf(name)
	if err != nil {
		t.Fatal(err)
	}
	return revision
}

func TestTheHistoryOfARevisionIsThatOfItsCommitsAlone(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(200), "old.go")
	r.commitChange(daysAgo(30), "a/a.go")
	r.git("tag", "--annotate", "--message", "a version", "v1")
	r.commitChange(daysAgo(20), "a/a.go", "b/b.go")
	commit := r.git("rev-parse", "HEAD")
	r.git("branch", "before")
	r.commitChange(daysAgo(10), "a/a.go", "c.go")
	for name, want := range map[string]map[string]int{
		"v1": {"a/a.go": 1}, "before": {"a/a.go": 2, "b/b.go": 1}, commit: {"a/a.go": 2, "b/b.go": 1}, commit[:12]: {"a/a.go": 2, "b/b.go": 1},
		"HEAD~2": {"a/a.go": 1}, "HEAD": {"a/a.go": 3, "b/b.go": 1, "c.go": 1},
	} {
		history, err := revisionOf(t, filepath.Join(r.dir, "a"), name).Read(6, present, churn.History{}, everything)

		if err != nil {
			t.Fatal(err)
		}
		wantCommits(t, history, want)
		if whole := read(t, r.dir, 6); history.Root != whole.Root {
			t.Errorf("the root of the history of %s is %s, want %s", name, history.Root, whole.Root)
		}
	}
}

func TestARevisionThatDoesNotExistIsSaidSo(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(1), "a.go")
	for _, name := range []string{"mian", "", "HEAD~5", "a.go", "0123456789012345678901234567890123456789", "0123", "012"} {
		got, err := located(t, r.dir).RevisionOf(name)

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
	for _, name := range []string{"^HEAD", "--all", "-q", "HEAD..HEAD", "HEAD...HEAD", "HEAD:a.go", ":a.go", r.git("rev-parse", "HEAD^{tree}")} {
		got, err := located(t, r.dir).RevisionOf(name)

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
	started := map[string][]string{} // the names of the commits by their first four digits
	for number := range 100000 {
		r.write("commit", fmt.Sprintf("tree %s\nauthor A <a@example.com> 0 +0000\ncommitter A <a@example.com> %d +0000\n"+
			"gpgsig -----BEGIN PGP SIGNATURE-----\n \n -----END PGP SIGNATURE-----\n\n%d\n", tree, daysAgo(9-number%2).Unix(), number))
		name := r.git("hash-object", "-w", "-t", "commit", "commit")
		start := name[:4]
		if started[start] = append(started[start], name); len(started[start]) < 2 {
			continue
		}

		_, err := located(t, r.dir).RevisionOf(start)

		if !errors.Is(err, churn.ErrAmbiguous) || !strings.HasPrefix(err.Error(), "the revision "+start+" is ambiguous: git has 2 commits that start so ("+start) {
			t.Errorf("the error of %s is %v, want one that says that it is ambiguous", start, err)
		}
		for _, name := range started[start] {
			if !strings.Contains(fmt.Sprint(err), name[:5]) {
				t.Errorf("the error is %v, want it to name %s", err, name)
			}
			revisionOf(t, r.dir, name)
		}
		if len(filesIn(t, checks)) != 0 {
			t.Error("the program that checks signatures was started")
		}
		if r.git("log", "-1", started[start][0]); len(filesIn(t, checks)) == 0 {
			t.Error("git starts no program to check a signature, so this test shows nothing of it")
		}
		return
	}
	t.Error("no two commits start alike, so this test shows nothing")
}

func TestARevisionThatAShallowCloneDoesNotHaveIsToldWithHowToFetchIt(t *testing.T) {
	r := newRepository(t)
	for day := range 3 {
		r.commitChange(daysAgo(9-day), "a.go")
	}
	r.git("branch", "before", "HEAD~1")
	shallow := r.clone("--depth=1")
	for _, name := range []string{"before", "HEAD~2"} {
		_, err := located(t, shallow.dir).RevisionOf(name)

		want := "the repository is a shallow clone that does not have the revision " + name + "; fetch the whole history with " +
			"`git fetch --unshallow`, or with `fetch-depth: 0` in the checkout of a GitHub workflow"
		if !errors.Is(err, churn.ErrShallow) || errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
			t.Errorf("the error of the revision %s is %v, want %q", name, err, want)
		}
	}
	revisionOf(t, shallow.dir, "HEAD")

	shallow.git("fetch", "--quiet", "--unshallow")

	revisionOf(t, shallow.dir, "HEAD~2")
}

func TestARevisionThatIsNotReadAsItIsIsQuotedInWhatGivesIt(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a.go")
	r.commitChange(daysAgo(8), "a.go")
	r.git("branch", "turned\u202e")
	shallow, whole := r.clone("--depth=1"), r.clone()
	for _, test := range []struct{ directory, name, want string }{
		{shallow.dir, "gone\x1b7", "does not have the revision \"gone\\x1b7\"; fetch"},
		{whole.dir, "gone\x1b7", "the revision \"gone\\x1b7\" does not exist"},
		{whole.dir, "-gone\x1b7", "the revision \"-gone\\x1b7\" is not that of a commit"},
		{whole.dir, "gone\x1b7..HEAD", "the revision \"gone\\x1b7..HEAD\" is not that of a commit"},
		{whole.dir, ":/gone\x1b7", "the revision \":/gone\\x1b7\" has a form that is not taken: give \"HEAD^{/gone\\x1b7}\" in its place"},
		{whole.dir, "turned\u202e", "the branch \"origin/turned\\u202e\" of a remote does: give \"origin/turned\\u202e\" in its place"},
	} {
		if _, err := located(t, test.directory).RevisionOf(test.name); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("the error of the revision %q is %v, want in it %q", test.name, err, test.want)
		}
	}
}

func TestARevisionThatOnlyARemoteHasIsToldWithTheNameToGive(t *testing.T) {
	r := newRepository(t)
	for day := range 2 {
		r.commitChange(daysAgo(9-day), "a.go")
	}
	r.git("branch", "team/topic")
	for _, clone := range []repository{r.clone(), r.clone("--depth=1", "--no-single-branch")} {
		clone.git("remote", "add", "fork", r.dir)
		clone.git("fetch", "--quiet", "fork", "main:refs/remotes/fork/main", "main:refs/remotes/fork/only")
		clone.git("checkout", "--quiet", "--detach")
		clone.git("branch", "--quiet", "--delete", "--force", "main")
		for name, remote := range map[string]string{"main": "origin/main", "team/topic": "origin/team/topic", "only": "fork/only"} {
			_, err := located(t, clone.dir).RevisionOf(name)

			want := "the revision " + name + " does not exist in the repository, but the branch " + remote + " of a remote does: give " + remote + " in its place"
			if !errors.Is(err, churn.ErrNoRevision) || err.Error() != want {
				t.Errorf("the error of the revision %s is %v, want %q", name, err, want)
			}
			revisionOf(t, clone.dir, remote)
		}
		for _, name := range []string{"topic", "mai", "m*", "in/main"} {
			if _, err := located(t, clone.dir).RevisionOf(name); err == nil || strings.Contains(err.Error(), "remote") {
				t.Errorf("the error of the revision %s is %v, want one that names no branch of a remote", name, err)
			}
		}
	}
}
