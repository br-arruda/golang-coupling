package analysis_test

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/manifest"
)

// tied is a module of a test: its package web calls or writes a name of its package gen, which generated code declares.
type tied struct {
	directory, path string
	// use is what web does with gen, and declares what gen has.
	use, declares string
	// more is at the end of the file of web, and others are more packages, by their names, with what their files have.
	more   string
	others map[string]string
}

const (
	writesA = "gen.A = 1"
	hasA    = "var A int"
	callsO  = "gen.O()"
	hasO    = "func O() {}"
	writesB = "gen.B = 1"
	hasB    = "var B int"
	writesC = "gen.C = 1"
	hasC    = "var C int"
)

func (m tied) files() map[string]string {
	files := map[string]string{
		m.directory + "/go.mod":     "module " + m.path + "\n",
		m.directory + "/web/web.go": "package web\n\nimport \"" + m.path + "/gen\"\n\nfunc Set() { " + m.use + " }\n" + m.more,
	}
	for name, content := range m.others {
		files[m.directory+"/"+name+"/"+name+".go"] = "package " + name + "\n" + content
	}
	return files
}

// filesOf are those of these modules, with their generated code.
func filesOf(modules []tied) map[string]string {
	files := map[string]string{}
	for _, each := range modules {
		maps.Copy(files, each.files())
		file, content := each.generated()
		files[file] = content
	}
	return files
}

// comparedBelow is what a comparison tells of the packages in one directory, whose modules have it in their paths.
type comparedBelow struct {
	added, unknown, unchanged []balance.Issue
	worsened                  []balance.Change
}

func ofDirectory(directory string, changed balance.Comparison, now *analysis.Analysis) comparedBelow {
	isOfIt := func(issue balance.Issue) bool { // the source of one about the dependents of a package is their number
		return strings.Contains(issue.Source+" "+issue.Target, ".com/"+directory+"/")
	}
	is := func(one balance.Issue) func(balance.Issue) bool {
		return func(other balance.Issue) bool {
			return one.Kind == other.Kind && one.Source == other.Source && one.Target == other.Target
		}
	}
	found := comparedBelow{added: only(changed.New, isOfIt), unknown: only(changed.NotCompared, isOfIt)}
	found.worsened = only(changed.Worsened, func(each balance.Change) bool { return isOfIt(each.Issue) })
	found.unchanged = only(now.Report.Issues, func(each balance.Issue) bool {
		return isOfIt(each) && !slices.ContainsFunc(found.added, is(each)) && !slices.ContainsFunc(found.unknown, is(each))
	})
	return found
}

func only[T any](all []T, isWanted func(T) bool) []T {
	return slices.DeleteFunc(slices.Clone(all), func(each T) bool { return !isWanted(each) })
}

// way is how the generated code of a table is there at the revision.
type way struct {
	name string
	// isIgnored says that nobody knows it, as git was told to ignore it, and isPrepared that the project made it again in a directory.
	isIgnored, isPrepared bool
}

// everyWay is that of each: what is told with the generated code in git is told with the revision prepared.
var everyWay = []way{{"in git", false, false}, {"ignored", true, false}, {"ignored, and prepared", false, true}}

// ignored is this pattern, where git ignores the code.
func (w way) ignored(pattern string) string {
	if w.isIgnored || w.isPrepared {
		return pattern
	}
	return ""
}

// prepared is a directory with the last commit and all that these cases have at the revision, and empty when the way has none.
func (w way) prepared(t *testing.T, repository string, cases map[string]became) string {
	t.Helper()
	if !w.isPrepared {
		return ""
	}
	base := worktreeOf(t, repository, "HEAD")
	for directory, each := range cases {
		for file, content := range below(directory, each.before) {
			if content != "" {
				write(t, filepath.Join(base, filepath.FromSlash(file)), content)
			}
		}
	}
	return base
}

func (m tied) generated() (file, content string) {
	return m.directory + "/gen/gen.go", "package gen\n\n" + m.declares + "\n"
}

