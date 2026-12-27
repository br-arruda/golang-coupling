package churn_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// followed is the history of the directory, with its files followed to where they came from.
func followed(t *testing.T, directory string, months int) churn.History {
	t.Helper()
	history := read(t, directory, months)
	history.FollowFiles(everything, &churn.KnownMoves{})
	return history
}

// arrivalsAfter gives those of a repository after this change. Four commits, on three days, changed the file x.go of its directory a, and the
// first of them y.go too.
func arrivalsAfter(t *testing.T, change func(r repository)) map[string]churn.Arrival {
	t.Helper()
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/x.go", "a/y.go", "a/x_test.go")
	r.commitChange(daysAgo(8), "a/x.go", "a/x_test.go")
	r.commitChange(daysAgo(7), "a/x.go")
	r.commitChange(daysAgo(7), "a/x.go", "a/x_test.go")
	change(r)
	return followed(t, r.dir, 6).Arrivals
}

// rename moves a directory or a file in the working tree, and tells git nothing.
func (r repository) rename(from, to string) {
	r.t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(to))
	if err := errors.Join(os.MkdirAll(filepath.Dir(full), 0o750), os.Rename(filepath.Join(r.dir, filepath.FromSlash(from)), full)); err != nil {
		r.t.Fatal(err)
	}
}

// arrived are these files, which came from a directory to another one with the text that they had.
func arrived(commits, days int, from, to string, names ...string) churn.Arrival {
	arrival := churn.Arrival{Count: churn.Count{Commits: commits, Days: days}}
	for _, name := range names {
		arrival.Files = append(arrival.Files, churn.ArrivedFile{Path: to + "/" + name, Was: from + "/" + name})
	}
	return arrival
}

func TestADirectoryIsToldTheCommitsThatItsFilesHadWhereTheyCameFrom(t *testing.T) {
	for name, test := range map[string]struct {
		change func(r repository)
		want   map[string]churn.Arrival
	}{
		"nothing moved":                   {func(repository) {}, nil},
		"a new directory with a new file": {func(r repository) { r.commitChange(daysAgo(6), "b/new.go") }, nil},
		"a copy":                          {func(r repository) { r.write("b/x.go", "// a copy\n"); r.commit(daysAgo(6)) }, nil},
		"the whole directory, in a commit": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(6))
		}, map[string]churn.Arrival{"b": arrived(5, 4, "a", "b", "x.go", "y.go")}},
		"the whole directory, in no commit": {func(r repository) { r.rename("a", "b") },
			map[string]churn.Arrival{"b": arrived(4, 3, "a", "b", "x.go", "y.go")}},
		"the whole directory, staged": {func(r repository) { r.git("mv", "a", "b") },
			map[string]churn.Arrival{"b": arrived(4, 3, "a", "b", "x.go", "y.go")}},
		"one file, to a directory with commits of its own": {func(r repository) {
			r.commitChange(daysAgo(7), "b/own.go")
			r.rename("a/y.go", "b/y.go")
			r.commit(daysAgo(6))
			r.commitChange(daysAgo(5), "b/y.go")
			r.commitChange(daysAgo(4), "a/x.go")
		}, map[string]churn.Arrival{"b": arrived(4, 4, "a", "b", "y.go")}},
		"twice": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(6))
			r.commitChange(daysAgo(5), "b/x.go")
			r.rename("b", "c")
			r.commit(daysAgo(4))
		}, map[string]churn.Arrival{"c": arrived(7, 6, "a", "c", "x.go", "y.go")}},
		"and back": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(6))
			r.commitChange(daysAgo(5), "b/x.go")
			r.rename("b", "a")
			r.commit(daysAgo(4))
		}, map[string]churn.Arrival{"a": arrived(7, 6, "b", "a", "x.go", "y.go")}}, // it did one of these commits elsewhere
		"and another came in its place": {func(r repository) {
			r.rename("a", "b")
			r.commit(daysAgo(6))
			r.commitChange(daysAgo(5), "a/x.go")
		}, map[string]churn.Arrival{"b": arrived(5, 4, "a", "b", "x.go", "y.go")}},
		"one file, which is there no more": {func(r repository) {
			r.commitChange(daysAgo(7), "b/own.go")
			r.rename("a/x.go", "b/x.go")
			r.commit(daysAgo(6))
			r.git("rm", "--quiet", "b/x.go")
			r.commit(daysAgo(5))
		}, nil},
		"one file, which is there no more and was removed in no commit": {func(r repository) {
			r.commitChange(daysAgo(7), "b/own.go")
			r.rename("a/x.go", "b/x.go")
			r.commit(daysAgo(6))
			r.remove("b/x.go")
		}, nil},
		"one file, and later a new one with its name where it was": {func(r repository) {
			r.git("rm", "--quiet", "a/x.go")
			r.commit(daysAgo(6))
			r.commitChange(daysAgo(5), "c/x.go")
			r.rename("c/x.go", "a/x.go")
			r.commit(daysAgo(4))
		}, map[string]churn.Arrival{"a": arrived(7, 6, "c", "a", "x.go")}},
		"only a test": {func(r repository) {
			r.commitChange(daysAgo(7), "b/own.go")
			r.rename("a/x_test.go", "b/x_test.go")
			r.commit(daysAgo(6))
		}, nil},
		"in a wide commit": {func(r repository) {
			r.rename("a", "b")
			r.commitChange(daysAgo(6), inDirectories(8, "p.go")...)
		}, map[string]churn.Arrival{"b": {Files: arrived(0, 0, "a", "b", "x.go", "y.go").Files, Count: churn.Count{Commits: 4, Days: 3, Wide: 1}}}},
		"in two branches that were merged, by the same commit": {func(r repository) {
			r.git("checkout", "--quiet", "-b", "moves")
			r.rename("a", "b")
			r.commit(daysAgo(6))
			r.git("checkout", "--quiet", "main")
			r.commitChange(daysAgo(5), "c/new.go")
			r.git("cherry-pick", "moves")
			r.git("merge", "--quiet", "--no-edit", "moves")
		}, map[string]churn.Arrival{"b": arrived(6, 5, "a", "b", "x.go", "y.go")}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := arrivalsAfter(t, test.change); len(got)+len(test.want) > 0 && !reflect.DeepEqual(got, test.want) {
				t.Errorf("the arrivals are %+v, want %+v", got, test.want)
			}
		})
	}
}

