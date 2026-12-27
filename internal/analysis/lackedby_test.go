package analysis_test

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// A person who reads that a name is of generated code looks for a generator, which is not there when the name is in a file that git
// has and that the analysis leaves out.
func TestTheNoteOfTheNamesThatTheRevisionLacksSaysWhereTheyAre(t *testing.T) {
	t.Parallel()
	const (
		start     = "The code of the revision uses names that were not found there, as those of "
		generated = "code that is generated and that git did not have then, or that the configuration leaves out."
		behindTag = "1 file that was left out for the tag ent, which the analysis does not set (gen/ent.go)"
		platform  = "1 file that does not build for linux/amd64 with cgo (gen/gen_windows.go)"
		uses      = "package web\n\nimport \"example.com/shop/gen\"\n\n"
		ofEnt     = "//go:build ent\n\npackage gen\n\n"
	)
	for name, test := range map[string]struct {
		files map[string]string
		want  string
	}{
		"in a file with a tag": {
			map[string]string{"gen/ent.go": ofEnt + "var A int\n", "web/web.go": uses + "var X = gen.A\n"}, behindTag + ".",
		},
		"a method of a type in one": {
			map[string]string{"gen/ent.go": ofEnt + "func (T) M() {}\n", "gen/t.go": "package gen\n\ntype T struct{}\n", "web/web.go": uses + "func F(t gen.T) { t.M() }\n"}, behindTag + ".",
		},
		"a field of a type in one, by what gives the type": {
			map[string]string{"gen/ent.go": ofEnt + "type T struct{ N int }\n", "gen/t.go": "package gen\n\nfunc New() *T { return nil }\n", "web/web.go": uses + "var X = gen.New().N\n"}, behindTag + ".",
		},
		"in a package with no file that is read, now as then": {
			map[string]string{"gen/ent.go": ofEnt + "var A int\n", "gen/gen.go": "", "web/web.go": uses + "var X = gen.A\n"}, "",
		},
		"in a file of another system": {
			map[string]string{"gen/gen_windows.go": "package gen\n\nvar A int\n", "web/web.go": uses + "var X = gen.A\n"}, platform + ".",
		},
		"in no file that is there": {
			map[string]string{"gen/ent.go": ofEnt + "var B int\n", "web/web.go": uses + "var X = gen.A\n"}, generated,
		},
		"with a file that has what another one has for this system": {
			map[string]string{
				"gen/ent.go": ofEnt + "func New() *T { return nil }\n", "gen/no.go": "//go:build !ent\n\npackage gen\n\nfunc New() *T { return nil }\n",
				"web/web.go": uses + "var X = gen.New().N\n",
			}, generated,
		},
		"in both files and in none": {
			map[string]string{
				"gen/ent.go": ofEnt + "var A int\n", "gen/gen_windows.go": "package gen\n\nvar B int\n", "web/web.go": uses + "var X = gen.A + gen.B + gen.C\n",
			}, behindTag + ", of " + platform + ", or of " + generated,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"go.mod": "module example.com/shop\n", "gen/kept.go": "package gen\n"}
			maps.Copy(files, test.files)
			if text, isThere := files["gen/gen.go"]; isThere && text == "" { // no file of the package is read
				delete(files, "gen/gen.go")
				delete(files, "gen/kept.go")
			}
			repository := repositoryOf(t, files)
			write(t, filepath.Join(repository, "web", "more.go"), "package web\n")

			_, then, _, _ := comparedWith(t, repository, "HEAD")

			note := noteNamed(then.Manifest, "names-not-at-the-revision")
			if names := strings.Contains(note, "--baseline-tree"); names != strings.HasSuffix(test.want, generated) {
				t.Errorf("the note names the flag that has the generated code: %t, in\n%q", names, note)
			}
			if test.want == "" && note != "" || !strings.HasPrefix(note, start+test.want) && test.want != "" {
				t.Errorf("the note is\n%q, want it to start with\n%q", note, start+test.want)
			}
		})
	}
}
