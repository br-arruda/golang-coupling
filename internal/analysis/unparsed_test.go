package analysis_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestACommitMayHaveChangedAVariableOnlyWhenAVersionOfTheFileThatDeclaresItCannotBeParsed(t *testing.T) {
	t.Parallel()
	const (
		one, two = "package hub\n\nvar Now = 1\n", "package hub\n\nvar Now = 2\n"
		old, was = "package hub\n\nvar Old = 1\n", "package hub\n\nvar Old = 2\n"
		none     = "package hub\n\nfunc Use() {}\n"
		broken   = "package hub\n\n<<<<<<< ours\n"
		stands   = "package hub\n\nvar Now = now\n"
	)
	cases := map[string]struct {
		commits      []map[string]string
		did, mayHave int
	}{
		"beside the one that does": {[]map[string]string{
			{"hub/now.go": one, "hub/use.go": none}, {"hub/use.go": broken}, {"hub/use.go": none + "\nfunc More() {}\n"},
		}, 0, 0},
		"beside the one that does, which the commits change elsewhere": {[]map[string]string{
			{"hub/now.go": one, "hub/use.go": none}, {"hub/now.go": one + "\nconst A = 1\n", "hub/use.go": broken}, {"hub/now.go": one, "hub/use.go": none},
		}, 0, 0},
		"beside the one that does, which a commit changes too": {[]map[string]string{
			{"hub/now.go": one, "hub/use.go": none}, {"hub/now.go": two, "hub/use.go": broken}, {"hub/use.go": none},
		}, 1, 0},
		"twice before its repair": {[]map[string]string{
			{"hub/now.go": one}, {"hub/now.go": broken}, {"hub/now.go": broken + "\nvar Now = 3\n"}, {"hub/now.go": one},
		}, 0, 3},
		"and a commit from before did": {[]map[string]string{
			{"hub/now.go": one}, {"hub/now.go": two}, {"hub/now.go": broken}, {"hub/now.go": two},
		}, 1, 2},
		"and is removed, beside a change around it": {[]map[string]string{
			{"hub/now.go": one, "hub/use.go": none}, {"hub/use.go": broken}, {"hub/now.go": one + "\nconst A = 1\n", "hub/use.go": ""},
		}, 0, 0},
		"and is new, beside a change around it": {[]map[string]string{
			{"hub/now.go": one}, {"hub/now.go": one + "\nconst A = 1\n", "hub/use.go": broken}, {"hub/use.go": none},
		}, 0, 0},
		"where it got its name, and later one beside it": {[]map[string]string{
			{"hub/now.go": old, "hub/use.go": none}, {"hub/now.go": broken}, {"hub/now.go": one}, {"hub/use.go": broken}, {"hub/use.go": none},
		}, 0, 2},
		"to which it goes from one that is as it was, with another name": {[]map[string]string{
			{"hub/now.go": old, "hub/use.go": none}, {"hub/now.go": was}, {"hub/now.go": none, "hub/use.go": broken}, {"hub/now.go": "", "hub/use.go": two},
		}, 0, 3},
		"in which another gets its name, after a change of that one": {[]map[string]string{
			{"hub/now.go": one + "\nvar Old = 1\n"}, {"hub/now.go": one + "\nvar Old = 2\n"}, {"hub/now.go": broken},
			{"hub/now.go": one + "\nvar New = 2\n", "use/use.go": "package use\n\nimport \"example.com/shop/hub\"\n\nfunc Set() { hub.New = 1 }\n"},
		}, 0, 2},
		"to which it goes": {[]map[string]string{
			{"hub/now.go": one, "hub/use.go": none}, {"hub/now.go": none, "hub/use.go": broken}, {"hub/now.go": "", "hub/use.go": two},
		}, 0, 2},
		"from which it goes": {[]map[string]string{
			{"hub/use.go": one}, {"hub/use.go": broken}, {"hub/now.go": two, "hub/use.go": none},
		}, 0, 2},
		"that another file replaces": {[]map[string]string{
			{"hub/now.go": one, "hub/use.go": none}, {"hub/now.go": "", "hub/use.go": broken}, {"hub/use.go": "", "hub/new.go": two},
		}, 0, 2},
		"that replaces another": {[]map[string]string{
			{"hub/now.go": one}, {"hub/now.go": "", "hub/use.go": broken}, {"hub/use.go": none, "hub/new.go": two},
		}, 0, 2},
		"and never can again, beside the one that does": {[]map[string]string{
			{"hub/now.go": one, "hub/use.go": none}, {"hub/use.go": broken}, {"hub/use.go": broken + "\n"},
		}, 0, 0},
		"and never can again, when it goes to another": {[]map[string]string{
			{"hub/use.go": one}, {"hub/use.go": broken, "hub/now.go": one}, {"hub/use.go": broken + "\n"},
		}, 0, 2},
		"when it gets its name there, after a change under the older one and one of something else": {[]map[string]string{
			{"hub/now.go": old}, {"hub/now.go": was}, {"hub/now.go": was + "\nfunc use() {}\n"}, {"hub/now.go": broken}, {"hub/now.go": two},
		}, 0, 3},
		"when a commit from before changed what is still beside it": {[]map[string]string{
			{"hub/now.go": one + "\nvar Old = 1\n"}, {"hub/now.go": one + "\nvar Old = 2\n"}, {"hub/now.go": broken}, {"hub/now.go": one},
		}, 0, 2},
		"that declares what its value stands for, after a change of that": {[]map[string]string{
			{"hub/now.go": stands, "hub/use.go": "package hub\n\nconst now = 1\n"}, {"hub/use.go": "package hub\n\nconst now = 2\n"}, {"hub/use.go": broken},
			{"hub/use.go": "package hub\n\nconst now = 3\n"},
		}, 1, 2},
		"that declares what its type stands for, after a change of that": {[]map[string]string{
			{"hub/now.go": "package hub\n\nvar Now [now]int\n", "hub/use.go": "package hub\n\nconst now = 1\n"}, {"hub/use.go": "package hub\n\nconst now = 2\n"}, {"hub/use.go": broken},
			{"hub/use.go": "package hub\n\nconst now = 3\n"},
		}, 1, 2},
		"that declares what its value stands for, which another commit changes beside it": {[]map[string]string{
			{"hub/now.go": stands, "hub/use.go": none, "hub/one.go": "package hub\n\nconst now = 1\n"}, {"hub/use.go": broken}, {"hub/one.go": "package hub\n\nconst now = 2\n"},
		}, 1, 0},
	}
	directories := inDirectories(cases)
	var commits []map[string]string
	for _, name := range slices.Sorted(maps.Keys(cases)) {
		test := cases[name]
		commits = append(commits, below(directories[name], together(map[string]string{"go.mod": "module example.com/shop\n"}, writerOfHub)))
		for _, each := range test.commits {
			commits = append(commits, below(directories[name], each))
		}
	}

	project := run(t, analysis.Options{Path: repositoryAfter(t, commits[0], commits[1:]...)}).Project

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			module := "example.com/" + directories[name] + "/shop"
			traits, _ := project.Traits(coupling.Package{ImportPath: module + "/hub", ModulePath: module})
			written := writesBelow(t, project, directories[name])

			if did, mayHave := written.Altered, written.MayAlter; !traits.Used.Read || did != test.did || mayHave != test.mayHave {
				t.Errorf("%d commits changed the variable and %d may have, want %d and %d, in %+v", did, mayHave, test.did, test.mayHave, traits.Used)
			}
		})
	}
}

