package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/manifest"
	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// Review is the text that tells what a change does to the declarations of each package. What was found in the code comes
// first, and what is not known is apart from it.
type Review struct {
	*review.Review
	// Issues compares those of now with those of the revision, as a comparison prints them, and is nil when they were not
	// compared. CoChanges are the pairs of files of now that changed together.
	Issues    *Comparison
	CoChanges []balance.CoChange
	// Owners are those of the files that the change is about, and nil when nobody looked for them.
	Owners *ownership.Told
	// Path is the analyzed one as the person typed it, for the commands of this tool that the text may give, and Directory the one that
	// it stands for, for those of another. Both are "." or empty for where the command was started.
	Path, Directory string
	// Flags are those that the person gave and that change what is judged, with their values, for the same commands.
	Flags []string
	// ContextFlags are those that say where the declared rules are, for the commands that tell a review.
	ContextFlags []string
	// All names what no other package sees and every file, in place of their number.
	All bool
	// BlindSpots asks for the description of each blind spot, in place of their number.
	BlindSpots bool
}

// limitsOfUses are what no list of uses tells, each a sentence.
var limitsOfUses = []string{
	"Uses were looked for by name, in the files of the other packages that an analysis reads. No use found is no proof that a change is " +
		"safe: a user may be hidden in a test, in a generated file, in a file for another platform or behind a build tag, or in a " +
		"module outside the project, and so may be a type that satisfies an interface without a word of it, and a value that is reached only as an interface.",
	"Under a name are the uses of its parts too, whether or not these changed, so a list of uses may be wider than the change.",
}

// limitsOfTexts are what no comparison of the declarations tells, each a sentence.
var limitsOfTexts = []string{
	"The declarations were compared by their texts, by the package that each name in them is of and, where the reading tells them, by the " +
		"type of a variable and by the value of a constant. These are not told: a variable with the text that it had, when the type of its " +
		"value was not found, unless a length in it or the type of what it names is another; a declaration of a package with no changed " +
		"file, though it may rest on what changed in another, as the length of an array does on a constant; and a file that a build line now keeps from some systems.",
	"A value of a type that is not exported may reach another package as an interface: what the type declares is then told as " +
		"not visible, though the interface may call it.",
	"What a change of a type does to these is not told: whether its values can still be compared with == or be a key of a map, " +
		"whether it can still be converted to another struct type, and the layout that unsafe and encoding/binary see.",
}

// limits are the sentences that hold for this review.
func (r Review) limits() []string {
	limits := slices.Clone(limitsOfTexts)
	if slices.ContainsFunc(r.Packages, review.Package.IsTouched) {
		limits = slices.Concat(limitsOfUses, limits)
	}
	if r.IsFollowed {
		limits = append(limits, limitOfFollowing)
	}
	limits = append(limits, r.limitsOfUncompared()...)
	if r.hasTests() && r.IsFollowed {
		limits = append(limits, limitOfTestsFollowed)
	} else if r.hasTests() {
		limits = append(limits, limitOfTests)
	}
	return append(limits, r.limitsOfDeclared()...)
}

// limitsOfDeclared are those of what a person declared, and are told also when no changed file was compared.
func (r Review) limitsOfDeclared() []string {
	var limits []string
	if r.ownedSay() {
		limits = append(limits, limitOfOwners)
	}
	if r.Shared != nil {
		limits = append(limits, limitOfRules)
	}
	if r.Decided != nil {
		limits = append(limits, limitOfDecisions)
	}
	return limits
}

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (r Review) Write(w io.Writer) error {
	closing := Summary{Manifest: r.Unknown.Manifest, BlindSpots: r.BlindSpots}
	return writeText(w, joined("\n",
		r.heading(), aboutShells(r.commands()), r.parted(), r.issues(), r.owners(), "Found in the Code:\n"+r.found(), joined("\n", listOf(r.Packages, r.changesOf)...), r.same(), r.tests(), r.rules(), r.decisions(),
		r.notKnown(), closing.notAnalyzed(plain, section("Notes of "+r.since()+":", noteLines(plain, r.notesOfRevision())...)),
	))
}

