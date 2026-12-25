package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// PackageAt is the package to which the pages lead by this address, if there is one.
func PackageAt(project *coupling.Project, address string) (coupling.Package, bool) {
	packages := project.Packages()
	at := slices.IndexFunc(packages, func(each coupling.Package) bool { return Summary{Project: project}.addressOf(each) == address })
	if at < 0 {
		return coupling.Package{}, false
	}
	return packages[at], true
}

// PanelNotNamed is for a page that was asked for a package by a name for which PackageNamed gives none. The page has the search of
// the panel, so it shows no other package than those that the name fits.
type PanelNotNamed struct {
	Project *coupling.Project
	Name    string
}

type panelNotNamedDocument struct {
	Why string `json:"why"`
	// IsTestSupport says that the name is of packages that were read as test files are, which the search of the panel has not.
	IsTestSupport bool `json:"test_support,omitempty"`
	// Candidates are the packages that the name fits, when there is more than one.
	Candidates []panelCandidate `json:"candidates"`
}

type panelCandidate struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// Write writes the document at once, on one line, as only the pages read it.
func (p PanelNotNamed) Write(w io.Writer) error {
	named, support := p.Project.Named(p.Name), p.Project.TestSupportNamed(p.Name)
	told := panelNotNamedDocument{Why: fmt.Sprintf("No package of the project has the name %s.", legible.Repeated(p.Name))}
	switch {
	case len(named) > 0:
		told.Why = fmt.Sprintf("The name %s fits %d packages. Choose the one that changes.", legible.Repeated(p.Name), len(named))
	case len(support) > 0:
		told.IsTestSupport = true
		// The page writes the reason as it is, with no code in it, so the marks of code are left out.
		told.Why = capitalized(isOfTestSupport(p.Project, legible.Repeated(p.Name), support)) + strings.ReplaceAll(aboutTestSupport, "`", "") + "."
	}
	told.Candidates = listOf(named, func(each coupling.Package) panelCandidate {
		return panelCandidate{Summary{Project: p.Project}.addressOf(each), nameOf(p.Project, each)}
	})
	return writeOnOneLine(w, told)
}
