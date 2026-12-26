package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/gittest"
)

const ownersOfWeb = "\n[[components]]\nname = \"web\"\npackages = ['internal/web/**']\nowners = [\"@web\"]\n"

// withoutOwners takes the owners out of each part of a document.
func withoutOwners(document any) {
	switch part := document.(type) {
	case map[string]any:
		delete(part, "owners")
		for _, each := range part {
			withoutOwners(each)
		}
	case []any:
		for _, each := range part {
			withoutOwners(each)
		}
	}
}

func TestTheOwnersThatAChangeOrAFocusCrossesToAreInEveryOutputOfAReview(t *testing.T) {
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.27\n", "CODEOWNERS": "* @all\nweb/ @web\n[a-z]/ @c\n",
		"store/store.go": "package store\n\nfunc Get() {}\n", "web/web.go": "package web\n\nimport \"example.com/shop/store\"\n\nfunc Serve() { store.Get() }\n",
	})
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a shop")
	write(t, filepath.Join(root, "store", "store.go"), "package store\n\nfunc Get(...int) {}\n")

	for flags, want := range map[string]string{
		"--changed-since HEAD":         "\n    - @web: ./web\n",
		"--json --changed-since HEAD":  `"answer": "other",`,
		"--agent --changed-since HEAD": `"answer":"other",`,
		"--agent --focus store":        `"answer":"other",`,
	} {
		printed := succeed(t, append(strings.Fields(flags), root)...)
		if !strings.Contains(strings.ReplaceAll(printed, `"answer": "other"`, `"answer":"other"`), strings.ReplaceAll(want, `": "`, `":"`)) {
			t.Errorf("golang-coupling %s prints\n%s\nwant in it\n%s", flags, printed, want)
		}
	}
	for _, flags := range [][]string{{"--changed-since", "HEAD"}, {"--focus", "store"}} {
		owners := at(t, agentOf(t, append(append([]string{"--agent"}, flags...), root)...), "owners")
		if tell := fmt.Sprintln(at(t, owners, "to_tell", "entries", 0, "owners", "entries"), at(t, owners, "file"), at(t, owners, "lines_not_read", "entries", 0, "line")); tell != "[@web] CODEOWNERS 3\n" {
			t.Errorf("%s has the owners %v, want @web to be told, by CODEOWNERS and with its line 3 not read", flags, owners)
		}
	}
}
