package analysis_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// usesIn tells each declaration with uses in a line, and each package with who depends on it and who else may.
func usesIn(of *review.Review) string {
	var text strings.Builder
	list := func(title string, users []review.User) {
		for _, user := range users {
			_, _ = fmt.Fprintf(&text, "; %s %s:", title, user.Directory)
			for _, each := range user.References {
				_, _ = fmt.Fprintf(&text, " %s %s %s:%d", each.Kind, each.Name, each.File, each.Line)
			}
		}
	}
	names := func(neighbours []review.Neighbour) string {
		var all []string
		for _, each := range neighbours {
			all = append(all, each.Directory)
		}
		return strings.Join(all, ",")
	}
	for _, pkg := range of.Packages {
		_, _ = fmt.Fprintf(&text, "%s [%s] [%s] %s\n", pkg.Directory, names(pkg.Dependents), names(pkg.Further), pkg.Audience)
		for _, each := range pkg.Declarations {
			if each.Uses == nil {
				continue
			}
			text.WriteString("  " + each.Name)
			list("by", each.Uses.Found)
			list("left in", each.Uses.Left)
			if each.Uses.OfParts > 0 {
				_, _ = fmt.Fprintf(&text, "; %d of parts", each.Uses.OfParts)
			}
			text.WriteString("\n")
		}
	}
	return text.String()
}

// usesAfter gives the uses that a review has when these files, at a revision, are changed to those. An empty one is removed.
func usesAfter(t *testing.T, before, after map[string]string) (*review.Review, string) {
	t.Helper()
	repository := repositoryOf(t, before)
	for name, content := range after {
		if content == "" {
			git(t, repository, "rm", "--quiet", name)
			continue
		}
		write(t, filepath.Join(repository, filepath.FromSlash(name)), content)
	}
	of := reviewOf(t, repository, "HEAD")
	return of, usesIn(of)
}

const (
	goModOfShop = "module example.com/shop\n"
	webOfShop   = "package web\n\nimport \"example.com/shop/store\"\n\n"
)

func TestTheUsesOfWhatChangedAreThoseOfNowAndOfWhatWasRemovedThoseOfTheRevision(t *testing.T) {
	t.Parallel()
	_, got := usesAfter(t, map[string]string{
		"go.mod":         goModOfShop,
		"store/store.go": "package store\n\ntype Store struct{ Name, Gone string }\n\nfunc New() *Store { return nil }\n\nfunc (*Store) Open(a int) {}\n\nfunc (*Store) Close() {}\n\nfunc Unused() {}\n\nfunc same() {}\n",
		"web/web.go":     webOfShop + "func Serve(s *store.Store) {\n\ts.Open(1)\n\ts.Close()\n\t_ = s.Gone\n}\n",
		"api/api.go":     "package api\n\nimport (\n\t\"example.com/shop/store\"\n\t\"example.com/shop/web\"\n)\n\nfunc Run() {\n\tweb.Serve(store.New())\n\tstore.New().Close()\n}\n",
		"main.go":        "package main\n\nimport \"example.com/shop/web\"\n\nfunc main() { web.Serve(nil) }\n",
		"cmd/api/a.go":   "package main\n\nimport \"example.com/shop/api\"\n\nfunc main() { api.Run() }\n",
	}, map[string]string{
		"store/store.go": "package store\n\ntype Store struct{ Name string }\n\nfunc New() *Store { return &Store{} }\n\nfunc (*Store) Open(a string) {}\n\nfunc Added() {}\n\nfunc same() { _ = 1 }\n",
		"other/other.go": "package other\n\ntype Store struct{}\n",
		"api/more.go":    "package api\n\nimport \"example.com/shop/other\"\n\nvar more = other.Unused(other.Store{}.Close())\n",
		"web/web.go":     webOfShop + "// Serve serves.\nfunc Serve(s *store.Store) {\n\ts.Open(\"\")\n\t_ = s.Gone\n}\n",
	})

	const want = `api [] [] anyone
other [] [] anyone
store [api,web] [.,cmd/api] anyone
  Store.Close; by api: Call Store.Close api/api.go:10; by web: Call Store.Close web/web.go:7; left in api: Call Store.Close api/api.go:10
  Store.Gone; by web: FieldRead Store.Gone web/web.go:8; left in web: FieldRead Store.Gone web/web.go:8
  Unused
  Store.Open; by web: Call Store.Open web/web.go:7
  New; by api: Call New api/api.go:9 Call New api/api.go:10
web [.,api] [cmd/api] anyone
  Serve; by .: Call Serve main.go:5; by api: Call Serve api/api.go:9
`
	if got != want {
		t.Errorf("the uses are\n%s\nwant\n%s", got, want)
	}
}