// notesOfRevision are those of how the issues of now were found at the revision, and those of what was read of it.
func (r Review) notesOfRevision() []manifest.Note {
	if r.Issues == nil {
		return r.Unknown.AtRevision
	}
	return append(r.Issues.Baseline.notesOfPairs(r.Issues.Summary, func(in manifest.Naming) string { return in.Name(r.Revision) }), r.Unknown.AtRevision...)
}

// namesOfRevision are all those of its notes that write only the first.
func (r Review) namesOfRevision() map[string][]string {
	if r.Issues == nil {
		return nil
	}
	return r.Issues.Baseline.Manifest.Names
}

func (r Review) heading() string {
	return linesOf("Review of a Change: "+legible.Name(r.Name), strings.Repeat("═", 59),
		fmt.Sprintf("From: %s (commit %s)", r.since(), ShortCommit(r.Commit)),
		"To: the working tree, with what is staged, what is not and the new files")
}

// since is the revision as a text for a person has it.
func (r Review) since() string { return legible.Name(r.Revision) }

// parted warns that the revision has commits of its own, and gives the command that leaves them out.
func (r Review) parted() string {
	if r.Parted == nil {
		return ""
	}
	warning := fmt.Sprintf("%[1]s is no ancestor of HEAD, so what %[1]s gained since the two parted reads here as undone. ", r.since())
	switch {
	case r.Parted.IsCut:
		return warning + "The commit where they did is not known, because this is a shallow clone; fetch the whole history with " +
			"`git fetch --unshallow`.\n"
	case r.Parted.At == "":
		return warning + "They have no commit in common to compare with.\n"
	default:
		return warning + "To review only what was done since then:\n  " + r.shown(r.sinceTheyParted()) + "\n"
	}
}

// sinceTheyParted reviews only what was done since the revision and HEAD parted.
func (r Review) sinceTheyParted() *commandLine {
	r.Flags = slices.Concat(r.Flags, r.ContextFlags)
	return r.command(ShortCommit(r.Parted.At), "--changed-since")
}

// commands are all those that the text shows.
func (r Review) commands() []commandLine {
	all, _ := r.testCommands(r.Tests.Packages)
	more, _ := r.testCommands(r.candidatesReached())
	all = append(all, more...)
	if command := r.fromMergeBase(); command != nil {
		all = append(all, *command)
	}
	if command := r.gateCommand(); r.Issues != nil && command != nil {
		all = append(all, *command)
	}
	return all
}

// fromMergeBase is the command that reviews only what was done since the revision parted from what is checked out, nil when it did
// not, when nobody knows where, or when it cannot be shown.
func (r Review) fromMergeBase() *commandLine {
	if r.Parted == nil || r.Parted.At == "" || r.Parted.IsCut {
		return nil
	}
	return r.sinceTheyParted()
}

// command is one of this program about the same path, with these flags for this revision, or nil when a word cannot be shown.
func (r Review) command(revision string, flags ...string) *commandLine {
	command := commandLine{arguments: slices.Concat([]string{"golang-coupling"}, flags, []string{revision}, r.Flags)}
	if r.Path != "" && r.Path != "." {
		command.arguments = append(command.arguments, NotAFlag(r.Path))
	}
	if slices.ContainsFunc(command.arguments, func(word string) bool { return !canBeShown(word) }) {
		return nil
	}
	return &command
}

// shown is the line of a command, or why there is none.
func (r Review) shown(command *commandLine) string {
	switch {
	case command != nil:
		return command.String()
	case !canBeShown(r.Path):
		return "No command is shown, as the path " + legible.Name(r.Path) + " has a character that cannot be written in one."
	case !canBeShown(r.Revision):
		return "No command is shown, as the revision " + r.since() + " has a character that cannot be written in one."
	case slices.ContainsFunc(r.Flags, func(word string) bool { return !canBeShown(word) }):
		return "No command is shown, as the name of the configuration has a character that cannot be written in one."
	default:
		return "No command is shown, as the name of the file of --context has a character that cannot be written in one."
	}
}

