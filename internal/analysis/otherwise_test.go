package analysis_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

// changeOf is a package before and after a change, with what a review has to tell of it.
type changeOf struct {
	was, is string
	// beside are other files that both sides have, by their paths, and moved those that the second side has in another form.
	beside, moved map[string]string
	// want has each declaration that changed with its change, in the order of a review.
	want string
}

func wantToldAs(t *testing.T, changes map[string]changeOf) {
	t.Helper()
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n", "a/a.go": "package a\n\n" + change.was + "\n"}
			for path, text := range change.beside {
				files[path] = text
			}
			root := repositoryOf(t, files)
			write(t, filepath.Join(root, "a", "a.go"), "package a\n\n"+change.is+"\n")
			for path, text := range change.moved {
				write(t, filepath.Join(root, filepath.FromSlash(path)), text)
			}

			var told []string
			for _, pkg := range reviewOf(t, root, "HEAD").Packages {
				if pkg.Directory == "a" {
					for _, each := range pkg.Declarations {
						told = append(told, fmt.Sprintf("%s %s", each.Name, each.Change))
					}
				}
			}

			if got := strings.Join(told, ", "); got != change.want {
				t.Errorf("from\n%s\nto\n%s\nthe review tells %q, want %q", change.was, change.is, got, change.want)
			}
		})
	}
}

const (
	others = " " + string(review.Visible)
	inside = " " + string(review.Inside)
)

// Only a constant is a length or a constant of another, only a variable has an address, and only a type is a type.
func TestADeclarationThatBecomesOneOfAnotherKindChangedForOthers(t *testing.T) {
	t.Parallel()
	wantToldAs(t, map[string]changeOf{
		"a constant with no type":         {was: "const X = 5", is: "var X = 5", want: "X" + others},
		"a constant with a type":          {was: "const X int = 5", is: "var X int = 5", want: "X" + others},
		"a constant from outside":         {was: "import \"time\"\n\nconst D = 5 * time.Second", is: "import \"time\"\n\nvar D = 5 * time.Second", want: "D" + others},
		"a group of constants":            {was: "const (\n\tA = 1\n\tb = 2\n)", is: "var (\n\tA = 1\n\tb = 2\n)", want: "A" + others + ", b" + inside},
		"a variable to a constant":        {was: `var X = "a"`, is: `const X = "a"`, want: "X" + others},
		"a type to a variable":            {was: "type X int", is: "var X int", want: "X" + others},
		"a variable to a type":            {was: "var X int", is: "type X int", want: "X" + others},
		"a type to a variable of a value": {was: "type X int", is: "var X int = 3", want: "X" + others},
		"a value to a type":               {was: "var X = 5", is: "type X int", want: "X" + others},
		"a constant to an unknown value":  {was: "import \"os\"\n\nconst X = 5\n\nvar _ = os.Args", is: "import \"os\"\n\nvar X = os.Getpid()\n\nvar _ = os.Args", want: "X" + others},
		"a function to a variable":        {was: "func X() {}", is: "var X = func() {}", want: "X" + others},
		"a method to a field":             {was: "type T struct{}\n\nfunc (T) M() {}", is: "type T struct{ M func() }", want: "T.M" + others},
	})
}
