package output

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/review"
)

const commitOfReview = "0123456789abcdef0123456789abcdef01234567"

// reviewOfShop is a change with something in each list.
func reviewOfShop() Review {
	declared := func(change review.Change, name string, kind coupling.DeclarationKind, exported bool, line int) review.Declaration {
		return review.Declaration{Name: name, Kind: kind, Change: change, Visible: exported, File: "internal/store/store.go", Line: line}
	}
	return Review{Review: &review.Review{
		Name: "example.com/shop", Revision: "v1", Commit: commitOfReview,
		Packages: []review.Package{
			{Directory: ".", ImportPath: "example.com/shop", Name: "shop", Was: "store", Files: []string{"a.go"}},
			{Directory: "cmd/shop", ImportPath: "example.com/shop/cmd/shop", Name: "main", Command: true, Files: []string{"cmd/shop/main.go"},
				Declarations: []review.Declaration{{Name: "main", Kind: coupling.FunctionDeclaration, Change: review.Inside, File: "cmd/shop/main.go", Line: 9}}},
			{Directory: "internal/old", ImportPath: "example.com/shop/internal/old", Name: "old", Is: review.Removed, Files: []string{"internal/old/old.go"}},
			{Directory: "internal/rates", ImportPath: "example.com/shop/internal/rates", Name: "rates", Files: []string{"internal/rates/a.go", "internal/rates/b.go"}},
			{Directory: "internal/store", ImportPath: "example.com/shop/internal/store", Name: "store", Is: review.Added, Files: []string{"internal/store/store.go"},
				Declarations: []review.Declaration{
					declared(review.Added, "New", coupling.FunctionDeclaration, true, 3), declared(review.Added, "clean", coupling.FunctionDeclaration, false, 8),
					declared(review.Removed, "Store.Close", coupling.MethodDeclaration, true, 5),
					declared(review.Visible, "Store.Get", coupling.MethodDeclaration, true, 7), declared(review.Visible, "Limit", coupling.ConstantDeclaration, true, 1),
					declared(review.Inside, "Open", coupling.FunctionDeclaration, true, 20), declared(review.Inside, "read", coupling.FunctionDeclaration, false, 30),
					declared(review.Inside, "write", coupling.FunctionDeclaration, false, 40),
				}},
		},
		Unknown: review.Unknown{
			NotCompared: []review.NotCompared{
				{Reason: review.Tests, Files: []string{"a_test.go"}}, {Reason: review.NotGo, Files: []string{"1", "2", "3", "4", "5", "6", "7"}},
			},
			Broken:    []review.Broken{{File: "b.go", Line: 4, Error: "expected ')'"}, {File: "c.go", AtRevision: true, Line: 2, Error: "expected '}'"}, {File: "d.go", Error: "permission denied"}},
			Elsewhere: 2,
			Manifest: manifest.Manifest{
				BlindSpots: []manifest.BlindSpot{{Name: "timing", Description: "Nor is time."}}, Notes: []manifest.Note{{Name: "closed", Text: "One is closed."}},
			},
		},
	}}
}

