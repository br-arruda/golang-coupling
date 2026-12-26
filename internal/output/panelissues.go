package output

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// panelIssue is an issue of the document of --json, with the names that a person reads and evidence in words.
type panelIssue struct {
	ID       string       `json:"id"`
	Kind     balance.Kind `json:"issue_type"`
	Severity string       `json:"severity"`
	// Diagnostic says that it is a place to look into, and no verdict. An issue may count for no grade and be none: a Low one.
	Diagnostic     bool `json:"diagnostic,omitempty"`
	CountsForGrade bool `json:"counts_for_grade"`
	// Standing says whether it counts for the grade, and why it does not.
	Standing string `json:"standing"`
	// Source and Target are the names of packages, or a count, as in the report. Those that are a package of the list have
	// their place in it too.
	Source        string          `json:"source"`
	Target        string          `json:"target"`
	SourcePackage *int            `json:"source_package,omitempty"`
	TargetPackage *int            `json:"target_package,omitempty"`
	Description   string          `json:"description"`
	Action        string          `json:"suggestion"`
	Evidence      []panelEvidence `json:"evidence"`
}

// panelEvidence is a place of the code, and what is there.
type panelEvidence struct {
	File string `json:"file"`
	// Name is what the terminal prints for the file, where it is another text.
	Name string `json:"name,omitempty"`
	// Line is absent for what the history shows, which is about a whole file.
	Line int    `json:"line,omitempty"`
	What string `json:"what"`
	// Package is the other package of the coupling that the place is an example of, and References how many it has. Both are
	// absent for an issue that is not about many couplings.
	Package    *int `json:"package,omitempty"`
	References int  `json:"references,omitempty"`
}

// panelKind is what is told once of all the issues of a kind.
type panelKind struct {
	Why string `json:"why"`
	// Evidence says what the evidence of these issues is, and in what order.
	Evidence string `json:"evidence"`
}

var evidenceOfKinds = map[balance.Kind]string{
	balance.GlobalComplexity:     "The references that make the coupling, the strongest first.",
	balance.CascadingChangeRisk:  "The references that make the coupling, the strongest first.",
	balance.GodPackage:           "The functions and the types that the size counts, those of the file with the most of them first.",
	balance.HighEfferentCoupling: "The strongest reference to each package that this one depends on, the most used package first.",
	balance.HighAfferentCoupling: "The strongest reference of each package that depends on this one, the one that uses it most first.",
	balance.PrimitiveObsession:   "The place where the function is declared.",
	balance.HiddenCoupling:       "The two files that the same commits changed. The history names files, and no line.",
	balance.AccidentalVolatility: "The commits of the package show it, and no line of code does.",
}

// inWords says what a reference does to what it names.
func inWords(reference coupling.Reference) string {
	switch {
	case reference.ForEffect:
		return "imports the package only for its effect, by no name"
	case reference.Kind == coupling.BareImport:
		return "imports the package; which names of it the file uses is not known"
	default:
		return uses[reference.Kind] + " " + legible.Name(reference.Name)
	}
}

// uses has for the strong kinds the words of the description of their issues.
var uses = map[coupling.Kind]string{
	coupling.Call:               "calls",
	coupling.TypeUse:            "names the type",
	coupling.ConstantUse:        "uses the constant",
	coupling.FunctionValue:      "uses as a value the function",
	coupling.VariableRead:       "reads the variable",
	coupling.InterfaceEmbedding: "embeds the interface",
	coupling.FieldRead:          "reads the field",
	coupling.FieldWrite:         "writes the field",
	coupling.FieldAddress:       "takes the address of the field",
	coupling.LiteralField:       "gives in a literal the field",
	coupling.StructEmbedding:    "embeds the struct",
	coupling.StructDefinition:   "defines a type from the struct",
	coupling.VariableWrite:      "writes the variable",
	coupling.Linkname:           "a //go:linkname to",
	coupling.UnsafeConversion:   "a conversion through unsafe of",
}

// panelIssues gives the issues of the report in its order, with the packages by their place in the list.
type panelIssues struct {
	evidence
	names  names
	places map[string]int // by import path
	// The packages and the couplings inside the project, by the import paths of their ends.
	packages map[string]coupling.Package
	from, to map[string][]coupling.Coupling
	project  *coupling.Project
}

func (p Panel) issues(packages []panelPackage) []panelIssue {
	of := panelIssues{
		evidence: evidenceOf(p.Project, p.CoChanges), names: namesOf(p.Project), project: p.Project,
		places: map[string]int{}, packages: map[string]coupling.Package{},
		from: map[string][]coupling.Coupling{}, to: map[string][]coupling.Coupling{},
	}
	for place, pkg := range packages {
		of.places[pkg.is.ImportPath] = place
	}
	for _, pkg := range p.Project.Packages() {
		of.packages[pkg.ImportPath] = pkg
	}
	inside, _ := p.couplings()
	for _, each := range inside {
		of.from[each.Source.ImportPath] = append(of.from[each.Source.ImportPath], each)
		of.to[each.Target.ImportPath] = append(of.to[each.Target.ImportPath], each)
	}
	return listOf(p.Report.Issues, of.issue)
}

