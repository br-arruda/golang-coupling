package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/config"
)

// ownersIn is a file of owners with these lines, which was read.
func ownersIn(t *testing.T, lines ...string) *config.CodeOwners {
	t.Helper()
	owners, err := config.LoadCodeOwners(project(t, map[string]string{"CODEOWNERS": strings.Join(lines, "\n")}))
	if err != nil {
		t.Fatal(err)
	}
	return owners
}

// ownersOf is who owns a file, "nobody" when that is known to be so, and "not known" when it is not.
func ownersOf(owners *config.CodeOwners, file string) string {
	switch found, isKnown := owners.Of(file); {
	case !isKnown && len(found) == 0:
		return "not known"
	case !isKnown:
		return "not known, and yet " + strings.Join(found, " ")
	case len(found) == 0:
		return "nobody"
	default:
		return strings.Join(found, " ")
	}
}

func TestTheFileOfOwnersIsTheFirstWhereGitHubLooksForIt(t *testing.T) {
	const first, second, third = ".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"
	for want, files := range map[string][]string{first: {third, second, first}, second: {third, second}, third: {third}, "": {"internal/CODEOWNERS", ".gitlab/CODEOWNERS"}} {
		all := map[string]string{"go.mod": ""}
		for _, each := range files {
			all[each] = "* @of/" + filepath.Dir(each) + "\n"
		}
		owners, err := config.LoadCodeOwners(project(t, all))
		if err != nil {
			t.Fatal(err)
		}
		if owners.File != want {
			t.Errorf("with %v the file is %q, want %q", files, owners.File, want)
		}
	}
}

// The first lines are the ones of the example of GitHub, whose comments say what each stands for.
func TestTheOwnersOfAFileAreThoseOfTheLastLineThatStandsForIt(t *testing.T) {
	github := ownersIn(t,
		"# This is a comment.", "*       @global-owner1 @global-owner2", "*.js    @js-owner #This is an inline comment.", "*.go docs@example.com", "*.txt @octo-org/octocats",
		"/build/logs/ @doctocat", "docs/* docs@example.com", "apps/ @octocat", "/docs/ @doctocat", "/scripts/ @doctocat @octocat", "**/logs @octocat", "", "/apps/ @octocat", "/apps/github")
	docs := ownersIn(t, "* @all", "docs/* @docs", "/api/*/ @api")
	more := ownersIn(t,
		"*_gen.go @gen", "/pkg/**/logs* @logs", "/cmd @cmd", "/web/ @web", `/a\ b/ @space`, "/{x,y}/ @braces", "/one?/ @one", "/***.md @stars", "\t/tab\t@tab\r", "mid/dle @mid", "Case/ @case", "/deep/** @deep", `/star\*/ @plain`)
	for name, test := range map[string]struct {
		owners     *config.CodeOwners
		file, want string
	}{
		"any file":                                {github, "Makefile", "@global-owner1 @global-owner2"},
		"with an extension, at any depth":         {github, "a/b/c.js", "@js-owner"},
		"an email":                                {github, "a/b.go", "docs@example.com"},
		"below a directory of the root":           {github, "build/logs/a/b.go", "@octocat"}, // **/logs comes later
		"a directory of the root is no other one": {github, "x/build/a.js", "@js-owner"},
		"a directory anywhere":                    {github, "x/apps/y/a.go", "@octocat"},
		"any of two owners":                       {github, "scripts/a.go", "@doctocat @octocat"},
		"a directory after two stars":             {github, "deeply/nested/logs/a/b", "@octocat"},
		"a line with no owner":                    {github, "apps/github/a.go", "nobody"},
		"beside the line with no owner":           {github, "apps/githubs/a.go", "@octocat"},

		"what is in the directory":           {docs, "docs/getting-started.md", "@docs"},
		"what is further below is not":       {docs, "docs/build-app/troubleshooting.md", "@all"},
		"a slash in the middle is the root":  {docs, "x/docs/a.md", "@all"},
		"each directory in one":              {docs, "api/v1/a/b.go", "@api"},
		"a file is no directory":             {docs, "api/a.go", "@all"},
		"the end of a name":                  {more, "a/b_gen.go", "@gen"},
		"directories in the middle":          {more, "pkg/a/b/logstore/c.go", "@logs"},
		"no directory in the middle":         {more, "pkg/logs/c.go", "@logs"},
		"a directory with no slash":          {more, "cmd/tool/main.go", "@cmd"},
		"the start of another name":          {more, "cmds/main.go", "nobody"},
		"a directory with a slash":           {more, "web/a.go", "@web"},
		"a file with the name of it":         {more, "web", "nobody"},
		"a space after a backslash":          {more, "a b/c.go", "@space"},
		"braces are letters":                 {more, "{x,y}/c.go", "@braces"},
		"and no choice":                      {more, "x/c.go", "nobody"},
		"one character":                      {more, "one1/c.go", "@one"},
		"and it is no slash":                 {more, "one/c.go", "nobody"},
		"more stars than two are one":        {more, "a.md", "@stars"},
		"and stand for no directory":         {more, "a/b.md", "nobody"},
		"tabs, and the end of Windows":       {more, "tab", "@tab"},
		"a middle slash with no other":       {more, "mid/dle/a.go", "@mid"},
		"and at the root alone":              {more, "x/mid/dle/a.go", "nobody"},
		"capital letters":                    {more, "case/a.go", "nobody"},
		"two stars at the end":               {more, "deep/a/b.go", "@deep"},
		"which are not the directory itself": {more, "deep", "nobody"},
		"a star after a backslash":           {more, "star*/a.go", "@plain"},
		"which stands for itself alone":      {more, "stars/a.go", "nobody"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ownersOf(test.owners, test.file); got != test.want {
				t.Errorf("%s is of %s, want %s", test.file, got, test.want)
			}
		})
	}
}

