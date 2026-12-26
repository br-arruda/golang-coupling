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
			if own, written, name := linkedBy(comment.Text); written != "" {
				importPath := u.resolve(u.pkg.Module, written)
				reference := u.referenceAt(coupling.Linkname, name, comment.Pos())
				reference.In = own
				u.add(u.target(importPath), reference)
				u.reach(importPath, name)
			}
		}
	}
}

// linkedBy gives the name of the file that a comment ties and the package and the name that it ties it to, all empty when it
// is no such directive. A path has its dots
// after the last "/" written as "%2e", because a dot ends it there.
func linkedBy(comment string) (own, importPath, name string) {
	words := strings.Fields(comment)
	if len(words) != 3 || words[0] != "//go:linkname" {
		return "", "", ""
	}
	last := strings.LastIndex(words[2], "/") + 1
	element, name, hasName := strings.Cut(words[2][last:], ".")
	if !hasName {
		return "", "", ""
	}
	importPath, err := url.PathUnescape(words[2][:last] + element)
	if err != nil {
		return "", "", ""
	}
	return words[1], importPath, strings.NewReplacer("(*", "", ")", "").Replace(name)
}