// changeWords are how a list, a count and a declaration tell each change.
var changeWords = map[review.Change]struct{ title, count, one string }{
	review.Added:   {"Added:", "added", "added"},
	review.Removed: {"Removed:", "removed", "removed"},
	review.Visible: {"Changed in what other packages see:", "changed in what other packages see", "changed"},
	review.Unsure: {"Changed, or what it rests on did, and whether other packages can see it is not known, as its type, its value or a length in it was not found on both sides:",
		"changed, and whether other packages can see it is not known", "changed"},
	review.Inside: {"Changed only inside:", "changed only inside", "changed"},
}

// found counts the declarations, or says in a sentence that there is none.
func (r Review) found() string {
	var all []review.Declaration
	packages := 0
	for _, each := range r.Packages {
		all = append(all, each.Declarations...)
		if len(each.Declarations) > 0 {
			packages++
		}
	}
	if len(all) == 0 {
		return r.nothingFound()
	}
	where := numbered(packages, "%d package", "%d packages")
	if packages < len(r.Packages) {
		where = fmt.Sprintf("%d of the %d packages whose files were compared", packages, len(r.Packages))
	}
	title := numbered(len(all), "%d declaration is not as it was", "%d declarations are not as they were") + " at " + r.since() + ", in " + where + ":"
	var lines []string
	for _, change := range review.Changes {
		count, seen := 0, 0
		for _, each := range all {
			if each.Change == change {
				count++
				if each.Visible {
					seen++
				}
			}
		}
		if count == 0 {
			continue
		}
		line := fmt.Sprintf("- %s: %d", changeWords[change].count, count)
		if change == review.Added || change == review.Removed {
			line += fmt.Sprintf(" (%d of them visible to other packages)", seen)
		}
		lines = append(lines, line)
	}
	return section(title, lines...)
}

// nothingFound tells a change that touches no declaration from no change.
func (r Review) nothingFound() string {
	nothing := "Nothing changed"
	if len(r.Unknown.Unversioned) > 0 {
		nothing += " in what git tells"
	}
	switch {
	case len(r.Packages) > 0:
		return "None in what was read: every declaration is as it was at " + r.since() + ".\n"
	case len(r.Unknown.NotCompared)+len(r.Unknown.Broken) > 0:
		return "None in what was read: no file that was compared changed.\n"
	case r.Unknown.Elsewhere > 0:
		return nothing + ": no file of the analyzed directory is otherwise than at " + r.since() + ".\n"
	default:
		return nothing + ": no file is otherwise than at " + r.since() + ".\n"
	}
}

// titleOf names a package by its directory, with what is not usual of it.
func titleOf(pkg review.Package) string {
	var about []string
	if pkg.Was != "" {
		about = append(about, fmt.Sprintf("package %s, which was %s", pkg.Name, pkg.Was))
	}
	switch pkg.Is {
	case review.Added:
		about = append(about, "a new package")
	case review.Removed:
		about = append(about, "the package is gone")
	}
	if pkg.Command {
		about = append(about, "a command, which no package imports")
	}
	name := directoryName(pkg.Directory)
	if len(about) == 0 {
		return name
	}
	return name + " (" + strings.Join(about, "; ") + ")"
}

// changesOf lists the declarations of a package that are not as they were, nothing when all are.
func (r Review) changesOf(pkg review.Package) string {
	var parts []string
	for _, change := range review.Changes {
		var lines []string
		for _, each := range pkg.Declarations {
			if each.Visible && each.Change == change {
				lines = append(lines, fmt.Sprintf("- %s (%s) - %s", each.Name, each.Kind, r.placeOf(each)))
				lines = append(lines, r.usesOf(each)...)
				lines = append(lines, r.reachedBy(each.ReachedBy)...)
			}
		}
		parts = append(parts, listBelow(changeWords[change].title, lines...))
	}
	parts = append(parts, r.crossings(pkg), r.unseen(pkg), r.reach(pkg))
	if list := joined("", parts...); list != "" {
		return titleOf(pkg) + "\n" + list
	}
	return ""
}

func (r Review) placeOf(declaration review.Declaration) string {
	return placeOf(declaration.File, declaration.Line) + r.atRevision(declaration.Change == review.Removed)
}

