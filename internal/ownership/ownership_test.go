package ownership_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// ownedBy are the sources of a repository with these lines in its CODEOWNERS and this context, each in no file when it is empty.
func ownedBy(t *testing.T, lines, context string) ownership.Sources {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{"CODEOWNERS": lines, ".coupling-context.toml": context} {
		if content == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	owners, err := config.LoadCodeOwners(root)
	if err != nil {
		t.Fatal(err)
	}
	declared, err := config.LoadContext(root, "")
	if err != nil {
		t.Fatal(err)
	}
	return ownership.Sources{
		CodeOwners: owners, Context: declared, ContextFile: ".coupling-context.toml",
		DirectoryOf: func(directory string) string { return filepath.Join(root, filepath.FromSlash(directory)) },
		PlaceOf:     func(file string) (string, bool) { return file, !strings.HasPrefix(file, "sub/") },
	}
}

// changed is a review in which Open of store/store.go changed, and these files use it.
func changed(users ...string) *review.Review {
	return &review.Review{Packages: []review.Package{{
		Directory: "store", Files: []string{"store/store.go"},
		Declarations: []review.Declaration{{Name: "Open", Change: review.Visible, Visible: true, File: "store/store.go", Uses: &review.Uses{Found: usersIn(users...)}}},
	}}}
}

func usersIn(files ...string) []review.User {
	var users []review.User
	for _, each := range files {
		directory, _, _ := strings.Cut(each, "/")
		use := review.Reference{Reference: coupling.Reference{File: each}}
		if last := len(users) - 1; last >= 0 && users[last].Directory == directory {
			users[last].References = append(users[last].References, use)
		} else {
			users = append(users, review.User{Neighbour: review.Neighbour{Directory: directory}, References: []review.Reference{use}})
		}
	}
	return users
}

func directories(all []review.Neighbour) string {
	var names []string
	for _, each := range all {
		names = append(names, each.Directory)
	}
	return strings.Join(names, " ")
}

// told writes in short the owners of each name with its uses, and then who is to be told.
func told(of *ownership.Told) string {
	var text strings.Builder
	for _, name := range of.Names {
		_, _ = fmt.Fprintf(&text, "%s of %v", name.Name, name.Owners)
		if !name.IsKnown {
			text.WriteString(" not known")
		}
		for _, use := range name.Uses {
			_, _ = fmt.Fprintf(&text, "; %s %v in %s", use.Answer, use.Owners, directories(use.Packages))
		}
		text.WriteString("\n")
	}
	for _, each := range of.ToTell {
		_, _ = fmt.Fprintf(&text, "tell %v of %s\n", each.Owners, directories(each.Packages))
	}
	if len(of.Unknown) > 0 {
		_, _ = fmt.Fprintf(&text, "not known %v\n", of.Unknown)
	}
	return text.String()
}

func TestTheOwnersOfEachUseAreTheSameOrOthersOrNotKnown(t *testing.T) {
	for name, test := range map[string]struct{ lines, context, users, want string }{
		"the same":                              {"* @a", "", "web/w.go", "Open of [@a]; same [@a] in web\n"},
		"one of them on both sides":             {"/store/ @all @a\n/web/ @b @ALL", "", "web/w.go", "Open of [@all @a]; same [@b @ALL] in web\n"},
		"others":                                {"/store/ @a\n/web/ @b @c", "", "web/w.go", "Open of [@a]; other [@b @c] in web\ntell [@b @c] of web\n"},
		"others, by owners and not by package":  {"/store/ @a\n/web/ @b\n/api/ @b\n/tax/ @c", "", "api/a.go tax/t.go web/w.go", "Open of [@a]; other [@b] in api web; other [@c] in tax\ntell [@b] of api web\ntell [@c] of tax\n"},
		"the same owners in another order":      {"/store/ @a\n/web/ @b @c\n/api/ @C @b", "", "api/a.go web/w.go", "Open of [@a]; other [@C @b] in api web\ntell [@C @b] of api web\n"},
		"a package with files of two owners":    {"* @a\n/web/x.go @b", "", "web/w.go web/x.go web/y.go", "Open of [@a]; other [@b] in web; same [@a] in web\ntell [@b] of web\n"},
		"no owner of the use":                   {"/store/ @a\n/web/", "", "api/a.go web/w.go", "Open of [@a]; no-owner [] in api web\n"},
		"no owner of the name":                  {"/web/ @b", "", "web/w.go", "Open of []; other [@b] in web\ntell [@b] of web\n"},
		"no owner of either":                    {"/tax/ @b", "", "web/w.go", "Open of []; no-owner [] in web\n"},
		"a line above the use that is not read": {"/store/ @a\n!/web/ @b", "", "web/w.go", "Open of [@a]; not-known [] in web\nnot known [web/w.go]\n"},
		"one that may stand for the name":       {"* @a\n/st[ox]re/ @b", "", "tax/t.go web/w.go", "Open of [] not known; not-known [@a] in tax web\nnot known [store/store.go]\n"},
		"a use in a repository of its own":      {"* @a", "", "sub/s.go", "Open of [@a]; not-known [] in sub\nnot known [sub/s.go]\n"},
		"no file at all":                        {"", "", "web/w.go", "Open of [] not known; not-known [] in web\nnot known [store/store.go web/w.go]\n"},
		"no use":                                {"* @a", "", "", ""},
		"the context over the file":             {"* @a", components, "web/w.go api/a.go", "Open of [@a]; other [ana] in web; same [@a] in api\ntell [ana] of web\n"},
		"the context alone":                     {"", components, "web/w.go api/a.go", "Open of [] not known; not-known [] in api; not-known [ana] in web\nnot known [api/a.go store/store.go]\n"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := told(ownership.Of(changed(strings.Fields(test.users)...), ownedBy(t, test.lines, test.context))); got != test.want {
				t.Errorf("it is told\n%s\nwant\n%s", got, test.want)
			}
		})
	}
}

