package source_test

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

func TestTheImportsOfATextGetOtherPathsAndNothingElseChanges(t *testing.T) {
	const text = "// Code generated from \"a\".\npackage gen\n\n//line other.txt:90\nimport (\n\t\"a\"\n\tn `a/b` // of \"a\"\n\t_ \"c\"\n)\nimport \"a\"\n\nvar A = \"a\" + n.B\n"
	const want = "// Code generated from \"a\".\npackage gen\n\n//line other.txt:90\nimport (\n\t\"x/a\"\n\tn \"x/a/b\" // of \"a\"\n\t_ \"c\"\n)\nimport \"x/a\"\n\nvar A = \"a\" + n.B\n"
	longer := func(path string) string {
		if strings.HasPrefix(path, "a") {
			return "x/" + path
		}
		return path
	}

	if got := string(source.WithImports([]byte(text), longer)); got != want {
		t.Errorf("the text is\n%s\nwant\n%s", got, want)
	}
	if got := string(source.WithImports([]byte("package\n\nimport \"a\"\n"), longer)); got != "package\n\nimport \"a\"\n" {
		t.Errorf("a text that cannot be read is now\n%s\nwant it as it was", got)
	}
}
