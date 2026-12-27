package manifest

import (
	"cmp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// RefusedRepository is one of which git tells nothing.
type RefusedRepository struct {
	// Name is the path of its directory from the analyzed directory, with "/", and "." for the one that holds this directory.
	Name string
	// IsOfAnotherOwner says that git takes it as one of another person, and Words are those of git.
	IsOfAnotherOwner bool
	Words            string
	// IsSparse says that its checkout is sparse.
	IsSparse bool
	// Unasked is why git was not asked, NoGit, UnreadIndex or PartialClone, and empty when it was.
	Unasked NoHistory
	// IndexRemedy is what a person can do where the index is why.
	IndexRemedy string
}

// settingOfOwner is what makes git read a repository of another person.
const settingOfOwner = "`git config --global --add safe.directory <path>`"

// said are words that git may have written, in one line and between these two, and nothing in the quoted form.
func (n Naming) said(before, words, after string) string {
	if n.isQuoted {
		return ""
	}
	return before + n.words(legible.Words(onOneLine(words))) + after
}

// notAsked tells the sparse checkouts that git could not be asked about and that no other note tells.
func notAsked(facts Facts, unknown lost, in Naming) string {
	repositories := sparseNotAsked(facts)
	if len(repositories) == 0 {
		return ""
	}
	first := repositories[0]
	why, remedy := string(GitFailed)+in.said(" (", first.Words, ")"), "correct what git says and run the command again"
	switch {
	case first.IsOfAnotherOwner:
		why, remedy = "git takes its repository as one of another owner", "if you trust its owner, run "+settingOfOwner+" with its whole path as the <path>"
	case first.Unasked == NoGit:
		why, remedy = first.Words, "install git"
	case first.Unasked == PartialClone:
		why, remedy = first.Words, fetchMissing
	case first.Unasked == UnreadIndex:
		why, remedy = cmp.Or(in.said("", first.Words, ""), string(UnreadIndex)), first.IndexRemedy
	}
	end := func(of, leaves string) string {
		return ", because" + of + why + ", so if " + leaves + " Go files, " + unknown.inMany + " unknown; " + remedy
	}
	return in.listed(namesOfRefused(repositories),
		"sparse checkout {names} could not be asked which files it leaves out"+end(" ", "it leaves out"),
		"sparse checkouts {names} could not be asked which files they leave out"+end(", of the first, ", "they leave out"))
}

// sparseNotAsked are those that notAsked tells, by name. Git refuses the ones below the analyzed directory with a note of their
// own, and the note of the history says why it does not answer for the one that holds it, but where a person turned it off.
func sparseNotAsked(facts Facts) []RefusedRepository {
	return refusedWhere(facts, func(each RefusedRepository) bool {
		isTold := facts.NoHistory != "" && facts.NoHistory != TurnedOff && (each.Name == "." || each.Unasked == facts.NoHistory)
		return each.IsSparse && (each.Name == "." || each.Unasked != "") && !isTold
	})
}

// refusal is why git refuses a repository, and what a person can do about it.
type refusal struct{ why, remedy string }

// ofAnotherOwner tells the repositories that git takes as those of another person. Git has a setting to have them read.
func ofAnotherOwner(facts Facts, unknown lost, in Naming) string {
	const setting = settingOfOwner
	return refused(refusedFor(facts, true), unknown, in,
		refusal{"which takes it as one of another owner", "if you trust its owner, run " + setting + " with its whole path as the <path>"},
		refusal{"which takes them as those of another owner", "if you trust their owner, run " + setting + " for each, with its whole path as the <path>"})
}

// refusedForMore tells those that git refuses for another reason, which are its words. They are those of the first one.
func refusedForMore(facts Facts, unknown lost, in Naming) string {
	repositories := refusedFor(facts, false)
	if len(repositories) == 0 {
		return ""
	}
	const remedy = "correct what git says and run the command again"
	one, many := in.said(": ", repositories[0].Words, ""), in.said(", of the first: ", repositories[0].Words, "")
	return refused(repositories, unknown, in,
		refusal{"for a reason of its own" + one, remedy}, refusal{"for a reason of its own" + many, remedy})
}

// refused tells these repositories, with the refusal of one and that of many.
func refused(repositories []RefusedRepository, unknown lost, in Naming, one, many refusal) string {
	var sparse []string
	for _, each := range repositories {
		if each.IsSparse {
			sparse = append(sparse, each.Name)
		}
	}
	const follows = " not checked out is not known, and what is there was read as code of the project; "
	if len(sparse) > 0 {
		lacks := " sparse, so if it leaves out Go files, " + unknown.inMany + " unknown; "
		one.remedy, many.remedy = "its checkout is"+lacks+one.remedy, "the checkout of "+in.enumerated(sparse)+" is"+lacks+many.remedy
	}
	return in.listed(namesOfRefused(repositories),
		"repository below the analyzed directory {names} is refused by git, "+one.why+", so which of its files and submodules are"+follows+one.remedy,
		"repositories below the analyzed directory {names} are refused by git, "+many.why+", so which of their files and submodules are"+follows+many.remedy)
}

// refusedFor are those below the analyzed directory that git refuses for their owner, or the others, by name.
func refusedFor(facts Facts, isOfAnotherOwner bool) []RefusedRepository {
	return refusedWhere(facts, func(each RefusedRepository) bool {
		return each.Name != "." && each.Unasked == "" && each.IsOfAnotherOwner == isOfAnotherOwner
	})
}

func refusedWhere(facts Facts, isOne func(RefusedRepository) bool) []RefusedRepository {
	all := slices.DeleteFunc(slices.Clone(facts.Refused), func(each RefusedRepository) bool { return !isOne(each) })
	slices.SortFunc(all, func(a, b RefusedRepository) int { return strings.Compare(a.Name, b.Name) })
	return all
}

func namesOfRefused(repositories []RefusedRepository) []string {
	var names []string
	for _, each := range repositories {
		names = append(names, each.Name)
	}
	return names
}