// What a comparison tells of modules that move, change their paths and take the places of others is the same with the generated
// code in git and with git told to ignore it, where the revision has it only where its module was.
func TestAPlaceOfTheRevisionIsOfOneModuleOfNow(t *testing.T) {
	t.Parallel()
	api, old := tied{"api", "ex.com/api", writesA, hasA, "", nil}, tied{"old", "ex.com/old", callsO, hasO, "", nil}
	at := func(module tied, directory string) tied { module.directory = directory; return module }
	named := func(module tied, path string) tied { module.path = path; return module }
	edited := func(module tied) tied { module.more = "\nvar edited int\n"; return module }
	with := func(module tied, content string, others ...string) tied {
		module.others = map[string]string{}
		for _, each := range others {
			module.others[each] = content
		}
		return module
	}
	const other = "\nvar N int\n"
	type moving struct {
		before, now []tied
		new         int
		// unsure is how many of the issues are not compared when git ignores the code, in place of new or not.
		unsure int
	}
	cases := map[string]moving{
		"one moves and a new one takes its place":           {[]tied{at(api, "old")}, []tied{api, old}, 0, 0},
		"one moves and a new one with an issue takes it":    {[]tied{old}, []tied{at(old, "api"), at(api, "old")}, 1, 0},
		"the new one is before it":                          {[]tied{at(api, "new")}, []tied{at(api, "z"), at(old, "new")}, 0, 0},
		"one gets another path and a new one takes its own": {[]tied{{"a", "ex.com/b", writesA, hasA, "", nil}}, []tied{{"a", "ex.com/a", writesA, hasA, "", nil}, {"b", "ex.com/b", callsO, hasO, "", nil}}, 0, 0},
		"the same with the directories exchanged":           {[]tied{{"b", "ex.com/b", writesA, hasA, "", nil}}, []tied{{"b", "ex.com/a", writesA, hasA, "", nil}, {"a", "ex.com/b", callsO, hasO, "", nil}}, 0, 0},
		"one goes round and another takes its path": {
			[]tied{api, old}, []tied{at(api, "third"), named(old, "ex.com/api"), {"api", "ex.com/new", writesB, hasB, "", nil}}, 1, 0},
		"one moves and a new one has more packages with the names of those that it had": {
			[]tied{with(at(api, "old"), "", "x", "y")}, []tied{with(api, "", "x2", "y2"), with(old, other, "x", "y")}, 0, 0},
		"one that is edited moves and a new one that has its place has more packages": {
			[]tied{with(at(api, "old"), "", "x")}, []tied{with(edited(api), other, "x2"), with(old, other, "x")}, 0, 1},
		"one that is edited moves and a new one that has its place has no more": {
			[]tied{at(api, "old")}, []tied{edited(api), old}, 0, 1},
		"one that is edited gets another path and a new one elsewhere takes its own": {
			[]tied{api}, []tied{edited(named(api, "ex.com/z")), {"z", "ex.com/api", writesB, hasB, "", nil}}, 1, 2},
		"two that are edited exchange their paths": {
			[]tied{{"a", "ex.com/a", writesA, hasA, "", nil}, {"b", "ex.com/b", writesB, hasB, "", nil}},
			[]tied{edited(tied{"a", "ex.com/b", writesA, hasA, "", nil}), edited(tied{"b", "ex.com/a", writesB, hasB, "", nil})}, 0, 2},
		"two that are not exchange them": {
			[]tied{{"a", "ex.com/a", writesA, hasA, "", nil}, {"b", "ex.com/b", writesB, hasB, "", nil}},
			[]tied{{"a", "ex.com/b", writesA, hasA, "", nil}, {"b", "ex.com/a", writesB, hasB, "", nil}}, 0, 0},
		"one that is edited moves where another one was": {
			[]tied{api, old}, []tied{edited(at(api, "old"))}, 0, 1},
		"one stays and what is generated has another name": {
			[]tied{api}, []tied{{"api", "ex.com/api", writesB, hasB, "", nil}}, 0, 1},
		"another one has the path of one that is gone": {
			[]tied{api}, []tied{{"z", "ex.com/api", writesB, hasB, "", nil}}, 0, 1},
		"two move and one is where another one that is gone was": {
			[]tied{api, {"old", "ex.com/old", writesB, hasB, "", nil}, {"third", "ex.com/third", writesC, hasC, "", nil}},
			[]tied{at(api, "old"), {"api", "ex.com/third", writesC, hasC, "", nil}}, 0, 1},
		"one that is edited moves to a directory that had nothing of it": {[]tied{at(api, "a/z")}, []tied{edited(at(api, "a"))}, 0, 0},
		"one that is edited moves to a new place":                        {[]tied{api}, []tied{edited(at(api, "z"))}, 0, 0},
		"one that is edited gets another path":                           {[]tied{api}, []tied{edited(named(api, "ex.com/z"))}, 0, 0},
		"one that is edited stays and a new one is near":                 {[]tied{api}, []tied{edited(api), {"z", "ex.com/z", writesB, hasB, "", nil}}, 1, 0},
	}
	directories := inDirectories(cases)
	isUnsure := func(_ string, test moving) bool { return test.unsure > 0 }
	isSure := func(_ string, test moving) bool { return test.unsure == 0 }
	// Each repository has many of the cases. The unsure ones are apart, as the code of the revision has errors only there.
	for title, repository := range map[string]struct {
		ignored string
		without func(name string, test moving) bool
	}{
		"in git":              {"", func(string, moving) bool { return false }},
		"ignored":             {"gen/", isUnsure},
		"ignored, and unsure": {"gen/", isSure},
	} {
		t.Run(title, func(t *testing.T) {
			of := maps.Clone(cases)
			maps.DeleteFunc(of, repository.without)
			all, hasErrors := map[string]became{}, false
			for name, test := range of {
				hasErrors = hasErrors || repository.ignored != "" && test.unsure > 0
				all[directories[name]] = became{filesOf(test.before), filesOf(test.now)}
			}
			root := repositoryOfCases(t, repository.ignored, map[string]string{".coupling.toml": "[subdomains]\ncore = ['**']\n"}, all)

			now, then, changed, _ := comparedWith(t, root, "HEAD")
			changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

			for name, test := range of {
				t.Run(name, func(t *testing.T) {
					got := ofDirectory(directories[name], changed, now)
					wantNew, wantUnsure := test.new, 0
					if repository.ignored != "" && test.unsure > 0 {
						wantNew, wantUnsure = 0, test.unsure
					}
					if len(got.added) != wantNew || len(got.unknown) != wantUnsure || len(got.worsened) != 0 {
						t.Errorf("in %s the comparison is %+v, want %d new and %d not compared; the issues of the revision are\n%+v\nwith the notes %+v",
							directories[name], got, wantNew, wantUnsure, then.Report.Issues, then.Manifest.Notes)
					}
				})
			}
			if got := noteNamed(then.Manifest, "type-errors"); got != "" && !hasErrors {
				t.Errorf("the revision has the note %q, want none: its code is right", got)
			}
		})
	}
}

// The code that git ignores now is where another module of the revision had code of the same name in git.
func TestTheCodeOfAModuleGoesToItsPlaceAlsoWhereTheRevisionHasAFileWithItsPathOfNow(t *testing.T) {
	t.Parallel()
	api, old := tied{"api", "ex.com/api", writesA, hasA, "", nil}, tied{"old", "ex.com/old", callsO, hasO, "", nil}
	files := map[string]string{".coupling.toml": "[subdomains]\ncore = ['**']\n", ".gitignore": "api/gen/\n"}
	for _, each := range []tied{api, old} {
		for file, content := range each.files() {
			files[file] = content
		}
	}
	file, content := old.generated()
	files[file] = content
	repository := repositoryOf(t, files)
	for _, directory := range []string{"api", "old"} {
		if err := os.RemoveAll(filepath.Join(repository, directory)); err != nil {
			t.Fatal(err)
		}
	}
	api.directory = "old"
	for file, content := range api.files() {
		write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
	}
	file, content = api.generated()
	write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
	write(t, filepath.Join(repository, ".gitignore"), "old/gen/\n")
	git(t, repository, "rm", "--quiet", "--cached", "old/gen/gen.go") // or git has it still, and it changed
	git(t, repository, "add", "--all")

	_, then, changed, _ := comparedWith(t, repository, "HEAD")

	if len(changed.New)+len(changed.Worsened) != 0 {
		t.Errorf("the comparison is %+v with the notes %+v, want nothing new", changed, then.Manifest.Notes)
	}
}

// Only the couplings through a name that the code of the revision did not find are not known: another package may use the same
// generated code since the change, and that is new.
func TestAPackageThatUsesGeneratedCodeSinceTheChangeIsNewBesideOneWhoseNameChanged(t *testing.T) {
	t.Parallel()
	uses := func(name string) string {
		return "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Set() { gen." + name + " = 1 }\n"
	}
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", ".coupling.toml": "[subdomains]\ncore = ['**']\n", ".gitignore": "gen/\n",
		"web/web.go": uses("A"), "more/more.go": "package web\n",
	})
	write(t, filepath.Join(repository, "gen", "gen.go"), "package gen\n\nvar B int\n")
	write(t, filepath.Join(repository, "web", "web.go"), uses("B"))
	write(t, filepath.Join(repository, "more", "more.go"), uses("B"))

	now, then, changed, _ := comparedWith(t, repository, "HEAD")
	changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

	if len(changed.New) != 1 || changed.New[0].Source != "example.com/shop/more" || len(changed.NotCompared) != 1 || changed.NotCompared[0].Source != "example.com/shop/web" {
		t.Errorf("the comparison is %+v, want the issue of more as new and that of web as not compared", changed)
	}
	const want = "The code of the revision uses names that were not found there, as those of code that is generated and that git did not have then, or that the configuration leaves out. " +
		"It may do more than read those of 1 package (./gen), as write one, give its address away or convert to it, so its couplings there are not compared: " +
		"an issue about them is told apart, and fails no gate. " +
		"To compare with generated code as it was, prepare the revision with it in a directory, and name that one with --baseline-tree beside --baseline."
	if note := noteNamed(then.Manifest, "names-not-at-the-revision"); note != want {
		t.Errorf("the note is\n%q, want\n%q", note, want)
	}
}