// atRevision marks a place that is of the files of the revision, and not of those of now.
func (r Review) atRevision(isThere bool) string {
	if !isThere {
		return ""
	}
	return " at " + r.since()
}

// listBelow is a title in the part of a package, with its lines below it, or nothing when there is none.
func listBelow(title string, lines ...string) string {
	if len(lines) == 0 {
		return ""
	}
	return "  " + title + "\n    " + strings.Join(lines, "\n    ") + "\n"
}

// unseen tells what the package declares for itself: how many, or each when all are asked for.
func (r Review) unseen(pkg review.Package) string {
	const title = "Not visible to other packages:"
	var lines, counts, reachedBy []string
	for _, change := range review.Changes {
		count := 0
		for _, each := range pkg.Declarations {
			if !each.Visible && each.Change == change {
				lines = append(lines, fmt.Sprintf("- %s (%s), %s - %s", each.Name, each.Kind, changeWords[change].one, r.placeOf(each)))
				if r.All {
					lines = append(lines, r.reachedBy(each.ReachedBy)...)
				}
				reachedBy = append(reachedBy, each.ReachedBy...)
				count++
			}
		}
		if count > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", count, changeWords[change].one))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if r.All {
		return listBelow(title, lines...)
	}
	slices.Sort(reachedBy)
	return "  " + title + " " + strings.Join(counts, ", ") + " — see --all\n" + linesOf(listOf(r.reachedBy(slices.Compact(reachedBy)), func(line string) string { return "  " + line })...)
}

// reachedBy tells the names of the package that use what changed, by themselves or through others, below what is told of it.
func (r Review) reachedBy(names []string) []string {
	if len(names) == 0 {
		return nil
	}
	return []string{"  Reached inside the package by names that are declared as they were and may behave otherwise: " + r.first(names)}
}

// same lists the packages whose files changed in nothing that they declare.
func (r Review) same() string {
	var lines []string
	for _, each := range r.Packages {
		if len(each.Declarations) == 0 {
			lines = append(lines, "- "+titleOf(each)+": "+r.first(each.Files))
		}
	}
	return section("Compared, with no difference in what they declare:", lines...)
}

// maxFiles is how many files of a list are named.
const maxFiles = 5

// first names the first files of a list and how many more there are, or all when they are asked for.
func (r Review) first(files []string) string { return r.firstOf(listOf(files, legible.Name)) }

// firstOf is first for what is already written so that a person can read it.
func (r Review) firstOf(parts []string) string {
	if more := len(parts) - maxFiles; more > 0 && !r.All {
		return strings.Join(parts[:maxFiles], ", ") + fmt.Sprintf(" and %d more — see --all", more)
	}
	return strings.Join(parts, ", ")
}

// reasonWords are how a number of files that were not compared is told, for one and for many.
var reasonWords = map[review.Reason][2]string{
	review.Tests:         {"%d test file", "%d test files"},
	review.TestSupport:   {"%d file of a package that is test support", "%d files of packages that are test support"},
	review.Generated:     {"%d generated file", "%d generated files"},
	review.NotGo:         {"%d file that is not Go", "%d files that are not Go"},
	review.NotBuilt:      {"%d file for another platform", "%d files for another platform"},
	review.BehindTag:     {"%d file behind a build tag", "%d files behind a build tag"},
	review.Excluded:      {"%d file that the configuration leaves out", "%d files that the configuration leaves out"},
	review.NotCheckedOut: {"%d file that is not in this checkout, which is sparse", "%d files that are not in this checkout, which is sparse"},
	review.NeverRead:     {"%d file in a directory that Go leaves out", "%d files in directories that Go leaves out"},
	review.Links:         {"%d link in the place of a file", "%d links in the place of files"},
	review.Submodules:    {"%d submodule", "%d submodules"},
	review.Filtered:      {"%d file that may be as it was, which only a filter of git tells", "%d files that may be as they were, which only a filter of git tells"},
	review.InNoModule:    {"%d file in no module", "%d files in no module"},
	review.InMixedPlace:  {"%d file of a directory with more than one package", "%d files of directories with more than one package"},
	review.InClosedPlace: {"%d file of a directory that could not be read", "%d files of directories that could not be read"},
}

