package output

import (
	"fmt"
	"io"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// PanelNotNamed is for a page that was asked for a package by a name for which PackageNamed gives none. The page has the search of
// the panel, so it shows no other package than those that the name fits.
type PanelNotNamed struct {
	Project *coupling.Project
	Name    string
}

type panelNotNamedDocument struct {
	Why string `json:"why"`
	// Candidates are the packages that the name fits, when there is more than one.
	Candidates []panelCandidate `json:"candidates"`
}

type panelCandidate struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// Write writes the document at once, on one line, as only the pages read it.
func (p PanelNotNamed) Write(w io.Writer) error {
	named := p.Project.Named(p.Name)
	told := panelNotNamedDocument{Why: fmt.Sprintf("No package of the project has the name %s.", legible.Repeated(p.Name))}
	if len(named) > 0 {
		told.Why = fmt.Sprintf("The name %s fits %d packages. Choose the one that changes.", legible.Repeated(p.Name), len(named))
	}
	told.Candidates = listOf(named, func(each coupling.Package) panelCandidate {
		return panelCandidate{Summary{Project: p.Project}.pathOf(each), nameOf(p.Project, each)}
	})
	return writeOnOneLine(w, told)
}