// A change that takes away a generated name which the code used leaves one coupling that is not sure. The packages at its two ends
// may have become hubs with the same change, by other couplings or with it: that is told as with the generated code in git.
func TestAHubThatIsNewIsToldAlsoWhenAGeneratedNameThatItOrItsUserHadIsGone(t *testing.T) {
	t.Parallel()
	uses := func(name, body string, others ...string) string {
		text := "package " + name + "\n\nimport (\n"
		for _, each := range others {
			text += "\t\"example.com/shop/" + each + "\"\n"
		}
		return text + ")\n\n" + body
	}
	calls := func(others ...string) string {
		body := "func Do() {\n"
		for _, each := range others {
			body += "\t" + each + ".Do()\n"
		}
		return uses("p", body+"}\n", others...)
	}
	users := func(files map[string]string, of string, count int) map[string]string {
		for i := range count {
			files[fmt.Sprintf("u%d/u.go", i)] = calls(of)
		}
		return files
	}
	generated := func(name, more string) string { return "package gen\n\n" + more + "func " + name + "() {}\n" }
	hub := func(name string) string { return uses("app", "func Do() { gen."+name+"() }\n", "gen") }
	eight := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	withEight := func(files map[string]string) map[string]string {
		for _, each := range eight {
			files[each+"/a.go"] = "package " + each + "\n\nfunc Do() {}\n"
		}
		return files
	}
	cases := map[string]struct {
		before, now map[string]string
		want        string
	}{
		"the user of the name": {
			users(map[string]string{"gen/x.pb.go": generated("Old", ""), "app/app.go": hub("Old")}, "app", 1),
			users(map[string]string{"gen/x.pb.go": generated("New", ""), "app/app.go": hub("New")}, "app", 9),
			"High Afferent Coupling 9 dependents example.com/shop/app",
		},
		"the package that had it, by what it uses": {
			withEight(map[string]string{"gen/x.pb.go": generated("Old", ""), "gen/own.go": "package gen\n", "app/app.go": hub("Old")}),
			map[string]string{"gen/x.pb.go": generated("New", ""), "gen/own.go": strings.Replace(calls(eight...), "package p", "package gen", 1), "app/app.go": hub("New")},
			"High Efferent Coupling example.com/shop/gen 8 dependencies",
		},
		"the package that had it, by those that use it": {
			users(map[string]string{"gen/x.pb.go": generated("Old", "func Do() {}\n\n"), "app/app.go": hub("Old")}, "gen", 1),
			users(map[string]string{"gen/x.pb.go": generated("New", "func Do() {}\n\n"), "app/app.go": hub("New")}, "gen", 9),
			"High Afferent Coupling 10 dependents example.com/shop/gen",
		},
	}
	directories := inDirectories(cases)
	for _, way := range everyWay {
		all, core := map[string]became{}, []string{}
		for name, test := range cases {
			before := together(map[string]string{"go.mod": "module example.com/shop\n"}, test.before)
			all[directories[name]] = became{before, together(before, test.now)}
			core = append(core, "'"+directories[name]+"/app'", "'"+directories[name]+"/gen'")
		}
		settings := "[subdomains]\ncore = [" + strings.Join(core, ", ") + "]\n\n[thresholds]\nmax_dependents = 3\nmax_dependencies = 3\n"
		root := repositoryOfCases(t, way.ignored("*.pb.go"), map[string]string{".coupling.toml": settings}, all)

		now, then, changed, _ := comparedFrom(t, root, "HEAD", way.prepared(t, root, all))
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		for name, test := range cases {
			t.Run(fmt.Sprintf("%s, %s", name, way.name), func(t *testing.T) {
				of := ofDirectory(directories[name], changed, now)
				var got []string
				for _, each := range of.added {
					got = append(got, strings.ReplaceAll(strings.Join([]string{string(each.Kind), each.Source, each.Target}, " "), directories[name]+"/", ""))
				}
				if !slices.Equal(got, []string{test.want}) {
					t.Errorf("the new issues are %q with %+v not compared, want %s", got, of.unknown, test.want)
				}
				if len(of.unknown) != 0 {
					t.Errorf("not compared are %+v, want none", of.unknown)
				}
			})
		}
	}
}

// A package that goes to another module, and a directory of a module that becomes another one, are told as with the code in git.
func TestThePackagesOfOneModuleThatGoToAnotherAreToldAsWithTheirCodeInGit(t *testing.T) {
	t.Parallel()
	pkg := func(directory, path, use, declares, more string) map[string]string {
		return map[string]string{
			directory + "/web/web.go": "package web\n\nimport \"" + path + "/gen\"\n\nfunc Set() { " + use + " }\n" + more,
			directory + "/gen/gen.go": "package gen\n\n" + declares + "\n",
		}
	}
	joined := func(all ...map[string]string) map[string]string {
		files := map[string]string{}
		for _, each := range all {
			maps.Copy(files, each)
		}
		return files
	}
	outer := map[string]string{"go.mod": "module ex.com/m\n", "root.go": "package m\n"}
	two := joined(outer, map[string]string{"a/go.mod": "module ex.com/a\n", "a/a.go": "package a\n", "b/go.mod": "module ex.com/b\n", "b/b.go": "package b\n"})
	inner := map[string]string{"sub/go.mod": "module ex.com/sub\n"}
	const edited = "\nvar edited int\n"
	cases := map[string]struct {
		before, now map[string]string
		// new are the issues that are new, and unsure those that are not compared when git ignores the code, in place of new or not.
		new, unsure int
	}{
		"a package goes to another module": {joined(two, pkg("a", "ex.com/a", writesA, hasA, "")), joined(two, pkg("b", "ex.com/b", writesA, hasA, "")), 1, 0},
		"it is edited":                     {joined(two, pkg("a", "ex.com/a", writesA, hasA, "")), joined(two, pkg("b", "ex.com/b", writesA, hasA, edited)), 1, 0},
		"it goes where another one was": {
			joined(two, pkg("a", "ex.com/a", writesA, hasA, ""), pkg("b", "ex.com/b", writesB, hasB, "")), joined(two, pkg("b", "ex.com/b", writesA, hasA, "")), 0, 1},
		// Two packages of a directory are near, and as two at the top of a module they are not.
		"a directory becomes a module": {joined(outer, pkg("sub", "ex.com/m/sub", writesA, hasA, "")), joined(outer, inner, pkg("sub", "ex.com/sub", writesA, hasA, "")), 1, 0},
		"it becomes one and is edited": {joined(outer, pkg("sub", "ex.com/m/sub", writesA, hasA, "")), joined(outer, inner, pkg("sub", "ex.com/sub", writesA, hasA, edited)), 1, 0},
		"a new module is where a package was that moves": {joined(outer, pkg("sub", "ex.com/m/sub", writesA, hasA, "")),
			joined(outer, inner, pkg("sub", "ex.com/sub", callsO, hasO, ""), pkg("moved", "ex.com/m/moved", writesA, hasA, "")), 0, 0},
		"a new module with an issue is where it was": {joined(outer, pkg("sub", "ex.com/m/sub", writesA, hasA, "")),
			joined(outer, inner, pkg("sub", "ex.com/sub", writesB, hasB, ""), pkg("moved", "ex.com/m/moved", writesA, hasA, "")), 1, 1},
	}
	directories := inDirectories(cases)
	for _, way := range everyWay {
		isIgnored := way.isIgnored
		all := map[string]became{}
		for name, test := range cases {
			all[directories[name]] = became{test.before, test.now}
		}
		root := repositoryOfCases(t, way.ignored("gen/"), map[string]string{".coupling.toml": "[subdomains]\ncore = ['**']\n"}, all)

		now, then, changed, _ := comparedFrom(t, root, "HEAD", way.prepared(t, root, all))
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		for name, test := range cases {
			t.Run(fmt.Sprintf("%s, %s", name, way.name), func(t *testing.T) {
				wantNew, wantUnsure := test.new, 0
				if isIgnored && test.unsure > 0 {
					wantNew, wantUnsure = 0, test.unsure
				}
				if got := ofDirectory(directories[name], changed, now); len(got.added) != wantNew || len(got.unknown) != wantUnsure {
					t.Errorf("the comparison is %+v, want %d new and %d not compared; the notes are %+v", got, wantNew, wantUnsure, then.Manifest.Notes)
				}
			})
		}
	}
}