func TestTheUsesOfANameHaveThoseOfItsPartsButForThePartsThatChangedToo(t *testing.T) {
	t.Parallel()
	_, got := usesAfter(t, map[string]string{
		"go.mod":         goModOfShop,
		"store/store.go": "package store\n\nvar Head struct{ Meta struct{ A, B int } }\n\ntype Item struct {\n\tID int\n\tName string\n\topen bool\n}\n\ntype Gone struct{ A int }\n",
		"web/web.go":     webOfShop + "func Serve(i store.Item, g store.Gone) int {\n\ti.ID = store.Head.Meta.A\n\ti.Name = \"\"\n\treturn g.A\n}\n",
	}, map[string]string{
		"store/store.go": "package store\n\nvar Head struct{ Meta struct{ A int; B string } }\n\ntype Item struct {\n\tID int\n\tName []byte\n\topen int\n}\n",
	})

	const want = `store [web] [] anyone
  Gone; by web: TypeUse Gone web/web.go:5 FieldRead Gone.A web/web.go:8; left in web: TypeUse Gone web/web.go:5
  Head; by web: FieldRead Head.Meta web/web.go:6 FieldRead Head.Meta.A web/web.go:6 VariableRead Head web/web.go:6
  Item.Name; by web: FieldWrite Item.Name web/web.go:7
  Item; by web: TypeUse Item web/web.go:5 FieldWrite Item.ID web/web.go:6; 1 of parts
`
	if got != want {
		t.Errorf("the uses are\n%s\nwant\n%s", got, want)
	}
}

func TestATypeThatIsNotExportedIsUsedByWhatItGives(t *testing.T) {
	t.Parallel()
	_, got := usesAfter(t, map[string]string{
		"go.mod":         goModOfShop,
		"store/store.go": "package store\n\ntype shop struct{ Name string }\n\nfunc (*shop) Open() {}\n\nfunc New() *shop { return nil }\n",
		"web/web.go":     webOfShop + "func Serve() {\n\ts := store.New()\n\ts.Open()\n\t_ = s.Name\n}\n",
	}, map[string]string{
		"store/store.go": "package store\n\ntype shop struct {\n\tName string\n\topen bool\n}\n\nfunc (*shop) Open() { _ = 1 }\n\nfunc New() *shop { return nil }\n",
	})

	const want = `store [web] [] anyone
  shop; by web: FieldRead shop.Name web/web.go:8; 1 of parts
  shop.Open; by web: Call shop.Open web/web.go:7
`
	if got != want {
		t.Errorf("the uses are\n%s\nwant\n%s", got, want)
	}
}

