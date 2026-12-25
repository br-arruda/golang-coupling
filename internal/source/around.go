package source

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
)

// Around is what the files of a package tell of the declarations of each one, as far as their syntax does. The one with no
// value is for a file that is alone.
type Around struct {
	// aliases are the names behind those that the package gives to a type, or to a pointer to one.
	aliases map[string]string
	// reached are the types of which another package may get a value, whether or not they are exported. When isLost, any may be.
	reached map[string]bool
	isLost  bool
	// literal are the types that are not exported and of which another package can write a literal all the same.
	literal map[string]bool
}

// AroundOf takes the texts of the files of a package that are read, and those of the ones beside them that are not, as for
// another platform: these count only when they are of the same package, and after the others.
func AroundOf(read, unread []string) Around {
	of := Around{aliases: map[string]string{}}
	var files []*ast.File
	for place, text := range append(read[:len(read):len(read)], unread...) {
		tree, err := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution)
		if place >= len(read) && len(files) > 0 && tree.Name.Name != files[0].Name.Name {
			continue
		}
		files = append(files, tree)
		of.isLost = of.isLost || err != nil // what gives a value may be in the rest of it
		for spec := range typeSpecsOf(tree) {
			if behind := ownerOf(spec.Type); spec.Assign.IsValid() && behind != "" && of.aliases[spec.Name.Name] == "" {
				of.aliases[spec.Name.Name] = behind
			}
		}
	}
	if !of.isLost {
		found := reachIn(files, of)
		of.reached, of.isLost, of.literal = found.types, found.isLost, found.literalsLedTo()
	}
	return of
}

// With is for the files of one side of a change, with the types that are reached on the other side too.
func (a Around) With(other Around) Around {
	both := func(one, other map[string]bool) map[string]bool {
		all := map[string]bool{}
		maps.Copy(all, one)
		maps.Copy(all, other)
		return all
	}
	return Around{a.aliases, both(a.reached, other.reached), a.isLost || other.isLost, both(a.literal, other.literal)}
}

// hasLiteral says whether another package can write a literal of a type: by its name, or by one that leads to it.
func (a Around) hasLiteral(name string) bool {
	return a.isLost || a.literal[name] || ast.IsExported(name)
}

// isReached says whether another package may get a value of a type.
func (a Around) isReached(name string) bool {
	return a.isLost || a.reached[name] || ast.IsExported(name)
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