func TestAReviewTellsWhatWasFoundInTheCodeApartFromWhatIsNotKnown(t *testing.T) {
	const want = `Review of a Change: example.com/shop
═══════════════════════════════════════════════════════════
From: v1 (commit 0123456789ab)
To: the working tree, with what is staged, what is not and the new files

Issues Compared with v1:
  Not compared: the analyzed directory had no Go package to analyze at v1, so every issue of now would read as new.

Found in the Code:
9 declarations are not as they were at v1, in 2 of the 5 packages whose files were compared:
  - added: 2 (1 of them visible to other packages)
  - removed: 1 (1 of them visible to other packages)
  - changed in what other packages see: 2
  - changed only inside: 4

./cmd/shop (a command, which no package imports)
  Not visible to other packages: 1 changed — see --all

./internal/store (a new package)
  Added:
    - New (function) - internal/store/store.go:3
  Removed:
    - Store.Close (method) - internal/store/store.go:5 at v1
  Changed in what other packages see:
    - Store.Get (method) - internal/store/store.go:7
    - Limit (constant) - internal/store/store.go:1
  Changed only inside:
    - Open (function) - internal/store/store.go:20
  Not visible to other packages: 1 added, 2 changed — see --all
  No other package that was read depends on it.
  What the changes that are not visible reach inside the package was not followed.

Compared, with no difference in what they declare:
  - . (package shop, which was store): a.go
  - ./internal/old (the package is gone): internal/old/old.go
  - ./internal/rates: internal/rates/a.go, internal/rates/b.go

Not Known:
  Uses were looked for by name, in the files of the other packages that an analysis reads. No use found is no proof that a change is safe: a user may be hidden in a test, in a generated file, in a file for another platform or behind a build tag, or in a module outside the project, and so may be a type that satisfies an interface without a word of it, and a value that is reached only as an interface.
  Under a name are the uses of its parts too, whether or not these changed, so a list of uses may be wider than the change.
  The declarations were compared by their texts, by the package that each name in them is of and, where the reading tells them, by the type of a variable and by the value of a constant. These are not told: a variable with the text that it had, when the type of its value was not found, unless a length in it or the type of what it names is another; a declaration of a package with no changed file, though it may rest on what changed in another, as the length of an array does on a constant; and a file that a build line now keeps from some systems.
  A value of a type that is not exported may reach another package as an interface: what the type declares is then told as not visible, though the interface may call it.
  What a change of a type does to these is not told: whether its values can still be compared with == or be a key of a map, whether it can still be converted to another struct type, and the layout that unsafe and encoding/binary see.
  Nothing was followed from a changed file that was not compared, as a generated one, or that was not read whole: who uses what it declares is not told.
  Changed files that were not compared:
    - 1 test file: a_test.go
    - 7 files that are not Go: 1, 2, 3, 4, 5 and 2 more — see --all
  Changed files that could not be read whole, so what they declare was not compared:
    - b.go:4: expected ')'
    - c.go:2 at v1: expected '}'
    - d.go: permission denied
  2 files that changed outside the analyzed directory were not looked at.

Not Analyzed (blind spots):
Run-specific notes:
  - One is closed.
ℹ 1 structural blind spots not analyzed — see --blind-spots.
`
	if got := written(t, reviewOfShop()); got != want {
		t.Errorf("the review is\n%s\nwant\n%s", got, want)
	}
}

func TestAReviewNamesEverythingWhenAllIsAskedFor(t *testing.T) {
	of := reviewOfShop()
	of.All = true

	got := written(t, of)

	for _, want := range []string{
		"\n  Not visible to other packages:\n    - main (function), changed - cmd/shop/main.go:9\n",
		"\n  Not visible to other packages:\n    - clean (function), added - internal/store/store.go:8\n    - read (function), changed - internal/store/store.go:30\n" +
			"    - write (function), changed - internal/store/store.go:40\n",
		"\n    - 7 files that are not Go: 1, 2, 3, 4, 5, 6, 7\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the review is\n%s\nwant in it\n%s", got, want)
		}
	}
	if strings.Contains(got, "see --all") {
		t.Errorf("the review is\n%s\nwant nothing left out", got)
	}
}

func TestAReviewWithNothingInAListHasASentenceForIt(t *testing.T) {
	const heading = "would read as new.\n\nFound in the Code:\n"
	nothing := func() Review {
		return Review{Review: &review.Review{Name: "shop", Revision: "v1", Commit: commitOfReview}}
	}
	same, unread, one := nothing(), nothing(), nothing()
	same.Packages = []review.Package{{Directory: "tax", Files: []string{"tax/a.go"}}}
	unread.Unknown.NotCompared = []review.NotCompared{{Reason: review.Generated, Files: []string{"gen.go"}}}
	one.Packages = []review.Package{{Directory: "tax", Files: []string{"tax/a.go"}, Declarations: []review.Declaration{{Name: "F", Kind: "function", Change: review.Added, Visible: true, File: "tax/a.go", Line: 3}}}}
	for _, test := range []struct {
		of   Review
		want string
	}{
		{nothing(), heading + "Nothing changed: no file is otherwise than at v1.\n\nNot Analyzed"},
		{same, heading + "None in what was read: every declaration is as it was at v1.\n\nCompared, with no difference in what they declare:\n  - ./tax: tax/a.go\n\nNot Known:\n"},
		{same, "\n  Every changed file was compared.\n"},
		{unread, heading + "None in what was read: no file that was compared changed.\n\nNot Known:\n"},
		{unread, "\n    - 1 generated file: gen.go\n"},
		{one, heading + "1 declaration is not as it was at v1, in 1 package:\n  - added: 1 (1 of them visible to other packages)\n\n./tax\n  Added:\n"},
	} {
		expect(t, test.of, test.want)
	}
	elsewhere := nothing()
	elsewhere.Unknown.Elsewhere = 1
	expect(t, elsewhere, heading+"Nothing changed: no file of the analyzed directory is otherwise than at v1.\n\nNot Known:\n  1 file that changed outside the analyzed directory was not looked at.\n\nNot Analyzed")
}