const components = "version = 1\n[[components]]\nname = \"web\"\npackages = [\"web\"]\nowners = [\"ana\"]\n"

// GitHub asks the owners of each changed file already, and one of the owners of a file is enough.
func TestWhoOwnsAChangedFileIsNotAmongThoseToBeTold(t *testing.T) {
	const lines = "/store/ @a\n/web/ @b @c\n/tax/ @c\n/api/ @d"
	for name, more := range map[string]func(of *review.Review){
		"one that was compared":     func(of *review.Review) { of.Packages[0].Files = append(of.Packages[0].Files, "tax/t.go") },
		"one that was not compared": func(of *review.Review) { of.Unknown.NotCompared = []review.NotCompared{{Files: []string{"tax/t.sql"}}} },
		"one that does not parse":   func(of *review.Review) { of.Unknown.Broken = []review.Broken{{File: "tax/t.go"}} },
	} {
		of := changed("api/a.go", "web/w.go")
		more(of)
		if got, want := told(ownership.Of(of, ownedBy(t, lines, ""))), "Open of [@a]; other [@b @c] in web; other [@d] in api\ntell [@d] of api\n"; got != want {
			t.Errorf("with %s it is told\n%s\nwant\n%s", name, got, want)
		}
	}
}

func TestTheUsesLeftOfWhatWasRemovedCountToo(t *testing.T) {
	of := changed("web/w.go")
	of.Packages[0].Declarations[0].Uses.Left = usersIn("tax/t.go", "web/w.go")

	const want = "Open of [@a]; other [@b] in tax; same [@a] in web\ntell [@b] of tax\n"
	if got := told(ownership.Of(of, ownedBy(t, "* @a\n/tax/ @b", ""))); got != want {
		t.Errorf("it is told\n%s\nwant\n%s", got, want)
	}
}

func TestWhyNoFileTellsTheOwnersIsToldApart(t *testing.T) {
	none, large, sparse, bare := ownedBy(t, "", ""), ownedBy(t, "* @a", ""), ownedBy(t, "", ""), ownership.Sources{}
	large.CodeOwners, large.Err = &config.CodeOwners{File: "CODEOWNERS"}, errors.New("is too large")
	sparse.LeftOut = ".github/CODEOWNERS"
	overIt := ownedBy(t, "* @a", "")
	overIt.LeftOut = ".github/CODEOWNERS"
	for name, test := range map[string]struct {
		from ownership.Sources
		lack ownership.Lack
		file string
	}{
		"a file":                          {ownedBy(t, "* @a", ""), "", "CODEOWNERS"},
		"no file":                         {none, ownership.NoFile, ""},
		"one that cannot be read":         {large, ownership.NotRead, "CODEOWNERS"},
		"one that is not in the checkout": {sparse, ownership.NotCheckedOut, ".github/CODEOWNERS"},
		"one that is not, and would go before one": {overIt, ownership.NotCheckedOut, ".github/CODEOWNERS"},
		"no repository": {bare, ownership.NoRepository, ""},
	} {
		got := ownership.Of(changed("web/w.go"), test.from)
		if got.Lack != test.lack || got.File != test.file || (got.Names[0].IsKnown) != (test.lack == "") {
			t.Errorf("%s is told as %q of %q, with the owners %+v, want %q of %q", name, got.Lack, got.File, got.Names[0], test.lack, test.file)
		}
	}
}

func TestADecisionHasTheUsesThatCrossAtEitherEndOfItsPackages(t *testing.T) {
	of := ownership.Of(changed("api/a.go", "tax/t.go", "web/w.go"), ownedBy(t, "/store/ @a\n/web/ @b\n/tax/ @b\n!/api/", ""))
	for directory, want := range map[string]string{
		"store": "[{Open store [@a] [{[@b] [{ tax} { web}]}]}] [api/a.go]", "web": "[{Open store [@a] [{[@b] [{ web}]}]}] []", "api": "[] [api/a.go]", "other": "[] []",
	} {
		crossed, unknown := of.Crossed(func(is string) bool { return is == directory })
		if got := fmt.Sprint(crossed, unknown); got != want {
			t.Errorf("a decision about %s has %s, want %s", directory, got, want)
		}
	}
}
