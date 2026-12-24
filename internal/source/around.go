package source

import (
	"go/parser"
	"go/token"
)

// Around is what the files of a package tell of the declarations of each one, as far as their syntax does. The one with no
// value is for a file that is alone.
type Around struct {
	// aliases are the names behind those that the package gives to a type, or to a pointer to one.
	aliases map[string]string
}

// AroundOf takes the texts of the files of a package that are read, and those of the ones beside them that are not, as for
// another platform: these count only when they are of the same package, and after the others.
func AroundOf(read, unread []string) Around {
	of := Around{aliases: map[string]string{}}
	name := ""
	for place, text := range append(read[:len(read):len(read)], unread...) {
		tree, _ := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution)
		if tree == nil || place >= len(read) && tree.Name.Name != name {
			continue
		}
		name = tree.Name.Name
		for spec := range typeSpecsOf(tree) {
			if behind := ownerOf(spec.Type); spec.Assign.IsValid() && behind != "" && of.aliases[spec.Name.Name] == "" {
				of.aliases[spec.Name.Name] = behind
			}
		}
	}
	return of
}

// typeBehind is the name of the type that a name of the package stands for: another one when it is an alias.
func (a Around) typeBehind(name string) string {
	behind := name
	for range a.aliases { // no more, as two may be wrong and stand for each other
		next, isAlias := a.aliases[behind]
		if !isAlias {
			return behind
		}
		behind = next
	}
	if _, isAlias := a.aliases[behind]; isAlias {
		return name
	}
	return behind
}