// The commits before the window say nothing, and a move in one of them neither.
func TestAFileThatCameBeforeTheWindowDidNotArrive(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(60), "a/x.go")
	r.rename("a", "b")
	r.commit(daysAgo(50))
	r.commitChange(daysAgo(9), "b/x.go")
	if got := followed(t, r.dir, 6).Arrivals; len(got) != 1 {
		t.Fatalf("the arrivals of a longer window are %+v, want the file", got)
	}

	if got := followed(t, r.dir, 1).Arrivals; len(got) != 0 {
		t.Errorf("the arrivals are %+v, want none in this window", got)
	}
}

// What is no code of the product has no volatility, so nothing arrives there, and what came from there had commits all the same.
func TestOnlyTheProductHasArrivals(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "tools/x.go", "a/y.go")
	r.commitChange(daysAgo(8), "tools/x.go")
	r.rename("tools/x.go", "a/x.go")
	r.commit(daysAgo(7))
	r.rename("a/y.go", "tools/y.go")
	r.commit(daysAgo(6))
	place := located(t, r.dir)

	partOf := func(directory string) churn.Part {
		if filepath.Base(directory) == "tools" {
			return churn.NoPart
		}
		return churn.OfProduct
	}
	history, err := place.Read(6, present, partOf)

	want := map[string]churn.Arrival{"a": arrived(4, 4, "tools", "a", "x.go")}
	history.FollowFiles(partOf, &churn.KnownMoves{})
	if err != nil || !reflect.DeepEqual(history.Arrivals, want) {
		t.Errorf("the arrivals are %+v (error %v), want %+v", history.Arrivals, err, want)
	}
}

// A revision has what was committed and nothing of the working tree.
func TestTheArrivalsOfARevisionAreThoseOfItsCommits(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/x.go")
	r.rename("a", "b")
	r.commit(daysAgo(8))
	r.rename("b", "c")

	history, err := revisionOf(t, r.dir, "HEAD").Read(6, present, churn.History{}, everything)

	want := map[string]churn.Arrival{"b": arrived(2, 2, "a", "b", "x.go")}
	history.FollowFiles(everything, &churn.KnownMoves{})
	if err != nil || !reflect.DeepEqual(history.Arrivals, want) {
		t.Errorf("the arrivals are %+v (error %v), want %+v", history.Arrivals, err, want)
	}
}

