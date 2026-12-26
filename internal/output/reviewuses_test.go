package output

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// usersOfShop are two packages with these uses of a name, and one of its parts.
func usersOfShop(name string) []review.User {
	at := func(file string, line int, kind coupling.Kind, name, in string) review.Reference {
		return review.Reference{Reference: coupling.Reference{Kind: kind, File: file, Line: line, Name: name, In: in}}
	}
	return []review.User{
		{Neighbour: review.Neighbour{ImportPath: "example.com/shop", Directory: "."}, References: []review.Reference{at("a.go", 9, coupling.Call, name, "Run")}},
		{Neighbour: review.Neighbour{ImportPath: "example.com/shop/web", Directory: "web"}, References: []review.Reference{
			at("web/a.go", 7, coupling.VariableWrite, name, "Serve"), at("web/b.go", 3, coupling.FieldRead, name+".Name", "Get"),
		}},
	}
}

// reviewWith has one package, of which these declarations are not as they were.
func reviewWith(pkg review.Package, declarations ...review.Declaration) Review {
	pkg.Directory, pkg.Files, pkg.Declarations = "store", []string{"store/a.go"}, declarations
	return Review{Review: &review.Review{Name: "shop", Revision: "v1", Commit: commitOfReview, Packages: []review.Package{pkg}}}
}

func changedWith(change review.Change, name string, kind coupling.DeclarationKind, uses review.Uses) review.Declaration {
	return review.Declaration{Name: name, Kind: kind, Change: change, Visible: true, File: "store/a.go", Line: 5, Uses: &uses}
}

func TestEachDeclarationHasItsUsesBelowItOrASentence(t *testing.T) {
	const web = `        .
          🟢 Run (Call, Contract) - a.go:9
        ./web
          🟠 Serve (VariableWrite, Functional) - web/a.go:7
          🟡 Get (FieldRead, Model) - web/b.go:3, of Shop.Name
`
	one := usersOfShop("Shop")[:1]
	for name, test := range map[string]struct {
		change   review.Change
		declared string
		kind     coupling.DeclarationKind
		uses     review.Uses
		want     string
	}{
		"used":          {review.Visible, "Shop", coupling.TypeDeclaration, review.Uses{Found: usersOfShop("Shop")}, "      Used by 2 packages, 3 times:\n" + web},
		"used once":     {review.Inside, "Shop", coupling.VariableDeclaration, review.Uses{Found: one}, "      Used by 1 package, 1 time:\n        .\n"},
		"not used":      {review.Visible, "Shop", coupling.FunctionDeclaration, review.Uses{}, "      No use was found.\n  No other"},
		"used in parts": {review.Visible, "Shop", coupling.TypeDeclaration, review.Uses{OfParts: 2}, ":5\n      2 uses are of parts of it that changed too, and are told there.\n  No other"},
		"used in both":  {review.Visible, "Shop", coupling.TypeDeclaration, review.Uses{Found: one, OfParts: 1}, "a.go:9\n      1 use is of a part of it that changed too, and is told there.\n"},
		"not left":      {review.Removed, "Shop", coupling.TypeDeclaration, review.Uses{Found: one}, "      Used at v1 by 1 package, 1 time:\n        .\n          🟢 Run (Call, Contract) - a.go:9\n      No use in the working tree was found to be left without it.\n"},
		"left":          {review.Removed, "Shop", coupling.TypeDeclaration, review.Uses{Found: one, Left: usersOfShop("Shop")}, "      Still used in the working tree, where nothing declares it any more, by 2 packages, 3 times:\n" + web},
		"left of what it had": {review.Visible, "Shop.Base", coupling.FieldDeclaration, review.Uses{Left: usersOfShop("Shop.Name")[1:]},
			"store/a.go:5\n      Names that came with it, and that nothing declares any more, are still used in the working tree by 1 package, 2 times:\n        ./web\n"},
		"used, if it is seen": {review.Unsure, "Shop", coupling.VariableDeclaration, review.Uses{Found: one},
			"  Changed, or what it rests on did, and whether other packages can see it is not known, as its type, its value or a length in it was not found on both sides:\n" +
				"    - Shop (variable) - store/a.go:5\n      Used by 1 package, 1 time:\n"},
		"never used":      {review.Removed, "Shop", coupling.TypeDeclaration, review.Uses{}, "store/a.go:5 at v1\n      No use was found at v1.\n  No other"},
		"with no name":    {review.Visible, "shop", coupling.TypeDeclaration, review.Uses{}, "      No other package can write this name, and no use of its methods and fields was found.\n"},
		"a part of it is": {review.Visible, "shop", coupling.TypeDeclaration, review.Uses{Found: one}, "      Used by 1 package, 1 time:\n        .\n          🟢 Run (Call, Contract) - a.go:9, of Shop\n"},
		"by a linkname":   {review.Visible, "shop", coupling.FunctionDeclaration, review.Uses{}, "      No use was found.\n"},
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, reviewWith(review.Package{}, changedWith(test.change, test.declared, test.kind, test.uses)), test.want)
		})
	}
}