func TestWhatIsLeftOfAPackageThatIsGoneOrHasAnotherPathIsFoundByThePathThatItHad(t *testing.T) {
	t.Parallel()
	const old = "package old\n\nfunc Old() {}\n"
	const user = "package web\n\nimport \"example.com/shop/old\"\n\nfunc Serve() { old.Old() }\n"
	_, gone := usesAfter(t, map[string]string{"go.mod": goModOfShop, "old/old.go": old, "web/web.go": user}, map[string]string{"old/old.go": ""})
	_, renamed := usesAfter(t, map[string]string{"go.mod": goModOfShop, "old/old.go": old, "web/web.go": user},
		map[string]string{"go.mod": "module example.com/store\n", "old/old.go": "package old\n\nfunc New() {}\n"})

	_, silent := usesAfter(t, map[string]string{"go.mod": goModOfShop, "old/old.go": "package old\n\nfunc init() {}\n\nfunc shut() {}\n",
		"web/web.go": "package web\n\nimport _ \"example.com/shop/old\"\n"}, map[string]string{"old/old.go": ""})
	if want := "old [web] [] anyone\n"; silent != want {
		t.Errorf("the uses of a package that is gone and gave no name are\n%s\nwant\n%s", silent, want)
	}

	const uses = "\n  Old; by web: Call Old web/web.go:5; left in web: Call Old web/web.go:5\n"
	if want := "old [web] [] anyone" + uses; gone != want {
		t.Errorf("the uses of a package that is gone are\n%s\nwant\n%s", gone, want)
	}
	if want := "old [] [] anyone" + uses; renamed != want {
		t.Errorf("the uses of a package with another path are\n%s\nwant\n%s", renamed, want)
	}
}

func TestNothingIsLookedForWhenNothingThatWasThereIsOtherwise(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": goModOfShop, "store/store.go": "package store\n\nfunc Open() {}\n", "web/web.go": webOfShop + "func Serve() { store.Open(); store.Gone() }\n"}

	of, got := usesAfter(t, files, map[string]string{"store/store.go": "package store\n\nfunc Open() {}\n\nfunc New() {}\n"})

	if want := "store [] [] anyone\n"; got != want {
		t.Errorf("the uses are\n%s\nwant\n%s", got, want)
	}
	if notes := of.Unknown.Manifest.Notes; len(notes) != 1 || notes[0].Name != "type-errors" || len(of.Unknown.AtRevision) != 1 || of.Unknown.AtRevision[0].Name != "names-not-at-the-revision" {
		t.Errorf("the notes are %+v and of the revision %+v, want the error of types once, as the issues come from a whole reading, and what it leaves unsure there", notes, of.Unknown.AtRevision)
	}
}

func TestWhoElseMayUseAPackageFollowsFromWhereItIsAndFromWhatWasRead(t *testing.T) {
	t.Parallel()
	const before, after = "package p\n\nfunc F() {}\n", "package p\n\nfunc F(a int) {}\n"
	files, changed := map[string]string{"shop/go.mod": goModOfShop, "tool/go.mod": "module example.com/all/internal/tool\n"}, map[string]string{}
	for _, each := range []string{"shop/p.go", "shop/lib/p.go", "shop/internal/p.go", "shop/lib/internal/deep/p.go", "shop/internals/p.go", "tool/p.go", "tool/internal/p.go"} {
		files[each], changed[each] = before, after
	}
	files["shop/cmd/a.go"], changed["shop/cmd/a.go"] = "package main\n\nfunc main() {}\n", "package main\n\nfunc main() { _ = 1 }\n"
	repository := repositoryOf(t, files)
	for name, content := range changed {
		write(t, filepath.Join(repository, filepath.FromSlash(name)), content)
	}
	for _, test := range []struct{ path, want string }{
		{".", "shop anyone, shop/cmd nobody, shop/internal within-internal, shop/internals anyone, shop/lib anyone, shop/lib/internal/deep within-internal, " +
			"tool anyone, tool/internal within-internal"},
		{"shop/internal", ". rest-of-module"},
		{"shop/lib", ". anyone, internal/deep within-internal"},
	} {
		var all []string
		for _, each := range reviewOf(t, filepath.Join(repository, filepath.FromSlash(test.path)), "HEAD").Packages {
			all = append(all, each.Directory+" "+string(each.Audience))
		}
		if got := strings.Join(all, ", "); got != test.want {
			t.Errorf("who may use the packages of %s is %s, want %s", test.path, got, test.want)
		}
	}
}