// The commits are read all the same, with the moves that they show.
func TestAWorkingTreeThatGitDoesNotCompareIsToldAsWhatTheArrivalsLack(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/x.go")
	r.rename("a", "b")
	r.commit(daysAgo(8))
	r.rename("b", "c")
	replaceGit(t, comparesNoTree)

	history := followed(t, r.dir, 6)

	want := map[string]churn.Arrival{"b": arrived(2, 2, "a", "b", "x.go")}
	if !errors.Is(history.ArrivalsLack, churn.ErrGitFailed) || !reflect.DeepEqual(history.Arrivals, want) {
		t.Errorf("the arrivals are %+v and lack %v, want %+v and what git failed at", history.Arrivals, history.ArrivalsLack, want)
	}
}

// changedWhenMoved gives what was told of a repository where a commit removed a/x.go and added b/x.go, with these texts.
func changedWhenMoved(t *testing.T, was, is string) repository {
	t.Helper()
	r := newRepository(t)
	r.git("config", "uploadpack.allowFilter", "true")
	for day := range 4 {
		r.write("a/x.go", was+strings.Repeat("\n", day))
		r.commit(daysAgo(9 - day))
	}
	r.git("rm", "--quiet", "a/x.go")
	r.write("b/x.go", is)
	r.commit(daysAgo(5))
	return r
}

const (
	pricedText = "package a\n\nimport \"errors\"\n\nvar errNone = errors.New(\"none\")\n\n// Price is one.\nfunc Price(of int) int {\n\treturn of * 3\n}\n"
	// repricedText has two of the three lines of pricedText that tell it from another file, and another one.
	repricedText = "package b\n\nimport \"errors\"\n\nvar errNone = errors.New(\"none\")\n\n// Price is new.\nfunc Price(of int) int {\n\treturn of * 4\n}\n"
	// storedText has one, as it has what any Go file has.
	storedText = "package b\n\nimport \"errors\"\n\nvar errFull = errors.New(\"full\")\n\n// Price is one.\nfunc Store(of int) int {\n\treturn of * 3\n}\n"
)

// The names say that the file may be the same, and its lines whether it is: otherwise the commits of another file would come with it.
func TestAFileThatACommitMovedAndChangedIsFollowedOnlyWithMostOfItsLines(t *testing.T) {
	changed := arrived(5, 5, "a", "b", "x.go")
	changed.Files[0].IsChanged = true
	uncommitted := changed
	uncommitted.Commits, uncommitted.Days = 4, 4
	for name, test := range map[string]struct {
		is             string
		want, notInGit map[string]churn.Arrival
	}{
		"with most of its lines":             {repricedText, map[string]churn.Arrival{"b": changed}, map[string]churn.Arrival{"b": uncommitted}},
		"with its name alone":                {storedText, nil, nil},
		"with nothing but what any file has": {"// Package b is new.\npackage b\n", nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := changedWhenMoved(t, pricedText, test.is)
			if got := followed(t, r.dir, 6); len(got.DoubtfulArrivals)+len(test.want) > 0 && !reflect.DeepEqual(got.DoubtfulArrivals, test.want) || got.ArrivalsDoubted != nil {
				t.Errorf("the arrivals are %+v (not compared: %v), want %+v", got.DoubtfulArrivals, got.ArrivalsDoubted, test.want)
			}
			r.git("reset", "--quiet", "HEAD~1")
			if got := followed(t, r.dir, 6); len(got.DoubtfulArrivals)+len(test.notInGit) > 0 && !reflect.DeepEqual(got.DoubtfulArrivals, test.notInGit) || len(got.Arrivals) > 0 {
				t.Errorf("with the move in no commit the arrivals are %+v, and those that are certain %+v, want %+v and none", got.DoubtfulArrivals, got.Arrivals, test.notInGit)
			}
		})
	}
}

