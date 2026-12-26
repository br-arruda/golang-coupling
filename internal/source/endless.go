package source

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"
)

// endlessIn are the embedded fields by which a generic type has an ever larger instance of itself, as in
// "type T[E any] struct{ *T[[]E] }". Go refuses such a type, but only after it has looked for the members that the package
// uses, and a member that is not there is looked for without end: each instance embeds one that was not seen yet. So this
// comes before the check that counts.
//
// The rule is the one of Go, an "instantiation cycle": a type parameter reaches itself through the arguments of the types,
// and is made larger on the way. Without such a cycle a type has a finite number of instances, so no code that compiles has a
// field here. Go looks for it only when nothing else is wrong, and here most packages have names that were not read.
// It says whether the check that tells it ended.
func (r *reader) endlessIn(pkg *unit, files []*ast.File) (endless []*ast.Field, isEnded bool) {
	embedded := embeddedInstances(files)
	if len(embedded) == 0 {
		return nil, true
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Instances: map[*ast.Ident]types.Instance{}}
	if _, isEnded = r.checkWithNamed(embedded, pkg, files, info, func(error) {}); !isEnded {
		return nil, false
	}
	growing := growingInstances(info)
	return slices.DeleteFunc(embedded, func(field *ast.Field) bool { return !namesAnyOf(field.Type, growing) }), true
}

// isOfEndless says whether an error is of one of these fields. Each is counted by itself, as Go tells an instantiation cycle only
// of a package with no other error, and as a type made of itself only one that no pointer leads to.
func isOfEndless(mistake types.Error, endless []*ast.Field) bool {
	if strings.HasPrefix(mistake.Msg, "instantiation cycle") {
		return len(endless) > 0
	}
	return isRecursion(mistake) && slices.ContainsFunc(endless, func(field *ast.Field) bool {
		return field.Pos() <= mistake.Pos && mistake.Pos < field.End()
	})
}

// embeddedInstances are the embedded fields of the generic types that are an instance of one. The others embed the same type
// for any argument.
func embeddedInstances(files []*ast.File) []*ast.Field {
	var embedded []*ast.Field
	for _, file := range files {
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if spec.TypeParams != nil {
				embedded = append(embedded, instancesEmbeddedIn(spec.Type)...)
			}
			return false
		})
	}
	return embedded
}

func instancesEmbeddedIn(written ast.Expr) []*ast.Field {
	var embedded []*ast.Field
	ast.Inspect(written, func(node ast.Node) bool {
		if holder, ok := node.(*ast.StructType); ok {
			for _, field := range holder.Fields.List {
				if len(field.Names) == 0 && instanceIn(field.Type) != nil {
					embedded = append(embedded, field)
				}
			}
		}
		return true
	})
	return embedded
}

// instanceIn is the generic type that an embedded field is an instance of, nil when it is of a type that is not generic.
func instanceIn(embedded ast.Expr) ast.Expr {
	switch embedded := embedded.(type) {
	case *ast.StarExpr:
		return instanceIn(embedded.X)
	case *ast.ParenExpr:
		return instanceIn(embedded.X)
	case *ast.IndexExpr:
		return embedded.X
	case *ast.IndexListExpr:
		return embedded.X
	default:
		return nil
	}
}

// nameEmbedded writes the name of each embedded field, which it has anyway: the field stays where it is, and its members are
// no longer those of the type that has it. What it gives puts the fields back as they were.
func nameEmbedded(fields []*ast.Field) (restore func()) {
	for _, field := range fields {
		field.Names = []*ast.Ident{nameOfInstance(instanceIn(field.Type))}
	}
	return func() {
		for _, field := range fields {
			field.Names = nil
		}
	}
}

func nameOfInstance(generic ast.Expr) *ast.Ident {
	switch generic := generic.(type) {
	case *ast.Ident:
		return &ast.Ident{Name: generic.Name, NamePos: generic.NamePos}
	case *ast.SelectorExpr:
		return &ast.Ident{Name: generic.Sel.Name, NamePos: generic.Sel.NamePos}
	default:
		return &ast.Ident{Name: "_", NamePos: generic.Pos()} // Go refuses any other
	}
}

// flow is a type parameter that is in an argument for another: "T[[]E]" takes E to the parameter of T, and makes it larger.
type flow struct {
	from, to *types.TypeParam
	grows    bool
	by       *ast.Ident
}

// growingInstances are the names of the generic types that are given the arguments of a cycle that grows.
func growingInstances(info *types.Info) map[*ast.Ident]bool {
	flows := flowsIn(info)
	next := map[*types.TypeParam][]*types.TypeParam{}
	for _, each := range flows {
		next[each.from] = append(next[each.from], each.to)
	}
	growing := map[*ast.Ident]bool{}
	for _, larger := range flows {
		if !larger.grows || !reaches(larger.to, larger.from, next) {
			continue
		}
		for _, each := range flows {
			if reaches(larger.to, each.from, next) && reaches(each.to, larger.from, next) {
				growing[each.by] = true
			}
		}
	}
	return growing
}

func flowsIn(info *types.Info) []flow {
	var flows []flow
	for name, instance := range info.Instances {
		generic, ok := info.Uses[name].(*types.TypeName)
		if !ok {
			continue // a function, which gives no type its members
		}
		declared, ok := generic.Type().(interface{ TypeParams() *types.TypeParamList }) // a type or an alias
		if !ok {
			continue
		}
		parameters := declared.TypeParams()
		for i := range min(parameters.Len(), instance.TypeArgs.Len()) {
			argument := types.Unalias(instance.TypeArgs.At(i))
			for _, from := range parametersIn(argument) {
				flows = append(flows, flow{from, parameters.At(i), argument != from, name})
			}
		}
	}
	return flows
}

// parametersIn are the type parameters that a type is written with.
func parametersIn(of types.Type) []*types.TypeParam {
	var parts []types.Type
	switch of := types.Unalias(of).(type) {
	case *types.TypeParam:
		return []*types.TypeParam{of}
	case *types.Named: // which is written with its arguments, whatever its declaration has
		parts = slices.Collect(of.TypeArgs().Types())
	default:
		parts = partsOf(of)
	}
	var found []*types.TypeParam
	for _, part := range parts {
		found = append(found, parametersIn(part)...)
	}
	return found
}

func reaches(from, to *types.TypeParam, next map[*types.TypeParam][]*types.TypeParam) bool {
	seen := map[*types.TypeParam]bool{from: true}
	for left := []*types.TypeParam{from}; len(left) > 0; left = left[1:] {
		if left[0] == to {
			return true
		}
		for _, each := range next[left[0]] {
			if !seen[each] {
				seen[each] = true
				left = append(left, each)
			}
		}
	}
	return false
}

func namesAnyOf(in ast.Node, names map[*ast.Ident]bool) bool {
	isThere := false
	ast.Inspect(in, func(node ast.Node) bool {
		name, ok := node.(*ast.Ident)
		isThere = isThere || ok && names[name]
		return !isThere
	})
	return isThere
}
