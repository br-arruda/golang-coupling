package analysis

import (
	"maps"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// unparsedNames is what the versions that could not be parsed may hide of the names of a package.
type unparsedNames struct {
	// after is what the files exported once they could be parsed again.
	after offer
	// mayHaveOne says that a declaration of today may have got its name in one of these versions.
	mayHaveOne bool
	// doubts are of each commit, the last one first.
	doubts []doubt
	// named are the names that the commits seen so far may hide.
	named map[string]string
}

// lookFor looks at a commit that left a version that cannot be parsed: a name may be hidden there when one that others use
// is in the files after these versions and not before them, and another is before them and no longer after.
func (u *unparsedNames) lookFor(before, after offer, used namesOfToday) {
	came, went := false, false
	for name := range used {
		came = came || u.after[name] != nil && before[name] == nil
	}
	for name := range before {
		went = went || u.after[name] == nil && after[name] == nil
	}
	u.mayHaveOne = u.mayHaveOne || came && went
}

// doubt is what a commit may have changed of a package in versions of files that could not be parsed, by the names of then.
type doubt struct {
	// declared are those that one of these files declares in its last version before them that could be parsed, or in the
	// first one after them. What neither has is declared in another file, and a change of it is seen there.
	declared map[string]string
	// named are those that may have got their name in these versions, so that an earlier commit may have changed them under
	// another one.
	named map[string]string
}

// brokenFile is a file with versions that cannot be parsed, one after the other.
type brokenFile struct {
	commits []int
	// after is what it exported once it could be parsed again, nothing when it never could.
	after map[string]string
}

// doubtsOf gives the doubt of each commit, which are in order from the last one back.
func (e exportsOfTexts) doubtsOf(commits [][]churn.FileChange) []doubt {
	doubts, open := make([]doubt, len(commits)), map[string]*brokenFile{}
	leave := func(file *brokenFile, declared map[string]string) {
		for _, at := range file.commits {
			doubts[at].declared = joined(doubts[at].declared, declared)
		}
	}
	for at, files := range commits {
		for _, each := range files {
			isBefore, isAfter := e.isUnparsed(each.Before), e.isUnparsed(each.After)
			if !isBefore && !isAfter {
				continue
			}
			file := open[each.Path]
			if file != nil && !isAfter { // what broke it before the repair that was last seen is in no commit, as in one of a merge
				leave(file, file.after)
			}
			if file == nil || !isAfter {
				file = &brokenFile{}
				open[each.Path] = file
			}
			file.commits = append(file.commits, at)
			if !isAfter {
				file.after = e.sideOf(each.After, files, true)
			}
			if !isBefore {
				before := e.sideOf(each.Before, files, false)
				leave(file, joined(before, file.after))
				doubts[at].named = joined(doubts[at].named, without(file.after, before))
				delete(open, each.Path)
			}
		}
	}
	for _, file := range open { // it could not be parsed since before the window
		leave(file, file.after)
	}
	return doubts
}

// sideOf is what a file exports on one side of the versions that cannot be parsed. When the commit removes the file, or adds
// it, that is what the other files of the commit get, or lose: another file may have taken its place.
func (e exportsOfTexts) sideOf(version churn.Version, files []churn.FileChange, isAfter bool) map[string]string {
	if version != "" {
		return e[version]
	}
	var before, after map[string]string
	for _, each := range files {
		before, after = joined(before, e[each.Before]), joined(after, e[each.After])
	}
	if isAfter {
		return without(after, before)
	}
	return without(before, after)
}

func (e exportsOfTexts) isUnparsed(version churn.Version) bool {
	return version != "" && e[version] == nil
}

func joined(one, other map[string]string) map[string]string {
	all := map[string]string{}
	maps.Copy(all, one)
	maps.Copy(all, other)
	return all
}

func without(some, others map[string]string) map[string]string {
	left := maps.Clone(some)
	maps.DeleteFunc(left, func(name, _ string) bool { return others[name] != "" })
	return left
}

// doubtful are the declarations of today that an uncertain commit may have changed, in a version that cannot be parsed or
// under a name that a later one hides, and those that stand for one of that version.
func (u *unparsedNames) doubtful(at int, used namesOfToday, declared *standing) []string {
	var names []string
	for name, today := range used {
		if declared.reaches(name, u.doubts[at].declared) || u.mayHaveOne && u.named[name] != "" {
			names = append(names, today)
		}
	}
	u.named = joined(u.named, u.doubts[at].named)
	return inOrder(names)
}