// Each case is a use of generated names at the revision that are gone, in a package that writes a variable of the same package since the
// change. It is new only where nothing that the revision shows, nor what it does not, could have made the coupling a strong one. One that
// was strong by what is there is no new one, whatever the code did with what is gone.
func TestAWriteSinceTheChangeIsNewOnlyWhereTheRevisionShowsThatWhatIsGoneWasOnlyRead(t *testing.T) {
	t.Parallel()
	const marked = "// Code generated by x. DO NOT EDIT.\n\n"
	uses := func(body string) string {
		return "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Do(a *int) { " + body + " }\n"
	}
	cases := map[string]struct {
		was, now    string
		files       map[string]string // more of the checkout, which the revision has when git does not ignore them
		isNew       bool
		isInAnyCase bool // it is so with the generated code in git too
	}{
		"a call and a type":                           {uses("gen.F(); var _ gen.T"), "gen.B = 1", nil, true, true},
		"a method of a type that is there":            {uses("var x gen.Kept; x.Gone()"), "gen.B = 1", nil, true, true},
		"a write":                                     {uses("gen.A = 1"), "gen.B = 1", nil, false, false},
		"a read and, in another function, a write":    {uses("println(gen.A)") + "\nfunc More() { gen.A++ }\n", "gen.B = 1", nil, false, false},
		"an address, of which nobody tells the use":   {uses("set(&gen.A)") + "\nfunc set(*int) {}\n", "gen.B = 1", nil, false, true},
		"a read, beside a write of a name that is":    {uses("println(gen.A); gen.Own = 1"), "gen.B = 1", nil, false, false},
		"a read, beside a conversion through a name":  {uses("println(gen.A); _ = (*gen.Kept)(gen.P(a))"), "gen.B = 1", nil, true, false},
		"a read, beside a linkname":                   {uses("println(gen.A)") + "\n//go:linkname own example.com/shop/gen.hidden\nfunc own()\n", "gen.B = 1", nil, false, false},
		"a read, and a name that now lacks as well":   {uses("println(gen.A); gen.Never = 1"), "gen.Never = 1; gen.B = 1", nil, false, false},
		"a read, with an ignored file of the package": {uses("println(gen.A)"), "gen.B = 1", map[string]string{"web/more.pb.go": "package web\n"}, false, true},
		"a read, with an ignored file of it that a tool is told to have written": {uses("println(gen.A)"), "gen.B = 1",
			map[string]string{"web/more.pb.go": marked + "package web\n"}, true, true},
	}
	// Each has a strong coupling by what is there, while what is gone was only read.
	wereStrong := map[string]bool{"a read, beside a write of a name that is": true, "a read, beside a linkname": true}
	directories := inDirectories(cases)
	for _, way := range everyWay {
		isIgnored := way.isIgnored
		all := map[string]became{}
		for name, test := range cases {
			files := map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": test.was,
				"gen/kept.go": "package gen\n\ntype Kept struct{ N int }\n\nvar Own int\n\nfunc hidden() {}\n",
				"gen/x.pb.go": "package gen\n\nimport \"unsafe\"\n\nvar A int\n\ntype T struct{}\n\ntype P = unsafe.Pointer\n\nfunc F() {}\n\nfunc (Kept) Gone() {}\n"}
			before := together(files, test.files)
			all[directories[name]] = became{before, together(before, map[string]string{"gen/x.pb.go": "package gen\n\nvar B int\n", "web/web.go": uses(test.now)})}
		}
		root := repositoryOfCases(t, way.ignored("*.pb.go"), map[string]string{".coupling.toml": "[subdomains]\ncore = ['**']\n"}, all)

		now, then, changed, _ := comparedFrom(t, root, "HEAD", way.prepared(t, root, all))
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		var read []string // the packages of which the code of the revision only read what is gone
		for name, test := range cases {
			directory := directories[name]
			if test.isNew || wereStrong[name] {
				read = append(read, "./"+directory+"/gen")
			}
			t.Run(fmt.Sprintf("%s, %s", name, way.name), func(t *testing.T) {
				got, want := ofDirectory(directory, changed, now), test.isInAnyCase
				if isIgnored {
					want = test.isNew
				}
				if (len(got.added) == 1) != want || isIgnored && !want && len(got.unknown)+len(got.unchanged) == 0 {
					t.Errorf("the comparison is %+v, want the write as new: %t", got, want)
				}
				ends := balance.Ends{Source: "example.com/" + directory + "/shop/web", Target: "example.com/" + directory + "/shop/gen"}
				if isIgnored && then.Unsure.OnlyRead[ends] != (test.isNew || wereStrong[name]) {
					t.Errorf("the revision is said to only read what is gone: %t", then.Unsure.OnlyRead[ends])
				}
			})
		}
		slices.Sort(read)
		told, note := fmt.Sprintf("It only reads those of %d packages (%s)", len(read), discovery.FirstNames(read)), noteNamed(then.Manifest, "names-not-at-the-revision")
		if isIgnored && !strings.Contains(note, told) {
			t.Errorf("the note is %q, want one with %q", note, told)
		}
	}
}