// This is how a package of one file gets another name. With any other change, or beside another file, the two may be of anything.
func TestAFileWithAnotherNameIsFollowedWhereItIsTheWholePackageAndOnlyItsClauseChanged(t *testing.T) {
	renamed := strings.NewReplacer("package a", "package fresh", "// Price is one.", "// Price is it.").Replace(pricedText)
	for name, test := range map[string]struct {
		change         func(r repository)
		isNotCommitted bool
		want           bool
	}{
		"in a commit":  {change: func(r repository) { r.write("fresh/fresh.go", renamed) }, want: true},
		"in no commit": {change: func(r repository) { r.write("fresh/fresh.go", renamed) }, isNotCommitted: true, want: true},
		"with a test beside it": {change: func(r repository) {
			r.write("fresh/fresh.go", renamed)
			r.write("fresh/fresh_test.go", "package fresh\n")
		}, want: true},
		"with another line":           {change: func(r repository) { r.write("fresh/fresh.go", renamed+"\nvar Other int\n") }},
		"with another file beside it": {change: func(r repository) { r.write("fresh/fresh.go", renamed); r.write("fresh/more.go", "package fresh\n") }},
		"beside another equal one":    {change: func(r repository) { r.write("fresh/fresh.go", renamed); r.write("other/other.go", renamed) }},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepository(t)
			for day := range 4 {
				r.write("a/a.go", pricedText+strings.Repeat("\n", day))
				r.commit(daysAgo(9 - day))
			}
			r.git("rm", "--quiet", "a/a.go")
			test.change(r)
			commits := 4
			if !test.isNotCommitted {
				r.commit(daysAgo(5))
				commits++
			}

			got := followed(t, r.dir, 6).Arrivals

			want := map[string]churn.Arrival{}
			if test.want {
				want["fresh"] = churn.Arrival{Count: churn.Count{Commits: commits, Days: commits}, Files: []churn.ArrivedFile{{Path: "fresh/fresh.go", Was: "a/a.go", IsChanged: true}}}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("the arrivals are %+v, want %+v", got, want)
			}
		})
	}
}

// Of two files that one was split into, the history goes to neither: it would count twice.
func TestAFileThatWasSplitIsNotFollowed(t *testing.T) {
	r := changedWhenMoved(t, pricedText, repricedText)
	r.write("c/x.go", repricedText+"\nvar Other int\n")
	r.git("add", "--all")
	r.git("commit", "--quiet", "--amend", "--no-edit")

	if got := followed(t, r.dir, 6).Arrivals; len(got) != 0 {
		t.Errorf("the arrivals are %+v, want none", got)
	}
}

// Each has the commits since the move, or some of them. Without the texts, only a file with the same one is known to be the same.
func TestTheArrivalsOfAPartialAndOfAShallowCloneAreThoseThatTheyCanShow(t *testing.T) {
	same, changed := changedWhenMoved(t, pricedText, pricedText+"\n\n\n"), changedWhenMoved(t, pricedText, repricedText)
	withChanges := func(commits, days int) map[string]churn.Arrival {
		arrival := arrived(commits, days, "a", "b", "x.go")
		arrival.Files[0].IsChanged = true
		return map[string]churn.Arrival{"b": arrival}
	}
	for name, test := range map[string]struct {
		of      repository
		option  string
		want    map[string]churn.Arrival
		doubted bool
	}{
		"a partial one, with the same text":    {same, "--filter=blob:none", map[string]churn.Arrival{"b": arrived(5, 5, "a", "b", "x.go")}, false},
		"a partial one, with another text":     {changed, "--filter=blob:none", map[string]churn.Arrival{}, true},
		"a shallow one, with another text":     {changed, "--depth=4", withChanges(3, 3), false}, // of the first of the four nobody knows what it changed
		"a shallow one that has only the move": {changed, "--depth=2", withChanges(1, 1), false},
	} {
		history := followed(t, test.of.clone(test.option).dir, 6)
		var lacks churn.Partial
		if !reflect.DeepEqual(history.DoubtfulArrivals, test.want) || errors.As(history.ArrivalsDoubted, &lacks) != test.doubted {
			t.Errorf("in %s the arrivals are %+v (not compared: %v), want %+v", name, history.DoubtfulArrivals, history.ArrivalsDoubted, test.want)
		}
	}
}