func TestAStructWhoseLiteralsWithNoKeysChangedSaysItAndWhichUsesTheyAre(t *testing.T) {
	uses := review.Uses{Found: usersOfShop("Shop")[1:]}
	uses.Found[0].References[1].Unkeyed = true
	declared := changedWith(review.Visible, "Shop", coupling.TypeDeclaration, uses)
	declared.Unkeyed = true
	of := reviewWith(review.Package{}, declared)

	expect(t, of, `    - Shop (type) - store/a.go:5
      A literal with no keys depends on the number, the order and the types of its fields, and one of these is not as it was.
      Used by 1 package, 2 times:
        ./web
          🟠 Serve (VariableWrite, Functional) - web/a.go:7
          🟡 Get (FieldRead, Model) - web/b.go:3, of Shop.Name, in a literal with no keys
`)
	got := onOneLine(t, written(t, ReviewJSON{Review: of}))
	for _, want := range []string{
		`"line":5,"changes_literals_with_no_keys":true,"uses":`, `"in":"Get","is_in_literal_with_no_keys":true}`, `"in":"Serve"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
}

func TestATypeThatIsNoLongerAStructSaysThatItsLiteralsWithNoKeysAreNotJudged(t *testing.T) {
	declared := changedWith(review.Visible, "Shop", coupling.TypeDeclaration, review.Uses{Found: usersOfShop("Shop")[:1]})
	declared.Unkeyed, declared.NoStruct = true, true
	of := reviewWith(review.Package{}, declared)

	expect(t, of, "a.go:5\n      A literal with no keys was found, and the type is no longer written as a struct with fields for it to give: "+
		"whether it still compiles, and still means the same, is not told.\n      Used by ")
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"changes_literals_with_no_keys":true,"is_no_struct_now":true,"uses":`) {
		t.Errorf("the document is\n%s\nwant that the type is no struct now", got)
	}
}

func TestARemovedFieldSaysWhereTheLiteralsWithNoKeysOfItsStructAreTold(t *testing.T) {
	uses := review.Uses{Found: usersOfShop("Shop.Name")[:1], LiteralsUnder: "Shop"}
	of := reviewWith(review.Package{}, changedWith(review.Removed, "Shop.Name", coupling.FieldDeclaration, uses))

	expect(t, of, "a.go:9\n      No use that writes this name was found to be left in the working tree. "+
		"The literals of Shop with no keys, which write none, are told under Shop.\n")
	const want = `"told_under_parts":0,"left_without_declaration":[],"literals_with_no_keys_told_under":"Shop"}`
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, want) {
		t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
	}
}

func TestAStructOfWhichNoLiteralWithNoKeysWasFoundIsNamedInWhatIsNotKnown(t *testing.T) {
	of := reviewWith(review.Package{})
	of.Unknown.Structs = []review.Named{{Directory: "store", Name: "Shop"}, {Directory: ".", Name: "Size"}}

	expect(t, of, "whether there is one elsewhere is not known:\n    - Shop - ./store\n    - Size - .\n")
	const want = `"structs_with_no_literal_found":[{"directory":"store","name":"Shop"},{"directory":".","name":"Size"}]`
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, want) {
		t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
	}
}

func TestWhatChangedInsideTellsTheNamesOfItsPackageThatReachIt(t *testing.T) {
	const reached = "Reached inside the package by names that are declared as they were and may behave otherwise: "
	seen := changedWith(review.Inside, "Shop", coupling.TypeDeclaration, review.Uses{})
	seen.ReachedBy = []string{"Run"}
	shut := review.Declaration{Name: "shut", Kind: coupling.FunctionDeclaration, Change: review.Inside, File: "store/a.go", Line: 8, ReachedBy: []string{"Close", "Open"}}
	lock := review.Declaration{Name: "lock", Kind: coupling.FunctionDeclaration, Change: review.Inside, File: "store/a.go", Line: 9, ReachedBy: []string{"A", "B", "C", "Open", "Z"}}
	gone := review.Declaration{Name: "gone", Kind: coupling.FunctionDeclaration, Change: review.Removed, File: "store/a.go", Line: 9}
	of := reviewWith(review.Package{}, seen, shut, lock, gone)
	of.IsFollowed = true

	expect(t, of, "\n      No use was found.\n      "+reached+"Run\n  Not visible to other packages: 1 removed, 2 changed — see --all\n    "+reached+"A, B, C, Close, Open and 1 more — see --all\n"+
		"  No other package that was read depends on it.\n  What the changes that are not visible reach inside the package was followed by their names alone.\n")
	want := `"file":"store/a.go","line":8,"reached_by":["Close","Open"]}`
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, want) {
		t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
	}
	of.All = true
	expect(t, of, "\n    - shut (function), changed - store/a.go:8\n      "+reached+"Close, Open\n    - lock (function), changed - store/a.go:9\n      "+reached+"A, B, C, Open, Z\n")
	for _, others := range [][]review.Declaration{nil, {seen}} { // what was followed is in another package, or is what others see
		of = reviewWith(review.Package{}, append(others, gone)...)
		of.IsFollowed = true
		expect(t, of, "What the changes that are not visible reach inside the package was not followed.\n")
	}
}

