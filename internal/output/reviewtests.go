package output

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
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
	parts = append(parts, listBelow("To run all of them:", r.testCommands()...),
		listBelow("Changed, with no test file in the directory, though tests elsewhere may cover them:", r.firstLines(listOf(tests.Without, inList))...),
		listBelow("Changed, with test files that the checkout does not have or that the configuration leaves out:", r.firstLines(listOf(tests.Unread, inList))...),
		listBelow("Test files that changed:", r.firstLines(listOf(tests.Files, func(each review.TestFile) string {
			return "- " + each.Path + ", " + changeOfFile(each)
		}))...))
	list := joined("", parts...)
	if len(tests.Packages) == 0 {
		return "Tests to Run, as Candidates:\nNone in what was read.\n" + list
	}
	return "Tests to Run, as Candidates:\n" + noTestWasRun + "\n" + list
}

func inList(neighbour review.Neighbour) string {
	return "- " + coupling.DirectoryName(neighbour.Directory)
}

func changeOfFile(file review.TestFile) string {
	if file.Change == "" {
		return "changed"
	}
	return string(file.Change)
}

func candidateLine(candidate review.Candidate) string {
	line := coupling.DirectoryName(candidate.Directory)
	switch candidate.FirstReason() {
	case review.ItUses:
		line += " (" + strings.Join(listOf(candidate.Uses, func(each review.Used) string {
			return numbered(len(each.Names), "%d name", "%d names") + " of " + coupling.DirectoryName(each.Directory)
		}), ", ") + ")"
	case review.ItsTestsImport:
		line += " (" + strings.Join(listOf(candidate.Imports, func(each review.Neighbour) string { return coupling.DirectoryName(each.Directory) }), ", ") + ")"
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
// package of another one.
func (r Review) testCommands() []string {
	packages, isOut := map[string][]string{}, map[string]bool{}
	var modules []string
	for _, each := range r.Tests.Packages {
		if each.NotBuilt {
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
		packages[each.Module] = append(packages[each.Module], forShell(coupling.DirectoryName(path.Join(".", inside))))
	}
	slices.Sort(modules)
	return listOf(modules, func(module string) string {
		at := path.Join(".", module)
		if r.Path != "" && r.Path != "." {
			at = strings.TrimSuffix(r.Path, "/")
			if module != "." {
				at += "/" + module
			}
		}
		command := "go test "
		if isOut[module] {
			command = "GOWORK=off " + command
		}
		if at != "." {
			command += "-C " + forShell(at) + " "
		}
		return command + strings.Join(packages[module], " ")
	})
}

// forShell is a path as a person can paste it.
func forShell(name string) string {
	if strings.ContainsAny(name, " \t'()&;$") {
		return strconv.Quote(name)
	}
	return name
}
