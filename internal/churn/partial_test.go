package churn_test

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
	"github.com/br-arruda/golang-coupling/internal/gittest"
)

const remedy = "; fetch what is missing with `git fetch --refetch --no-filter`, " +
	"or with `git -c fetch.negotiationAlgorithm=noop fetch --no-filter --depth=2147483647` where git is older than 2.36, " +
	"or leave out `filter` and `sparse-checkout` in the checkout of a GitHub workflow"

func wantPartial(t *testing.T, err error, lacks string) {
	t.Helper()
	partial, ok := errors.AsType[churn.Partial](err)
	if want := "the repository is a partial clone that lacks " + lacks + remedy; !ok || partial.Lacks != lacks || err.Error() != want {
		t.Errorf("the error is %v, want %s", err, want)
	}
}

func TestWhatAPartialCloneLacksIsToldWithHowMuchAndWithTheRemedy(t *testing.T) {
	const lists = "lists of the files in directories (at least "
	r := historyOf(t, on(daysAgo(9), "a/a.go", "b.go", "go.mod"), on(daysAgo(8), "a/a.go", "b.go"), on(daysAgo(7), "a/a.go"))
	r.git("config", "uploadpack.allowFilter", "true")
	for _, test := range []struct{ filter, copied, history, versions string }{
		{"blob:none", "files to read (2 of 3)", "", "versions of the files that the commits changed (2 of 3)"},
		{"tree:0", lists + "1)", lists + "2)", ""},
		{"tree:1", lists + "1)", lists + "2)", ""},
	} {
		t.Run(test.filter, func(t *testing.T) {
			place := located(t, r.clone("--filter="+test.filter).dir)
			revision := revisionIn(t, place, "HEAD~2")

			_, err := revision.Copy(".", t.TempDir())
			wantPartial(t, err, test.copied)
			if _, err := revision.Differences(); test.history != "" {
				wantPartial(t, err, test.copied)
			} else if err != nil {
				t.Errorf("the lists of the files are there, and to compare them gives the error %v", err)
			}
			if _, err := branchIn(t, place, 6).Changed("a"); test.history != "" {
				wantPartial(t, err, test.history)
			} else if err != nil {
				t.Errorf("the lists of the files are there, and what each commit changed gives the error %v", err)
			}

			if _, err := revision.Moves(churn.History{}); test.history != "" {
				wantPartial(t, err, test.history)
			} else if err != nil {
				t.Errorf("the lists of the files are there, and to look for what moved gives the error %v", err)
			}

			history, err := place.Read(6, present, everything)
			if test.history != "" {
				wantPartial(t, err, test.history)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			changes, err := history.ChangesIn([]string{"a"}, noneIsKnown, func(churn.Version, string) {})
			wantPartial(t, err, test.versions)
			if changes != nil {
				t.Errorf("the changes are %v, want none: they are not all known", changes)
			}
		})
	}
}

// What was fetched makes the same clone whole, though git still has it as a partial one.
func TestTheRemedyGivesAPartialCloneAllThatIsRead(t *testing.T) {
	commands := regexp.MustCompile("`git ([^`]+)`").FindAllStringSubmatch(churn.Remedy, -1)
	if len(commands) != 2 {
		t.Fatalf("the remedy has the commands %q, want one for the gits of now and one for the older ones", commands)
	}
	for _, command := range commands {
		for _, filter := range []string{"blob:none", "tree:0"} {
			t.Run(command[0]+" with "+filter, func(t *testing.T) {
				clone, first, _ := partialClone(t, filter)
				version := clone.git("version")
				if strings.Contains(command[1], "--refetch") && (strings.Contains(version, " 2.34.") || strings.Contains(version, " 2.35.")) {
					t.Skipf("this command needs git 2.36, and this is %s", version)
				}
				clone.git(strings.Fields(command[1])...)

				_, notCopied := revisionOf(t, clone.dir, first).Copy(".", t.TempDir())
				_, notChanged := read(t, clone.dir, 6).ChangesIn([]string{"a"}, noneIsKnown, func(churn.Version, string) {})

				if err := errors.Join(notCopied, notChanged); err != nil {
					t.Errorf("after the remedy, the clone gives the error %v", err)
				}
			})
		}
	}
}

func TestThePartialCloneWithNoCheckoutIsToldAsSuchWhenItIsComparedWithItsLastCommit(t *testing.T) {
	r := newRepository(t)
	r.git("config", "uploadpack.allowFilter", "true")
	r.commitChange(daysAgo(9), "a.go")

	_, err := churn.Uncommitted(r.clone("--filter=tree:0", "--no-checkout").dir, ".")

	wantPartial(t, err, "lists of the files in directories (at least 1)")
}

// The error of a damaged repository is not that it is a partial clone, which no fetch mends.
func TestAFailureOfAnotherCauseIsNotToldAsThatOfAPartialClone(t *testing.T) {
	r := historyOf(t, on(daysAgo(9), "a.go"), on(daysAgo(8), "a.go"))
	r.git("config", "uploadpack.allowFilter", "true")
	clone := r.clone("--filter=blob:none")
	packs, err := filepath.Glob(filepath.Join(clone.dir, ".git", "objects", "pack", "*.pack"))
	if err != nil {
		t.Fatal(err)
	}
	for _, pack := range packs {
		if err := errors.Join(os.Chmod(pack, 0o600), os.Truncate(pack, 40)); err != nil {
			t.Fatal(err)
		}
	}

	_, err = located(t, clone.dir).Read(6, present, everything)

	if _, isPartial := errors.AsType[churn.Partial](err); isPartial || !errors.Is(err, churn.ErrGitFailed) {
		t.Errorf("the error is %v, want one of git", err)
	}
}

// The links are read before the files, to know which file each one leads to.
func TestTheLinksThatAPartialCloneLacksAreToldAsLinks(t *testing.T) {
	r := newRepository(t)
	r.git("config", "uploadpack.allowFilter", "true")
	files := map[string]string{"a.go": "package a\n", "b.go": "package b\n"}
	gittest.Import(t, r.dir, gittest.Commit{At: daysAgo(9), Files: files, Links: map[string]string{"link.go": "a.go"}})

	_, err := revisionOf(t, r.clone("--filter=blob:none", "--no-checkout").dir, "HEAD").Copy(".", t.TempDir())

	wantPartial(t, err, "symbolic links to read (1 of 1)")
}
