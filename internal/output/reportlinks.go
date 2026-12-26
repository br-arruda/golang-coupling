package output

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// reportTarget is what a name in the report leads to in the pages of the panel: a package, by its address, or an issue, by its
// identifier. It has nothing for any other text.
type reportTarget struct {
	Package string `json:"package,omitempty"`
	Issue   string `json:"issue,omitempty"`
}

// reportLinks marks the names of a report as it writes them, so that nobody looks for a name in its text. The report that a person
// reads in the terminal has none, and its text is the same but for the marks.
type reportLinks struct {
	packages map[string]string // the address of each package that has a page, by import path
	targets  []reportTarget
}

func reportLinksOf(summary Summary) *reportLinks {
	links := &reportLinks{packages: map[string]string{}}
	for _, pkg := range (Panel{Summary: summary}).withNotRead(summary.Project.Packages()) {
		links.packages[pkg.ImportPath] = summary.addressOf(pkg)
	}
	return links
}

// toPackage marks a name that is written, when it is of a package that has a page. The source or the target of an issue may be a count.
func (l *reportLinks) toPackage(importPath, written string) string {
	if l == nil || l.packages[importPath] == "" {
		return written
	}
	return l.marked(written, reportTarget{Package: l.packages[importPath]})
}

func (l *reportLinks) toIssue(issue balance.Issue, written string) string {
	if l == nil {
		return written
	}
	return l.marked(written, reportTarget{Issue: identifierOf(issue.Key())})
}

// A mark has a character on each side that no text of the command has, as legible writes it by its number. Between the two is the
// place of the target among the others, and nothing where the name ends.
const (
	sideOfMark = "\x00"
	endOfLink  = sideOfMark + sideOfMark
)

var aLinkMark = regexp.MustCompile(sideOfMark + `(\d*)` + sideOfMark)

func (l *reportLinks) marked(written string, target reportTarget) string {
	l.targets = append(l.targets, target)
	return sideOfMark + strconv.Itoa(len(l.targets)-1) + sideOfMark + written + endOfLink
}

// textBetweenMarks does with a text what writeText does, and leaves its marks.
func textBetweenMarks(text string) string {
	var all strings.Builder
	end := 0
	for _, mark := range aLinkMark.FindAllStringIndex(text, -1) {
		all.WriteString(legible.Text(text[end:mark[0]]) + text[mark[0]:mark[1]])
		end = mark[1]
	}
	return all.String() + legible.Text(text[end:])
}

func withoutMarks(text string) string { return aLinkMark.ReplaceAllString(text, "") }

// linkAt tells whether a text starts with a mark, what the text after it leads to, and how long the mark is.
func linkAt(text string, targets []reportTarget) (target reportTarget, isMark bool, length int) {
	if !strings.HasPrefix(text, sideOfMark) {
		return reportTarget{}, false, 0
	}
	found := aLinkMark.FindStringSubmatchIndex(text)
	if found == nil || found[0] != 0 {
		return reportTarget{}, false, 0
	}
	if place, err := strconv.Atoi(text[found[2]:found[3]]); err == nil && place < len(targets) {
		target = targets[place]
	}
	return target, true, found[1]
}

// tie names the source and the target of an issue as code, each package with its page.
func (r Report) tie(names names, issue balance.Issue) string {
	return names.tieIn(issue, func(sourceOrTarget, name string) string { return r.links.toPackage(sourceOrTarget, asCode(name)) })
}

// In the triage, which has each issue in one line, its kind opens it, at the start of every line. Where a kind has a section, an issue is
// opened by the words that tell it apart from the others there: what was counted of its package, which is its source or its target, as
// "newRegistryClient: 9 of 10 parameters", and else, where two packages or one alone are all that it has, what its description says
// first. Its severity never opens it.

// tieToIssue does what tie does, and what was counted leads to the issue.
func (r Report) tieToIssue(names names, issue balance.Issue) string {
	count := issue.Count()
	return names.tieIn(issue, func(sourceOrTarget, name string) string {
		if count != "" && strings.HasSuffix(sourceOrTarget, count) { // the name of a function is before the count of its parameters
			return r.links.toIssue(issue, asCode(name))
		}
		return r.links.toPackage(sourceOrTarget, asCode(name))
	})
}

// described writes the description of an issue, whose start leads to it: the first sentence, or of a coupling what comes before its
// grounds, which are between parentheses.
func (r Report) described(issue balance.Issue) string {
	text := inProse(issue.Description)
	if r.links == nil {
		return text
	}
	first := strings.TrimSuffix(text, ".")
	if sentence, _, isCut := strings.Cut(text, ". "); isCut {
		first = sentence
	}
	if issue.Count() == "" {
		first, _, _ = strings.Cut(first, " (")
	}
	return r.links.toIssue(issue, first) + text[len(first):]
}

func (r Report) quoted(pkg coupling.Package) string {
	return r.links.toPackage(pkg.ImportPath, asCode(nameOf(r.Project, pkg)))
}