// unversionedWords are those of the files that have no earlier version.
var unversionedWords = map[review.Reason][2]string{
	review.Ignored:    {"%d file that git ignores", "%d files that git ignores"},
	review.Links:      {"%d file behind a link", "%d files behind links"},
	review.Submodules: {"%d file in a repository of its own, as a submodule is", "%d files in repositories of their own, as a submodule is"},
}

// counted tells each number of files in the words of its reason, with their names.
func (r Review) counted(files []review.NotCompared, words map[review.Reason][2]string) []string {
	return listOf(files, func(each review.NotCompared) string {
		return "- " + numbered(len(each.Files), words[each.Reason][0], words[each.Reason][1]) + ": " + r.first(each.Files)
	})
}

// limitsOfUncompared are those of the changed Go files that were not compared, tests aside.
func (r Review) limitsOfUncompared() []string {
	if slices.ContainsFunc(r.Uncompared(nil), func(each review.Uncompared) bool { return each.Reason != review.NotGo }) {
		return []string{limitOfUncompared}
	}
	return nil
}

// notKnown lists what the review does not know of the change, and is nothing when nothing changed.
func (r Review) notKnown() string {
	unknown := r.Unknown
	parts := append(r.limitsOfUncompared(), r.limitsOfDeclared()...)
	if len(r.Packages) > 0 {
		parts = r.limits()
		if len(unknown.NotCompared)+len(unknown.Broken) == 0 {
			every := "Every changed file was compared."
			if len(unknown.Unversioned) > 0 {
				every = "Every file that git tells as changed was compared."
			}
			parts = append(parts, every)
		}
	}
	for i := range parts {
		parts[i] = "  " + parts[i] + "\n"
	}
	parts = append(parts,
		listBelow("Changed files that were not compared:", r.counted(unknown.NotCompared, reasonWords)...),
		listBelow("Changed files that could not be read whole, so what they declare was not compared:", listOf(unknown.Broken, r.broken)...),
		listBelow("Go files that an analysis reads and that have no earlier version here, so whether they changed is not known:",
			r.counted(unknown.Unversioned, unversionedWords)...),
	)
	parts = append(parts, r.ownersNotKnown(), listBelow("Structs of which the number, the order or the types of the fields changed, which a literal with no keys depends on. "+
		"None was found in what was read, and whether there is one elsewhere is not known:",
		listOf(unknown.Structs, namedLine)...),
		listBelow("Structs with their fields in another order or with a field more. A struct with no name that another package writes out with "+
			"the fields as they were can no longer be assigned to them, and no use shows it:", r.firstLines(listOf(unknown.Rearranged, namedLine))...),
		listBelow("Fields with another tag. What reads the tags as the program runs, as encoding/json does, may read and write them under "+
			"another name or in another way, and a struct with no name that another package writes out without that tag can no longer be assigned "+
			"to them. No use shows it:", r.firstLines(listOf(unknown.Tagged, namedLine))...),
		listBelow("Types with a new field or method that another type embeds, or that embed one. Where a type gets the same name from two "+
			"places, a use of it may no longer compile or may mean another one, and no use shows it:", r.firstLines(listOf(unknown.Promoted, namedLine))...))
	if unknown.Elsewhere > 0 {
		parts = append(parts, "  "+numbered(unknown.Elsewhere, "%d file that changed outside the analyzed directory was not looked at.",
			"%d files that changed outside the analyzed directory were not looked at.")+"\n")
	}
	if list := joined("", parts...); list != "" {
		return "Not Known:\n" + list
	}
	return ""
}

func namedLine(each review.Named) string {
	return "- " + each.Name + " - " + directoryName(each.Directory)
}

func (r Review) broken(file review.Broken) string {
	place := legible.Name(file.File)
	if file.Line > 0 {
		place = placeOf(file.File, file.Line)
	}
	return "- " + place + r.atRevision(file.AtRevision) + ": " + legible.Words(file.Error)
}
