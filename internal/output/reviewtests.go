package output

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// limitOfTests is what the candidates do not tell.
const limitOfTests = "Of a test file only the imports were read, and whether git tells it as changed. A package whose tests reach the change " +
	"through other packages, or through a name that is as it was, is no candidate, nor is one for a changed file that is not Go, as those of testdata and what is embedded."

// limitOfTestsFollowed is limitOfTests where what changed inside a package was followed to the code that it reaches.
var limitOfTestsFollowed = strings.Replace(limitOfTests, "whose tests reach", "whose tests alone reach", 1)

// limitOfFollowing is what the names that may behave otherwise do not tell.
const limitOfFollowing = "What changed in a package was followed by its name: to what uses it there, and then from package to package. These ways are not " +
	"followed, and what they reach is told nowhere: a call through an interface, a function that is held as a value and called later, a variable that one function sets and another reads, reflection, " +
	"a method that is looked up by its name, go:linkname, an init, which nothing names, a generated file, and a member of a value that comes from a package outside the " +
	"project, as list.Element.Value.(*T).f, or that a type has from one that it embeds. A struct is followed by the " +
	"fields that are not as they were and not by its own name, so who copies, compares or converts a whole one is told nowhere. An interface is followed by its " +
	"methods too and, when one is new, gone or of another type, to who asserts it or switches on it in the code: who only names it, or gives a value of its own type for it, " +
	"is not told, nor is who asserts it by reflection or by a type parameter, as errors.As does. What is new or gone is followed only " +
	"to who has the same text and gets another thing by it, as a method in the place of a promoted one. Who uses a name that changed is told under that name, and is followed no further."

// limitOfUncompared is said wherever a Go file changed and what it declares was not compared, also when nothing else was followed.
const limitOfUncompared = "Nothing was followed from a changed file that was not compared, as a generated one, or that was not read whole: who uses what it declares is not told."

// weakerEvidence is said with the candidates that were reached. What comes after it ends the sentence.
const weakerEvidence = "They were reached by following the references from what changed in a package, and no declaration that they use was found to have changed, so this is " +
	"weaker evidence than that of the other candidates"

// ofAsserting is said in a document, where the candidates that assert an interface are among those of weakerEvidence.
const ofAsserting = "That is not so of an entry with asserts_an_interface_with_other_methods: it asserts an interface, or switches on one, whose methods are not as they were, " +
	"so the same value may give another answer."

// noTestWasRun is said with every list of candidates.
const noTestWasRun = "No test was run. A candidate is a package whose tests may cover the change, and is no proof that they do."

// candidateWords are how the candidates of each reason are told. Each candidate is told once, by the strongest of its reasons.
var candidateWords = []struct {
	reason review.Because
	title  string
}{
	{review.ItChanged, "Changed:"},
	{review.ItUses, "Use a name that was removed or changed:"},
	{review.ItsTestsImport, "Their tests import a package that changed:"},
}

// hasTests says whether there is something to tell of the tests.
func (r Review) hasTests() bool {
	return len(r.Tests.Packages)+len(r.Tests.Reached)+len(r.Tests.Without)+len(r.Tests.Unread)+len(r.Tests.Files) > 0
}

// tests gives the candidates, the command that runs them, and what changed that has no test file. It is nothing when no Go
// file changed.
func (r Review) tests() string {
	if !r.hasTests() {
		return ""
	}
	tests := r.Tests
	commands, notShown := r.testCommands(tests.Packages)
	var parts []string
	for _, words := range candidateWords {
		var lines []string
		for _, each := range tests.Packages {
			if each.FirstReason() == words.reason {
				lines = append(lines, "- "+candidateLine(each))
			}
		}
		parts = append(parts, listBelow(words.title, r.firstLines(lines)...))
	}
	parts = append(parts, listBelow("To run all of them:", listOf(commands, commandLine.String)...),
		listBelow("In no command, as the name of the directory has a character that cannot be written in one:",
			listOf(notShown, func(each string) string { return "- " + legible.Name(each) })...),
		r.reached(),
		listBelow("Changed, with no test file in the directory, though tests elsewhere may cover them:", r.firstLines(listOf(tests.Without, inList))...),
		listBelow("Changed, with test files that the checkout does not have or that the configuration leaves out:", r.firstLines(listOf(tests.Unread, inList))...),
		listBelow("Test files that changed:", r.firstLines(listOf(tests.Files, func(each review.TestFile) string {
			return "- " + legible.Name(each.Path) + ", " + changeOfFile(each)
		}))...))
	list := joined("", parts...)
	if len(tests.Packages)+len(tests.Reached) == 0 {
		return "Tests to Run, as Candidates:\nNone in what was read.\n" + list
	}
	return "Tests to Run, as Candidates:\n" + noTestWasRun + "\n" + list
}

