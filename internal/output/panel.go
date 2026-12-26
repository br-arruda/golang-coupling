package output

import (
	"cmp"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Panel is the analysis for the pages of the web panel, which show it and conclude nothing: whatever a person reads there
// that is a count, a level or a reason is in the document. Its report has to list all the issues, the Low ones too.
type Panel struct {
	Summary
	// Version is the one of the tool.
	Version string
	// CoChanges are the pairs of files that the same commits changed, the evidence of a hidden coupling.
	CoChanges []balance.CoChange
	// Outside is what the packages of the project use outside it.
	Outside balance.Outside
	// Months is the window of the history, 0 when none was read.
	Months int
	// MostPackages is how many packages a commit changes at most to count for how often each of them changes.
	MostPackages int
	// At is the commit that it is the analysis of, nil for the project as it is now.
	At *CommitAt
}

// panelVersion is of this document alone, which changes with the pages that read it.
const panelVersion = 1

// panelDocument has what the document of --json has under the same names, and is no part of what the command promises to
// other programs. A field that is absent is something that is not known.
type panelDocument struct {
	PanelVersion    int    `json:"schema_version"`
	AnalyzerVersion string `json:"analyzer_version"`
	Project         string `json:"project"`
	// Revision is the commit at which the project was as the document says, and absent for now.
	Revision   *panelCommit      `json:"revision,omitempty"`
	Summary    totalsDocument    `json:"summary"`
	GradeLabel string            `json:"grade_label"`
	Rationale  rationaleDocument `json:"grade_rationale"`
	Manifest   manifestDocument  `json:"analysis_manifest"`
	// Diagnostics are how many of the issues that the summary counts are listed and not graded.
	Diagnostics countsDocument `json:"diagnostics"`
	// Total is how many issues there are. Standings says how many of them count for the grade: of "all", and of those of each
	// severity that has some, by its name in lower case.
	Total     int               `json:"total_issues"`
	Standings map[string]string `json:"issue_standings"`
	// Names are all of those of a note of the manifest that has only the first of them, by its area.
	Names       map[string][]string `json:"names_not_analyzed,omitempty"`
	Packages    []panelPackage      `json:"packages"`
	Directories []panelDirectory    `json:"directories"`
	// Couplings are in the order in which a page lists them, and Modules are those outside the project that some of them name.
	Couplings []panelCoupling `json:"couplings"`
	Modules   []panelModule   `json:"modules"`
	Levels    panelLevels     `json:"levels"`
	// Issues are those of the report in its order, and Kinds what is said of all those of a kind.
	Issues []panelIssue               `json:"issues"`
	Kinds  map[balance.Kind]panelKind `json:"kinds"`
	Start  panelStart                 `json:"start"`
}

// panelPackage is a package of the project. The others are told by their places in the list of the packages, from 0.
type panelPackage struct {
	// Path is the directory of the package from the analyzed one, or its import path when it is not known, as addressOf writes
	// it. No other package of the list has it.
	Path string `json:"path"`
	// Directory is the true one, for a search, where Path is another text.
	Directory string `json:"directory,omitempty"`
	// Name is the one that a person reads in every text of the command.
	Name       string `json:"name"`
	ImportPath string `json:"import_path"`
	// ImportName is what the terminal prints for the import path, where it is another text.
	ImportName string `json:"import_name,omitempty"`
	// NotRead is of a package of the project that another uses and that the analysis left out: nothing else is known of it.
	NotRead    bool            `json:"not_read,omitempty"`
	Volatility panelVolatility `json:"volatility"`
	Functions  *int            `json:"functions,omitempty"`
	Methods    *int            `json:"methods,omitempty"`
	Types      *int            `json:"types,omitempty"`
	Statements *int            `json:"statements,omitempty"`
	Out        *int            `json:"couplings_out,omitempty"`
	In         int             `json:"couplings_in"`
	DependsOn  []int           `json:"depends_on,omitzero"`
	Dependents []int           `json:"depended_on_by"`
	// Issues is absent for a package with none, and Ranked for one that is not among those to look at first.
	Issues *panelIssuesOf `json:"issues,omitempty"`
	Ranked *panelRanked   `json:"ranked,omitempty"`

	is        coupling.Package
	directory string // what Path is the address of
}

type countsDocument struct {
	Critical int `json:"critical_issues"`
	High     int `json:"high_issues"`
	Medium   int `json:"medium_issues"`
	Low      int `json:"low_issues"`
}

// Write writes the document at once, on one line, as only the pages read it: indented, it is half as large again.
func (p Panel) Write(w io.Writer) error {
	outside := p.Project.CountedOutside()
	packages := p.packages()
	ranking := p.rank(packages)
	couplings, modules := p.tiesOf(packages)
	var revision *panelCommit
	if p.At != nil {
		revision = new(p.At.forPanel())
	}
	return writeOnOneLine(w, panelDocument{
		PanelVersion:    panelVersion,
		AnalyzerVersion: p.Version,
		Project:         legible.Name(p.Name),
		Revision:        revision,
		Summary:         p.totals(len(outside)),
		GradeLabel:      p.Report.Grade.Label(),
		Rationale:       p.rationale(),
		Manifest:        p.manifest(),
		Diagnostics:     countsOfDiagnostics(p.Report),
		Total:           len(p.Report.Issues),
		Standings:       standings(p.Report.Issues),
		Names:           p.names(),
		Packages:        packages,
		Directories:     directoriesWith(packages),
		Couplings:       couplings,
		Modules:         modules,
		Levels:          levelsOfPanel(),
		Issues:          p.issues(packages),
		Kinds:           p.kinds(),
		Start:           panelStart{ranking, p.together()},
	})
}

func countsOfDiagnostics(report balance.Report) countsDocument {
	report.Issues = onlyThose(report.Issues, isDiagnostic)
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
			Path: addressOf(p.pathOf(pkg)), Directory: directoryIfOther(p.pathOf(pkg)), Name: nameOf(p.Project, pkg), ImportPath: textOf(pkg.ImportPath), ImportName: nameIfOther(pkg.ImportPath),
			is: pkg, directory: p.pathOf(pkg),
			NotRead:    !wasRead[pkg],
			Volatility: p.volatilityOf(pkg, wasRead[pkg]),
			In:         len(dependents), Dependents: placesOf(dependents),
		}
		if wasRead[pkg] {
			out := len(dependencies)
			told.Out, told.DependsOn = &out, placesOf(dependencies)
		}
		if described {
			told.Functions, told.Methods = &traits.Functions, &traits.Methods
			told.Types, told.Statements = &traits.Types, &traits.Statements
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
