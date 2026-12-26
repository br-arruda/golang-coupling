package source

import (
	"go/types"
	"strings"
)

// addInside keeps that the declaration which is being read uses a name of its own package. What a function declares for itself is no
// name of the package.
//
// A struct is followed by its fields and not by its own name: each of its methods has that name in front, and a function that takes or
// makes one names it too, whatever they do with the field that changed.
func (u *user) addInside(object types.Object) {
	if !u.found.FollowsInside || u.isGenerated || object == nil || object.Pkg() != u.pkg.types || !u.isFollowed(origin(object)) {
		return
	}
	used := TypeName{u.pkg.identity(), u.nameOf(object)}
	for each := range strings.SplitSeq(u.within, ", ") {
		if each == "" || each == used.Name {
			continue
		}
		if u.inside[used] == nil {
			u.inside[used] = map[string]bool{}
		}
		u.inside[used][each] = true
	}
}

// isFollowed says whether an object is one that a change of the package tells by its name, but for a struct.
func (u *user) isFollowed(object types.Object) bool {
	if method, ok := object.(*types.Func); ok && method.Signature().Recv() != nil {
		return true
	}
	if object.Parent() != u.pkg.types.Scope() {
		return u.owners[object].name != "" // a field
	}
	if _, isType := object.(*types.TypeName); isType {
		_, isStruct := object.Type().Underlying().(*types.Struct)
		return !isStruct
	}
	return true
}
