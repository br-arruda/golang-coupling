package churn_test

import (
	"errors"
	"fmt"
	"path"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// textWith is a Go file of a package with twenty lines that tell it from another, of which so many are of this family and the others of its own.
func textWith(pkg, family string, ofFamily int, own string) string {
	text := "// Package " + pkg + " is one.\npackage " + pkg + "\n\n"
	for at := range 20 {
		of := own
		if at < ofFamily {
			of = family
		}
		text += fmt.Sprintf("var %s%d = %d\n", of, at, at)
	}
	return text
}

// countedAfter gives how many commits count for the package b, when a commit removed a file of the package a, which four commits had changed,
// and did this too, and how many would with every file that may have come to it. One commit is that of the move.
func countedAfter(t *testing.T, was string, others map[string]string, move func(r repository)) (counted, withAll int) {
	t.Helper()
	r := newRepository(t)
	for file, text := range others {
		r.write(file, text)
	}
	const file = "a/x.go"
	for day := range 4 {
		r.write(file, was+strings.Repeat("\n", 4-day))
		r.commit(daysAgo(9 - day))
	}
	r.write(file, was)
	r.commit(daysAgo(5))
	r.git("rm", "--quiet", file)
	move(r)
	r.commit(daysAgo(4))
	history := followed(t, r.dir, 6)
	if len(history.DoubtfulArrivals) == 0 {
		return history.CountOf("b").Commits, history.CountOf("b").Commits
	}
	return history.CountOf("b").Commits, history.DoubtfulArrivals["b"].Commits
}

// The commits of a file are counted for the package that it came to only when it is certainly the same one: otherwise a package would get those
// of another. What is only likely is told, and not counted.
func TestTheCommitsOfAFileCountWhereItWentOnlyWithTheSameLinesThatNoOtherFileHas(t *testing.T) {
	const none = 1 // the commit that made the move
	was := textWith("a", "Of", 0, "A")
	changed := func(lines int) string {
		return strings.Replace(textWith("b", "New", lines, "A"), "is one", "is another", 1)
	}
	for name, test := range map[string]struct {
		was, is, as      string
		others           map[string]string
		counted, withAll int
	}{
		"the same text":                       {was: was, is: was, counted: 6, withAll: 6},
		"the same text with another name":     {was: was, is: was, as: "b/y.go", counted: 6, withAll: 6},
		"nearly all of the lines":             {was: was, is: changed(2), counted: 6, withAll: 6},
		"most of the lines":                   {was: was, is: changed(3), counted: none, withAll: 6},
		"all of the lines, and as many again": {was: was, is: changed(0) + strings.Replace(textWith("b", "Of", 0, "B"), "package b\n", "", 1), counted: none, withAll: 6},
		"the whole package but its clause":    {was: was, is: changed(0), as: "b/y.go", counted: 6, withAll: 6},
		"no line but comments":                {was: "// Package a is one.\npackage a\n", is: "// Package a is one.\npackage a\n", counted: 6, withAll: 6},

		"of a family, with little of its own":  {was: textWith("a", "Of", 17, "A"), is: textWith("b", "Of", 17, "B"), counted: none, withAll: 6},
		"of a family of which another stays":   {was: textWith("a", "Of", 19, "A"), is: textWith("b", "Of", 19, "B"), others: map[string]string{"c/x.go": textWith("c", "Of", 19, "C")}, counted: none, withAll: 6},
		"of a family, with what is of its own": {was: textWith("a", "Of", 15, "A"), is: textWith("b", "Of", 15, "A"), others: map[string]string{"c/x.go": textWith("c", "Of", 15, "C")}, counted: 6, withAll: 6},
		"as another that stays":                {was: was, is: was, others: map[string]string{"c/y.go": was}, counted: none, withAll: 6},
		"as another that stays with more":      {was: was, is: was, others: map[string]string{"c/x.go": was + "var More = 1\n"}, counted: none, withAll: 6},
		"as a test that stays":                 {was: was, is: was, others: map[string]string{"c/x_test.go": was}, counted: 6, withAll: 6},
		"the whole package, as another one that stays": {was: was, is: changed(0), as: "b/y.go",
			others: map[string]string{"c/z.go": textWith("c", "Of", 0, "A")}, counted: none, withAll: 6},
		"the whole package, as one of the files of another that stays": {was: was, is: changed(0), as: "b/y.go",
			others: map[string]string{"c/z.go": textWith("c", "Of", 0, "A"), "c/more.go": "package c\n"}, counted: 6, withAll: 6},
	} {
		t.Run(name, func(t *testing.T) {
			if test.as == "" {
				test.as = "b/x.go"
			}
			counted, withAll := countedAfter(t, test.was, test.others, func(r repository) { r.write(test.as, test.is) })
			if counted != test.counted || withAll != test.withAll {
				t.Errorf("%d commits count, and %d would with all, want %d and %d", counted, withAll, test.counted, test.withAll)
			}
		})
	}
}

// What the project has beside a file is what it had when the commit moved the file, and not what it has now.
func TestAFileOfTheSameLinesIsLookedForWhenTheFileMoved(t *testing.T) {
	const text = "package a\n\nvar One = 1\n"
	for name, test := range map[string]struct {
		before, after func(r repository)
		want          int
	}{
		"one that was there and is gone":  {func(r repository) { r.write("c/x.go", text) }, func(r repository) { r.remove("c/x.go") }, 1},
		"one that came later":             {func(repository) {}, func(r repository) { r.write("c/x.go", text) }, 3},
		"one that was gone":               {func(r repository) { r.write("c/x.go", text); r.commit(daysAgo(9)); r.remove("c/x.go") }, func(repository) {}, 3},
		"one that had other lines before": {func(r repository) { r.write("c/x.go", text) }, func(r repository) { r.write("c/x.go", "package c\n\nvar Two = 2\n") }, 1},
	} {
		r := newRepository(t)
		r.write("a/x.go", text+"\n\n")
		r.commit(daysAgo(10))
		test.before(r)
		r.write("a/x.go", text)
		r.commit(daysAgo(8))
		r.rename("a/x.go", "b/x.go")
		r.commit(daysAgo(7))
		test.after(r)
		r.write("d/d.go", "package d\n")
		r.commit(daysAgo(6))

		if got := followed(t, r.dir, 6).CountOf("b").Commits; got != test.want {
			t.Errorf("with %s, %d commits count, want %d", name, got, test.want)
		}
	}
}

// Two steps are two moves, and the commits of before a doubtful one are not counted.
func TestAFileIsCountedBackToTheMoveThatIsDoubtful(t *testing.T) {
	r := newRepository(t)
	text := textWith("a", "Of", 0, "A")
	r.write("a/x.go", text+"\n")
	r.commit(daysAgo(10))
	r.write("a/x.go", text)
	r.commit(daysAgo(9))
	r.git("rm", "--quiet", "a/x.go")
	r.write("b/x.go", textWith("b", "New", 5, "A"))
	r.commit(daysAgo(8))
	r.commitChange(daysAgo(7), "b/x.go")
	r.rename("b", "c")
	r.commit(daysAgo(6))

	history := followed(t, r.dir, 6)

	if got := history.Arrivals["c"]; got.Commits != 3 || !reflect.DeepEqual(got.Files, []churn.ArrivedFile{{Path: "c/x.go", Was: "b/x.go"}}) {
		t.Errorf("what is counted is %+v, want 3 commits, from b", got)
	}
	if got := history.DoubtfulArrivals["c"]; got.Commits != 5 || !reflect.DeepEqual(got.Files, []churn.ArrivedFile{{Path: "c/x.go", Was: "a/x.go", IsChanged: true}}) {
		t.Errorf("what is told is %+v, want 5 commits, from a", got)
	}
}

// Without the texts nobody knows whether the file is the same, so there may be as many commits as if it were.
func TestAPartialCloneTellsHowManyCommitsThereMayBe(t *testing.T) {
	for name, test := range map[string]struct {
		is            string
		want, most    int
		isNotCompared bool
	}{
		"with the same text": {pricedText, 5, 5, false},
		"with another text":  {repricedText, 1, 5, true},
	} {
		r := changedWhenMoved(t, pricedText+"\n\n\n", test.is)
		if test.is == pricedText {
			r = changedWhenMoved(t, pricedText, pricedText+"\n\n\n")
		}

		history := followed(t, r.clone("--filter=blob:none").dir, 6)

		var lacks churn.Partial
		if got, most := history.CountOf("b").Commits, history.MostOf("b").Commits; got != test.want || most != test.most || errors.As(history.ArrivalsDoubted, &lacks) != test.isNotCompared {
			t.Errorf("%s, %d commits count and there may be %d (not compared: %v), want %d and %d", name, got, most, history.ArrivalsDoubted, test.want, test.most)
		}
	}
}

// What one history found of the commits serves another one, which asks git for nothing of them and finds the same.
func TestTheMovesThatOneHistoryFoundServeAnother(t *testing.T) {
	r := newRepository(t)
	for at, name := range []string{"x.go", "y.go"} {
		r.write("a/"+name, textWith("a", "Of", 0, "A"+fmt.Sprint(at)))
		r.write("c/"+name, textWith("c", "Of", 10, "C"))
	}
	r.commit(daysAgo(9))
	for _, name := range []string{"x.go", "y.go"} {
		r.rename("a/"+name, "b/"+name)
	}
	r.write("b/y.go", textWith("b", "Of", 1, "A1"))
	r.commit(daysAgo(8))
	want := followed(t, r.dir, 6)
	known := &churn.KnownMoves{}
	first := read(t, r.dir, 6)
	first.FollowFiles(everything, known)
	history, err := revisionOf(t, r.dir, "HEAD").Read(6, present, first, everything)
	if err != nil {
		t.Fatal(err)
	}
	replaceGit(t, givesNoObject)

	history.FollowFiles(everything, known)

	if history.ArrivalsDoubted != nil || !reflect.DeepEqual(history.Arrivals, want.Arrivals) || !reflect.DeepEqual(history.DoubtfulArrivals, want.DoubtfulArrivals) || len(want.Arrivals["b"].Files) != 2 {
		t.Errorf("the arrivals are %+v and %+v (not compared: %v), want %+v and %+v",
			history.Arrivals, history.DoubtfulArrivals, history.ArrivalsDoubted, want.Arrivals, want.DoubtfulArrivals)
	}
}

// The commits that changed a file elsewhere are given for the directory that has it now, under the names that it had, and still for the
// one that it left.
func TestTheChangesOfAFileAreGivenForBothOfItsDirectories(t *testing.T) {
	r := newRepository(t)
	r.commitChange(daysAgo(9), "a/x.go", "a/y.go")
	r.commitChange(daysAgo(8), "a/x.go", "e/e.go")
	r.rename("a/x.go", "b/x.go")
	r.commit(daysAgo(7))
	r.commitChange(daysAgo(6), "b/x.go")
	history := followed(t, r.dir, 6)
	filesOf := func(files []churn.FileChange) string {
		var all []string
		for _, each := range files {
			all = append(all, strings.Trim(fmt.Sprint(each.Before != "", " ", each.Path, " ", each.After != ""), " "))
		}
		return strings.Join(all, ", ")
	}
	for directory, want := range map[string][]string{
		"a": {"true a/x.go false | ", "true a/x.go true | ", "false a/x.go true, false a/y.go true | "},
		"b": {"true b/x.go true | ", "false b/x.go true | true a/x.go false", " | true a/x.go true", " | false a/x.go true"},
	} {
		changes, err := history.ChangesIn([]string{directory}, noneIsKnown, func(churn.Version, string) {})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, each := range changes {
			got = append(got, filesOf(each.Files)+" | "+filesOf(each.Arrived[directory]))
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the changes of %s are %q, want %q", directory, got, want)
		}
	}
	if got, want := history.ChangedWith("b"), map[string]int{"a": 1, "e": 1}; !reflect.DeepEqual(got, want) { // y.go is what is still of a
		t.Errorf("the others that changed with b are %v, want %v", got, want)
	}
	if path.Dir(history.Arrivals["b"].Files[0].Was) != "a" {
		t.Errorf("the arrivals are %+v", history.Arrivals)
	}
}
