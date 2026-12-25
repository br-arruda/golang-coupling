package output

import (
	"io"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// ImpactJSON is the impact of a change of a package for a program. It has every part of the text, whole.
type ImpactJSON struct {
	Impact
	// Version is the one of the tool.
	Version string
}

// attentionMeaning keeps the score from being read as a probability.
const attentionMeaning = "a heuristic of the attention that a change asks for, not a probability of failure"

// impactDocument names what it has in common with the document of the whole analysis as that one does.
type impactDocument struct {
	SchemaVersion   int                    `json:"schema_version"`
	AnalyzerVersion string                 `json:"analyzer_version"`
	ScoringVersion  string                 `json:"scoring_version"`
	Package         namedDocument          `json:"package"`
	Volatility      volatilityDocument     `json:"volatility"`
	Attention       int                    `json:"risk_score"`
	Level           balance.AttentionLevel `json:"risk_level"`
	// Counted is the volatility that the score rests on: that of what others use of the package, where it was read.
	Counted coupling.Volatility `json:"risk_volatility"`
	// Meaning keeps the score from being read as a probability.
	Meaning      string              `json:"risk_meaning"`
	Dependencies []neighbourDocument `json:"dependencies"`
	Dependents   []neighbourDocument `json:"dependents"`
	Cascading    cascadingDocument   `json:"cascading_impact"`
	Manifest     manifestDocument    `json:"analysis_manifest"`
}

// namedDocument is how a package is told: the directory is absent when it is not known.
type namedDocument struct {
	ImportPath string `json:"import_path"`
	Directory  string `json:"directory,omitempty"`
}

// neighbourDocument is a package that the one that changes depends on, or that depends on it.
type neighbourDocument struct {
	Package   namedDocument      `json:"package"`
	Distance  coupling.Distance  `json:"distance"`
	Strengths []strengthDocument `json:"strengths"`
	// References is the number of all of them.
	References int `json:"total_count"`
}

type strengthDocument struct {
	Strength coupling.Strength `json:"strength"`
	Count    int               `json:"count"`
}

// cascadingDocument is what a change may reach, directly or not. When the search was cut, its numbers are lower bounds.
type cascadingDocument struct {
	Affected int `json:"total_affected"`
	// Percentage is over the packages of the project.
	Percentage  rounded         `json:"percentage"`
	SecondOrder []namedDocument `json:"second_order"`
	Paths       []pathDocument  `json:"paths"`
	// MaxDepth is absent when the search had no limit.
	MaxDepth int  `json:"max_depth,omitempty"`
	Cut      bool `json:"truncated"`
}

// pathDocument has the import paths from the package that changes to the one that is reached.
type pathDocument struct {
	Package namedDocument `json:"package"`
	Path    []string      `json:"path"`
}

// Write writes the document at once, indented and with a line break at the end.
func (i ImpactJSON) Write(w io.Writer) error {
	return writeIndented(w, i.document())
}

func (i ImpactJSON) document() impactDocument {
	traits, _ := i.Project.Traits(i.Of)
	reach := i.Project.Reach(i.Of, i.MaxDepth)
	attention := balance.AttentionTo(i.Project, i.Of, reach)
	dependencies, dependents := i.neighbours()
	return impactDocument{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: i.Version,
		ScoringVersion:  coupling.ScoringVersion,
		Package:         i.named(i.Of),
		Volatility:      volatilityDocumentOf(traits),
		Attention:       attention.Score,
		Level:           attention.Level,
		Counted:         traits.VolatilityForDependents().Volatility(),
		Meaning:         attentionMeaning,
		Dependencies: listOf(dependencies, func(c coupling.Coupling) neighbourDocument {
			return i.neighbour(c.Target, c)
		}),
		Dependents: listOf(dependents, func(c coupling.Coupling) neighbourDocument {
			return i.neighbour(c.Source, c)
		}),
		Cascading: i.cascade(reach),
		Manifest:  manifestOf(i.Manifest),
	}
}

func (s Summary) named(pkg coupling.Package) namedDocument {
	return namedDocument{ImportPath: pkg.ImportPath, Directory: s.directoryOf(pkg)}
}

func (i ImpactJSON) neighbour(other coupling.Package, tie coupling.Coupling) neighbourDocument {
	return neighbourDocument{
		Package:  i.named(other),
		Distance: tie.Distance,
		Strengths: listOf(countsOf(tie), func(each strengthCount) strengthDocument {
			return strengthDocument{Strength: each.is, Count: each.count}
		}),
		References: len(tie.References),
	}
}

func (i ImpactJSON) cascade(reach coupling.Reach) cascadingDocument {
	return cascadingDocument{
		Affected:    len(reach.Paths),
		Percentage:  rounded(float64(len(reach.Paths)) / float64(len(i.Project.Packages())) * 100),
		SecondOrder: listOf(reach.At(2), i.named),
		Paths: listOf(reach.Paths, func(path []coupling.Package) pathDocument {
			return pathDocument{
				Package: i.named(path[len(path)-1]),
				Path:    listOf(path, func(pkg coupling.Package) string { return pkg.ImportPath }),
			}
		}),
		MaxDepth: i.MaxDepth,
		Cut:      reach.Cut,
	}
}
