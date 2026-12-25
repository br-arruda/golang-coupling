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
	return len(r.Tests.Packages)+len(r.Tests.Without)+len(r.Tests.Unread)+len(r.Tests.Files) > 0
}

// tests gives the candidates, the command that runs them, and what changed that has no test file. It is nothing when no Go
// file changed.
func (r Review) tests() string {
	if !r.hasTests() {
		return ""
	}
	tests := r.Tests
	commands, notShown := r.testCommands()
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
		listBelow("Changed, with no test file in the directory, though tests elsewhere may cover them:", r.firstLines(listOf(tests.Without, inList))...),
		listBelow("Changed, with test files that the checkout does not have or that the configuration leaves out:", r.firstLines(listOf(tests.Unread, inList))...),
		listBelow("Test files that changed:", r.firstLines(listOf(tests.Files, func(each review.TestFile) string {
			return "- " + legible.Name(each.Path) + ", " + changeOfFile(each)
		}))...))
	list := joined("", parts...)
	if len(tests.Packages) == 0 {
		return "Tests to Run, as Candidates:\nNone in what was read.\n" + list
	}
	return "Tests to Run, as Candidates:\n" + noTestWasRun + "\n" + list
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
	if candidate.NotBuilt {
		line += ", whose test files need a tag or another platform, so no command below runs them"
	}
	return line
}

// firstLines are the first lines of a list and how many more there are, or all when they are asked for.
func (r Review) firstLines(lines []string) []string {
	if more := len(lines) - maxFiles; more > 0 && !r.All {
		return append(lines[:maxFiles:maxFiles], fmt.Sprintf("and %d more — see --all", more))
	}
	return lines
}

// testCommands run every candidate that builds, whatever the lists show: one command for each module, as go test names no
// package of another one. A directory that no command can show is given apart, as a person would write it.
func (r Review) testCommands() (commands []commandLine, notShown []string) {
	packages, isOut := map[string][]string{}, map[string]bool{}
	var modules []string
	for _, each := range r.Tests.Packages {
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
			command.arguments = append(command.arguments, "-C", notAFlag(at))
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
