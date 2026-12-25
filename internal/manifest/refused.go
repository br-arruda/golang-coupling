package manifest

import "slices"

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

// ofAnotherOwner tells the repositories that git takes as those of another person. Git has a setting to have them read.
func ofAnotherOwner(facts Facts, unknown lost) string {
	const setting = "`git config --global --add safe.directory <path>`"
	return refused(facts, unknown, true,
		"which takes it as one of another owner", "which takes them as those of another owner",
		"if you trust its owner, run "+setting+" with its whole path as the <path>",
		"if you trust their owner, run "+setting+" for each, with its whole path as the <path>")
}

// refusedForMore tells those that git refuses for another reason, which are its words. They are those of the first one.
func refusedForMore(facts Facts, unknown lost) string {
	names, said := refusedNames(facts, false), ""
	for _, each := range facts.Refused {
		if !each.IsOfAnotherOwner && each.Name == names[0] {
			said = onOneLine(each.Words)
		}
	}
	const remedy = "correct what git says and run the command again"
	return refused(facts, unknown, false, "for a reason of its own: "+said, "for a reason of its own, of the first: "+said, remedy, remedy)
}

// refused tells the repositories of one of the two kinds, with why git refuses one and many, and what a person can do of each.
func refused(facts Facts, unknown lost, isOfAnotherOwner bool, whyOne, whyMany, one, many string) string {
	var sparse []string
	for _, each := range facts.Refused {
		if each.IsOfAnotherOwner == isOfAnotherOwner && each.IsSparse {
			sparse = append(sparse, each.Name)
		}
	}
	const follows = " not checked out is not known, and what is there was read as code of the project; "
	if len(sparse) > 0 {
		lacks := " sparse, so if it leaves out Go files, " + unknown.inMany + " unknown; "
		one, many = "its checkout is"+lacks+one, "the checkout of "+enumerated(sparse)+" is"+lacks+many
	}
	return listed(refusedNames(facts, isOfAnotherOwner),
		"repository below the analyzed directory {names} is refused by git, "+whyOne+", so which of its files and submodules are"+follows+one,
		"repositories below the analyzed directory {names} are refused by git, "+whyMany+", so which of their files and submodules are"+follows+many)
}

// refusedNames are the names of one of the two kinds, sorted.
func refusedNames(facts Facts, isOfAnotherOwner bool) []string {
	var names []string
	for _, each := range facts.Refused {
		if each.IsOfAnotherOwner == isOfAnotherOwner {
			names = append(names, each.Name)
		}
	}
	slices.Sort(names)
	return names
}
