package output

import (
	"fmt"
	"go/token"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// usesOf lists, below a declaration, where the other packages of the project use it. When there is none, it says so.
func (r Review) usesOf(declaration review.Declaration) []string {
	uses := declaration.Uses
	if uses == nil {
		return nil
	}
	of := changedName{declaration.Name, !isNameable(declaration)}
	isGone, when := declaration.Change == review.Removed, ""
	if isGone {
		when = " at " + r.since()
	}
	var lines []string
	switch {
	case declaration.NoStruct:
		lines = append(lines, "  A literal with no keys was found, and the type is no longer written as a struct with fields for it to give: "+
			"whether it still compiles, and still means the same, is not told.")
	case declaration.Unkeyed:
		lines = append(lines, "  A literal with no keys depends on the number, the order and the types of its fields, and one of these is not as it was.")
	}
	switch {
	case len(uses.Found) > 0:
		lines = append(lines, fmt.Sprintf("  Used%s by %s, %s:", when,
			numbered(len(uses.Found), "%d package", "%d packages"), numbered(referencesOf(uses.Found), "%d time", "%d times")))
		lines = append(lines, of.users(uses.Found)...)
	case uses.OfParts > 0, len(uses.Left) > 0: // a line below says it
	case of.cannotBeWritten:
		lines = append(lines, "  No other package can write this name, and no use of its methods and fields was found"+when+".")
	default:
		lines = append(lines, "  No use was found"+when+".")
	}
	if uses.OfParts > 0 {
		lines = append(lines, "  "+numbered(uses.OfParts, "%d use is of a part of it that changed too, and is told there.",
			"%d uses are of parts of it that changed too, and are told there."))
	}
	switch {
	case len(uses.Left) > 0 && !isGone:
		lines = append(lines, fmt.Sprintf("  Names that came with it, and that nothing declares any more, are still used in the working tree by %s, %s:",
			numbered(len(uses.Left), "%d package", "%d packages"), numbered(referencesOf(uses.Left), "%d time", "%d times")))
		lines = append(lines, of.users(uses.Left)...)
	case len(uses.Left) > 0:
		lines = append(lines, fmt.Sprintf("  Still used in the working tree, where nothing declares it any more, by %s, %s:",
			numbered(len(uses.Left), "%d package", "%d packages"), numbered(referencesOf(uses.Left), "%d time", "%d times")))
		lines = append(lines, of.users(uses.Left)...)
	case uses.LiteralsUnder != "":
		lines = append(lines, fmt.Sprintf("  No use that writes this name was found to be left in the working tree. "+
			"The literals of %[1]s with no keys, which write none, are told under %[1]s.", uses.LiteralsUnder))
	case isGone && declaration.Kind == coupling.TypeDeclaration && hasUnkeyed(uses.Found):
		lines = append(lines, "  No use that writes this name was found to be left in the working tree. "+
			"A literal with no keys may be left that has another name for the type.")
	case isGone && len(uses.Found) > 0:
		lines = append(lines, "  No use in the working tree was found to be left without it.")
	}
	return lines
}

// isNameable says whether another package can write the name of a declaration. It gets a value of a type that is not exported
// through something else, and then uses its methods and its fields.
func isNameable(declaration review.Declaration) bool {
	return declaration.Kind != coupling.TypeDeclaration || token.IsExported(declaration.Name)
}

// hasUnkeyed says whether a use is a value in a struct literal with no keys.
func hasUnkeyed(users []review.User) bool {
	return slices.ContainsFunc(users, func(each review.User) bool {
		return slices.ContainsFunc(each.References, func(each review.Reference) bool { return each.Unkeyed })
	})
}

func referencesOf(users []review.User) int {
	count := 0
	for _, each := range users {
		count += len(each.References)
	}
	return count
}

// changedName is the one of a declaration whose uses are listed.
type changedName struct {
	name            string
	cannotBeWritten bool
}

// users has each package with its references below it, as a trace has them. A use of a part of the name says of which.
func (n changedName) users(users []review.User) []string {
	var lines []string
	for _, each := range users {
		lines = append(lines, "    "+directoryName(each.Directory))
		for _, reference := range each.References {
			line := "      " + useLine(reference.In, reference.Reference)
			if reference.Name != n.name {
				line += ", of " + legible.Name(reference.Name)
			}
			if reference.Unkeyed {
				line += ", in a literal with no keys"
			}
			lines = append(lines, line)
		}
	}
	return lines
}

// reach tells who depends on a package of which something that it had is not as it was, and who else may use it.
func (r Review) reach(pkg review.Package) string {
	if !pkg.IsTouched() || pkg.Command {
		return ""
	}
	when, direct, further := "", len(pkg.Dependents), len(pkg.Further)
	if pkg.Is == review.Removed {
		when = " at " + r.since()
	}
	var lines []string
	switch {
	case direct == 0:
		lines = append(lines, "No other package that was read depends on it"+when+".")
	case further == 0:
		lines = append(lines, fmt.Sprintf("Packages that depend on it%s: %d directly, and none through others.", when, direct))
	case !r.All:
		lines = append(lines, fmt.Sprintf("Packages that depend on it%s: %d directly, and %d more through others — see --all", when, direct, further))
	default:
		lines = append(lines, fmt.Sprintf("Packages that depend on it%s: %d directly, and %d more through others:", when, direct, further))
		lines = append(lines, listOf(pkg.Further, func(each review.Neighbour) string { return "  - " + directoryName(each.Directory) })...)
	}
	if hasUnseenChange(pkg) {
		text := "What the changes that are not visible reach inside the package was not followed"
		if r.IsFollowed && slices.ContainsFunc(pkg.Declarations, isFollowed) {
			text = "What the changes that are not visible reach inside the package was followed by their names alone"
		}
		if direct > 0 {
			text += ". Outside it, what they reach directly is at most the " +
				numbered(direct, "%d package that depends on it directly", "%d packages that depend on it directly")
		}
		lines = append(lines, text+".")
	}
	if lacksUse(pkg) {
		lines = append(lines, r.audience(pkg.Audience))
	}
	return "  " + strings.Join(lines, "\n  ") + "\n"
}

// isFollowed says whether a declaration that no other package sees is one that was followed, in a review that follows them.
func isFollowed(declaration review.Declaration) bool {
	return !declaration.Visible && declaration.Change != review.Added && declaration.Change != review.Removed
}

// hasUnseenChange says whether a declaration that no other package sees was removed or changed.
func hasUnseenChange(pkg review.Package) bool {
	return slices.ContainsFunc(pkg.Declarations, func(each review.Declaration) bool { return !each.Visible && each.Change != review.Added })
}

// lacksUse says whether no use was found of a declaration.
func lacksUse(pkg review.Package) bool {
	return slices.ContainsFunc(pkg.Declarations, func(each review.Declaration) bool {
		return each.Uses != nil && len(each.Uses.Found)+len(each.Uses.Left)+each.Uses.OfParts == 0
	})
}

// audience says, where no use was found, who else could have one.
func (r Review) audience(of review.Audience) string {
	text := "Where no use was found: "
	switch of {
	case review.WithinInternal:
		text += "the package is below a directory internal, so the users found in what was read are all that the language allows"
	case review.RestOfModule:
		text += "the package is below a directory internal, and can have users in the rest of the module, which was not read"
	default:
		text += "the package can have users outside the project, which are not known"
	}
	var notRead []string
	platforms, behind := r.Unknown.OtherPlatform, r.Unknown.BehindTags
	if platforms > 0 {
		notRead = append(notRead, numbered(platforms, reasonWords[review.NotBuilt][0], reasonWords[review.NotBuilt][1]))
	}
	if behind > 0 {
		notRead = append(notRead, numbered(behind, reasonWords[review.BehindTag][0], reasonWords[review.BehindTag][1]))
	}
	if len(notRead) > 0 {
		were := " were"
		if platforms+behind == 1 {
			were = " was"
		}
		text += "; " + strings.Join(notRead, " and ") + were + " not read, and can have a use too"
	}
	return text + "."
}
