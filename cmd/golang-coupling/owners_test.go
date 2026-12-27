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

// A person is not left with a count: the decision is named, with the reason, and the one that was checked is not.
func TestADecisionThatTheChangeDoesNotTouchIsNamedWhenItWasNotChecked(t *testing.T) {
	const program = "package main\n\nimport _ \"example.com/shop/tax\"\n\nfunc main() {}\n"
	const decision = "\n[[decisions]]\nid = \"about-%[1]s\"\npackages = [\"%[1]s\"]\nreason = \"One\"\nreview_on = [\"new-issue\"]\n"
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.27\n", ".coupling-context.toml": "version = 1\n" + fmt.Sprintf(decision, "tax") + fmt.Sprintf(decision, "store"),
		"tax/tax.go": "package tax\n", "store/store.go": "package store\n", "web/web.go": "package web\n", "tools/a.go": program, "tools/b.go": program,
	})
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a shop")
	write(t, filepath.Join(root, "web", "web.go"), "package web\n\nfunc Serve() {}\n")

	const want = "nor a trigger that fired. For 1 of them not every trigger could be checked:\n    - about-tax: new-issue: not every reference of ./tools, nor of what uses it, is known, " +
		"for several programs in one directory: give each program a directory of its own, which ends this\n"
	if printed := succeed(t, "--changed-since", "HEAD", root); !strings.Contains(printed, want) || strings.Contains(printed, "about-store") {
		t.Errorf("the review is\n%s\nwant in it\n%sand no word of about-store", printed, want)
	}
	for _, flag := range []string{"--json", "--agent"} {
		if printed := succeed(t, flag, "--changed-since", "HEAD", root); !strings.Contains(printed, "about-tax") || strings.Contains(printed, "about-store") {
			t.Errorf("golang-coupling %s prints\n%s\nwant about-tax in it, and not about-store", flag, printed)
		}
	}
}

// No type from outside is read, not even one of Go, so the use of Reset is not found: the decision is kept, and says so.
func TestADecisionOnOtherOwnersSaysThatAUseThroughATypeFromOutsideIsNotFound(t *testing.T) {
	const store = "package store\n\ntype T struct{}\n\nfunc (*T) Reset(%s) {}\n"
	root := projectOf(t, map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.27\n", "CODEOWNERS": "/store/ @store\n/web/ @web\n", "store/store.go": fmt.Sprintf(store, ""),
		".coupling-context.toml": "version = 1\n\n[[decisions]]\nid = \"about-store\"\npackages = [\"store\"]\nreason = \"One\"\nreview_on = [\"cross-team\"]\n",
		"web/web.go":             "package web\n\nimport (\n\t\"sync/atomic\"\n\n\t\"example.com/shop/store\"\n)\n\nvar cur atomic.Pointer[store.T]\n\nfunc Serve() { cur.Load().Reset() }\n",
	})
	gittest.Init(t, root)
	git(t, root, "add", "--all")
	git(t, root, "commit", "--quiet", "--message", "a shop")
	write(t, filepath.Join(root, "store", "store.go"), fmt.Sprintf(store, "n ...int"))

	const limit = "A use through a type from outside the project, as store.T in atomic.Pointer[store.T], would not have been seen as one of other owners."
	const want = "Kept: about-store\n  Reason: One\n  Checked, and nothing of it happened: cross-team\n  " + limit + "\n"
	if printed := succeed(t, "--changed-since", "HEAD", root); !strings.Contains(printed, want) {
		t.Errorf("the review is\n%s\nwant in it\n%s", printed, want)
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
