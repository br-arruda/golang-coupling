package output

import (
	"io"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// ReviewJSON is a review for a program. It has every part of the text, whole.
type ReviewJSON struct {
	Review
	// Version is the one of the tool.
	Version string
}

// reviewDocument keeps what was found in the code apart from what is not known, as the text does.
type reviewDocument struct {
	SchemaVersion   int              `json:"schema_version"`
	AnalyzerVersion string           `json:"analyzer_version"`
	Revision        revisionDocument `json:"revision"`
	Found           foundDocument    `json:"found_in_code"`
	Unknown         unknownDocument  `json:"not_known"`
	Manifest        manifestDocument `json:"analysis_manifest"`
}

type revisionDocument struct {
	Name       string `json:"name"`
	Commit     string `json:"commit"`
	IsAncestor bool   `json:"is_ancestor"`
	// Base is there only for a revision that is no ancestor, when it is known.
	Base string `json:"merge_base,omitempty"`
}

type foundDocument struct {
	Packages []reviewedDocument `json:"packages"`
}

type reviewedDocument struct {
	Package namedDocument `json:"package"`
	Name    string        `json:"name"`
	// Was is absent when the name is the same.
	Was string `json:"previous_name,omitempty"`
	// Is is absent for a package that is on both sides.
	Is           review.Change      `json:"change,omitempty"`
	Command      bool               `json:"is_command"`
	Files        []string           `json:"compared_files"`
	Declarations []declaredDocument `json:"declarations"`
}

// declaredDocument is a declaration that is not as it was. The place of one that was removed is that of the revision.
type declaredDocument struct {
	Name    string                   `json:"name"`
	Kind    coupling.DeclarationKind `json:"kind"`
	Change  review.Change            `json:"change"`
	Visible bool                     `json:"is_visible_to_others"`
	File    string                   `json:"file"`
	Line    int                      `json:"line"`
}

type unknownDocument struct {
	Limits      []string              `json:"limits"`
	NotCompared []notComparedDocument `json:"files_not_compared"`
	Broken      []brokenDocument      `json:"files_not_read_whole"`
	Unversioned []notComparedDocument `json:"files_with_no_earlier_version"`
	Elsewhere   int                   `json:"files_changed_elsewhere"`
}

type notComparedDocument struct {
	Reason review.Reason `json:"reason"`
	Files  []string      `json:"files"`
}

type brokenDocument struct {
	File       string `json:"file"`
	AtRevision bool   `json:"at_revision"`
	// Line is absent for a file that could not be opened.
	Line  int    `json:"line,omitempty"`
	Error string `json:"error"`
}

// Write writes the document at once, indented and with a line break at the end.
func (r ReviewJSON) Write(w io.Writer) error {
	revision := revisionDocument{Name: r.Revision, Commit: r.Commit, IsAncestor: r.Parted == nil}
	if r.Parted != nil {
		revision.Base = r.Parted.At
	}
	files := func(each review.NotCompared) notComparedDocument { return notComparedDocument(each) }
	return writeIndented(w, reviewDocument{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: r.Version,
		Revision:        revision,
		Found:           foundDocument{listOf(r.Packages, reviewedOf)},
		Unknown: unknownDocument{
			Limits:      limits,
			NotCompared: listOf(r.Unknown.NotCompared, files),
			Broken:      listOf(r.Unknown.Broken, func(each review.Broken) brokenDocument { return brokenDocument(each) }),
			Unversioned: listOf(r.Unknown.Unversioned, files),
			Elsewhere:   r.Unknown.Elsewhere,
		},
		Manifest: manifestOf(r.Unknown.Manifest),
	})
}

func reviewedOf(pkg review.Package) reviewedDocument {
	return reviewedDocument{
		Package: namedDocument{ImportPath: pkg.ImportPath, Directory: pkg.Directory},
		Name:    pkg.Name, Was: pkg.Was, Is: pkg.Is, Command: pkg.Command, Files: pkg.Files,
		Declarations: listOf(pkg.Declarations, func(each review.Declaration) declaredDocument { return declaredDocument(each) }),
	}
}