func TestAPackageSaysWhoDependsOnItAndHowFarWhatWasNotFollowedMayReach(t *testing.T) {
	neighbours := func(directories ...string) (all []review.Neighbour) {
		for _, each := range directories {
			all = append(all, review.Neighbour{ImportPath: "example.com/shop/" + each, Directory: each})
		}
		return all
	}
	used := changedWith(review.Visible, "Shop", coupling.TypeDeclaration, review.Uses{Found: usersOfShop("Shop")[:1]})
	hidden := review.Declaration{Name: "shut", Kind: coupling.FunctionDeclaration, Change: review.Inside, File: "store/a.go", Line: 8}
	added := review.Declaration{Name: "New", Kind: coupling.FunctionDeclaration, Change: review.Added, File: "store/a.go", Line: 8}
	const notFollowed = "  What the changes that are not visible reach inside the package was not followed."
	for name, test := range map[string]struct {
		pkg          review.Package
		declarations []review.Declaration
		all          bool
		want         string
	}{
		"none":          {review.Package{}, []review.Declaration{used}, false, "\n  No other package that was read depends on it.\n\nNot Known"},
		"only directly": {review.Package{Dependents: neighbours("a", "b")}, []review.Declaration{used}, false, "\n  Packages that depend on it: 2 directly, and none through others.\n\nNot Known"},
		"through others": {review.Package{Dependents: neighbours("a"), Further: neighbours("b", "c")}, []review.Declaration{used}, false,
			"\n  Packages that depend on it: 1 directly, and 2 more through others — see --all\n\nNot Known"},
		"all of them": {review.Package{Dependents: neighbours("a"), Further: neighbours("b", "c")}, []review.Declaration{used}, true,
			"\n  Packages that depend on it: 1 directly, and 2 more through others:\n    - ./b\n    - ./c\n\nNot Known"},
		"at the revision": {review.Package{Is: review.Removed, Dependents: neighbours("a")}, []review.Declaration{used}, false,
			"\n  Packages that depend on it at v1: 1 directly, and none through others.\n\nNot Known"},
		"with what is not visible": {review.Package{Dependents: neighbours("a", "b")}, []review.Declaration{hidden}, false,
			"\n  Packages that depend on it: 2 directly, and none through others.\n" + notFollowed +
				" Outside it, what they reach directly is at most the 2 packages that depend on it directly.\n\nNot Known"},
		"with one that depends on it": {review.Package{Dependents: neighbours("a")}, []review.Declaration{hidden}, false,
			notFollowed + " Outside it, what they reach directly is at most the 1 package that depends on it directly.\n\nNot Known"},
		"with what is not visible and no user": {review.Package{}, []review.Declaration{hidden}, false, "depends on it.\n" + notFollowed + "\n\nNot Known"},
		"a command":                            {review.Package{Command: true}, []review.Declaration{hidden}, false, "1 changed — see --all\n\nNot Known"},
		"with one that is new":                 {review.Package{}, []review.Declaration{used, added}, false, "depends on it.\n\nNot Known"},
		"only what is new":                     {review.Package{}, []review.Declaration{added}, false, "1 added — see --all\n\nNot Known:\n  The declarations"},
	} {
		t.Run(name, func(t *testing.T) {
			of := reviewWith(test.pkg, test.declarations...)
			of.All = test.all
			expect(t, of, test.want)
		})
	}
}

