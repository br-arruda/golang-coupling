package output

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

type issueDocument struct {
	// ID is the same in every analysis that finds the issue, whatever its severity and its counts are, for as long as the path
	// of its module is the same.
	ID             string       `json:"id"`
	Kind           balance.Kind `json:"issue_type"`
	Severity       string       `json:"severity"`
	Source         string       `json:"source"`
	Target         string       `json:"target"`
	Description    string       `json:"description"`
	Action         string       `json:"suggestion"`
	Score          rounded      `json:"balance_score"`
	CountsForGrade bool         `json:"counts_for_grade"`
	// Evidence has a referenceDocument for each reference of the coupling that the issue is about, the coChangeDocument of a
	// hidden coupling or the functionDocument of an issue about a function. It is empty for an issue about one package,
	// which has its counts in the description.
	Evidence []any `json:"evidence"`
}

type referenceDocument struct {
	File string        `json:"file_path"`
	Line int           `json:"line"`
	Kind coupling.Kind `json:"kind"`
	// Name is absent for an import of which no name is known to be used.
	Name string `json:"name,omitempty"`
	// ForEffect is there, and true, only for a BareImport that is written with "_", so that the file uses no name through
	// it. Of a BareImport without it, which names the file uses is not known.
	ForEffect bool              `json:"is_for_effect,omitempty"`
	Strength  coupling.Strength `json:"inferred_strength"`
}

// functionDocument is a function and where it is declared, in the fields of a reference.
type functionDocument struct {
	File string `json:"file_path"`
	Line int    `json:"line"`
	Name string `json:"name"`
}

type coChangeDocument struct {
	FirstFile  string  `json:"file_a"`
	SecondFile string  `json:"file_b"`
	Commits    int     `json:"co_change_count"`
	Tied       int     `json:"with_import_count,omitempty"`
	Ratio      rounded `json:"coupling_ratio"`
	Strong     bool    `json:"is_strong"`
}

// tie is the import paths of the source and of the target of a coupling.
type tie struct{ source, target string }

// evidence is where an analysis found what its issues say.
type evidence struct {
	references map[tie][]coupling.Reference
	functions  map[balance.Issue]coupling.Signature
	coChanges  []balance.CoChange
}

func evidenceOf(project *coupling.Project, coChanges []balance.CoChange) evidence {
	references := map[tie][]coupling.Reference{}
	for _, c := range project.Couplings() {
		references[tie{c.Source.ImportPath, c.Target.ImportPath}] = c.References
	}
	return evidence{references: references, functions: balance.FunctionsOfIssues(project), coChanges: coChanges}
}

func (e evidence) issue(issue balance.Issue) issueDocument {
	return issueDocument{
		ID:             identifierOf(issue.Key()),
		Kind:           issue.Kind,
		Severity:       issue.Severity.String(),
		Source:         issue.Source,
		Target:         issue.Target,
		Description:    issue.Description,
		Action:         issue.Action,
		Score:          rounded(issue.Score),
		CountsForGrade: issue.Graded(),
		Evidence:       e.of(issue),
	}
}

func identifierOf(key balance.Key) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{string(key.Kind), key.Source, key.Target}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

func (e evidence) of(issue balance.Issue) []any {
	if function, ok := e.functions[issue]; ok {
		return []any{functionDocument{File: function.File, Line: function.Line, Name: function.Name}}
	}
	if together, ok := issue.FilesTogether(e.coChanges); ok {
		return []any{coChangeOf(together)}
	}
	return listOf(e.references[tie{issue.Source, issue.Target}], func(reference coupling.Reference) any {
		return referenceOf(reference)
	})
}

func referenceOf(reference coupling.Reference) referenceDocument {
	return referenceDocument{
		File: reference.File, Line: reference.Line, Kind: reference.Kind, Name: reference.Name,
		ForEffect: reference.ForEffect, Strength: reference.Kind.Strength(),
	}
}

func coChangeOf(together balance.CoChange) coChangeDocument {
	return coChangeDocument{
		FirstFile: together.FirstFile, SecondFile: together.SecondFile,
		Commits: together.Commits, Tied: together.Tied, Ratio: rounded(together.Ratio), Strong: together.IsStrong(),
	}
}
