package discovery

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/regular"
)

// File is a Go file to read.
type File struct {
	// Path is the absolute path of the file.
	Path string
	// Generated says that a tool wrote the file: it is read for what the others refer to, and is no source of couplings.
	Generated bool
}

// LeftOut is a Go file that is not read.
type LeftOut struct {
	// Path is the absolute path of the file.
	Path   string
	Reason Reason
	// Tags are the fewest that build a file that is BehindTag, as -tags takes them: "a,b". An experiment of Go that is on, and
	// that the file needs off, has a "!" before its tag, as in a constraint. It is empty for any other.
	Tags string
}

// Reason is why a file is not read, in words for a report.
type Reason string

// The reasons, in the order in which they are tried: a file is told with the first that applies.
const (
	// OutsideModules is a file with no go.mod of the project at or above it, or whose nearest one declares no path.
	OutsideModules Reason = "in no module of the project"
	TestFile       Reason = "test file"
	// Excluded is a file that the rule of the caller leaves out.
	Excluded Reason = "excluded"
	// NotCheckedOut is a file that the repository has and a sparse checkout does not. The search for the files does not see
	// it: the caller that knows of it adds it to those that are left out, before they are read.
	NotCheckedOut Reason = "not in the checkout, which is sparse"
	// NotBuilt is a file that its name, its build constraint or its package clause leaves out of the build, whatever tags are set,
	// or of which it cannot be told that a tag builds it.
	NotBuilt Reason = "not built for the platform of the analysis"
	// BehindTag is a file that is built for the platform with a tag that the analysis does not set: it has those that Go sets by
	// itself and no other.
	BehindTag Reason = "built only with a tag"
	// Unreadable is a file that cannot be opened, or whose package clause or build constraint cannot be read.
	Unreadable Reason = "package clause or build constraint that cannot be read"
)

// Compiler and Architecture are those of the platform of the analysis, as go/types takes them.
const (
	Compiler     = "gc"
	Architecture = "amd64"
)

// platform is the one of the analysis, whatever the machine is, so that a project gives the same answer everywhere.
var platform = build.Context{
	GOOS:        "linux",
	GOARCH:      Architecture,
	CgoEnabled:  true,
	Compiler:    Compiler,
	ToolTags:    toolTags(nil),
	ReleaseTags: build.Default.ReleaseTags, // those of the Go that built this program
	OpenFile: func(path string) (io.ReadCloser, error) {
		file, err := regular.Open(path)
		if err != nil {
			return nil, err // and not a file that is nil
		}
		return file, nil
	},
}

// IsBuilt says whether Go builds a file for the platform of the analysis with no tag, by its name and its build constraint.
func IsBuilt(file string) (bool, error) {
	return platform.MatchFile(filepath.Dir(file), filepath.Base(file))
}

// ParseFile is parser.ParseFile for a file that the project names.
func ParseFile(positions *token.FileSet, file string, mode parser.Mode) (*ast.File, error) {
	text, err := regular.Read(file)
	if err != nil {
		return nil, err
	}
	return parser.ParseFile(positions, file, text, mode)
}

// Platform is the one that decides which files build, as a report shows it: "linux/amd64 with cgo".
func Platform() string {
	cgo := map[bool]string{true: "with cgo", false: "without cgo"}
	return platform.GOOS + "/" + platform.GOARCH + " " + cgo[platform.CgoEnabled]
}

// testSuffix ends the names of the test files.
const testSuffix = "_test.go"

// notAPackage is the name that go/build keeps for a file that only documents a directory.
const notAPackage = "documentation"

// readFile reads a Go file up to its package clause, or gives the reason why it is left out. What is no regular file, as a pipe, is not
// opened. Go builds no package with a file that it cannot read, a test too, so such a test is no other thing here than any other file.
func readFile(directory, name string, excludes func(file string) bool) (*ast.File, Reason) {
	file := filepath.Join(directory, name)
	isTest := strings.HasSuffix(name, testSuffix)
	if isTest && canBeRead(file) {
		return nil, TestFile
	}
	if excludes(file) {
		return nil, Excluded
	}
	builds, err := IsBuilt(file)
	switch {
	case isTest && err == nil: // its name leaves it out, whatever it is
		return nil, TestFile
	case !builds && err == nil:
		return nil, NotBuilt
	}
	clause, err := ParseFile(token.NewFileSet(), file, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return nil, Unreadable
	}
	if clause.Name.Name == notAPackage {
		return nil, NotBuilt
	}
	if !builds { // its constraint does not parse, so nobody knows of which builds it is, and Go refuses its package
		return nil, Unreadable
	}
	return clause, ""
}

