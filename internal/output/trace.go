package output

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Trace is the text that follows a name across the packages: where it is declared, what it uses and what uses it.
type Trace struct {
	Summary
	// Of is the name, as the person gave it.
	Of string
	// Found is the name in each package that declares it. When there is none, the text has the names that contain this one.
	Found []coupling.Trace
}

// onlyWhatCrosses says what no trace has.
const onlyWhatCrosses = "The uses inside the package that declares the name are not listed, since only what crosses a package is read as a coupling.\n"

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (t Trace) Write(w io.Writer) error {
	text := t.notFound
	if len(t.Found) > 0 {
		text = t.found
	}
	t.Manifest = t.Manifest.OfReading()
	return writeText(w, joined("\n", text(), t.notAnalyzed(plain)))
}

func (t Trace) found() string {
	parts := []string{fmt.Sprintf("Dependency Trace: %s\n%s\n", legible.Name(t.Of), strings.Repeat("═", 50))}
	for _, each := range t.Found {
		parts = append(parts, t.definition(each), t.dependsOn(each), t.dependedBy(each))
	}
	return joined("\n", append(parts, onlyWhatCrosses+t.members())...)
}

func (t Trace) definition(of coupling.Trace) string {
	return fmt.Sprintf("📍 Defined in:\n   %s (%s) - %s\n",
		nameOf(t.Project, of.Package), of.Declaration.Kind, placeOf(of.Declaration.File, of.Declaration.Line))
}

func (t Trace) dependsOn(of coupling.Trace) string {
	if of.Declaration.Generated {
		return "📤 Depends on: not read, since a tool wrote the file\n"
	}
	whole := ""
	if of.Declaration.IsPart() {
		whole = fmt.Sprintf(", those of the whole %s %s", t.kindOfWhole(of), of.Declaration.Whole())
	}
	return fmt.Sprintf("📤 Depends on (%d items%s):\n%s", len(of.Uses), whole, t.uses(of.Uses))
}

// kindOfWhole is what the declaration that has the traced part is. One that no other package can name is a type, because only
// a type gives its parts without its own name.
func (t Trace) kindOfWhole(of coupling.Trace) coupling.DeclarationKind {
	for _, each := range t.Project.Declarations(of.Package) {
		if each.Name == of.Declaration.Whole() {
			return each.Kind
		}
	}
	return coupling.TypeDeclaration
}

func (t Trace) dependedBy(of coupling.Trace) string {
	by := slices.Clone(of.UsedBy)
	for i := range by {
		by[i].Reference.Name = by[i].Reference.In // what a person looks for there is who makes the reference
	}
	return fmt.Sprintf("📥 Depended by (%d items):\n%s", len(by), t.uses(by))
}

var strengthMarks = map[coupling.Strength]string{
	coupling.Intrusive: "🔴", coupling.Functional: "🟠", coupling.Model: "🟡", coupling.Contract: "🟢",
}

// uses lists the references below the package at the other end of each. They come by package.
func (t Trace) uses(uses []coupling.Use) string {
	if len(uses) == 0 {
		return "   (none)\n"
	}
	var text strings.Builder
	for i, each := range uses {
		if i == 0 || uses[i-1].Package != each.Package {
			_, _ = fmt.Fprintf(&text, "   %s\n", nameOf(t.Project, each.Package))
		}
		text.WriteString("      " + useLine(each.Reference.Name, each.Reference) + "\n")
	}
	return text.String()
}

// useLine tells a reference by the name of what is at its other end.
func useLine(name string, reference coupling.Reference) string {
	strength := reference.Kind.Strength()
	return fmt.Sprintf("%s %s (%s, %s) - %s", strengthMarks[strength], legible.Name(name), reference.Kind, strength, placeOf(reference.File, reference.Line))
}

// members says where the uses of the parts of a type are, when a type was traced.
func (t Trace) members() string {
	if !slices.ContainsFunc(t.Found, func(each coupling.Trace) bool { return each.Declaration.Kind == coupling.TypeDeclaration }) {
		return ""
	}
	return "The uses of its methods and fields are told with their own names, as in --trace Client.Do.\n"
}

// maxSimilar is how many names are suggested.
const maxSimilar = 10

func (t Trace) notFound() string {
	return fmt.Sprintf("Item '%s' not found: no package of the project declares it as a name that another package can use, "+
		"exported or reached by a //go:linkname.\n\n%s", legible.Name(t.Of), t.similar())
}

func (t Trace) similar() string {
	similar := t.Project.Similar(t.Of)
	var lines []string
	for _, each := range similar[:min(maxSimilar, len(similar))] {
		lines = append(lines, fmt.Sprintf("- %s (%s in %s)", legible.Name(each.Declaration.Name), each.Declaration.Kind, nameOf(t.Project, each.Package)))
	}
	if more := len(similar) - len(lines); more > 0 {
		lines = append(lines, fmt.Sprintf("... and %d more", more))
	}
	if len(lines) == 0 {
		return "No similar items found.\n"
	}
	return section("Similar items:", lines...)
}