func TestAFileThatAMergeBrokeOrMendedIsReadFromTheCommitsAroundTheMerge(t *testing.T) {
	t.Parallel()
	const none, now, broken = "package hub\n", "package hub\n\nvar Now = 1\n", "package hub\n\n<<<<<<< ours\n"
	type step struct {
		text    string
		isMerge bool   // no commit that is read has what a merge did
		beside  string // what another file has
	}
	for name, test := range map[string]struct {
		steps   []step
		mayHave int
	}{
		"broke it, and a commit mended it":                {[]step{{none, false, ""}, {broken, true, ""}, {now, false, ""}}, 1},
		"broke it twice, and the last repair has another": {[]step{{none, false, ""}, {broken, true, ""}, {none + "\nfunc Use() {}\n", false, ""}, {broken, true, ""}, {now, false, ""}}, 1},
		"broke it twice, once without the variable": {[]step{
			{none, false, ""}, {broken, true, ""}, {now, false, ""}, {none, false, now}, {broken, true, ""}, {none + "\nfunc Use() {}\n", false, ""},
		}, 1},
		"mended it, before it was broken again": {[]step{{none, false, ""}, {broken, false, ""}, {none, true, ""}, {broken, false, ""}, {now, false, ""}}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			repository := repositoryOf(t, together(map[string]string{"go.mod": "module example.com/shop\n"}, writerOfHub))
			for at, step := range test.steps {
				if step.isMerge {
					branch := fmt.Sprintf("side%d", at)
					git(t, repository, "checkout", "--quiet", "-b", branch)
					commitFiles(t, repository, map[string]string{branch + "/a.go": "package " + branch + "\n"})
					git(t, repository, "checkout", "--quiet", "-")
					git(t, repository, "merge", "--quiet", "--no-ff", "--no-commit", branch)
				}
				files := map[string]string{"hub/use.go": step.text}
				if step.beside != "" {
					files["hub/now.go"] = step.beside
				}
				commitFiles(t, repository, files)
			}

			project := run(t, analysis.Options{Path: repository}).Project
			traits, _ := project.Traits(packageOf("hub"))
			written := writesOf(t, project)

			if did, mayHave := written.Altered, written.MayAlter; did != 0 || mayHave != test.mayHave {
				t.Errorf("%d commits changed the variable and %d may have, want 0 and %d, in %+v", did, mayHave, test.mayHave, traits.Used)
			}
		})
	}
}

// writesOf is what the package that writes the variable Now does to it.
func writesOf(t *testing.T, project *coupling.Project) coupling.Writes {
	t.Helper()
	return writesBelow(t, project, "")
}

// writesBelow is writesOf for the project in a directory of a repository of many.
func writesBelow(t *testing.T, project *coupling.Project, directory string) coupling.Writes {
	t.Helper()
	for _, c := range project.Couplings() {
		if written := project.Writes(c); slices.Equal(written.Variables, []string{"Now"}) && strings.Contains(c.Source.ImportPath, directory) {
			return written
		}
	}
	t.Fatal("no package writes the variable alone")
	return coupling.Writes{}
}