func TestAReviewFromARevisionThatIsNoAncestorGivesTheCommandWithTheCommitWhereTheyParted(t *testing.T) {
	const undone = "v1 is no ancestor of HEAD, so what v1 gained since the two parted reads here as undone. "
	for _, test := range []struct {
		path   string
		parted review.Parted
		want   string
	}{
		{".", review.Parted{At: commitOfReview}, "To review only what was done since then:\n  golang-coupling --changed-since 0123456789ab\n"},
		{"internal/tax", review.Parted{At: commitOfReview}, "To review only what was done since then:\n  golang-coupling --changed-since 0123456789ab internal/tax\n"},
		{"my shop", review.Parted{At: commitOfReview}, "To review only what was done since then:\n  golang-coupling --changed-since 0123456789ab 'my shop'\n"},
		{".", review.Parted{}, "They have no commit in common to compare with.\n"},
		{".", review.Parted{IsCut: true}, "The commit where they did is not known, because this is a shallow clone; fetch the whole history with `git fetch --unshallow`.\n"},
	} {
		of := reviewOfShop()
		of.Path, of.Parted = test.path, &test.parted

		expect(t, of, "\n\n"+undone+test.want+"\nIssues Compared with v1:\n")
	}
}

func TestEachReasonHasItsWordsForOneFileAndForMany(t *testing.T) {
	of := reviewOfShop()
	for _, reason := range review.Reasons {
		for _, files := range [][]string{{"a"}, {"a", "b"}} {
			of.Unknown.NotCompared = []review.NotCompared{{Reason: reason, Files: files}}

			got := written(t, of)

			_, line, _ := strings.Cut(got, "not compared:\n    - ")
			line, _, _ = strings.Cut(line, "\n")
			if start := fmt.Sprintf("%d ", len(files)); !strings.HasPrefix(line, start) || !strings.HasSuffix(line, ": "+strings.Join(files, ", ")) || len(line) < 12 {
				t.Errorf("%d files that are not compared for being %s are told as %q", len(files), reason, line)
			}
		}
	}
}

func TestTheFilesWithNoEarlierVersionAreNotKnownAndNeverReadAsCompared(t *testing.T) {
	of := Review{Review: &review.Review{Name: "shop", Revision: "v1", Commit: commitOfReview}}
	of.Unknown.Unversioned = []review.NotCompared{
		{Reason: review.Ignored, Files: []string{"a.go", "b.go", "c.go", "d.go", "e.go", "f.go"}}, {Reason: review.Links, Files: []string{"g.go"}},
		{Reason: review.Submodules, Files: []string{"lib/h.go"}},
	}
	const list = `  Go files that an analysis reads and that have no earlier version here, so whether they changed is not known:
    - 6 files that git ignores: a.go, b.go, c.go, d.go, e.go and 1 more — see --all
    - 1 file behind a link: g.go
    - 1 file in a repository of its own, as a submodule is: lib/h.go
`
	expect(t, of, "Found in the Code:\nNothing changed in what git tells: no file is otherwise than at v1.\n\nNot Known:\n"+list+"\nNot Analyzed")
	of.Unknown.Elsewhere = 1
	expect(t, of, "\nNothing changed in what git tells: no file of the analyzed directory is otherwise than at v1.\n")
	of.Packages, of.Unknown.Elsewhere = []review.Package{{Directory: "tax", Files: []string{"tax/a.go"}}}, 0
	expect(t, of, "\n  Every file that git tells as changed was compared.\n"+list)
	of.Unknown.Unversioned = []review.NotCompared{
		{Reason: review.Ignored, Files: []string{"a.go"}}, {Reason: review.Links, Files: []string{"g.go", "h.go"}},
		{Reason: review.Submodules, Files: []string{"lib/h.go", "lib/i.go"}},
	}
	expect(t, of, ":\n    - 1 file that git ignores: a.go\n    - 2 files behind links: g.go, h.go\n    - 2 files in repositories of their own, as a submodule is: lib/h.go, lib/i.go\n")
	if got := onOneLine(t, written(t, ReviewJSON{Review: of})); !strings.Contains(got, `"files_not_read_whole":[],"files_with_no_earlier_version":[{"reason":"ignored","files":["a.go"]},`+
		`{"reason":"link","files":["g.go","h.go"]},{"reason":"submodule","files":["lib/h.go","lib/i.go"]}],"files_changed_elsewhere":0`) {
		t.Errorf("the document is\n%s\nwant the files with no earlier version in it", got)
	}
}

