package output

import (
	"cmp"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// Panel is the analysis for the pages of the web panel, which show it and conclude nothing: whatever a person reads there
// that is a count, a level or a reason is in the document. Its report has to list all the issues, the Low ones too.
type Panel struct {
	Summary
	// Version is the one of the tool.
	Version string
	// CoChanges are the pairs of files that the same commits changed, the evidence of a hidden coupling.
	CoChanges []balance.CoChange
}

// panelVersion is of this document alone, which changes with the pages that read it.
const panelVersion = 1

// panelDocument has what the document of --json has under the same names, and is no part of what the command promises to
// other programs. A field that is absent is something that is not known.
type panelDocument struct {
	PanelVersion    int               `json:"schema_version"`
	AnalyzerVersion string            `json:"analyzer_version"`
	Project         string            `json:"project"`
	Summary         totalsDocument    `json:"summary"`
	GradeLabel      string            `json:"grade_label"`
	Rationale       rationaleDocument `json:"grade_rationale"`
	Manifest        manifestDocument  `json:"analysis_manifest"`
	// Diagnostics are how many of the issues that the summary counts are listed and not graded.
	Diagnostics countsDocument `json:"diagnostics"`
	// Names are all of those of a note of the manifest that has only the first of them, by its area.
	Names       map[string][]string `json:"names_not_analyzed,omitempty"`
	Packages    []panelPackage      `json:"packages"`
	Directories []panelDirectory    `json:"directories"`
	// Issues are those of the report in its order, and Kinds what is said of all those of a kind.
	Issues []panelIssue               `json:"issues"`
	Kinds  map[balance.Kind]panelKind `json:"kinds"`
}

// panelPackage is a package of the project. The others are told by their places in the list of the packages, from 0.
type panelPackage struct {
	// Path is the directory of the package from the analyzed one, or its import path when it is not known. No other package
	// of the list has it.
	Path string `json:"path"`
	// Name is the one that a person reads in every text of the command.
	Name       string `json:"name"`
	ImportPath string `json:"import_path"`
	// NotRead is of a package of the project that another uses and that the analysis left out: nothing else is known of it.
	NotRead    bool            `json:"not_read,omitempty"`
	Volatility panelVolatility `json:"volatility"`
	Functions  *int            `json:"functions,omitempty"`
	Types      *int            `json:"types,omitempty"`
	Out        *int            `json:"couplings_out,omitempty"`
	In         int             `json:"couplings_in"`
	DependsOn  []int           `json:"depends_on,omitzero"`
	Dependents []int           `json:"depended_on_by"`
}

type countsDocument struct {
	Critical int `json:"critical_issues"`
	High     int `json:"high_issues"`
	Medium   int `json:"medium_issues"`
	Low      int `json:"low_issues"`
}

type panelVolatility struct {
	// Level is absent when it is not known.
	Level coupling.Volatility `json:"level,omitempty"`
	// Basis is what the level rests on, or what is not enough to tell it.
	Basis string `json:"basis"`
}

// Write writes the document at once, indented and with a line break at the end.
func (p Panel) Write(w io.Writer) error {
	inside, outside := p.couplings()
	packages := p.packages()
	return writeIndented(w, panelDocument{
		PanelVersion:    panelVersion,
		AnalyzerVersion: p.Version,
		Project:         p.Name,
		Summary:         p.totals(len(inside), len(outside)),
		GradeLabel:      p.Report.Grade.Label(),
		Rationale:       p.rationale(),
		Manifest:        manifestOf(p.Manifest),
		Diagnostics:     countsOfDiagnostics(p.Report),
		Names:           p.Manifest.Names,
		Packages:        packages,
		Directories:     directoriesWith(packages),
		Issues:          p.issues(packages),
		Kinds:           p.kinds(),
	})
}

func countsOfDiagnostics(report balance.Report) countsDocument {
	report.Issues = slices.DeleteFunc(slices.Clone(report.Issues), func(issue balance.Issue) bool { return !issue.Kind.Diagnostic() })
	return countsDocument{
		Critical: report.Count(balance.Critical), High: report.Count(balance.High),
		Medium: report.Count(balance.Medium), Low: report.Count(balance.Low),
	}
}

func (p Panel) packages() []panelPackage {
	read := p.Project.Packages()
	all := p.withNotRead(read)
	places := make(map[coupling.Package]int, len(all))
	for i, pkg := range all {
		places[pkg] = i
	}
	wasRead := make(map[coupling.Package]bool, len(read))
	for _, pkg := range read {
		wasRead[pkg] = true
	}
	placesOf := func(packages []coupling.Package) []int {
		return listOf(packages, func(pkg coupling.Package) int { return places[pkg] })
	}
	return listOf(all, func(pkg coupling.Package) panelPackage {
		traits, described := p.Project.Traits(pkg)
		dependencies, dependents := p.Project.Dependencies(pkg), p.Project.Dependents(pkg)
		told := panelPackage{
			Path: p.pathOf(pkg), Name: p.Project.DisplayName(pkg), ImportPath: pkg.ImportPath,
			NotRead:    !wasRead[pkg],
			Volatility: panelVolatility{Basis: basisOf(traits.Volatility)},
			In:         len(dependents), Dependents: placesOf(dependents),
		}
		if wasRead[pkg] {
			out := len(dependencies)
			told.Out, told.DependsOn = &out, placesOf(dependencies)
		}
		if level := traits.Volatility.Volatility(); level.Known() {
			told.Volatility.Level = level
		}
		if described {
			told.Functions, told.Types = &traits.Functions, &traits.Types
		}
		return told
	})
}

// withNotRead adds to the packages that were read those of the project that they use, by import path.
func (p Panel) withNotRead(read []coupling.Package) []coupling.Package {
	all := slices.Clone(read)
	for _, pkg := range read {
		all = append(all, p.Project.Dependencies(pkg)...)
	}
	slices.SortFunc(all, func(a, b coupling.Package) int { return strings.Compare(a.ImportPath, b.ImportPath) })
	return slices.Compact(all)
}

func (p Panel) pathOf(pkg coupling.Package) string {
	return cmp.Or(p.directoryOf(pkg), pkg.ImportPath)
}