// A package that is not of the core has a variable of a type of one that is: a write through it raises the issue of a write that was there.
// It is worse where the code of the revision only read what is gone, and where that write went through nothing that is gone.
func TestAnIssueThatRisesIsWorseOnlyWhereTheRevisionShowsWhatItWas(t *testing.T) {
	t.Parallel()
	const rises = "gen.V.F = 1"
	cases := map[string]struct {
		was, now       string
		isWorse, inGit bool // with the generated code ignored, and in git
	}{
		"a read of a name that is gone, set to a variable": {"gen.W = gen.K", "gen.W = 1; " + rises, true, true},
		"a read, beside a write":                           {"println(gen.K); gen.W = 1", "gen.W = 1; " + rises, true, true},
		"a write of a name that is gone":                   {"gen.G = 1; gen.W = 1", "gen.W = 1; " + rises, false, true},
		"a write that went through a type that is gone":    {"println(gen.K); gen.Q.F = 1", rises, false, false},
		"and through one that is gone of the core":         {"println(gen.K); gen.S.F = 1", rises, false, false},
		"a write of the whole of a value of such a type":   {"println(gen.K); gen.Q = gen.Q", rises, false, false},
		"a write through such a type alone":                {"gen.R.F = 1", rises, false, false},
		"nothing that is gone":                             {"gen.W = 1", "gen.W = 1; " + rises, true, true},
	}
	directories := inDirectories(cases)
	for _, way := range everyWay {
		isIgnored := way.isIgnored
		all := map[string]became{}
		for name, test := range cases {
			web := func(body string) string {
				return "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Do() { " + body + " }\n"
			}
			files := map[string]string{"go.mod": "module example.com/shop\n", "web/web.go": web(test.was),
				"lib/lib.go":  "package lib\n\ntype T struct{ F int }\n",
				"lib/z.pb.go": "package lib\n\ntype Z struct{ F int }\n",
				"gen/kept.go": "package gen\n\nimport \"example.com/shop/lib\"\n\nvar W int\n\nvar V lib.T\n\nvar S lib.Z\n",
				"gen/rest.go": "package gen\n\nvar Q, R L\n",
				"gen/x.pb.go": "package gen\n\nimport \"example.com/shop/lib\"\n\nconst K = 1\n\nvar G int\n\ntype L = lib.T\n"}
			now := together(files, map[string]string{"web/web.go": web(test.now), "gen/rest.go": "", "gen/kept.go": "package gen\n\nimport \"example.com/shop/lib\"\n\nvar W int\n\nvar V lib.T\n"})
			for _, gone := range []string{"gen/rest.go", "gen/x.pb.go", "lib/z.pb.go"} {
				delete(now, gone)
			}
			all[directories[name]] = became{files, now}
		}
		root := repositoryOfCases(t, way.ignored("*.pb.go"), map[string]string{".coupling.toml": "[subdomains]\ncore = ['**/lib']\nsupporting = ['**']\n"}, all)

		now, then, changed, _ := comparedFrom(t, root, "HEAD", way.prepared(t, root, all))
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		for name, test := range cases {
			t.Run(fmt.Sprintf("%s, %s", name, way.name), func(t *testing.T) {
				got, want := ofDirectory(directories[name], changed, now), test.inGit
				if isIgnored {
					want = test.isWorse
				}
				if (len(got.worsened) == 1) != want || len(got.added) != 0 || isIgnored && test.inGit != want && len(got.unknown) != 1 {
					t.Errorf("the comparison is %+v, want the issue as worse: %t", got, want)
				}
			})
		}
	}
}

// What a name that is gone is written with may be known, as the argument of a constructor that is generated and a generic type of the
// project are: the type is as unknown for it. Nothing changes but that the generated code is there.
func TestAWriteThroughATypeThatIsGoneIsNotWorseWhateverIsKnownBesideIt(t *testing.T) {
	t.Parallel()
	const (
		constructor = "func New(c Conf) *lib.T { return nil }"
		record      = "type L = lib.T"
		conf        = "type Conf struct{ N int }\n\n"
		box         = "type Box[T any] struct {\n\tF T\n\tP *T\n}\n\n"
		list        = "type List[T any] []T\n\n"
		keyed       = "type Map[K comparable, T any] map[K]T\n\n"
	)
	cases := map[string]struct{ kept, generated, write string }{
		"a constructor that takes nothing":        {"var X = New()", "func New() *lib.T { return nil }", "gen.X.F = 1"},
		"one that takes a value of the project":   {conf + "var X = New(Conf{N: 1})", constructor, "gen.X.F = 1"},
		"one that takes a variable of it":         {conf + "var Cfg Conf\n\nvar X = New(Cfg)", constructor, "gen.X.F = 1"},
		"a method of a type of the project":       {conf + "var Cfg Conf\n\nvar X = Cfg.New()", "func (c Conf) New() *lib.T { return nil }", "gen.X.F = 1"},
		"the whole of a generic type":             {box + "var X Box[L]", record, "gen.X = gen.X"},
		"a field of it":                           {box + "var X Box[L]", record, "gen.X.F = gen.X.F"},
		"what is deeper in it":                    {box + "var X Box[L]", record, "gen.X.F.F = 1"},
		"a pointer to it":                         {box + "var X *Box[L]", record, "gen.X.F.F = 1"},
		"an element of a list of the project":     {list + "var X List[L]", record, "gen.X[0].F = 1"},
		"one of a map of it":                      {keyed + "var X Map[string, L]", record, "gen.X[\"\"] = gen.X[\"\"]"},
		"a field with such a type":                {box + "type Has struct{ In Box[L] }\n\nvar X Has", record, "gen.X.In.F.F = 1"},
		"one that is embedded":                    {box + "type Has struct{ Box[L] }\n\nvar X Has", record, "gen.X.F.F = 1"},
		"an alias of it":                          {box + "type Is = Box[L]\n\nvar X Is", record, "gen.X.F.F = 1"},
		"a type that is defined as it":            {box + "type Is Box[L]\n\nvar X Is", record, "gen.X.F.F = 1"},
		"what a generic function makes of it":     {box + "func Mk[T any](of T) Box[T] { return Box[T]{F: of} }\n\nvar X = Mk(New())", record + "\n\nfunc New() L { return L{} }", "gen.X.F.F = 1"},
		"a type from outside, and what it is of":  {"var X []atomic.Pointer[L]", record, "gen.X[0] = gen.X[0]"},
		"one of a package that is there":          {"var X []atomic.Pointer[lib.Z]", "", "gen.X[0] = gen.X[0]"},
		"a value of a type of another package":    {conf + "var X = lib.New(Conf{N: 1})", "", "gen.X.F = 1"},
		"a channel of it":                         {"var X chan L", record, "gen.X = gen.X"},
		"a struct with no name":                   {"var X struct{ In L }", record, "gen.X.In.F = 1"},
		"a method of an interface that embeds it": {"type Reads interface{ Gets }\n\nvar R Reads\n\nvar X = R.Get()", "type Gets interface{ Get() *lib.T }", "gen.X.F = 1"},
		"a field of it, embedded beside another":  {"type Has struct {\n\tatomic.Int64\n\tRecord\n}\n\nvar H Has\n\nvar X = H.In", "type Record struct{ In *lib.T }", "gen.X.F = 1"},
	}
	directories := inDirectories(cases)
	for _, state := range []string{"in git again", "still ignored", "in git again, and prepared"} {
		all := map[string]became{}
		for name, test := range cases {
			gen := func(body string) string {
				text := "package gen\n\n"
				for _, each := range []string{"sync/atomic", "example.com/shop/lib"} {
					if strings.Contains(body, filepath.Base(each)+".") {
						text += "import \"" + each + "\"\n\n"
					}
				}
				return text + body + "\n"
			}
			files := map[string]string{"go.mod": "module example.com/shop\n",
				"web/web.go":  "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Do() { " + test.write + " }\n",
				"lib/lib.go":  "package lib\n\ntype T struct{ F int }\n",
				"lib/z.pb.go": "package lib\n\ntype Z struct{ F int }\n\nfunc New(of any) *T { return nil }\n",
				"gen/kept.go": gen(test.kept), "gen/x.pb.go": gen(test.generated)}
			all[directories[name]] = became{files, files}
		}
		root := repositoryOfCases(t, "*.pb.go", map[string]string{".coupling.toml": "[subdomains]\ncore = ['**/lib']\nsupporting = ['**']\n"}, all)
		base := way{isPrepared: strings.HasSuffix(state, "prepared")}.prepared(t, root, all)
		if state != "still ignored" {
			write(t, filepath.Join(root, ".gitignore"), "")
		}

		now, then, changed, _ := comparedFrom(t, root, "HEAD", base)
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		for name := range cases {
			t.Run(name+", "+state, func(t *testing.T) {
				got := ofDirectory(directories[name], changed, now)
				if all := slices.Concat(got.unknown, got.unchanged); len(got.worsened)+len(got.added) != 0 || len(all) != 1 || all[0].Severity != balance.High {
					t.Errorf("the comparison is %+v, want nothing new and nothing worse, and one issue that is High", got)
				}
				if isTold := len(got.unknown) == 1; isTold != (state == "in git again") {
					t.Errorf("the issue is told as not compared: %t", isTold)
				}
			})
		}
	}
}

