package analysis_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// tied is a module of a test: its package web calls or writes a name of its package gen, which generated code declares.
type tied struct {
	directory, path string
	// use is what web does with gen, and declares what gen has.
	use, declares string
}

const (
	writesA = "gen.A = 1"
	hasA    = "var A int"
	callsO  = "gen.O()"
	hasO    = "func O() {}"
	writesB = "gen.B = 1"
	hasB    = "var B int"
)

func (m tied) files() map[string]string {
	return map[string]string{
		m.directory + "/go.mod":     "module " + m.path + "\n",
		m.directory + "/web/web.go": "package web\n\nimport \"" + m.path + "/gen\"\n\nfunc Set() { " + m.use + " }\n",
	}
}

func (m tied) generated() (file, content string) {
	return m.directory + "/gen/gen.go", "package gen\n\n" + m.declares + "\n"
}

// What a comparison tells of modules that move, change their paths and take the places of others is the same with the generated
// code in git and with git told to ignore it, where the revision has it only where its module was.
func TestAPlaceOfTheRevisionIsOfOneModuleOfNow(t *testing.T) {
	api, old := tied{"api", "ex.com/api", writesA, hasA}, tied{"old", "ex.com/old", callsO, hasO}
	at := func(module tied, directory string) tied { module.directory = directory; return module }
	named := func(module tied, path string) tied { module.path = path; return module }
	for name, test := range map[string]struct {
		before, now []tied
		new         int
	}{
		"one moves and a new one takes its place":           {[]tied{at(api, "old")}, []tied{api, old}, 0},
		"one moves and a new one with an issue takes it":    {[]tied{old}, []tied{at(old, "api"), at(api, "old")}, 1},
		"the new one is before it":                          {[]tied{at(api, "new")}, []tied{at(api, "z"), at(old, "new")}, 0},
		"one gets another path and a new one takes its own": {[]tied{{"a", "ex.com/b", writesA, hasA}}, []tied{{"a", "ex.com/a", writesA, hasA}, {"b", "ex.com/b", callsO, hasO}}, 0},
		"the same with the directories exchanged":           {[]tied{{"b", "ex.com/b", writesA, hasA}}, []tied{{"b", "ex.com/a", writesA, hasA}, {"a", "ex.com/b", callsO, hasO}}, 0},
		"one goes round and another takes its path": {
			[]tied{api, old}, []tied{at(api, "third"), named(old, "ex.com/api"), {"api", "ex.com/new", writesB, hasB}}, 1},
	} {
		for _, isIgnored := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, ignored %t", name, isIgnored), func(t *testing.T) {
				files := map[string]string{".coupling.toml": "[subdomains]\ncore = ['**']\n", ".gitignore": "\n"}
				if isIgnored {
					files[".gitignore"] = "gen/\n"
				}
				for _, each := range test.before {
					for file, content := range each.files() {
						files[file] = content
					}
					file, content := each.generated()
					files[file] = content
				}
				repository := repositoryOf(t, files)
				for _, each := range test.before {
					if err := os.RemoveAll(filepath.Join(repository, each.directory)); err != nil {
						t.Fatal(err)
					}
				}
				for _, each := range test.now {
					for file, content := range each.files() {
						write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
					}
					file, content := each.generated()
					write(t, filepath.Join(repository, filepath.FromSlash(file)), content)
				}

				now, then, changed, _ := comparedWith(t, repository, "HEAD")

				if len(changed.New) != test.new || len(changed.Worsened) != 0 {
					t.Errorf("the comparison is %+v, want %d new\nthe issues of now are\n%+v\nand those of the revision\n%+v\nwith the notes %+v",
						changed, test.new, now.Report.Issues, then.Report.Issues, then.Manifest.Notes)
				}
				if got := noteNamed(then.Manifest, "type-errors"); got != "" {
					t.Errorf("the revision has the note %q, want none: its code is right", got)
				}
			})
		}
	}
}

// The code that git ignores now is where another module of the revision had code of the same name in git.
func TestTheCodeOfAModuleGoesToItsPlaceAlsoWhereTheRevisionHasAFileWithItsPathOfNow(t *testing.T) {
	api, old := tied{"api", "ex.com/api", writesA, hasA}, tied{"old", "ex.com/old", callsO, hasO}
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
