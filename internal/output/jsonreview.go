package output

import (
	"io"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// ReviewJSON is a review for a program. It has every part of the text, whole.
type ReviewJSON struct {
	Review
	// Version is the one of the tool.
	Version string
}

// reviewDocument keeps what was found in the code apart from what is not known, as the text does.
type reviewDocument struct {
	SchemaVersion   int           `json:"schema_version"`
	AnalyzerVersion string        `json:"analyzer_version"`
	Revision        sinceDocument `json:"revision"`
	// Issues is null when the directory had no package to analyze at the revision.
	Issues *issuesDocument                                            `json:"issues"`
	Owners *ownersDocuments[[]ownedDocument, []string, []notReadLine] `json:"owners,omitempty"`
	Found  foundDocument                                              `json:"found_in_code"`
	Tests  testsDocument                                              `json:"test_candidates"`
	// Declared is absent when no file declares a rule.
	Declared *declaredDocuments[[]ruleDocument] `json:"declared,omitempty"`
	// Decided is absent when no file has a decision.
	Decided  *decidedDocument `json:"decisions,omitempty"`
	Unknown  unknownDocument  `json:"not_known"`
	Manifest manifestDocument `json:"analysis_manifest"`
}

type revisionDocument struct {
	Name       string `json:"name"`
	Commit     string `json:"commit"`
	IsAncestor bool   `json:"is_ancestor"`
	// Base is there only for a revision that is no ancestor, when it is known.
	Base string `json:"merge_base,omitempty"`
}

// sinceDocument has for a program the command that the text shows of a revision that is no ancestor. It is absent for any other, and
// when the command cannot be shown.
type sinceDocument struct {
	revisionDocument
	Command *commandDocument `json:"merge_base_command,omitempty"`
}

type foundDocument struct {
	Packages []reviewedDocument `json:"packages"`
}

type reviewedDocument struct {
	Package namedDocument `json:"package"`
	Name    string        `json:"name"`
	// Was is absent when the name is the same.
	Was string `json:"previous_name,omitempty"`
	// Is is absent for a package that is on both sides.
	Is           review.Change      `json:"change,omitempty"`
	Command      bool               `json:"is_command"`
	Files        []string           `json:"compared_files"`
	Declarations []declaredDocument `json:"declarations"`
	// Dependents are absent when nothing that the package had is otherwise, and those of the revision when it is gone.
	Dependents *dependentsDocument `json:"dependents,omitempty"`
	// HasUnfollowed says that a declaration that is not visible to others was removed or changed. It may reach more than what reached_by
	// has, by the ways that are not followed, and the direct dependents are the most that it reaches directly outside the package.
	HasUnfollowed bool `json:"has_reach_not_followed"`
	// Audience is who may use the package besides those that were read.
	Audience review.Audience `json:"audience"`
}

// testsDocument are the packages whose tests may cover the change. None was run.
type testsDocument struct {
	Note     string              `json:"note"`
	Packages []candidateDocument `json:"packages"`
	// Commands run all of them but for those that are not built.
	Commands []commandDocument `json:"commands"`
	// Without have no test file in their directory, and of Unread it is not known.
	Without []namedDocument    `json:"changed_with_no_test_file"`
	Unread  []namedDocument    `json:"changed_with_test_files_not_read"`
	Files   []testFileDocument `json:"changed_test_files"`
	// Reached is absent when there is none.
	Reached *reachedDocument `json:"may_behave_otherwise,omitempty"`
}

// reachedDocument are the candidates that use nothing that changed, and that are in no list and no command of the others.
type reachedDocument struct {
	Notes    []string                   `json:"notes"`
	Packages []reachedCandidateDocument `json:"packages"`
	Commands []commandDocument          `json:"commands"`
}

type reachedCandidateDocument struct {
	Package namedDocument  `json:"package"`
	MayUse  []usedDocument `json:"uses_a_name_that_may_behave_otherwise"`
	// Asserts is absent for one that asserts no interface whose methods are not as they were.
	Asserts []assertedDocument `json:"asserts_an_interface_with_other_methods,omitempty"`
	// Steps is how many packages away the change is.
	Steps int  `json:"steps"`
	IsRun bool `json:"is_in_commands"`
}

// assertedDocument has the interfaces of a package, and the declarations that assert one of them or switch on it.
type assertedDocument struct {
	usedDocument
	By []string `json:"by"`
}

// candidateDocument is a directory with test files and all the reasons that make it a candidate.
type candidateDocument struct {
	Package namedDocument   `json:"package"`
	Changed bool            `json:"is_changed"`
	Uses    []usedDocument  `json:"uses_changed_names"`
	Imports []namedDocument `json:"tests_import_changed_packages"`
	// IsRun is false when no command has it: its test files need a tag or another platform, or no command can show its directory.
	IsRun bool `json:"is_in_commands"`
}

type usedDocument struct {
	Package namedDocument `json:"package"`
	Names   []string      `json:"names"`
}

type testFileDocument struct {
	File   string `json:"file"`
	Change string `json:"change"`
}

type dependentsDocument struct {
	Direct  []namedDocument `json:"direct"`
	Further []namedDocument `json:"through_others"`
}

// declaredDocument is a declaration that is not as it was. The place of one that was removed is that of the revision.
type declaredDocument struct {
	Name    string                   `json:"name"`
	Kind    coupling.DeclarationKind `json:"kind"`
	Change  review.Change            `json:"change"`
	Visible bool                     `json:"is_visible_to_others"`
	File    string                   `json:"file"`
	Line    int                      `json:"line"`
	// Unkeyed is absent when it is false.
	Unkeyed bool `json:"changes_literals_with_no_keys,omitempty"`
	// NoStruct is absent when it is false.
	NoStruct bool `json:"is_no_struct_now,omitempty"`
	// Uses is absent for one that was added and for one that is not visible.
	Uses *usesDocument `json:"uses,omitempty"`
	// Owners is absent when no other package uses the name, and when no file declares an owner.
	Owners *ownedName `json:"owners,omitempty"`
	// ReachedBy is absent when no name of the package that others can name, and that is declared as it was, uses this one.
	ReachedBy []string `json:"reached_by,omitempty"`
}

// usesDocument has the uses of a declaration that was removed as they were at the revision, and those that are left of it.
type usesDocument struct {
	AtRevision bool           `json:"at_revision"`
	Found      []userDocument `json:"found"`
	// OfParts is how many are of a part that was removed or changed too, and are found only there.
	OfParts int            `json:"told_under_parts"`
	Left    []userDocument `json:"left_without_declaration"`
	// LiteralsUnder is absent but for a removed field whose struct has literals with no keys: those are not in Left.
	LiteralsUnder string `json:"literals_with_no_keys_told_under,omitempty"`
}

type userDocument struct {
	Package    namedDocument `json:"package"`
	References []useDocument `json:"references"`
}

// useDocument is a reference with the declaration that it is made in, absent when it is in none.
type useDocument struct {
	referenceDocument
	In string `json:"in,omitempty"`
	// Unkeyed is absent when it is false.
	Unkeyed bool `json:"is_in_literal_with_no_keys,omitempty"`
}

type unknownDocument struct {
	Limits      []string              `json:"limits"`
	NotCompared []notComparedDocument `json:"files_not_compared"`
	Broken      []brokenDocument      `json:"files_not_read_whole"`
	Unversioned []notComparedDocument `json:"files_with_no_earlier_version"`
	Elsewhere   int                   `json:"files_changed_elsewhere"`
	// Structs changed only for a literal with no keys, and none was found.
	Structs []memberDocument `json:"structs_with_no_literal_found"`
	// Rearranged, Tagged and Promoted may break a user that no list of uses has.
	Rearranged []memberDocument `json:"structs_with_other_order_or_more_fields"`
	Tagged     []memberDocument `json:"fields_with_another_tag"`
	Promoted   []memberDocument `json:"new_members_among_embedded_types"`
	// OtherPlatform and BehindTags are how many files of the project were not read, whose uses are in no list.
	OtherPlatform int `json:"files_for_other_platforms"`
	BehindTags    int `json:"files_behind_build_tags"`
	// AtRevision are the notes about the revision that those of the manifest do not have.
	AtRevision []unseenDocument `json:"notes_of_revision"`
}

type memberDocument struct {
	Directory string `json:"directory"`
	Name      string `json:"name"`
}

type notComparedDocument struct {
	Reason review.Reason `json:"reason"`
	Files  []string      `json:"files"`
}

type brokenDocument struct {
	File       string `json:"file"`
	AtRevision bool   `json:"at_revision"`
	// Line is absent for a file that could not be opened.
	Line  int    `json:"line,omitempty"`
	Error string `json:"error"`
}

// Write writes the document at once, indented and with a line break at the end.
func (r ReviewJSON) Write(w io.Writer) error {
	commands, _ := r.testCommands(r.Tests.Packages)
	files := func(each review.NotCompared) notComparedDocument { return notComparedDocument(each) }
	return writeIndented(w, reviewDocument{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: r.Version,
		Revision:        r.sinceDocument(),
		Issues:          r.issuesDocument(),
		Owners:          r.ownersDocument(),
		Found:           foundDocument{listOf(r.Packages, r.reviewedOf)},
		Tests: testsDocument{
			Note: noTestWasRun, Packages: listOf(r.Tests.Packages, r.candidateOf), Commands: listOf(commands, commandLine.document),
			Without: listOf(r.Tests.Without, neighbourNamed), Unread: listOf(r.Tests.Unread, neighbourNamed),
			Files: listOf(r.Tests.Files, testFileOf), Reached: r.reachedDocument(),
		},
		Declared: r.declaredDocument(), Decided: r.decidedDocument(),
		Unknown: unknownDocument{
			Limits:      r.limits(),
			NotCompared: listOf(r.Unknown.NotCompared, files),
			Broken:      listOf(r.Unknown.Broken, func(each review.Broken) brokenDocument { return brokenDocument(each) }),
			Unversioned: listOf(r.Unknown.Unversioned, files),
			Elsewhere:   r.Unknown.Elsewhere,
			Structs:     listOf(r.Unknown.Structs, memberOf),
			Rearranged:  listOf(r.Unknown.Rearranged, memberOf), Tagged: listOf(r.Unknown.Tagged, memberOf), Promoted: listOf(r.Unknown.Promoted, memberOf),

			OtherPlatform: r.Unknown.OtherPlatform,
			BehindTags:    r.Unknown.BehindTags,
			AtRevision:    noteDocuments(r.notesOfRevision(), r.namesOfRevision()),
		},
		Manifest: manifestOf(r.Unknown.Manifest),
	})
}

func (r Review) revisionDocument() revisionDocument {
	revision := revisionDocument{Name: r.Revision, Commit: r.Commit, IsAncestor: r.Parted == nil}
	if r.Parted != nil {
		revision.Base = r.Parted.At
	}
	return revision
}

func (r Review) sinceDocument() sinceDocument {
	document := sinceDocument{revisionDocument: r.revisionDocument()}
	if command := r.fromMergeBase(); command != nil {
		is := command.document()
		document.Command = &is
	}
	return document
}

func testFileOf(file review.TestFile) testFileDocument {
	return testFileDocument{file.Path, changeOfFile(file)}
}

func (r Review) reviewedOf(pkg review.Package) reviewedDocument {
	document := reviewedDocument{
		Package: namedDocument{ImportPath: pkg.ImportPath, Directory: pkg.Directory},
		Name:    pkg.Name, Was: pkg.Was, Is: pkg.Is, Command: pkg.Command, Files: pkg.Files,
		Declarations: listOf(pkg.Declarations, r.declaredOf), Audience: pkg.Audience, HasUnfollowed: hasUnseenChange(pkg),
	}
	if pkg.IsTouched() {
		document.Dependents = &dependentsDocument{listOf(pkg.Dependents, neighbourNamed), listOf(pkg.Further, neighbourNamed)}
	}
	return document
}

func (r Review) candidateOf(candidate review.Candidate) candidateDocument {
	return candidateDocument{
		Package: namedDocument(candidate.Neighbour), Changed: candidate.Changed, Imports: listOf(candidate.Imports, neighbourNamed),
		Uses: listOf(candidate.Uses, usedNames), IsRun: r.isRun(candidate),
	}
}

// isRun says whether a command has the candidate.
func (r Review) isRun(candidate review.Candidate) bool {
	return !candidate.NotBuilt && canBeShown(r.fromHere(candidate.Directory))
}

func usedNames(used review.Used) usedDocument {
	return usedDocument{namedDocument(used.Neighbour), used.Names}
}

func assertedNames(asserted review.Asserted) assertedDocument {
	return assertedDocument{usedNames(asserted.Used), asserted.By}
}

func (r Review) reachedDocument() *reachedDocument {
	if len(r.Tests.Reached) == 0 {
		return nil
	}
	commands, _ := r.testCommands(r.candidatesReached())
	return &reachedDocument{
		Notes: r.notesOfReached(), Commands: listOf(commands, commandLine.document),
		Packages: listOf(r.Tests.Reached, func(each review.ReachedCandidate) reachedCandidateDocument {
			return reachedCandidateDocument{namedDocument(each.Neighbour), listOf(each.MayUse, usedNames), listOf(each.Asserts, assertedNames), each.Steps, r.isRun(each.Candidate)}
		}),
	}
}

// notesOfReached are how to take the candidates that were reached.
func (r Review) notesOfReached() []string {
	notes := []string{weakerEvidence + "."}
	if slices.ContainsFunc(r.Tests.Reached, func(each review.ReachedCandidate) bool { return len(each.Asserts) > 0 }) {
		notes = append(notes, ofAsserting)
	}
	if most := r.mostOfProject(); most != "" {
		notes = append(notes, most)
	}
	return notes
}

func neighbourNamed(neighbour review.Neighbour) namedDocument { return namedDocument(neighbour) }

func (r Review) declaredOf(declaration review.Declaration) declaredDocument {
	document := declaredDocument{
		Name: declaration.Name, Kind: declaration.Kind, Change: declaration.Change, Visible: declaration.Visible,
		File: declaration.File, Line: declaration.Line, Unkeyed: declaration.Unkeyed, NoStruct: declaration.NoStruct, Owners: r.ownedNameOf(declaration),
		ReachedBy: declaration.ReachedBy,
	}
	if uses := declaration.Uses; uses != nil {
		document.Uses = &usesDocument{
			AtRevision: declaration.Change == review.Removed, Found: listOf(uses.Found, userOf), OfParts: uses.OfParts, Left: listOf(uses.Left, userOf),
			LiteralsUnder: uses.LiteralsUnder,
		}
	}
	return document
}

func userOf(user review.User) userDocument {
	return userDocument{Package: namedDocument(user.Neighbour), References: listOf(user.References, useOf)}
}

func useOf(each review.Reference) useDocument {
	return useDocument{referenceOf(each.Reference), each.In, each.Unkeyed}
}

func memberOf(named review.Named) memberDocument { return memberDocument(named) }