func TestTheDocumentOfAReviewHasAllThatTheTextTells(t *testing.T) {
	of := reviewOfShop()
	of.Parted = &review.Parted{At: commitOfReview}
	of.Packages = of.Packages[:2]
	of.Unknown.NotCompared = of.Unknown.NotCompared[:1]

	got := onOneLine(t, written(t, ReviewJSON{Review: of, Version: "1.2.3"}))

	want := onOneLine(t, `{"schema_version":1,"analyzer_version":"1.2.3",
		"revision":{"name":"v1","commit":"`+commitOfReview+`","is_ancestor":false,"merge_base":"`+commitOfReview+`","merge_base_command":{"arguments":["golang-coupling","--changed-since","0123456789ab"]}},
		"issues":null,
		"found_in_code":{"packages":[
			{"package":{"import_path":"example.com/shop","directory":"."},"name":"shop","previous_name":"store","is_command":false,
				"compared_files":["a.go"],"declarations":[],"has_reach_not_followed":false,"audience":""},
			{"package":{"import_path":"example.com/shop/cmd/shop","directory":"cmd/shop"},"name":"main","is_command":true,
				"compared_files":["cmd/shop/main.go"],
				"declarations":[{"name":"main","kind":"function","change":"changed-inside","is_visible_to_others":false,"file":"cmd/shop/main.go","line":9}],
				"dependents":{"direct":[],"through_others":[]},"has_reach_not_followed":true,"audience":""}]},
		"test_candidates":{"note":"No test was run. A candidate is a package whose tests may cover the change, and is no proof that they do.",
			"packages":[],"commands":[],"changed_with_no_test_file":[],"changed_with_test_files_not_read":[],"changed_test_files":[]},
		"not_known":{
			"limits":["Uses were looked for by name, in the files of the other packages that an analysis reads. No use found is no proof that a change is safe: a user may be hidden in a test, in a generated file, in a file for another platform or behind a build tag, or in a module outside the project, and so may be a type that satisfies an interface without a word of it, and a value that is reached only as an interface.",
				"Under a name are the uses of its parts too, whether or not these changed, so a list of uses may be wider than the change.",
				"The declarations were compared by their texts, by the package that each name in them is of and, where the reading tells them, by the type of a variable and by the value of a constant. These are not told: a variable with the text that it had, when the type of its value was not found, unless a length in it or the type of what it names is another; a declaration of a package with no changed file, though it may rest on what changed in another, as the length of an array does on a constant; and a file that a build line now keeps from some systems.",
				"A value of a type that is not exported may reach another package as an interface: what the type declares is then told as not visible, though the interface may call it.",
				"What a change of a type does to these is not told: whether its values can still be compared with == or be a key of a map, whether it can still be converted to another struct type, and the layout that unsafe and encoding/binary see.",
				"Nothing was followed from a changed file that was not compared, as a generated one, or that was not read whole: who uses what it declares is not told."],
			"files_not_compared":[{"reason":"test","files":["a_test.go"]}],
			"files_not_read_whole":[{"file":"b.go","at_revision":false,"line":4,"error":"expected ')'"},
				{"file":"c.go","at_revision":true,"line":2,"error":"expected '}'"},{"file":"d.go","at_revision":false,"error":"permission denied"}],
			"files_with_no_earlier_version":[],"files_changed_elsewhere":2,"structs_with_no_literal_found":[],"structs_with_other_order_or_more_fields":[],"fields_with_another_tag":[],"new_members_among_embedded_types":[],
			"files_for_other_platforms":0,"files_behind_build_tags":0,"notes_of_revision":[]},
		"analysis_manifest":{"blind_spots":[{"area":"timing","description":"Nor is time."}],"notes":[{"area":"closed","description":"One is closed."}]}}`)
	if got != want {
		t.Errorf("the document is\n%s\nwant\n%s", got, want)
	}
	empty := Review{Review: &review.Review{Name: "shop", Revision: "v1", Commit: commitOfReview}}
	if got := onOneLine(t, written(t, ReviewJSON{Review: empty})); !strings.Contains(got, `"is_ancestor":true},"issues":null,"found_in_code":{"packages":[]},"test_candidates":{`) ||
		!strings.Contains(got, `"files_not_compared":[],"files_not_read_whole":[],"files_with_no_earlier_version":[],"files_changed_elsewhere":0`) {
		t.Errorf("the document with no change is\n%s\nwant its lists empty", got)
	}
}

func TestAReviewThatCannotBeWrittenIsAnError(t *testing.T) {
	full := errors.New("no space left")
	for _, output := range []interface{ Write(io.Writer) error }{reviewOfShop(), ReviewJSON{Review: reviewOfShop()}} {
		if err := output.Write(brokenWriter{full}); !errors.Is(err, full) {
			t.Errorf("the error is %v, want %v", err, full)
		}
	}
}
