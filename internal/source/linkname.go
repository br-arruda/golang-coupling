package source

import (
	"go/ast"
	"net/url"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// addLinknames adds the references of the directives that tie a name of the file to one that another package declares.
func (u *user) addLinknames(comments []*ast.CommentGroup) {
	for _, group := range comments {
		for _, comment := range group.List {
			if importPath, name := linkedBy(comment.Text); importPath != "" {
				u.add(u.target(importPath), u.referenceAt(coupling.Linkname, name, comment.Pos()))
			}
		}
	}
}

// linkedBy gives the package and the name that a comment ties, both empty when it is no such directive. A path has its dots
// after the last "/" written as "%2e", because a dot ends it there.
func linkedBy(comment string) (importPath, name string) {
	words := strings.Fields(comment)
	if len(words) != 3 || words[0] != "//go:linkname" {
		return "", ""
	}
	last := strings.LastIndex(words[2], "/") + 1
	element, name, hasName := strings.Cut(words[2][last:], ".")
	if !hasName {
		return "", ""
	}
	importPath, err := url.PathUnescape(words[2][:last] + element)
	if err != nil {
		return "", ""
	}
	return importPath, strings.NewReplacer("(*", "", ")", "").Replace(name)
}