func TestTheNotesOfAReviewAreThoseOfAWholeReadingAndThoseOfTheRevisionAreApart(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod": goModOfShop, ".gitignore": "ignored.go\n",
		"store/store.go": "package store\n\nfunc Open() {}\n\nfunc Close() {}\n",
		"web/web.go":     webOfShop + "import \"fmt\"\n\nfunc Serve() { store.Open(); fmt.Println(); var x int = \"\" }\n",
		"api/a.go":       "package api\n\nfunc F() {}\n",
	}
	repository := repositoryOf(t, files)
	in := func(name string) string { return filepath.Join(repository, filepath.FromSlash(name)) }
	write(t, in("web/ignored.go"), webOfShop+"func hidden() { store.Close() }\n")
	write(t, in("web/web.go"), webOfShop+"import \"fmt\"\n\nfunc Serve() { store.Open(); fmt.Println() }\n")
	write(t, in("api/a.go"), "package api\n\nfunc F() { return 1 }\n")
	named := func(of *review.Review) (now, then string) {
		for _, each := range of.Unknown.Manifest.Notes {
			now += each.Name + " "
		}
		for _, each := range of.Unknown.AtRevision {
			then += each.Name + " "
		}
		return now, then
	}

	of := reviewOf(t, repository, "HEAD")
	if now, then := named(of); now != "type-errors outside-packages-not-read " || then != "type-errors files-of-no-revision " {
		t.Errorf("the notes are %q and, of a revision where no use is looked for, %q; want those of both, as the issues come from both", now, then)
	}

	write(t, in("api/a.go"), "package api\n\nfunc F() {}\n")
	write(t, in("cmd/a.go"), "package main\n\nfunc main() {}\n")
	write(t, in("web/web.go"), webOfShop+"import \"fmt\"\n\nfunc Serve() { store.Open(); fmt.Println(); var x int = \"\" }\n")
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "a command")
	git(t, repository, "rm", "--quiet", "cmd/a.go")
	write(t, in("web/web.go"), webOfShop+"import \"fmt\"\n\nfunc Serve() { store.Open(); fmt.Println() }\n")
	of = reviewOf(t, repository, "HEAD")
	if _, then := named(of); then != "type-errors files-of-no-revision " {
		t.Errorf("the notes of the revision are %q when only a command is gone, want those of its reading that differ", then)
	}

	write(t, in("api/a.go"), "package api\n\nfunc F() { return 1 }\n")
	write(t, in("store/store.go"), "package store\n\nfunc Open() {}\n")
	of = reviewOf(t, repository, "HEAD")
	if now, then := named(of); now != "type-errors outside-packages-not-read " || then != "type-errors files-of-no-revision " {
		t.Errorf("the notes are %q and of the revision %q, want those of its reading that differ and of the file that git ignores", now, then)
	}
	const want = "store [web] [] anyone\n  Close; by web: Call Close web/ignored.go:5; left in web: Call Close web/ignored.go:5\n"
	if got := usesIn(of); !strings.Contains(got, want) {
		t.Errorf("the uses are\n%s\nwant in them the one of the file that git ignores\n%s", got, want)
	}
}

func TestAStructThatChangedForALiteralWithNoKeysIsNotKnownToWhenNoneWasFound(t *testing.T) {
	t.Parallel()
	of, _ := usesAfter(t, map[string]string{
		"go.mod":         goModOfShop,
		"store/store.go": "package store\n\ntype Pair struct{ From, To string }\n\ntype Size struct{ X, Y int }\n",
		"web/web.go":     webOfShop + "var one = store.Pair{From: \"x\"}\n",
	}, map[string]string{
		"store/store.go": "package store\n\ntype Pair struct{ To, From string }\n\ntype Size struct{ X, Y, Z int }\n",
	})

	if want := []review.Named{{Directory: "store", Name: "Pair"}, {Directory: "store", Name: "Size"}}; !slices.Equal(of.Unknown.Structs, want) {
		t.Errorf("the structs of which it is not known are %v, want %v", of.Unknown.Structs, want)
	}
	var got []string
	for _, each := range of.Packages[0].Declarations {
		got = append(got, fmt.Sprintf("%s %s %v", each.Name, each.Change, each.Unkeyed))
	}
	if want := []string{"Size.Z added false", "Pair changed-inside false"}; !slices.Equal(got, want) {
		t.Errorf("the changes are %q, want %q", got, want)
	}
}

