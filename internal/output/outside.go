package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Dependencies is the text about what the project uses outside it. It closes as a trace does, since it shows no finding.
type Dependencies struct {
	Summary
	Outside balance.Outside
	// All asks for every package that uses a module, in place of the first ones.
	All bool
}

// notFlagged says why the list has no issue in it.
const notFlagged = "Nothing here is flagged: a module that many packages use is most often used so by design. The list is for a " +
	"person who plans an upgrade or a replacement of a module, with the packages that it would reach.\n"

// Write writes the whole text at once. Its lines end with "\n" on every system.
func (d Dependencies) Write(w io.Writer) error {
	d.Manifest = d.Manifest.OfReading()
	_, err := io.WriteString(w, joined("\n", d.heading(), d.modules(), notFlagged, d.notAnalyzed(plain)))
	return err
}

func (d Dependencies) heading() string {
	standard, notRead := "not used", ""
	if d.Outside.StandardPackages > 0 {
		standard = fmt.Sprintf("%d of its packages, used by %s", d.Outside.StandardPackages, d.shareOf(d.Outside.StandardUsers))
	}
	if d.Outside.NotRead > 0 {
		notRead = "Not listed: " + numbered(d.Outside.NotRead, "%d package of the project itself that was not read",
			"%d packages of the project itself that were not read")
	}
	return linesOf("External Dependency Coupling: "+legible.Name(d.Name), strings.Repeat("═", 59),
		fmt.Sprintf("External modules: %d  Direct references: %d", len(d.Outside.Modules), d.Outside.References()),
		"Standard library: "+standard, notRead)
}

// shareOf tells a number of packages of the project with the share of them that it is.
func (d Dependencies) shareOf(packages int) string {
	return numbered(packages, "%d package", "%d packages") + " (" + percentage(packages, len(d.Project.Packages())) + ")"
}

func (d Dependencies) modules() string {
	if len(d.Outside.Modules) == 0 {
		return "No external module couplings detected.\n"
	}
	text := "Modules by Breadth:\n"
	for at, module := range d.Outside.Modules {
		text += fmt.Sprintf("%d. %s (%s; %s, %s, dominant: %s)\n   packages: %s\n", at+1, legible.Name(module.Path), versionsOf(module),
			d.shareOf(len(module.Users)), numbered(module.References, "%d reference", "%d references"), module.Strength, d.users(module))
	}
	return text
}

func versionsOf(module balance.OutsideModule) string {
	versions := strings.Join(listOf(module.Required, func(each coupling.Requirement) string {
		if each.Replaced {
			return legible.Name(each.Version) + " replaced"
		}
		return legible.Name(each.Version)
	}), ", ")
	switch len(module.Required) {
	case 0:
		return "module: not known"
	case 1:
		return "version: " + versions
	default:
		return "versions: " + versions
	}
}

// maxUsers is how many of the packages that use a module are named.
const maxUsers = 5

func (d Dependencies) users(module balance.OutsideModule) string {
	names := listOf(module.Users, func(each coupling.Package) string { return nameOf(d.Project, each) })
	if more := len(names) - maxUsers; more > 0 && !d.All {
		return strings.Join(names[:maxUsers], ", ") + fmt.Sprintf(" and %d more — see --all", more)
	}
	return strings.Join(names, ", ")
}