// A package outside the project is never read, so what the code has of it is nothing that the revision lacked: a write of the revision through
// such a type is known, and the issue that rises is worse. All of the code is in git, but for a constant that some of it reads.
func TestAnIssueThatRisesIsWorseWhereWhatWasWrittenIsOfAPackageOutside(t *testing.T) {
	t.Parallel()
	const client = "type Client struct{ http.Client }\n\nvar C Client\n\n"
	directories := map[string]string{}
	all := map[string]became{}
	for name, test := range map[string]struct{ declares, write string }{
		"the result of a promoted method":      {client + "var _, X = C.Get(\"x\")", "gen.X = nil"},
		"a promoted field":                     {client + "var X = C.Timeout", "gen.X = 1"},
		"a promoted method":                    {client + "var X = C.Get", "gen.X = nil"},
		"a method expression":                  {client + "var X = (*Client).Get", "gen.X = nil"},
		"a method of an embedded interface":    {"type Body interface{ io.ReadCloser }\n\nvar B Body\n\nvar X = B.Close()", "gen.X = nil"},
		"what is embedded in what is embedded": {client + "type Deep struct{ *Client }\n\nvar D Deep\n\nvar X = D.Timeout", "gen.X = 1"},
		"a field of a type defined as another": {"type Client http.Client\n\nvar C Client\n\nvar X = C.Timeout", "gen.X = 1"},
		"what a function gives has it":         {client + "func New() *Client { return nil }\n\nvar X = New().Timeout", "gen.X = 1"},
		"a type argument has it":               {client + "type Box[T any] struct{ F T }\n\nvar B Box[Client]\n\nvar X = B.F.Timeout", "gen.X = 1"},
		"a generic type from outside":          {"type Ptr[T any] struct{ atomic.Pointer[T] }\n\nvar P Ptr[int]\n\nvar X = P.Load()", "gen.X = nil"},
		"a module outside":                     {"type App struct{ cli.App }\n\nvar A App\n\nvar X = A.Run()", "gen.X = nil"},
		"the field of a type outside":          {"type Has struct{ C http.Client }\n\nvar H Has\n\nvar X = H.C.Timeout", "gen.X = 1"},
		"the result of a function outside":     {"var _, X = http.Get(\"x\")", "gen.X = nil"},
		"a function of C":                      {"var X = C.rand()", "gen.X = gen.X"},
		"a field of a type of C":               {"type Div struct{ C.div_t }\n\nvar D Div\n\nvar X = D.quot", "gen.X = gen.X"},
	} {
		imports := ""
		if strings.Contains(name, " of C") {
			imports = "// #include <stdlib.h>\nimport \"C\"\n\n"
		}
		for _, each := range []string{"net/http", "io", "sync/atomic", "example.org/cli"} {
			if strings.Contains(test.declares, path.Base(each)+".") {
				imports += "import \"" + each + "\"\n\n"
			}
		}
		for beside, bodies := range map[string][2]string{
			"alone":                          {test.write, "gen.V.F = 1"},
			"beside a name that is not here": {"println(gen.K); " + test.write, "println(gen.K); " + test.write + "; gen.V.F = 1"},
		} {
			files := func(body string) map[string]string {
				return map[string]string{"go.mod": "module example.com/shop\n",
					"web/web.go":  "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Do() { " + body + " }\n",
					"lib/lib.go":  "package lib\n\ntype T struct{ F int }\n",
					"gen/gen.go":  "package gen\n\n" + imports + "import \"example.com/shop/lib\"\n\nvar V lib.T\n\n" + test.declares + "\n",
					"gen/x.pb.go": "package gen\n\nconst K = 1\n"}
			}
			directories[name+", "+beside] = fmt.Sprintf("case%02d", len(directories))
			all[directories[name+", "+beside]] = became{files(bodies[0]), files(bodies[1])}
		}
	}
	root := repositoryOfCases(t, "*.pb.go", map[string]string{".coupling.toml": "[subdomains]\ncore = ['**/lib']\nsupporting = ['**']\n"}, all)
	write(t, filepath.Join(root, ".gitignore"), "")

	now, then, changed, _ := comparedWith(t, root, "HEAD")
	changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

	for name, directory := range directories {
		if got := ofDirectory(directory, changed, now); len(got.worsened) != 1 || len(got.unknown)+len(got.added) != 0 {
			t.Errorf("%s: the comparison is %+v, want one issue that is worse and none that is not compared", name, got)
		}
	}
}