// A literal with no keys gives its values by the places of the fields, which no name in it shows.
func TestALiteralWithNoKeysIsShownFirstWhenTheStructChangedForIt(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod":         goModOfShop,
		"store/store.go": "package store\n\ntype Pair struct {\n\tFrom string\n\tTo   string\n}\n",
		"api/api.go":     "package api\n\nimport \"example.com/shop/store\"\n\nfunc From(p store.Pair) string { return p.From }\n",
		"web/web.go": webOfShop + "var one store.Pair\n\nfunc From() string { return store.Pair{\"x\", \"y\"}.From }\n\n" +
			"var other = store.Pair{From: \"x\"}\n",
	}
	const literal = "LiteralField Pair.From web/web.go:7 LiteralField Pair.To web/web.go:7"
	const rest = " TypeUse Pair web/web.go:5 FieldRead Pair.From web/web.go:7 TypeUse Pair web/web.go:7 LiteralField Pair.From web/web.go:9 TypeUse Pair web/web.go:9"
	const inAPI, inWeb = "; by api: FieldRead Pair.From api/api.go:5 TypeUse Pair api/api.go:5", "; by web: "
	for name, test := range map[string]struct {
		fields  string
		unkeyed bool
	}{
		"the order":                   {"\tTo   string\n\tFrom string\n", true},
		"a field more":                {"\tFrom string\n\tTo   string\n\tsize int\n", true},
		"nothing that a literal sees": {"\tFrom string\n\tTo   string `json:\"to\"`\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			of, got := usesAfter(t, files, map[string]string{"store/store.go": "package store\n\ntype Pair struct {\n" + test.fields + "}\n"})

			want := "store [api,web] [] anyone\n  Pair" + inWeb + literal + rest + inAPI + "\n"
			if !test.unkeyed {
				want = "store [api,web] [] anyone\n  Pair.To; by web: LiteralField Pair.To web/web.go:7\n"
			}
			if got != want {
				t.Errorf("the uses are\n%s\nwant\n%s", got, want)
			}
			told := of.Packages[0].Declarations[0]
			if told.Unkeyed != test.unkeyed {
				t.Errorf("the change of %s is of its literals with no keys: %v, want %v", told.Name, told.Unkeyed, test.unkeyed)
			}
			for _, each := range told.Uses.Found[0].References {
				if isLiteral := each.Kind == coupling.LiteralField && each.Line == 7; each.Unkeyed != isLiteral {
					t.Errorf("%+v is in a literal with no keys: %v, want %v", each.Reference, each.Unkeyed, isLiteral)
				}
			}
		})
	}
}