func TestALineThatIsNotReadIsToldAndLeavesWhatItMayStandForNotKnown(t *testing.T) {
	for line, test := range map[string]struct {
		why     config.WhyNotRead
		pattern string
		// notKnown and known are files of @all but for this line.
		notKnown, known string
	}{
		"!/docs/ @x":         {config.Negation, "!/docs/", "docs/a/b.go", "web/a.go"},
		"/pkg/[ab]/ @x":      {config.CharacterRange, "/pkg/[ab]/", "pkg/a/c.go", "pkg/ab/c.go"},
		"/web/*.[ch] @x":     {config.CharacterRange, "/web/*.[ch]", "web/a.c", "web/a.go"},
		"/web/[ch @x":        {config.CharacterRange, "/web/[ch", "web/[ch/a.go", "web/c/a.go"},
		`\#a/ @x`:            {config.EscapedHash, `\#a/`, "#a/b.go", "a/b.go"},
		"/a//b @x":           {config.EmptyElement, "/a//b", "c/d.go", ""},
		"./a @x":             {config.EmptyElement, "./a", "c/d.go", ""},
		"/a/../b @x":         {config.EmptyElement, "/a/../b", "c/d.go", ""},
		"/ @x":               {config.EmptyElement, "/", "c/d.go", ""},
		"/web/ team":         {config.NoOwnerName, "/web/", "web/a.go", "api/a.go"},
		"/web/ @a/b/c":       {config.NoOwnerName, "/web/", "web/a.go", "api/a.go"},
		"/web/ @x @":         {config.NoOwnerName, "/web/", "web/a.go", "api/a.go"},
		"/web/ @x\x1b[31m":   {config.NoOwnerName, "/web/", "web/a.go", "api/a.go"},
		"[Section] @x":       {config.CharacterRange, "[Section]", "S/a.go", "web/a.go"},
		`/web/a\`:            {config.EmptyElement, `/web/a\`, "c/d.go", ""},
		"![Section][2] @x/y": {config.Negation, "![Section][2]", "S2/a.go", "S/a.go"},
	} {
		t.Run(line, func(t *testing.T) {
			owners := ownersIn(t, "* @all", line, "/later/ @later")
			if want := []config.NotReadLine{{Line: 2, Pattern: test.pattern, Why: test.why}}; !reflect.DeepEqual(owners.NotRead, want) {
				t.Errorf("not read are %+v, want %+v", owners.NotRead, want)
			}
			if got := ownersOf(owners, test.notKnown); got != "not known" {
				t.Errorf("%s is of %s, want not known", test.notKnown, got)
			}
			if got := ownersOf(owners, test.known); test.known != "" && got != "@all" {
				t.Errorf("%s is of %s, want @all", test.known, got)
			}
			if got := ownersOf(owners, "later/a.go"); got != "@later" {
				t.Errorf("a line after the one that is not read gives %s, want @later", got)
			}
		})
	}
}

func TestAFileOfOwnersThatCannotBeReadIsAnErrorThatNamesIt(t *testing.T) {
	large := strings.Repeat("# a comment\n", (3<<20)/12+1)
	owners, err := config.LoadCodeOwners(project(t, map[string]string{"CODEOWNERS": large, "docs/CODEOWNERS": "* @all\n"}))
	if err == nil || err.Error() != "cannot be read: it has 3 MB or more, and GitHub does not load it either" || owners.File != "CODEOWNERS" {
		t.Errorf("a file that is too large gives %+v and %v", owners, err)
	}
	if got := ownersOf(owners, "a.go"); got != "not known" {
		t.Errorf("a file is then of %s, want not known", got)
	}

	root := project(t, map[string]string{"docs/CODEOWNERS": "* @all\n"})
	if err := os.Mkdir(filepath.Join(root, "CODEOWNERS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if owners, err := config.LoadCodeOwners(root); err != nil || owners.File != "docs/CODEOWNERS" {
		t.Errorf("with a directory of the name the file is %+v and %v, want the next one", owners, err)
	}
}

func TestWithNoFileOfOwnersNothingIsKnown(t *testing.T) {
	owners, err := config.LoadCodeOwners(t.TempDir())
	if got := fmt.Sprint(owners.File, ownersOf(owners, "a.go"), err); got != "not known<nil>" {
		t.Errorf("with no file it is told %s", got)
	}
}