// reached gives, apart from the candidates of what changed, those that use a name which may behave otherwise.
func (r Review) reached() string {
	if len(r.Tests.Reached) == 0 {
		return ""
	}
	var asserting, others []string
	for _, each := range r.Tests.Reached {
		reasons := listOf(each.Asserts, func(asserted review.Asserted) string {
			return r.first(asserted.By) + " asserts " + r.first(asserted.Names) + " of " + directoryName(asserted.Directory)
		})
		reasons = append(reasons, listOf(each.MayUse, func(used review.Used) string {
			return r.first(used.Names) + " of " + directoryName(used.Directory)
		})...)
		line := "- " + directoryName(each.Directory) + ", " + numbered(each.Steps, "%d package", "%d packages") + " away (" + strings.Join(reasons, ", ") + ")" + notBuilt(each.Candidate)
		if len(each.Asserts) > 0 {
			asserting = append(asserting, line)
		} else {
			others = append(others, line)
		}
	}
	commands, notShown := r.testCommands(r.candidatesReached())
	most := r.mostOfProject()
	if most != "" {
		most = "  " + most + "\n"
	}
	return joined("",
		listBelow("Assert an interface, or switch on one, whose methods are not as they were, so the same value may give another answer:", r.firstLines(asserting)...),
		listBelow("Use a name that may behave otherwise, though it is as it was. "+weakerEvidence+":", r.firstLines(others)...),
		most,
		listBelow("To run these too:", listOf(commands, commandLine.String)...),
		listBelow("In neither command, as the name of the directory has a character that cannot be written in one:",
			listOf(notShown, func(each string) string { return "- " + legible.Name(each) })...))
}

// candidatesReached are the ones that were reached, as the commands take them.
func (r Review) candidatesReached() []review.Candidate {
	return listOf(r.Tests.Reached, func(each review.ReachedCandidate) review.Candidate { return each.Candidate })
}

// mostOfProject says, where it is so, that the candidates with those that were reached are most of what there is to run, and what makes
// them fewer.
func (r Review) mostOfProject() string {
	all := len(r.Tests.Packages) + len(r.Tests.Reached)
	if 2*all <= r.Tests.Tested {
		return ""
	}
	return fmt.Sprintf("With these the candidates are %d of the %d packages with tests, which is most of the project. The other candidates alone are a narrower list, then come "+
		"the nearest of these, and a change of fewer declarations may reach fewer packages.", all, r.Tests.Tested)
}

func inList(neighbour review.Neighbour) string {
	return "- " + directoryName(neighbour.Directory)
}

func changeOfFile(file review.TestFile) string {
	if file.Change == "" {
		return "changed"
	}
	return string(file.Change)
}

func candidateLine(candidate review.Candidate) string {
	line := directoryName(candidate.Directory)
	switch candidate.FirstReason() {
	case review.ItUses:
		line += " (" + strings.Join(listOf(candidate.Uses, func(each review.Used) string {
			return numbered(len(each.Names), "%d name", "%d names") + " of " + directoryName(each.Directory)
		}), ", ") + ")"
	case review.ItsTestsImport:
		line += " (" + strings.Join(listOf(candidate.Imports, func(each review.Neighbour) string { return directoryName(each.Directory) }), ", ") + ")"
	}
	return line + notBuilt(candidate)
}

func notBuilt(candidate review.Candidate) string {
	if !candidate.NotBuilt {
		return ""
	}
	return ", whose test files need a tag or another platform, so no command below runs them"
}

// firstLines are the first lines of a list and how many more there are, or all when they are asked for.
func (r Review) firstLines(lines []string) []string {
	if more := len(lines) - maxFiles; more > 0 && !r.All {
		return append(lines[:maxFiles:maxFiles], fmt.Sprintf("and %d more — see --all", more))
	}
	return lines
}

// testCommands run every one of these candidates that builds, whatever the lists show: one command for each module, as go test names no
// package of another one. A directory that no command can show is given apart, as a person would write it.
func (r Review) testCommands(candidates []review.Candidate) (commands []commandLine, notShown []string) {
	packages, isOut := map[string][]string{}, map[string]bool{}
	var modules []string
	for _, each := range candidates {
		if each.NotBuilt {
			continue
		}
		if at := r.fromHere(each.Directory); !canBeShown(at) {
			notShown = append(notShown, at)
			continue
		}
		if !slices.Contains(modules, each.Module) {
			modules = append(modules, each.Module)
		}
		isOut[each.Module] = each.OutOfWorkspace
		inside := each.Directory
		if each.Module != "." {
			inside = strings.TrimPrefix(strings.TrimPrefix(each.Directory, each.Module), "/")
		}
		packages[each.Module] = append(packages[each.Module], coupling.DirectoryName(path.Join(".", inside)))
	}
	slices.Sort(modules)
	return listOf(modules, func(module string) commandLine {
		command := commandLine{arguments: []string{"go", "test"}}
		if isOut[module] {
			command.environment = []string{"GOWORK=off"}
		}
		if at := r.moduleFromHere(module); at != "." {
			command.arguments = append(command.arguments, "-C", NotAFlag(at))
		}
		command.arguments = append(command.arguments, packages[module]...)
		return command
	}), notShown
}

// moduleFromHere is the directory of a module from where the command was started.
func (r Review) moduleFromHere(module string) string {
	switch at := strings.TrimSuffix(r.Directory, "/"); {
	case at == "" && r.Directory != "": // the root of the system
		return "/" + strings.TrimPrefix(module, ".")
	case at == "" || at == ".":
		return path.Join(".", module)
	case module != ".":
		return at + "/" + module
	default:
		return at
	}
}

// fromHere is a directory of the project from where the command was started, as the Go tool takes it.
func (r Review) fromHere(directory string) string {
	if at := r.moduleFromHere(directory); at != path.Join(".", directory) {
		return at
	}
	return coupling.DirectoryName(directory)
}