// What a use is of is known at the revision, by the declaration that is gone from the working tree.
func TestAUseThatIsLeftIsOfTheKindThatItWasOf(t *testing.T) {
	t.Parallel()
	const kept = "package store\n\ntype Box struct{ Kept int }\n\nvar B Box\n"
	const gone = "package store\n\ntype Box struct {\n\tKept int\n\tSize int\n\tDo   func()\n}\n\nvar B Box\n\nfunc (Box) Shut() {}\n\n" +
		"var V int\n\nvar F func()\n\nconst C = 1\n\nfunc G() {}\n\ntype T int\n\ntype S struct{ A int }\n\ntype I interface{ M() }\n"
	files := map[string]string{"go.mod": goModOfShop, "store/store.go": gone}
	codes := map[string]string{} // by the directory of the package that has each
	for i, code := range []string{
		"func f(b *store.Box) { b.Size = 1 }", "func f(b store.Box) int { return b.Size }", "func f(b *store.Box) *int { return &b.Size }", "func f() { store.B.Size++ }",
		"var x = store.Box{Size: 1}", "func f(b store.Box) { b.Do() }", "func f(b store.Box) { b.Shut() }", "func f(b store.Box) func() { return b.Shut }",
		"func f() { store.V = 1 }", "func f() int { return store.V }", "func f() { store.F() }", "var x = store.C", "func f() { store.G() }", "var x = store.G",
		"var x store.T", "var x = store.T(1)", "type own store.S", "type own struct{ store.S }", "type own interface{ store.I }", "var x store.S",
	} {
		directory := fmt.Sprintf("web%d", i)
		codes[directory], files[directory+"/web.go"] = code, webOfShop+code+"\n"
	}
	of, _ := usesAfter(t, files, map[string]string{"store/store.go": kept})

	for directory, code := range codes {
		usedBy := func(users []review.User) []review.User {
			return slices.DeleteFunc(slices.Clone(users), func(user review.User) bool { return user.Directory != directory })
		}
		found := 0
		for _, each := range of.Packages[0].Declarations {
			used, left := usedBy(each.Uses.Found), usedBy(each.Uses.Left)
			if len(used) == 0 {
				continue
			}
			found++
			if !reflect.DeepEqual(left, used) {
				t.Errorf("with %s the uses of %s that are left are\n%+v\nwant those of the revision\n%+v", code, each.Name, left, used)
			}
		}
		if found != 1 {
			t.Errorf("with %s, %d declarations that are gone were used, want 1", code, found)
		}
	}
}

// What a type has only because it embeds another is written nowhere in it.
func TestTheUsesOfWhatATypeNoLongerHasFromOneThatItEmbeddedAreLeft(t *testing.T) {
	const base = "type Base struct{ N int }\n\nfunc (Base) Hello() {}\n\ntype B[P any] struct{ N P }\n\nfunc (B[P]) Hello() {}\n\ntype base struct{ N int }\n\nfunc (base) Hello() {}\n\n"
	const use = webOfShop + "func F() {\n\tstore.New().Hello()\n\t_ = store.New().N\n\t_ = store.New().Own\n\t_ = store.New().Never\n}\n"
	const left = "; left in web: Call %[1]s.Hello web/web.go:6 FieldRead %[1]s.N web/web.go:7"
	tests := map[string]struct{ was, is, of, want string }{
		"one that gets a name":         {"type T struct{ Base; Own int }", "type T struct{ Base Base; Own int }", "T", "  T.Base" + left + "\n"},
		"a pointer to it":              {"type T struct{ *Base; Own int }", "type T struct{ Base *Base; Own int }", "T", "  T.Base" + left + "\n"},
		"one with a type argument":     {"type T struct{ B[int]; Own int }", "type T struct{ B B[int]; Own int }", "T", "  T.B" + left + "\n"},
		"one that is gone":             {"type T struct{ Base; Own int }", "type T struct{ Own int }", "T", "  T.Base" + left + "\n"},
		"in a type that no one writes": {"type t struct{ Base; Own int }", "type t struct{ Base Base; Own int }", "t", "  t.Base" + left + "\n"},
		"one that no one writes": {"type T struct{ base; Own int }", "type T struct{ base base; Own int }", "T",
			"  T; by web: FieldRead T.Own web/web.go:8" + left + "\n"},
		"with a method that is gone too": {"type T struct{ Base; Own int }\n\nfunc (T) Hello() {}", "type T struct{ Base Base; Own int }", "T",
			"  T.Hello; by web: Call T.Hello web/web.go:6; left in web: Call T.Hello web/web.go:6\n  T.Base; left in web: FieldRead T.N web/web.go:7\n"},
	}
	cases := map[string]became{}
	for name, test := range tests {
		of := func(declared string) string { // the use of Never was wrong before too
			return "package store\n\n" + base + declared + "\n\nfunc New() (made " + test.of + ") { return }\n"
		}
		before := map[string]string{"go.mod": goModOfShop, "store/store.go": of(test.was), "web/web.go": use}
		cases[name] = became{before, together(before, map[string]string{"store/store.go": of(test.is)})}
	}
	in, repository := repositoryByCase(t, "", nil, cases)
	of := reviewOf(t, repository, "HEAD")

	for name, test := range tests {
		got, want := toldOfCase(of, in[name], usesIn), "store [web] [] anyone\n"+strings.ReplaceAll(test.want, "%[1]s", test.of)
		if got != want {
			t.Errorf("of %s, the uses are\n%s\nwant\n%s", name, got, want)
		}
	}
}

