package manifest

import (
	"slices"
	"strings"
)

// RefusedRepository is one below the analyzed directory of which git tells nothing.
type RefusedRepository struct {
	// Name is the path of its directory from the analyzed directory, with "/".
	Name string
	// IsOfAnotherOwner says that git takes it as one of another person, and Words are those of git.
	IsOfAnotherOwner bool
	Words            string
	// IsSparse says that its checkout is sparse.
	IsSparse bool
}

// refusal is why git refuses a repository, and what a person can do about it.
type refusal struct{ why, remedy string }

// ofAnotherOwner tells the repositories that git takes as those of another person. Git has a setting to have them read.
func ofAnotherOwner(facts Facts, unknown lost) string {
	const setting = "`git config --global --add safe.directory <path>`"
	return refused(refusedFor(facts, true), unknown,
		refusal{"which takes it as one of another owner", "if you trust its owner, run " + setting + " with its whole path as the <path>"},
		refusal{"which takes them as those of another owner", "if you trust their owner, run " + setting + " for each, with its whole path as the <path>"})
}

// refusedForMore tells those that git refuses for another reason, which are its words. They are those of the first one.
func refusedForMore(facts Facts, unknown lost) string {
	repositories := refusedFor(facts, false)
	if len(repositories) == 0 {
		return ""
	}
	const remedy = "correct what git says and run the command again"
	said := onOneLine(repositories[0].Words)
	return refused(repositories, unknown,
		refusal{"for a reason of its own: " + said, remedy}, refusal{"for a reason of its own, of the first: " + said, remedy})
}

// refused tells these repositories, with the refusal of one and that of many.
func refused(repositories []RefusedRepository, unknown lost, one, many refusal) string {
	var sparse []string
	for _, each := range repositories {
		if each.IsSparse {
			sparse = append(sparse, each.Name)
		}
	}
	const follows = " not checked out is not known, and what is there was read as code of the project; "
	if len(sparse) > 0 {
		lacks := " sparse, so if it leaves out Go files, " + unknown.inMany + " unknown; "
		one.remedy, many.remedy = "its checkout is"+lacks+one.remedy, "the checkout of "+enumerated(sparse)+" is"+lacks+many.remedy
	}
	return listed(namesOfRefused(repositories),
		"repository below the analyzed directory {names} is refused by git, "+one.why+", so which of its files and submodules are"+follows+one.remedy,
		"repositories below the analyzed directory {names} are refused by git, "+many.why+", so which of their files and submodules are"+follows+many.remedy)
}

// refusedFor are those that git refuses for their owner, or the others, by name.
func refusedFor(facts Facts, isOfAnotherOwner bool) []RefusedRepository {
	return slices.SortedFunc(slices.Values(slices.DeleteFunc(slices.Clone(facts.Refused), func(each RefusedRepository) bool {
		return each.IsOfAnotherOwner != isOfAnotherOwner
	})), func(a, b RefusedRepository) int { return strings.Compare(a.Name, b.Name) })
}

func namesOfRefused(repositories []RefusedRepository) []string {
	var names []string
	for _, each := range repositories {
		names = append(names, each.Name)
	}
	return names
}