// What a write of now lacks says nothing of what the revision lacked, unless it is the same: a write of the revision through a type that is
// back is not known by what the code lacks since, and one through what nobody ever had is as known as it is now.
func TestWhatTheRevisionLackedIsKnownByItsNameAndNotByAnotherThatIsLackedNow(t *testing.T) {
	t.Parallel()
	const (
		one    = "gen.Q = gen.Q"
		rises  = "gen.V.F = 1"
		record = "package gen\n\nimport \"example.com/shop/lib\"\n\ntype L = lib.T\n"
	)
	cases := map[string]struct {
		was, now, generated string
		isWorse             bool
	}{
		"a type that is back, beside one that is lacked now":  {one, one + "; gen.P = gen.P", record, false},
		"a method that is back, beside one that is lacked":    {"gen.B.F = 1", "gen.B.F = 1; gen.C.F = 1", "package gen\n\nimport \"example.com/shop/lib\"\n\nfunc (Conf) New() *lib.T { return nil }\n", false},
		"a type of another package, back beside another one":  {"gen.Y = gen.Y", "gen.Y = gen.Y; gen.P = gen.P", "", false},
		"a type that is lacked on both sides":                 {"gen.P = gen.P", "gen.P = gen.P; " + rises, "", true},
		"one that is lacked on both sides, by another write":  {"gen.P = gen.P", "gen.O = gen.O; " + rises, "", true},
		"one that is lacked on both, beside one that is back": {one + "; gen.P = gen.P", "gen.P = gen.P; " + rises, record, false},
	}
	directories, all := inDirectories(cases), map[string]became{}
	for name, test := range cases {
		files := func(web string) map[string]string {
			return map[string]string{"go.mod": "module example.com/shop\n",
				"web/web.go":  "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Do() { " + web + " }\n",
				"lib/lib.go":  "package lib\n\ntype T struct{ F int }\n",
				"lib/z.pb.go": "package lib\n\ntype Z struct{ F int }\n",
				"gen/kept.go": "package gen\n\nimport \"example.com/shop/lib\"\n\ntype Conf struct{ N int }\n\nvar V lib.T\n\nvar Q L\n\nvar P, O M\n\nvar B = Conf{}.New()\n\nvar C = Conf{}.Other()\n\nvar Y lib.Z\n",
				"gen/x.pb.go": cmp.Or(test.generated, "package gen\n")}
		}
		all[directories[name]] = became{files(test.was), files(test.now)}
	}
	root := repositoryOfCases(t, "*.pb.go", map[string]string{".coupling.toml": "[subdomains]\ncore = ['**/lib']\nsupporting = ['**']\n"}, all)
	prepared := way{isPrepared: true}.prepared(t, root, all)
	write(t, filepath.Join(root, ".gitignore"), "")

	for _, base := range []string{"", prepared} {
		now, then, changed, _ := comparedFrom(t, root, "HEAD", base)
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		for name, test := range cases {
			t.Run(fmt.Sprintf("%s, prepared %t", name, base != ""), func(t *testing.T) {
				got, isUnknown := ofDirectory(directories[name], changed, now), base == "" && !test.isWorse
				if len(got.worsened) == 1 != test.isWorse || len(got.unknown) == 1 != isUnknown || len(got.added) != 0 {
					t.Errorf("the comparison is %+v, want the issue as worse: %t, and as not compared: %t", got, test.isWorse, isUnknown)
				}
			})
		}
	}
}

func TestThePackageWithCodeOfNoRevisionThatTheRevisionOnlyReadIsNamed(t *testing.T) {
	t.Parallel()
	const uses = "package web\n\nimport \"example.com/shop/gen\"\n\nfunc Do() { %s }\n"
	repository := repositoryOf(t, map[string]string{
		"go.mod": "module example.com/shop\n", ".gitignore": "*.pb.go\n", "gen/kept.go": "package gen\n", "web/web.go": fmt.Sprintf(uses, "gen.F()"),
	})
	write(t, filepath.Join(repository, "gen", "x.pb.go"), "package gen\n\nvar B int\n")
	write(t, filepath.Join(repository, "web", "web.go"), fmt.Sprintf(uses, "gen.B = 1"))

	_, then, _, _ := comparedWith(t, repository, "HEAD")

	const want = "It only reads those of 1 package (./gen), so a strong coupling there that is new or worse is told as such, unless what it wrote went through a type that was not found, "
	note := noteNamed(then.Manifest, "names-not-at-the-revision")
	if !strings.Contains(note, want) {
		t.Errorf("the note is %q, want one with %q", note, want)
	}
}

// Where the revision has a module that is gone, whose generated package nobody has now, nothing says what its code did with it. The
// package that is in its place writes a variable since the change, and is not told as new by what was not found,
// whether or not its own code of the revision only read a name that is gone as well.
func TestAWriteSinceTheChangeIsNotToldAsNewByAPackageThatWasNotFound(t *testing.T) {
	t.Parallel()
	const web = "package web\n\nimport \"%s/gen\"\n\nfunc Do() { %s }\n"
	for _, read := range []string{"X", "Gone"} {
		repository := repositoryOf(t, map[string]string{
			".gitignore": "gen/\n", ".coupling.toml": "[subdomains]\ncore = ['**']\n",
			"api/go.mod": "module example.com/api\n", "api/web/web.go": fmt.Sprintf(web, "example.com/api", "println(gen."+read+")"), "api/web/kept.go": "package web\n\nvar kept int\n",
			"old/go.mod": "module example.com/old\n", "old/web/web.go": fmt.Sprintf(web, "example.com/old", "println(gen.Y)"),
		})
		git(t, repository, "rm", "--quiet", "-r", "old")
		git(t, repository, "mv", "api", "old")
		write(t, filepath.Join(repository, "old", "web", "web.go"), fmt.Sprintf(web, "example.com/api", "gen.X = 1"))
		write(t, filepath.Join(repository, "old", "gen", "gen.go"), "package gen\n\nvar X int\n")

		now, then, changed, note := comparedWith(t, repository, "HEAD")
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		if len(then.Unsure.Packages) != 0 || len(changed.New) != 0 || len(changed.NotCompared) != 1 {
			t.Errorf("the comparison is %+v with %+v, want the write as not compared, for its coupling alone, where the revision read %s\n%s", changed, then.Unsure, read, note)
		}
	}
}

// A package that the configuration leaves out is left out of both sides, so what a type has from one of it is nothing that the revision lacks.
func TestWhatComesFromAPackageThatIsLeftOutIsNotLackedByTheRevision(t *testing.T) {
	t.Parallel()
	const use = "package use\n\nimport \"example.com/shop/mid\"\n\nfunc Do(o *mid.T) { o.F = %d }\n"
	const made = "package gen\n\ntype S struct{ F int }\n"
	files := map[string]string{
		"go.mod":   "module example.com/shop\n",
		"mid/m.go": "package mid\n\nimport \"example.com/shop/gen\"\n\ntype T struct{ gen.S }\n", "use/u.go": fmt.Sprintf(use, 1),
	}
	for settings, isLacking := range map[string]bool{"[analysis]\nexclude = ['gen/**']\n": false, "": true} {
		commit := together(files, map[string]string{".coupling.toml": settings, "gen/g.go": made})
		if isLacking {
			delete(commit, "gen/g.go") // and git has it since the change
		}
		root := repositoryAfter(t, commit)
		write(t, filepath.Join(root, "gen", "g.go"), made)
		write(t, filepath.Join(root, "use", "u.go"), fmt.Sprintf(use, 2))

		_, then, _, _ := comparedWith(t, root, "HEAD")

		if got := slices.ContainsFunc(then.Manifest.Notes, func(each manifest.Note) bool { return each.Name == "names-not-at-the-revision" }); got != isLacking || (len(then.Unsure.Couplings) > 0) != isLacking {
			t.Errorf("with the settings %q the names are lacking: %t, and not sure are %v; want %t", settings, got, then.Unsure.Couplings, isLacking)
		}
	}
}