// canBeRead says whether a file opens.
func canBeRead(file string) bool {
	opened, err := regular.Open(file)
	if err != nil {
		return false
	}
	_ = opened.Close() // nothing was written in it
	return true
}

// leftOutFor tells a file that is left out for this reason, and one that is not built for want of a tag with that tag.
func leftOutFor(reason Reason, file string) LeftOut {
	if reason == NotBuilt {
		if tags, _ := tagsFor(file); len(tags) > 0 {
			return LeftOut{Path: file, Reason: BehindTag, Tags: strings.Join(tags, ",")}
		}
	}
	return LeftOut{Path: file, Reason: reason}
}

// generatedMarks are the words, in lower case, that say that a tool wrote the file. They are those of the "lax" mode of
// golangci-lint, because many tools do not write the line that Go defines for it, which the first of them finds:
// https://github.com/golangci/golangci-lint/blob/main/pkg/result/processors/exclusion_generated_file_matcher.go
// The last one differs: there it starts with "* ", which misses the files that Swagger Codegen writes with no space after the
// "*", as the eight generated_base_api_*.go of Grafana.
var generatedMarks = []string{"code generated", "do not edit", "autogenerated file", "generated by: swagger codegen"}

// generatedPrefix starts the names that the code generators of Kubernetes give to their files, so that these sort last. Not
// all of them write a header, as the zz_openapi_gen.go of Grafana. No other name is evidence enough.
const generatedPrefix = "zz_"

// isGenerated says whether the name of a file, or a comment before its package clause, tells that a tool wrote it.
func isGenerated(name string, clause *ast.File) bool {
	return strings.HasPrefix(name, generatedPrefix) || hasMark(clause)
}

// SaysGenerated is what a file, given by its path, tells of a tool, also when its package clause cannot be read. One that is no Go file, as a
// go.mod, tells nothing.
func SaysGenerated(path string) (bool, error) {
	name := filepath.Base(path)
	if filepath.Ext(name) != ".go" || strings.HasPrefix(name, generatedPrefix) {
		return filepath.Ext(name) == ".go", nil
	}
	content, err := regular.Read(path)
	if err != nil {
		return false, err
	}
	var scan scanner.Scanner
	scan.Init(token.NewFileSet().AddFile(name, -1, len(content)), content, nil, scanner.ScanComments)
	for {
		_, kind, text := scan.Scan()
		if kind != token.COMMENT || isMark(text) {
			return kind == token.COMMENT, nil
		}
	}
}

func hasMark(clause *ast.File) bool {
	for _, group := range clause.Comments {
		for _, comment := range group.List {
			if comment.Pos() < clause.Package && isMark(comment.Text) {
				return true
			}
		}
	}
	return false
}

func isMark(comment string) bool {
	comment = strings.ToLower(comment)
	return slices.ContainsFunc(generatedMarks, func(mark string) bool { return strings.Contains(comment, mark) })
}

// mayDeclare says whether a file that was left out may be of the package of its directory, for which the function tells the names.
// One that says another name is not, as a program that is only run by hand beside the package, nor is a test, also one that cannot be read.
func mayDeclare(file string, isOfPackage func(name string) bool) bool {
	return !strings.HasSuffix(file, testSuffix) && isOf(file, isOfPackage)
}

// MayHave says whether a file says the name of the package, or cannot be read.
func (p Package) MayHave(file string) bool {
	return isOf(file, func(name string) bool { return name == p.Name })
}

// isOf says whether a file is of a package, for which the function tells the names, or cannot be read.
func isOf(file string, isOfPackage func(name string) bool) bool {
	clause, err := ParseFile(token.NewFileSet(), file, parser.PackageClauseOnly)
	return err != nil || isOfPackage(clause.Name.Name)
}

// unreadable is the error of a file or a directory that cannot be read, in plain words.
func unreadable(path string, err error) error {
	return fmt.Errorf("%s cannot be read: %w", legible.Name(path), regular.CauseOf(err))
}
