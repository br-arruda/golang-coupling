package output

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// maxAvailable is how many packages are shown to a person whose name fits none.
const maxAvailable = 10

// PackageNamed is the package of the project that a person means by this name. When there is not exactly one, the error
// shows the names to choose from.
func PackageNamed(project *coupling.Project, name string) (coupling.Package, error) {
	switch named := project.Named(name); len(named) {
	case 1:
		return named[0], nil
	case 0:
		if support := project.TestSupportNamed(name); len(support) > 0 {
			return coupling.Package{}, errors.New(isOfTestSupport(project, strconv.Quote(name), support) + aboutTestSupport)
		}
		all := project.Packages()
		text := fmt.Sprintf("no package of the project has the name %q\n\nAvailable packages:", name)
		for at, each := range all[:min(maxAvailable, len(all))] {
			text += fmt.Sprintf("\n  %d. %s", at+1, nameOf(project, each))
		}
		if more := len(all) - maxAvailable; more > 0 {
			text += fmt.Sprintf("\n  ... and %d more", more)
		}
		return coupling.Package{}, errors.New(text)
	default:
		return coupling.Package{}, fmt.Errorf("the name %q fits %d packages\n\nUse one of these names:\n  - %s",
			name, len(named), strings.Join(listOf(named, func(each coupling.Package) string { return nameOf(project, each) }), "\n  - "))
	}
}

// isOfTestSupport says of a name, which is quoted already, that these packages have it, and aboutTestSupport why that has no answer.
func isOfTestSupport(project *coupling.Project, name string, support []coupling.Package) string {
	return fmt.Sprintf("the name %s is that of test support (%s)", name, strings.Join(listOf(support, func(each coupling.Package) string { return nameOf(project, each) }), ", "))
}

const aboutTestSupport = ": each file there that is no test has a declaration that takes a type of a test, as `testing.T` or `testing.TB`, " +
	"and no code of the product that was found imports it. It was read as test files are, so what a change of it would reach is not known"