// The code of the revision used what a generated file had. That file is ignored still, is in git since the change, is gone, or what it had
// is in another file now: what that code did is the same in each, and so is what is new.
func TestNothingIsNewByWhatBecameOfAGeneratedFileThatGitIgnored(t *testing.T) {
	t.Parallel()
	const (
		core = "package core\n\nvar V int\n\ntype Item struct{ N int }\n"
		of   = "package use\n\nimport \"example.com/shop/core\"\n\nfunc Do() { %s }\n"
		made = "package core\n\nvar G int\n\nfunc NewT() *int { return nil }\n"
	)
	useOf := func(what string) map[string]string { return map[string]string{"use/use.go": fmt.Sprintf(of, what)} }
	reading := func(others ...string) map[string]string {
		files, imports, body := map[string]string{}, "", ""
		for _, each := range others {
			if each != "gen" {
				files[each+"/p.go"] = "package " + each + "\n\nvar X int\n"
			}
			imports, body = imports+"\t\"example.com/shop/"+each+"\"\n", body+"var _ = "+each+".X\n"
		}
		files["use/use.go"] = "package use\n\nimport (\n" + imports + ")\n\n" + body
		return files
	}
	through := map[string]string{"use/use.go": "package use\n\nimport (\n\t\"unsafe\"\n\n\t\"example.com/shop/core\"\n\t\"example.com/shop/gen\"\n)\n\n" +
		"var made = gen.NewT()\n\nfunc Do() any { return (*core.Item)(unsafe.Pointer(made)) }\n"}
	const madeS = "package gen\n\ntype S struct{ F int }\n"
	const byOutside = "package use\n\nimport \"example.com/shop/mid\"\n\nfunc Give(o *mid.O) any { o.F = 1; return mid.O{F: 1} }\n"
	byField := map[string]string{
		"mid/m.go": "package mid\n\nimport (\n\t\"example.org/data\"\n\n\t\"example.com/shop/gen\"\n)\n\ntype T struct{ gen.S }\n\ntype O struct{ data.O }\n",
		"use/m.go": "package use\n\nimport \"example.com/shop/mid\"\n\nfunc Set(o *mid.T) { o.F = 1 }\n",
	}
	cases := map[string]struct {
		before, now map[string]string
		// generated is what the ignored file had at the revision, and inGit says that git has it now.
		generated map[string]string
		inGit     string
		new       int
		// unsure is how many issues are not compared when the revision did not have the file, and -1 for one that is told as new then,
		// though it is not: a conversion through unsafe of what a name that was not found gives is not told as one.
		unsure int
	}{
		"it is in git now": {useOf("core.G = 1"), map[string]string{"core/x.pb.go": made}, map[string]string{"core/x.pb.go": made}, "core/x.pb.go", 0, 1},
		"it is gone, and its user writes another variable": {useOf("core.G = 1"), useOf("core.V = 1"), map[string]string{"core/x.pb.go": made}, "", 0, 1},
		"it is gone, and a person writes what it had":      {useOf("core.G = 1"), map[string]string{"core/core.go": core + "\nvar G int\n"}, map[string]string{"core/x.pb.go": made}, "", 0, 1},
		"it is gone, and its user is a hub by another package": {
			reading("a", "b", "c", "gen"), reading("a", "b", "c", "d"), map[string]string{"gen/x.pb.go": "package gen\n\nvar X int\n"}, "", 0, 1},
		"it is gone, and its user is no worse a hub": {
			reading("a", "b", "c", "d", "e", "f", "gen"), reading("a", "b", "c", "d", "e", "f", "g"), map[string]string{"gen/x.pb.go": "package gen\n\nvar X int\n"}, "", 0, 1},
		"it is gone, and what it had was converted to a type of a third package": {through, useOf("core.V = 1"),
			map[string]string{"gen/x.pb.go": "package gen\n\nfunc NewT() *int { return nil }\n"}, "", 0, -1},
		"it is gone, and what it had was given a type of its own package": {useOf("_ = core.Item(core.Zero)"), useOf("core.V = 1"),
			map[string]string{"core/x.pb.go": "package core\n\nvar Zero Item\n"}, "", 1, 0},
		"it is gone, and its user, which uses it still, was a hub with it": {
			reading("a", "b", "c", "gen"), reading("a", "b", "c", "d", "gen"), map[string]string{"gen/x.pb.go": "package gen\n\nvar X int\n"}, "", 0, 1},
		"it is in git now, and its user is a hub by a field that it has through a third package": {
			together(reading("a", "b"), byField), map[string]string{"gen/x.pb.go": madeS}, map[string]string{"gen/x.pb.go": madeS}, "gen/x.pb.go", 0, 1},
		"it is gone, and its user was a hub by a field that it had through a third package": {
			together(reading("a", "b"), byField), reading("a", "b", "c"), map[string]string{"gen/x.pb.go": madeS}, "", 0, 1},
		"it is there still, and its user is a hub by a field from outside": {
			together(reading("a", "b"), byField, map[string]string{"use/m.go": byOutside}), reading("a", "b", "c"), map[string]string{"gen/x.pb.go": madeS}, "", 1, 0},
		"it is gone, and its user only read it": {useOf("println(core.G)"), useOf("core.V = 1"), map[string]string{"core/x.pb.go": made}, "", 1, 0},
		"it is gone, and its user was within the limit with it": {
			reading("a", "b", "gen"), reading("a", "b", "c", "d"), map[string]string{"gen/x.pb.go": "package gen\n\nvar X int\n"}, "", 1, 0},
	}
	directories := inDirectories(cases)
	for _, way := range everyWay {
		isIgnored := way.isIgnored
		all := map[string]became{}
		for name, test := range cases {
			files := map[string]string{"go.mod": "module example.com/shop\n", "core/core.go": core}
			all[directories[name]] = became{together(files, test.before, test.generated), together(files, test.before, test.now)}
		}
		settings := "[subdomains]\ncore = ['**']\n\n[thresholds]\nmax_dependencies = 3\n"
		root := repositoryOfCases(t, way.ignored("*.pb.go"), map[string]string{".coupling.toml": settings}, all)
		for name, test := range cases {
			if test.inGit != "" {
				git(t, root, "add", "--force", directories[name]+"/"+test.inGit)
			}
		}

		now, then, changed, _ := comparedFrom(t, root, "HEAD", way.prepared(t, root, all))
		changed = changed.SetAside(then.Unsure, then.Project, now.Project, now.Limits)

		for name, test := range cases {
			t.Run(fmt.Sprintf("%s, %s", name, way.name), func(t *testing.T) {
				got, isNew, unsure := ofDirectory(directories[name], changed, now), test.new, 0
				if isIgnored {
					isNew, unsure = isNew+max(0, -test.unsure), max(0, test.unsure)
				}
				if len(got.added) != isNew || len(got.worsened) != 0 || len(got.unknown) != unsure {
					t.Errorf("the comparison is %+v, want %d new, none worse and %d not compared", got, isNew, unsure)
				}
			})
		}
	}
}