func TestWhereNoUseWasFoundThePackageSaysWhoElseCouldHaveOne(t *testing.T) {
	for _, test := range []struct {
		audience       review.Audience
		others, behind int
		want           string
	}{
		{review.WithinInternal, 0, 0, "the package is below a directory internal, so the users found in what was read are all that the language allows."},
		{review.RestOfModule, 0, 0, "the package is below a directory internal, and can have users in the rest of the module, which was not read."},
		{review.Anyone, 1, 0, "the package can have users outside the project, which are not known; 1 file for another platform was not read, and can have a use too."},
		{review.Anyone, 0, 1, "the package can have users outside the project, which are not known; 1 file behind a build tag was not read, and can have a use too."},
		{review.Anyone, 1, 2, "the package can have users outside the project, which are not known; 1 file for another platform and 2 files behind a build tag were not read, and can have a use too."},
		{review.Anyone, 1, 1, "the package can have users outside the project, which are not known; 1 file for another platform and 1 file behind a build tag were not read, and can have a use too."},
		{review.Anyone, 2, 0, "the package can have users outside the project, which are not known; 2 files for another platform were not read, and can have a use too."},
	} {
		of := reviewWith(review.Package{Audience: test.audience}, changedWith(review.Visible, "Shop", coupling.TypeDeclaration, review.Uses{}))
		of.Unknown.OtherPlatform, of.Unknown.BehindTags = test.others, test.behind
		expect(t, of, "\n  Where no use was found: "+test.want+"\n\nNot Known")
	}
	of := reviewWith(review.Package{}, changedWith(review.Visible, "Shop", coupling.TypeDeclaration, review.Uses{Found: usersOfShop("Shop")}),
		changedWith(review.Visible, "Tax", coupling.TypeDeclaration, review.Uses{OfParts: 1}))
	if got := written(t, of); strings.Contains(got, "Where no use was found") {
		t.Errorf("the review is\n%s\nwant nothing about a use that was not found", got)
	}
}

func TestTheNotesOfTheRevisionAreApartFromThoseOfNow(t *testing.T) {
	of := reviewWith(review.Package{})
	of.Unknown.Manifest.Notes = []manifest.Note{{Name: "now", Text: "One of now."}}
	of.Unknown.AtRevision = []manifest.Note{{Name: "then", Text: "One of then."}}

	expect(t, of, "\nRun-specific notes:\n  - One of now.\nNotes of v1:\n  - One of then.\nℹ")
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"notes_of_revision":[{"area":"then","description":"One of then."}]}`) {
		t.Errorf("the document is\n%s\nwant the note of the revision in it", got)
	}
}

func TestTheDocumentHasTheUsesOfEachDeclarationAndWhoDependsOnThePackage(t *testing.T) {
	uses := review.Uses{Found: usersOfShop("Shop")[1:], Left: usersOfShop("Shop")[:1], OfParts: 2}
	of := reviewWith(review.Package{
		Audience: review.Anyone, Dependents: []review.Neighbour{{ImportPath: "example.com/shop/web", Directory: "web"}},
		Further: []review.Neighbour{{ImportPath: "example.com/shop", Directory: "."}},
	}, changedWith(review.Removed, "Shop", coupling.VariableDeclaration, uses))
	of.Unknown.OtherPlatform, of.Unknown.BehindTags = 3, 4

	got := onOneLine(t, written(t, ReviewJSON{Review: of}))

	for _, want := range []string{
		`{"uses":{"at_revision":true,"found":[{"package":{"import_path":"example.com/shop/web","directory":"web"},"references":[
			{"file_path":"web/a.go","line":7,"kind":"VariableWrite","name":"Shop","inferred_strength":"Functional","in":"Serve"},
			{"file_path":"web/b.go","line":3,"kind":"FieldRead","name":"Shop.Name","inferred_strength":"Model","in":"Get"}]}],
			"told_under_parts":2,
			"left_without_declaration":[{"package":{"import_path":"example.com/shop","directory":"."},"references":[
			{"file_path":"a.go","line":9,"kind":"Call","name":"Shop","inferred_strength":"Contract","in":"Run"}]}]}}`,
		`{"dependents":{"direct":[{"import_path":"example.com/shop/web","directory":"web"}],"through_others":[{"import_path":"example.com/shop","directory":"."}]},
			"has_reach_not_followed":false,"audience":"anyone"}`,
		`{"files_for_other_platforms":3,"files_behind_build_tags":4}`,
	} {
		if want = strings.TrimSuffix(strings.TrimPrefix(onOneLine(t, want), "{"), "}"); !strings.Contains(got, want) {
			t.Errorf("the document is\n%s\nwant in it\n%s", got, want)
		}
	}
}

func TestTheNameOfAUseIsQuotedWhenItIsNotReadAsItIs(t *testing.T) {
	uses := review.Uses{Found: []review.User{{Neighbour: review.Neighbour{Directory: "web"}, References: []review.Reference{
		{Reference: coupling.Reference{Kind: coupling.Linkname, File: "web/a.go", Line: 7, Name: "Shop.\x1b7", In: "serve\x1b7"}},
	}}}}
	expect(t, reviewWith(review.Package{}, changedWith(review.Visible, "Shop", coupling.TypeDeclaration, uses)),
		"          🔴 \"serve\\x1b7\" (Linkname, Intrusive) - web/a.go:7, of \"Shop.\\x1b7\"\n")
}