func TestANewUseOfWhatATypeHasIsNotLeftFromATypeThatItEmbedded(t *testing.T) {
	of := func(declared string) string {
		return "package store\n\ntype Base struct{ N int }\n\ntype T struct{ " + declared + " }\n\nfunc New() (made T) { return }\n"
	}
	_, got := usesAfter(t, map[string]string{"go.mod": goModOfShop, "store/store.go": of("Base"), "web/web.go": webOfShop + "var A = store.New().N\n"},
		map[string]string{"store/store.go": of("Base Base; Own int"), "web/web.go": webOfShop + "var A = store.New().N\n\nvar B = store.New().Own\n"})

	// The type of A was found before and is not now, as nothing has the N that it is of.
	if want := "store [web] [] anyone\n  T.Base; left in web: FieldRead T.N web/web.go:5\nweb [] [] anyone\n  A\n"; got != want {
		t.Errorf("the uses are\n%s\nwant\n%s", got, want)
	}
}

// A name that is not exported is of others all the same where a //go:linkname of theirs reaches it.
func TestAChangeOfANameThatALinknameReachesIsForThePackageThatTiesIt(t *testing.T) {
	const ties = "package web\n\nimport _ \"unsafe\"\n\n//go:linkname hold example.com/shop/store.hold\nfunc hold()\n\n//go:linkname drop example.com/shop/store.(*pool).drop\nfunc drop()\n\n" +
		"//go:linkname gone example.com/shop/store.gone\nfunc gone()\n"
	root := repositoryOf(t, map[string]string{
		"go.mod": goModOfShop, "web/web.go": ties,
		"store/store.go": "package store\n\ntype pool struct{}\n\nfunc (*pool) drop() {}\n\nfunc (*pool) own() {}\n\nfunc hold() {}\n\nfunc gone() {}\n\nfunc other() {}\n",
	})
	write(t, filepath.Join(root, "store", "store.go"), "package store\n\ntype pool struct{}\n\nfunc (*pool) drop(int) {}\n\nfunc (*pool) own(int) {}\n\nfunc hold() { other(1) }\n\nfunc other(int) {}\n")

	got := reviewOf(t, root, "HEAD")

	want := "store [web] [] anyone\n" +
		"  gone; by web: Linkname gone web/web.go:11; left in web: Linkname gone web/web.go:11\n" +
		"  pool.drop; by web: Linkname pool.drop web/web.go:8\n" +
		"  hold; by web: Linkname hold web/web.go:5\n"
	if told := usesIn(got); told != want {
		t.Errorf("the uses are\n%s\nwant\n%s", told, want)
	}
	if told, want := packagesIn(got), "store example.com/shop/store store store/store.go; removed gone store/store.go:11; changed-for-others pool.drop store/store.go:5; "+
		"changed-inside hold store/store.go:9; changed-inside other store/store.go:11; changed-inside pool.own store/store.go:7\n"; told != want {
		t.Errorf("the packages are\n%s\nwant\n%s", told, want)
	}
}
