package output

import (
	"errors"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// owned is a review in which two names of a package are used by files of others.
func owned() Review {
	b, c, all := []string{"@acme/web"}, []string{"@c", "c@example.com"}, []string{"@all"}
	return Review{
		Review: &review.Review{Name: "shop", Revision: "v1", Commit: commitOfReview, Packages: []review.Package{{
			Directory: "store", Name: "store", Files: []string{"store/store.go"}, Declarations: []review.Declaration{
				{Name: "Open", Kind: "function", Change: review.Visible, Visible: true, File: "store/store.go", Line: 3, Uses: &review.Uses{}},
				{Name: "Shut", Kind: "function", Change: review.Visible, Visible: true, File: "store/store.go", Line: 9, Uses: &review.Uses{}},
			},
		}}},
		Owners: &ownership.Told{
			File: ".github/CODEOWNERS", NotRead: []config.NotReadLine{{Line: 7, Pattern: "!docs/", Why: config.Negation}, {Line: 9, Pattern: "[a-z].go\x1b", Why: config.CharacterRange}},
			Names: []ownership.Name{
				{Name: "Open", File: "store/store.go", Owners: all, IsKnown: true, Uses: []ownership.Use{
					{Answer: ownership.Other, Owners: b, Packages: []review.Neighbour{inShop("api"), inShop("web")}, Files: []string{"api/a.go", "web/w.go"}},
					{Answer: ownership.Other, Owners: c, Packages: []review.Neighbour{inShop("tax")}, Files: []string{"tax/t.go"}},
					{Answer: ownership.NotKnown, Packages: []review.Neighbour{inShop("docs")}, Files: []string{"docs/d.go"}},
					{Answer: ownership.NoOwner, Packages: []review.Neighbour{inShop("tools")}, Files: []string{"tools/t.go"}},
					{Answer: ownership.Same, Owners: all, Packages: []review.Neighbour{inShop("cmd")}, Files: []string{"cmd/c.go"}},
				}},
				{Name: "Shut", File: "store/store.go", Owners: all, IsKnown: true, Uses: []ownership.Use{{Answer: ownership.Same, Owners: all, Packages: []review.Neighbour{inShop("cmd")}, Files: []string{"cmd/c.go"}}}},
			},
			ToTell:  []review.Owned{{Owners: b, Packages: []review.Neighbour{inShop("api"), inShop("web")}}, {Owners: c, Packages: []review.Neighbour{inShop("tax")}}},
			Unknown: []string{"docs/d.go"},
		},
	}
}

func TestAReviewTellsOnceWhoIsToBeToldAndUnderEachNameWhereItCrosses(t *testing.T) {
	expect(t, owned(), `
Declared Owners:
By .github/CODEOWNERS. That a use is in a file of other owners is no issue, and is no coupling by itself.
  Who owns code that uses a changed name, and no changed file:
    - @acme/web: ./api, ./web
    - @c, c@example.com: ./tax

Found in the Code:
`)
	expect(t, owned(), `
    - Open (function) - store/store.go:3
      No use was found.
      It is of @all, and files of others use it: @acme/web in 2 packages, @c, c@example.com in ./tax. Who owns those of ./docs is not known.
    - Shut (function) - store/store.go:9
      No use was found.
`)
	expect(t, owned(), `
  Lines of .github/CODEOWNERS in a form that is not read, so who owns the files that one may stand for is not known:
    - line 7: !docs/ (a negation, which GitHub does not read either)
    - line 9: [a-z].go\x1b (a range of characters, which GitHub does not read either)
`)
	expect(t, owned(), limitOfOwners)
}

func TestTheFileOfTheOwnersIsToldWithWhatTheChangeDidToIt(t *testing.T) {
	const crosses = "Who owns code that uses a changed name"
	for want, set := range map[string]func(of *ownership.Told){
		"itself.\nThis change has .github/CODEOWNERS too: the owners are those of now.\n":                                                                        func(of *ownership.Told) { of.HasChanged = true },
		"That a use is in a file of other owners is no issue, and is no coupling by itself.\nThis change removed CODEOWNERS, which declared owners before it.\n": func(of *ownership.Told) { of.Removed = "CODEOWNERS" },
		"By mine.toml, and by .github/CODEOWNERS where that one says nothing.":                                                                                   func(of *ownership.Told) { of.ContextFile = "mine.toml" },
		"itself.\nThis change has mine.toml and .github/CODEOWNERS too: the owners are those of now.\n": func(of *ownership.Told) {
			of.ContextFile, of.ContextHasChanged, of.HasChanged = "mine.toml", true, true
		},
		"itself.\nThis change has mine.toml too: the owners are those of now.\n": func(of *ownership.Told) { of.ContextFile, of.ContextHasChanged = "mine.toml", true },
		"By mine.toml. That": func(of *ownership.Told) { of.ContextFile, of.File, of.Lack = "mine.toml", "", ownership.NoFile },
		"\n  Who owns the files of which mine.toml says nothing is not known: none of .github/":    func(of *ownership.Told) { of.ContextFile, of.File, of.Lack = "mine.toml", "", ownership.NoFile },
		"\nEvery use that was found of a changed name is in a file of its owners, or of nobody.\n": func(of *ownership.Told) { of.ToTell, of.Unknown, of.Names = nil, nil, of.Names[1:] },
		"\nWho owns code that uses a changed name owns a changed file too.\n":                      func(of *ownership.Told) { of.ToTell = nil },
	} {
		of := owned()
		set(of.Owners)
		expect(t, of, want)
	}

	quiet := owned() // nothing that changed is used
	quiet.Owners.Names, quiet.Owners.ToTell, quiet.Owners.Unknown = nil, nil, nil
	if got := written(t, quiet); strings.Contains(got, "Declared Owners") || strings.Contains(got, crosses) || strings.Contains(got, "that is not read, so") {
		t.Errorf("the review is\n%s\nwant no word of the owners", got)
	}
	quiet.Owners.HasChanged = true
	expect(t, quiet, "\nThis change has .github/CODEOWNERS too: ")
	quiet.Owners.HasChanged, quiet.Owners.ContextFile, quiet.Owners.ContextHasChanged = false, "mine.toml", true
	expect(t, quiet, "\nThis change has mine.toml too: ")
}

func TestAProjectWithNoFileOfOwnersIsToldSoOnce(t *testing.T) {
	of := owned()
	of.Owners = &ownership.Told{Lack: ownership.NoFile, Names: []ownership.Name{{Name: "Open", File: "store/store.go", Uses: []ownership.Use{{Answer: ownership.NotKnown, Packages: []review.Neighbour{inShop("web")}}}}}}

	const want = "Who owns the files is not known: none of .github/CODEOWNERS, CODEOWNERS and docs/CODEOWNERS is at the root of the repository."
	got := written(t, of)
	if strings.Count(got, want) != 1 || strings.Contains(got, "Declared Owners") || strings.Contains(got, "It is of") || strings.Contains(got, limitOfOwners) {
		t.Errorf("the review is\n%s\nwant once %q, and no other word of the owners", got, want)
	}

	of.Owners.Removed, of.Owners.Names = "CODEOWNERS", nil // which nothing else would tell
	expect(t, of, want+" This change removed CODEOWNERS, which declared owners before it.\n")

	of.Owners.Removed, of.Owners.HasChanged = "", true
	of.Owners.Lack, of.Owners.File, of.Owners.Err = ownership.NotRead, "CODEOWNERS", errors.New("cannot be read: it is a pipe")
	expect(t, of, "Who owns the files is not known: CODEOWNERS cannot be read: it is a pipe.")
}

func TestANameWithManyOwnersOfItsUsesStaysInOneLine(t *testing.T) {
	of := owned()
	name := &of.Owners.Names[0]
	name.Uses, of.Owners.ToTell = nil, nil
	for _, each := range []string{"@a", "@b", "@c", "@d", "@e", "@f", "@g"} {
		name.Uses = append(name.Uses, ownership.Use{Answer: ownership.Other, Owners: []string{each}, Packages: []review.Neighbour{inShop("web")}, Files: []string{"web/w.go"}})
		of.Owners.ToTell = append(of.Owners.ToTell, review.Owned{Owners: []string{each}, Packages: []review.Neighbour{inShop("web")}})
	}
	name.Owners = nil

	expect(t, of, "      It is of nobody, and files of others use it: @a in ./web, @b in ./web, @c in ./web, @d in ./web, @e in ./web and 2 more — see --all.\n")
	expect(t, of, "    - @e: ./web\n    and 2 more — see --all\n")
	of.All = true
	expect(t, of, "@f in ./web, @g in ./web.\n")
}

func TestTheDocumentsHaveTheOwnersOfBothSidesWithTheAnswer(t *testing.T) {
	of := owned()
	of.Owners.HasChanged = true
	got := onOneLine(t, written(t, ReviewJSON{Review: of}))
	for _, want := range []string{
		`"owners":{"file":".github/CODEOWNERS","file_has_changed":true,"note":"` + noteOfOwners + `","to_tell":[{"owners":["@acme/web"],"packages":[{"import_path":"example.com/shop/api","directory":"api"},`,
		`"files_not_known":["docs/d.go"],"lines_not_read":[{"line":7,"pattern":"!docs/","why":"negation"},`,
		`"owners":{"owners":["@all"],"are_known":true,"uses":[{"answer":"other","owners":["@acme/web"],"packages":[`,
		`"files":["api/a.go","web/w.go"]}`, `{"answer":"not-known","owners":[],"packages":[{"import_path":"example.com/shop/docs","directory":"docs"}],"files":["docs/d.go"]}`,
		`{"answer":"no-owner","owners":[]`, `{"answer":"same","owners":["@all"]`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
	of.Owners.ContextFile, of.Owners.ContextHasChanged = "mine.toml", true
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"context_file":"mine.toml","context_file_has_changed":true`) {
		t.Errorf("the document is\n%s\nwant the change of the context file", got)
	}
	agent := onOneLine(t, written(t, Agent{Review: of}))
	for _, want := range []string{
		`"to_tell":{"cut":0,"entries":[{"owners":{"cut":0,"entries":["@acme/web"]},"packages":{"cut":0,"entries":["api","web"]}}`, `"pattern":"!docs/","why":"negation"`,
		`{"answer":"other","owners":{"cut":0,"entries":["@acme/web"]},"packages":{"cut":0,"entries":["api","web"]}}`, howToReadOwners,
	} {
		if !strings.Contains(agent, want) {
			t.Errorf("the document of an agent is\n%s\nwant in it\n%s", agent, want)
		}
	}

	of.Owners = &ownership.Told{Lack: ownership.NoFile}
	for _, print := range []string{written(t, ReviewJSON{Review: of}), written(t, Agent{Review: of})} {
		if got := onOneLine(t, print); !strings.Contains(got, `"owners":{"file":"","file_has_changed":false,"not_known_because":"no-file","note":"Who owns the files is not known: none of`) || strings.Contains(got, `"are_known"`) {
			t.Errorf("with no file the document is\n%s\nwant why nothing is known, once", got)
		}
	}
}

func TestADecisionComesBackWithTheOwnersThatAChangedNameCrossesTo(t *testing.T) {
	of, on := owned(), []config.Trigger{config.CrossTeam}
	names := []string{"web/w.go"}
	of.Decided = &review.Decided{File: ".coupling-context.toml", Told: []review.Decision{
		{Decision: config.Decision{ID: "one-store", Reason: "One", ReviewOn: on}, Answer: review.ToReview, Fired: []review.Fired{{Trigger: config.CrossTeam, Crossed: []review.Crossed{
			{Name: "Open", Directory: "store", Owners: []string{"@all"}, Others: []review.Owned{{Owners: []string{"@acme/web"}, Packages: []review.Neighbour{inShop("api"), inShop("web")}}, {Owners: []string{"@c", "@d"}, Packages: []review.Neighbour{inShop("tax")}}}},
			{Name: "Shut", Directory: ".", Others: []review.Owned{{Owners: []string{"@c"}, Packages: []review.Neighbour{inShop("tax")}}}},
		}}}},
		{Decision: config.Decision{ID: "two", Reason: "Two", ReviewOn: on}, Answer: review.NotKnown, Missing: []review.Missing{
			{Triggers: on, Why: review.OwnersNotKnown, Names: names}, {Triggers: on, Why: review.OwnersNotKnown, Names: []string{"a.go", "b.go"}}, {Triggers: on, Why: review.UsesNotWhole},
			{Triggers: on, Why: review.UsersNotRead, Names: names}, {Triggers: on, Why: review.UsersNotRead, Names: []string{"a.go", "b.go"}},
		}},
	}}
	expect(t, of, `
    - cross-team: Open of ./store, of @all, is used by files of @acme/web in ./api, ./web; of @c, @d in ./tax
    - cross-team: Shut of ., of nobody, is used by files of @c in ./tax
`)
	expect(t, of, `
    - cross-team: who owns web/w.go, which has or uses a changed name, is not known
    - cross-team: who owns a.go, b.go, which have or use a changed name, is not known
    - cross-team: as told above for every decision
    - cross-team: web/w.go imports a package with a changed name and was not read for its uses, so whether files of other owners use it is not known
    - cross-team: a.go, b.go import a package with a changed name and were not read for their uses, so whether files of other owners use it is not known
`)
	for document, want := range map[string]string{
		written(t, ReviewJSON{Review: of}): `"came_back_by":[{"trigger":"cross-team","packages":[],"issues":[],"names":[{"name":"Open","directory":"store","owners":["@all"],"used_by":[{"owners":["@acme/web"],"packages":[{"import_path":"example.com/shop/api"`,
		written(t, Agent{Review: of}):      `"names":{"cut":0,"entries":[{"name":"Open","directory":"store","owners":{"cut":0,"entries":["@all"]},"used_by":{"cut":0,"entries":[{"owners":{"cut":0,"entries":["@acme/web"]},"packages":{"cut":0,"entries":["api","web"]}}`,
	} {
		if got := onOneLine(t, document); !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
}