func (p panelIssues) issue(issue balance.Issue) panelIssue {
	return panelIssue{
		ID: identifierOf(issue.Key()), Kind: issue.Kind, Severity: issue.Severity.String(),
		Diagnostic: issue.Kind.Diagnostic(), CountsForGrade: issue.Graded(), Standing: standingOf(issue),
		Source: legible.Name(p.names.of(issue.Source)), Target: legible.Name(p.names.of(issue.Target)),
		SourcePackage: p.placeOf(issue.Source), TargetPackage: p.placeOf(issue.Target),
		Description: legible.Words(issue.Description), Action: issue.Action,
		Evidence: p.of(issue),
	}
}

// placeOf is nil for a count.
func (p panelIssues) placeOf(sourceOrTarget string) *int {
	if place, isPackage := p.places[sourceOrTarget]; isPackage {
		return &place
	}
	return nil
}

func (p panelIssues) of(issue balance.Issue) []panelEvidence {
	switch issue.Kind {
	case balance.GodPackage:
		return whatCounts(p.project.Counted(p.packages[issue.Source]))
	case balance.HighEfferentCoupling:
		return p.strongestOfEach(p.from[issue.Source], func(c coupling.Coupling) string { return c.Target.ImportPath })
	case balance.HighAfferentCoupling:
		return p.strongestOfEach(p.to[issue.Target], func(c coupling.Coupling) string { return c.Source.ImportPath })
	}
	if function, ok := p.functions[issue]; ok {
		return []panelEvidence{panelEvidence{File: function.File, Line: function.Line, What: "declares " + legible.Name(function.Name)}.named()}
	}
	if together, ok := issue.FilesTogether(p.coChanges); ok {
		what := numbered(together.Commits, "changed in %d commit together with the other", "changed in %d commits together with the other")
		if together.Tied > 0 {
			what += fmt.Sprintf(", %d of them with an import between the packages", together.Tied)
		}
		return []panelEvidence{panelEvidence{File: together.FirstFile, What: what}.named(), panelEvidence{File: together.SecondFile, What: what}.named()}
	}
	return listOf(strongestFirst(p.references[tie{issue.Source, issue.Target}]), placeInWords)
}

// whatCounts has the declarations of a file together, and first the files with the most of them.
func whatCounts(counted []coupling.Declaration) []panelEvidence {
	ofFile := map[string]int{}
	for _, each := range counted {
		ofFile[each.File]++
	}
	sorted := slices.Clone(counted)
	slices.SortStableFunc(sorted, func(a, b coupling.Declaration) int {
		return cmp.Or(cmp.Compare(ofFile[b.File], ofFile[a.File]), cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	return listOf(sorted, func(each coupling.Declaration) panelEvidence {
		return panelEvidence{File: each.File, Line: each.Line, What: "declares the " + string(each.Kind) + " " + legible.Name(each.Name)}.named()
	})
}

// strongestOfEach has a place for each of these couplings, those with the most references first.
func (p panelIssues) strongestOfEach(couplings []coupling.Coupling, other func(coupling.Coupling) string) []panelEvidence {
	sorted := slices.Clone(couplings)
	slices.SortStableFunc(sorted, func(a, b coupling.Coupling) int {
		return cmp.Or(cmp.Compare(len(b.References), len(a.References)), cmp.Compare(other(a), other(b)))
	})
	return listOf(sorted, func(c coupling.Coupling) panelEvidence {
		told := placeInWords(strongestFirst(c.References)[0])
		told.Package, told.References = p.placeOf(other(c)), len(c.References)
		return told
	})
}

func strongestFirst(references []coupling.Reference) []coupling.Reference {
	sorted := slices.Clone(references)
	slices.SortStableFunc(sorted, func(a, b coupling.Reference) int {
		return cmp.Compare(b.Kind.Strength().Value(), a.Kind.Strength().Value())
	})
	return sorted
}

// named has the file, given by its true name, as a document has it.
func (e panelEvidence) named() panelEvidence {
	e.File, e.Name = textOf(e.File), nameIfOther(e.File)
	return e
}

func placeInWords(reference coupling.Reference) panelEvidence {
	return panelEvidence{File: reference.File, Line: reference.Line, What: inWords(reference)}.named()
}

// kinds tells of the kinds that the report has.
func (p Panel) kinds() map[balance.Kind]panelKind {
	told := map[balance.Kind]panelKind{}
	for _, issue := range p.Report.Issues {
		told[issue.Kind] = panelKind{Why: whyOf(issue.Kind), Evidence: evidenceOfKinds[issue.Kind]}
	}
	return told
}
