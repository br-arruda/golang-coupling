package manifest

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestTheManifestHasEveryNameOfANoteThatHasOnlyTheFirst(t *testing.T) {
	names := []string{"g", "b", "a", "c", "d", "e", "f"}
	facts := Facts{
		NotBuilt: names, Submodules: names, SubmodulesUnused: names, InSubmodules: names, PackagesNotRead: names, BehindGoMod: names, NotSearched: names, ModulesNotFound: names, Published: names, ModulesUnused: names, Excluded: names, ExcludedNotFound: names, Unreadable: names, Closed: names, Mixed: names, NotParsed: names, NotParsedUnused: names, ForNewerGo: names, OutsideModules: names, TestSupport: names, MayBeTestSupport: names, SharingPath: names, Undecided: names, Outside: names, TypeErrors: names, NeedTests: names, ManyPrograms: names, Unchecked: names,
		ImportCycles: names, Untied: names, UntiedNames: 9, UntiedAlone: names, UntiedAloneNames: 9, Missing: names, MissingNames: 9, Unmatched: names, RulesUnmatched: names, RulesRemoved: names, UnknownVolatility: names,
	}
	for _, directory := range names { // the note names the directories of these files
		facts.NotCheckedOut = append(facts.NotCheckedOut, directory+"/1.go", directory+"/2.go")
		facts.Refused = append(facts.Refused, RefusedRepository{Name: directory}, RefusedRepository{Name: directory, IsOfAnotherOwner: true}, RefusedRepository{Name: directory, Unasked: NoGit, IsSparse: true})
	}

	got := New(facts)

	var cut []string
	for _, note := range got.Notes {
		if strings.Contains(note.Text, "and 2 more") {
			cut = append(cut, note.Name)
			if want := []string{"a", "b", "c", "d", "e", "f", "g"}; !slices.Equal(got.Names[note.Name], want) {
				t.Errorf("of %s the names are %q, want %q", note.Name, got.Names[note.Name], want)
			}
		}
	}
	if len(cut) != 40 || len(got.Names) != len(cut) {
		t.Errorf("the notes that are cut are %q and those with names are %q, want the same forty", cut, slices.Sorted(maps.Keys(got.Names)))
	}
}

func TestANoteThatHasAllItsNamesHasNoOtherList(t *testing.T) {
	if got := New(Facts{NotBuilt: []string{"a", "b", "c", "d", "e", "f"}[:5]}).Names; len(got) != 0 {
		t.Errorf("the names are %q, want none", got)
	}
}
