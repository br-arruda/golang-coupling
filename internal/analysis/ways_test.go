package analysis_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/review"
)

// restingWay is one in which Get rests on what changes: a declaration as it was and as it is, with the rest of the package, which has the same
// text on both sides. A name in front of a dot is the kind of what changed.
type restingWay struct{ was, is, rest string }

// followedWays are those by which a change is followed to Get.
var followedWays = map[string]restingWay{
	"function.a call":              {"func f() int { return 1 }", "func f() int { return 2 }", "func Get() int { return f() }"},
	"function.a value":             {"func f() int { return 1 }", "func f() int { return 2 }", "var v = f\n\nfunc Get() int { return v() }"},
	"function.a closure":           {"func f() int { return 1 }", "func f() int { return 2 }", "func Get() int { return func() int { return f() }() }"},
	"function.a keyed element":     {"func f() int { return 1 }", "func f() int { return 2 }", "type t struct{ n int }\n\nfunc Get() int { return t{n: f()}.n }"},
	"function.an unkeyed element":  {"func f() int { return 1 }", "func f() int { return 2 }", "func Get() int { return []int{f()}[0] }"},
	"function.a generic one":       {"func f[T any](x T) T { return x }", "func f[T any](x T) T { var y T; return y }", "func Get() int { return f(1) }"},
	"function.its result":          {"func f() int { return 1 }", "func f() uint8 { return 1 }", "func Get() bool { x := f(); return x > 0 }"},
	"function.a type by its value": {"func f() int { return 1 }", "func f() uint8 { return 1 }", "var v = f()\n\nfunc Get() bool { return v > 0 }"},

	"method.a call":                 {"func (t) m() int { return 1 }", "func (t) m() int { return 2 }", "type t int\n\nfunc Get() int { return t(0).m() }"},
	"method.a value":                {"func (t) m() int { return 1 }", "func (t) m() int { return 2 }", "type t int\n\nfunc Get() int { g := t(0).m; return g() }"},
	"method.an expression":          {"func (t) m() int { return 1 }", "func (t) m() int { return 2 }", "type t int\n\nfunc Get() int { return t.m(0) }"},
	"method.of what is embedded":    {"func (t) m() int { return 1 }", "func (t) m() int { return 2 }", "type t int\n\ntype u struct{ *t }\n\nfunc Get() int { return u{}.m() }"},
	"method.of a generic type":      {"func (t[T]) m() int { return 1 }", "func (t[T]) m() int { return 2 }", "type t[T any] struct{}\n\nfunc Get() int { return t[int]{}.m() }"},
	"method.by a value of a call":   {"func (t) m() int { return 1 }", "func (t) m() int { return 2 }", "type t int\n\nfunc mk() t { return 0 }\n\nfunc Get() int { x := mk(); return x.m() }"},
	"method.its receiver a pointer": {"func (t) m() int { return 1 }", "func (*t) m() int { return 1 }", "type t int\n\nfunc Get() int { var x t; return x.m() }"},
	"method.of an interface": {"type t interface{ m() int }", "type t interface{ m() uint8 }",
		"type u struct{ t t }\n\nfunc Get() bool { return u{}.t.m() > 0 }"},
	"method.of an interface that is embedded": {"type t interface{ m() int }", "type t interface{ m() uint8 }",
		"type u struct{ t }\n\nfunc Get() bool { return u{}.m() > 0 }"},
	"method.of an interface that is in another": {"type t interface{ m() int }", "type t interface{ m() uint8 }",
		"type v interface{ t }\n\nfunc Get(x v) bool { return x.m() > 0 }"},

	"type.a variable":                            {"type t []int", "type t []int64", "var v t\n\nfunc Get() int { return len(v) }"},
	"type.a parameter":                           {"type t []int", "type t []int64", "func Get() int { return f(nil) }\n\nfunc f(x t) int { return len(x) }"},
	"type.a result":                              {"type t []int", "type t []int64", "func f() (x t) { return }\n\nfunc Get() int { return len(f()) }"},
	"type.a conversion":                          {"type t int", "type t uint8", "func Get() int { x := 300; return int(t(x)) }"},
	"type.a literal":                             {"type t []int", "type t [3]int", "func Get() int { return len(t{1, 2}) }"},
	"type.an element":                            {"type t int", "type t uint8", "type u []t\n\nvar v u\n\nfunc Get() bool { return v[0] > 0 }"},
	"type.a key":                                 {"type t int", "type t uint8", "type u map[t]int\n\nfunc Get(x u) int { return len(x) }"},
	"type.a field":                               {"type t []int", "type t []int64", "type u struct{ n t }\n\nvar v u\n\nfunc Get() int { return len(v.n) }"},
	"type.an exported field":                     {"type t []int", "type t []int64", "type U struct{ N t }\n\nvar v U\n\nfunc Get() int { return len(v.N) }"},
	"type.a field of a field":                    {"type t []int", "type t []int64", "type u struct{ in struct{ n t } }\n\nvar v u\n\nfunc Get() int { return len(v.in.n) }"},
	"type.a field of an alias":                   {"type t []int", "type t []int64", "type u = struct{ n t }\n\nfunc mk() u { return u{} }\n\nfunc Get() int { return len(mk().n) }"},
	"type.a field of a slice":                    {"type t []int", "type t []int64", "type u []struct{ n t }\n\nvar v u\n\nfunc Get() int { return len(v[0].n) }"},
	"type.an embedded one":                       {"type t []int", "type t []int64", "type u struct{ t }\n\nvar v u\n\nfunc Get() int { return len(v.t) }"},
	"type.a length":                              {"type t [2]int", "type t [3]int", "const n = len(t{})\n\nfunc Get() int { return n }"},
	"type.a constraint":                          {"type t interface{ ~int }", "type t interface{ ~int | ~uint8 }", "func f[T t](x T) T { return x }\n\nfunc Get() int { return f(1) }"},
	"type.a constraint of a type":                {"type t interface{ ~int }", "type t interface{ ~int | ~uint8 }", "type u[T t] []T\n\nfunc Get() int { return len(u[int]{}) }"},
	"type.a constraint of struct":                {"type t interface{ ~int }", "type t interface{ ~int | ~uint8 }", "type u[T t] struct{ n T }\n\nfunc Get() int { return u[int]{}.n }"},
	"type.an argument":                           {"type t int", "type t uint8", "func f[T any](x T) T { return x }\n\nfunc Get() bool { return f[t](1) > 0 }"},
	"type.a case":                                {"type t int", "type t uint8", "func Get(x any) bool { switch x.(type) {\n\tcase t:\n\t\treturn true\n\t}\n\treturn false\n}"},
	"type.an assertion":                          {"type t interface{ m() }", "type t interface{ m(); n() }", "func Get(x any) bool { _, ok := x.(t); return ok }"},
	"type.an assertion of a value from outside":  {"type t []int", "type t []int64", "var l list.List\n\nfunc Get() bool { _, ok := l.Front().Value.(t); return ok }"},
	"type.an argument of a type from outside":    {"type t []int", "type t []int64", "func all() (x iter.Seq2[[]t, error]) { return }\n\nfunc Get() { all() }"},
	"function.in a value of a type from outside": {"func f() int { return 1 }", "func f() int { return 2 }", "func Get() any { return iter.Seq[int](list.List{Len: f()}) }"},
	"function.in a part of what is from outside": {"func f() int { return 1 }", "func f() int { return 2 }", "func Get() any { return list.New().Front().Value.([]int)[f()] }"},
	"constant.beside a value from outside":       {"const n = 1", "const n = 2", "func Get() any { return list.New().Len() + n }"},
	"type.another one":                           {"type t []int", "type t []int64", "type u t\n\nfunc Get() int { return len(u{}) }"},
	"type.an alias of it":                        {"type t []int", "type t []int64", "type u = t\n\nfunc Get() int { return len(u{}) }"},
	"type.a function type":                       {"type t func() int", "type t func() uint8", "var v t\n\nfunc Get() bool { return v() > 0 }"},
	"type.a channel":                             {"type t chan int", "type t chan uint8", "var v t\n\nfunc Get() bool { return <-v > 0 }"},
	"type.a pointer":                             {"type t *int", "type t *uint8", "var v t\n\nfunc Get() bool { return *v > 0 }"},
	"type.no longer a struct":                    {"type t struct{ n int }", "type t []int", "var v t\n\nfunc Get() bool { return f(v) }\n\nfunc f(any) bool { return true }"},
	"type.a struct now":                          {"type t []int", "type t struct{ n int }", "var v t\n\nfunc Get() bool { return f(v) }\n\nfunc f(any) bool { return true }"},
	"type.a field of a local type":               {"type t []int", "type t []int64", "func Get() int { type u struct{ n t }; return len(u{}.n) }"},

	"interface.an assertion, with another method":          {"type T interface{ M() }", "type T interface{ M(); N() }", "func Get(x any) bool { _, ok := x.(T); return ok }"},
	"interface.an assertion, with one that is gone":        {"type T interface{ M(); N() }", "type T interface{ M() }", "func Get(x any) bool { _, ok := x.(T); return ok }"},
	"interface.an assertion, with a method that is hidden": {"type T interface{ M() }", "type T interface{ M(); n() }", "func Get(x any) bool { _, ok := x.(T); return ok }"},
	"interface.a method":                                   {"type T interface{ M() int }", "type T interface{ M() uint8 }", "type u struct{ T }\n\nfunc Get() bool { return u{}.M() > 0 }"},
	"interface.in another":                                 {"type T interface{ M() }", "type T interface{ M(); N() }", "type v interface{ T }\n\nfunc Get(x any) bool { _, ok := x.(v); return ok }"},
	"type.a constant":                                      {"type t int", "type t uint8", "const n t = 1\n\nfunc Get() any { return n }"},
	"type.a result of a method":                            {"type t int", "type t uint8", "type u struct{}\n\nfunc (u) m() (x t) { return }\n\nfunc Get() bool { return u{}.m() > 0 }"},
	"type.a struct that is an alias now":                   {"type t struct{ n int }", "type t = struct{ n int }", "func Get(x any) bool { _, ok := x.(t); return ok }"},
	"type.an instance":                                     {"type t int", "type t uint8", "type u[T any] struct{ n T }\n\ntype w struct{ in u[t] }\n\nfunc Get() bool { return w{}.in.n > 9 }"},
	"field.in a case of a switch":                          {"type t struct{ n int }", "type t struct{ n uint8 }", "func Get(x any) bool {\n\tswitch y := x.(type) {\n\tcase t:\n\t\treturn y.n > 9\n\t}\n\treturn false\n}"},
	"field.by two that are embedded":                       {"type t struct{ n int }", "type t struct{ n uint8 }", "type u struct{ *t }\n\ntype w struct{ u }\n\nfunc Get() bool { return w{}.n > 9 }"},
	"field.an embedded one further":                        {"type u struct{ t }", "type u struct{ *t }", "type t struct{ n int }\n\ntype w struct{ u }\n\nfunc Get() int { return w{}.n }"},
	"field.read":                                           {"type T struct{ n int }", "type T struct{ n uint8 }", "var v T\n\nfunc Get() bool { return v.n > 9 }"},
	"field.set":                                            {"type T struct{ n int }", "type T struct{ n uint8 }", "var v T\n\nfunc Get() { v.n = 9 }"},
	"field.its address":                                    {"type T struct{ n int }", "type T struct{ n uint8 }", "var v T\n\nfunc Get() any { return &v.n }"},
	"field.a keyed element":                                {"type T struct{ n int }", "type T struct{ n uint8 }", "func Get() any { return T{n: 1} }"},
	"field.an unkeyed element":                             {"type T struct{ n int }", "type T struct{ n uint8 }", "func Get() any { return T{1} }"},
	"field.an element with no type":                        {"type T struct{ n int }", "type T struct{ n uint8 }", "func Get() any { return []*T{{1}} }"},
	"field.in a method":                                    {"type T struct{ n int }", "type T struct{ n uint8 }", "func (t T) m() bool { return t.n > 9 }\n\nfunc Get() bool { return T{}.m() }"},
	"field.of a hidden struct":                             {"type t struct{ n int }", "type t struct{ n uint8 }", "var v t\n\nfunc Get() bool { return v.n > 9 }"},
	"field.exported":                                       {"type T struct{ N int }", "type T struct{ N uint8 }", "var v T\n\nfunc Get() bool { return v.N > 9 }"},
	"field.exported, of a hidden one":                      {"type t struct{ N int }", "type t struct{ N uint8 }", "var v t\n\nfunc Get() bool { return v.N > 9 }"},
	"field.a map":                                          {"type T struct{ n map[string]int }", "type T struct{ n map[string]uint8 }", "var v T\n\nfunc Get() int { return len(v.n) }"},
	"field.by the result of a call":                        {"type t struct{ n int }", "type t struct{ n uint8 }", "func mk() *t { return nil }\n\nfunc Get() bool { return mk().n > 9 }"},
	"field.in a range":                                     {"type t struct{ n int }", "type t struct{ n uint8 }", "var v []t\n\nfunc Get() (x bool) {\n\tfor _, each := range v {\n\t\tx = each.n > 9\n\t}\n\treturn x\n}"},
	"field.of what is embedded":                            {"type t struct{ n int }", "type t struct{ n uint8 }", "type u struct{ t }\n\nfunc Get() bool { return u{}.n > 9 }"},
	"field.of a generic struct":                            {"type t[T any] struct{ n int; o T }", "type t[T any] struct{ n uint8; o T }", "func Get() bool { return t[int]{}.n > 9 }"},
	"field.by an alias":                                    {"type t struct{ n int }", "type t struct{ n uint8 }", "type u = t\n\nfunc Get() bool { return u{}.n > 9 }"},
	"field.by a type of it":                                {"type t struct{ n int }", "type t struct{ n uint8 }", "type u t\n\nfunc Get() bool { return u{}.n > 9 }"},
	"field.of a field with no name":                        {"type t struct{ in struct{ n int } }", "type t struct{ in struct{ n uint8 } }", "func Get() bool { return t{}.in.n > 9 }"},
	"field.of a variable with no name":                     {"var v struct{ n int }", "var v struct{ n uint8 }", "func Get() bool { return v.n > 9 }"},
	"field.its tag":                                        {"type t struct{ N int }", "type t struct{ N int `json:\"n\"` }", "func Get() bool { return t{}.N > 9 }"},
	"field.a length in it":                                 {"const n = 1", "const n = 2", "type t struct{ a [n]int }\n\nfunc Get() int { return len(t{}.a) }"},
	"field.one of several on a line":                       {"type t struct{ m, n int }", "type t struct{ m, n uint8 }", "func Get() bool { return t{}.n > 9 }"},
	"field.in another order":                               {"type t struct{ m, n int }", "type t struct{ n, m int }", "func Get() any { return t{1, 2} }"},
	"field.renamed, by its place":                          {"type t struct{ m, n int }", "type t struct{ m, o int }", "func Get() any { return t{1, 2} }"},
	"field.an embedded one, a pointer":                     {"type u struct{ t }", "type u struct{ *t }", "type t struct{ n int }\n\nfunc Get() int { return u{}.n }"},
	"field.an embedded one, by a method":                   {"type u struct{ t }", "type u struct{ *t }", "type t struct{}\n\nfunc (t) m() int { return 1 }\n\nfunc Get() int { return u{}.m() }"},

	"constant.a value":              {"const n = 1", "const n = 2", "func Get() int { return n }"},
	"constant.another one":          {"const n = 1", "const n = 2", "const m = n + 1\n\nfunc Get() int { return m }"},
	"constant.its type":             {"const n = 1", "const n uint8 = 1", "func Get() any { return n }"},
	"constant.a length":             {"const n = 1", "const n = 2", "var v [n]int\n\nfunc Get() int { return len(v) }"},
	"constant.a length of a type":   {"const n = 1", "const n = 2", "type t [n]int\n\nfunc Get() int { return len(t{}) }"},
	"constant.a key of an array":    {"const n = 1", "const n = 2", "var v = [...]int{n: 1}\n\nfunc Get() int { return len(v) }"},
	"constant.a case":               {"const n = 1", "const n = 2", "func Get(x int) bool { switch x {\n\tcase n:\n\t\treturn true\n\t}\n\treturn false\n}"},
	"constant.its place in a group": {"const (\n\tm = iota\n\tn\n)", "const (\n\tm = iota\n\to\n\tn\n)", "func Get() int { return n }"},

	"variable.a value":      {"var v = 1", "var v = 2", "func Get() int { return v }"},
	"variable.its type":     {"var v int", "var v uint8", "func Get() bool { return v > 9 }"},
	"variable.its address":  {"var v = 1", "var v = 2", "func Get() *int { return &v }"},
	"variable.another one":  {"var v = 1", "var v = 2", "var w = v\n\nfunc Get() int { return w }"},
	"variable.of two names": {"var v, w = f(1)", "var v, w = f(2)", "func f(x int) (int, int) { return x, x }\n\nfunc Get() int { return w }"},

	"alias.a variable":    {"type t = []int", "type t = []int64", "var v t\n\nfunc Get() int { return len(v) }"},
	"alias.a field":       {"type t = []int", "type t = []int64", "type u struct{ n t }\n\nfunc Get() int { return len(u{}.n) }"},
	"alias.of a struct":   {"type t = one", "type t = two", "type one struct{ n int }\n\ntype two struct{ n uint8 }\n\nfunc Get() bool { return t{}.n > 9 }"},
	"alias.is a type now": {"type t = one", "type t one", "type one struct{ n int }\n\nfunc Get() any { return t{} }"},
	"alias.a method":      {"type t = one", "type t = two", "type one int\n\ntype two int\n\nfunc (one) m() int { return 1 }\n\nfunc (two) m() int { return 2 }\n\nfunc Get() int { return t(0).m() }"},

	"new.a method over a promoted one": {"", "func (u) m() int { return 2 }", promoted},
	"new.a method over one that is further": {"", "func (u) m() int { return 2 }",
		promoted + "\n\ntype w struct{ u }\n\nfunc (w) o() {}\n\nvar x w\n\nfunc Set() int { return x.m() }"},
	"new.a field over a promoted one":   {"type u struct{ t }", "type u struct{ t; n uint8 }", "type t struct{ n int }\n\nfunc Get() bool { return u{}.n > 9 }"},
	"new.an exported field over one":    {"type U struct{ T }", "type U struct{ T; N uint8 }", "type T struct{ N int }\n\nfunc Get() bool { return U{}.N > 9 }"},
	"new.a method that is nearer":       {"", "func (near) m() int { return 2 }", "type far struct{}\n\nfunc (far) m() int { return 1 }\n\ntype mid struct{ far }\n\ntype near struct{}\n\ntype u struct{ mid; near }\n\nfunc Get() int { return u{}.m() }"},
	"gone.a method over a promoted one": {"func (u) m() int { return 2 }", "", promoted},
	"gone.a method, by a pointer":       {"func (*u) m() int { return 2 }", "", "type t struct{}\n\nfunc (t) m() int { return 1 }\n\ntype u struct{ *t }\n\nfunc Get() int { return new(u).m() }"},
	"gone.a field over a promoted one":  {"type u struct{ t; n uint8 }", "type u struct{ t }", "type t struct{ n int }\n\nfunc Get() bool { return u{}.n > 9 }"},
	"gone.an exported field over one":   {"type U struct{ T; N uint8 }", "type U struct{ T }", "type T struct{ N int }\n\nfunc Get() bool { return U{}.N > 9 }"},
	"gone.what was embedded, for another": {"type u struct{ t }", "type u struct{ o }",
		"type t struct{}\n\nfunc (t) m() int { return 1 }\n\ntype o struct{}\n\nfunc (o) m() int { return 2 }\n\nfunc Get() int { return u{}.m() }"},
}

const promoted = "type t struct{}\n\nfunc (t) m() int { return 1 }\n\ntype u struct{ t }\n\nfunc Get() int { return u{}.m() }"

// unfollowedWays are those that the review tells as not followed.
var unfollowedWays = map[string]restingWay{
	"a call through an interface":        {"func (t) m() int { return 1 }", "func (t) m() int { return 2 }", "type t int\n\ntype i interface{ m() int }\n\nfunc mk() i { return t(0) }\n\nfunc Get() int { return mk().m() }"},
	"an init":                            {"func f() int { return 1 }", "func f() int { return 2 }", "func init() { f() }\n\nfunc Get() {}"},
	"a variable that another one sets":   {"func f() int { return 1 }", "func f() int { return 2 }", "var v int\n\nfunc Set() { v = f() }\n\nfunc Get() int { return v }"},
	"a function that is held as a value": {"func f() int { return 1 }", "func f() int { return 2 }", "var v func() int\n\nfunc Set() { v = f }\n\nfunc Get() int { return v() }"},
	"a struct that is compared":          {"type t struct{ n float64 }", "type t struct{ n int }", "var v, w t\n\nfunc Get() bool { return v == w }"},
	"a struct that is copied":            {"type t struct{ n int }", "type t struct{ n uint8 }", "var v t\n\nfunc Get() any { return v }"},
	"a struct that is converted":         {"type t struct{ n int }", "type t struct{ n uint8 }", "type u t\n\nfunc Get(x u) any { return t(x) }"},
	"an interface that a type parameter asserts": {"type T interface{ M() }", "type T interface{ M(); N() }",
		"func is[P any](x any) bool { _, ok := x.(P); return ok }\n\nfunc Get(x any) bool { return is[T](x) }"},
	"a field of a value from outside": {"type t struct{ n int }", "type t struct{ n uint8 }", "var l list.List\n\nfunc Get() bool { return l.Front().Value.(*t).n > 9 }"},
	"what a type has from outside":    {"type t struct{ sync.Mutex }", "type t struct{ sync.RWMutex }", "var v t\n\nfunc Get() { v.Lock() }"},
}

// toldWays are those that make Get another declaration by themselves, whatever its text is, so that its users are told as such.
var toldWays = map[string]restingWay{
	"new.a name of Go":  {"", "func min(a, b int) int { return a }", "func Get() int { return min(2, 1) }"},
	"gone.a name of Go": {"func max(a, b int) int { return a }", "", "func Get() int { return max(2, 1) }"},
	"gone.a type of Go": {"type any = int", "", "func Get() (x any) { return }"},
}

func TestAChangeIsFollowedByEachWayInWhichADeclarationCanRestOnIt(t *testing.T) {
	t.Parallel()
	before, after := map[string]string{"go.mod": goModOfShop + "\ngo 1.24\n"}, map[string]string{}
	add := func(ways map[string]restingWay, kind string) (all []string) {
		for i, name := range sortedKeys(ways) {
			way, directory := ways[name], fmt.Sprintf("%s%d", kind, i)
			all = append(all, directory)
			file := directory + "/a.go"
			before[file] = fmt.Sprintf("package %s\n\n%s%s\n\n%s\n", directory, importsOf(way), way.was, way.rest)
			after[file] = fmt.Sprintf("package %s\n\n%s%s\n\n%s\n", directory, importsOf(way), way.is, way.rest)
			before["by"+directory+"/b.go"] = fmt.Sprintf("package by%s\n\nimport \"example.com/shop/%s\"\n\nvar V = %s.Get\n", directory, directory, directory)
			before["by"+directory+"/b_test.go"] = "package by" + directory + "\n\n" + aTest
		}
		return all
	}
	yes, no, told := add(followedWays, "yes"), add(unfollowedWays, "no"), add(toldWays, "told")

	got, _ := usesAfter(t, before, after)

	reached := map[string]string{}
	for _, each := range got.Tests.Reached {
		reached[each.Directory] = strings.Join(each.MayUse[0].Names, ",")
	}
	named := map[string]bool{}
	for _, pkg := range got.Packages {
		for _, each := range pkg.Declarations {
			named[pkg.Directory] = named[pkg.Directory] || slices.Contains(each.ReachedBy, "Get")
		}
	}
	for i, name := range sortedKeys(followedWays) {
		if by := reached["by"+yes[i]]; by != "Get" || !named[yes[i]] {
			t.Errorf("%s: Get is told as reached: %t, and its user is reached by %q, want both", name, named[yes[i]], by)
		}
	}
	for i, name := range sortedKeys(unfollowedWays) {
		if by := reached["by"+no[i]]; by != "" || named[no[i]] {
			t.Errorf("%s: Get is told as reached: %t, and its user is reached by %q, want neither, or another word of the limits", name, named[no[i]], by)
		}
	}
	for i, name := range sortedKeys(toldWays) {
		isTold := slices.ContainsFunc(got.Tests.Packages, func(each review.Candidate) bool {
			return each.Directory == "by"+told[i] && len(each.Uses) > 0 && slices.Contains(each.Uses[0].Names, "Get")
		})
		if !isTold {
			t.Errorf("%s: want the user of Get among those of a name that changed", name)
		}
	}
}

// importsOf are the packages of Go that a way names.
func importsOf(way restingWay) string {
	var text strings.Builder
	names := map[string]string{"container/list": "list.", "iter": "iter.", "sync": "sync."}
	for _, path := range slices.Sorted(maps.Keys(names)) {
		if strings.Contains(way.was+way.rest, names[path]) {
			_, _ = fmt.Fprintf(&text, "import %q\n\n", path)
		}
	}
	return text.String()
}

func sortedKeys(ways map[string]restingWay) []string { return slices.Sorted(maps.Keys(ways)) }

// Each case has all the names that are told as reached, and those that rest on something else are not among them.
func TestAChangeIsFollowedToNoMoreThanWhatRestsOnIt(t *testing.T) {
	t.Parallel()
	const order = "\n\nfunc ByPlace() any { return t{1, 2} }\n\nfunc ByName() any { return t{m: 1} }\n\nfunc Taken(t) {}"
	for name, test := range map[string]struct {
		was, is, want string
		isFollowed    bool
	}{
		"an interface with another method": {"type T interface{ M() }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }", "type T interface{ M(); N() }\n\nfunc Is(x any) bool { _, ok := x.(T); return ok }",
			"T.N of a by Is\n", true},
		"what is new, which what changed uses":  {"func f() {}\n\nfunc G() { f() }", "func f() { fresh() }\n\nfunc fresh() {}\n\nfunc G() { f() }", "f of a by G\n", true},
		"what is gone, which what changed used": {"func f() { fresh() }\n\nfunc fresh() {}\n\nfunc G() { f() }", "func f() {}\n\nfunc G() { f() }", "f of a by G\n", true},
		"what is new, with no use":              {"func G() {}", "func G() {}\n\nfunc fresh() {}", "", false},
		"what is new in the place of another": {"type t struct{}\n\nfunc (t) m() {}\n\ntype u struct{ t }\n\nfunc G() { u{}.m() }", "type t struct{}\n\nfunc (t) m() {}\n\ntype u struct{ t }\n\nfunc (u) m() {}\n\nfunc G() { u{}.m() }",
			"u.m of a by G\n", true},
		"the order of the fields":                {"type t struct{ m, n int }" + order, "type t struct{ n, m int }" + order, "t of a by ByPlace\n", true},
		"the order and the type of a field":      {"type t struct{ m, n int; o int }" + order, "type t struct{ n, m int; o uint8 }" + order, "t of a by ByPlace\n", true},
		"a field of a struct":                    {"type t struct{ m, n int }" + order, "type t struct{ m int; n uint8 }" + order, "t of a by ByPlace\n", true},
		"a field that is gone from over another": {"type t struct{ in; n uint8 }\n\ntype in struct{ n int }\n\nfunc G() any { return t{}.n }\n\nfunc Taken(t) {}", "type t struct{ in }\n\ntype in struct{ n int }\n\nfunc G() any { return t{}.n }\n\nfunc Taken(t) {}", "t of a by G\n", true},
		"the tag of a field":                     {"type t struct{ m, n int }" + order, "type t struct{ m int; n int `json:\"n\"` }" + order, "t of a by ByPlace\n", true},
		"a field that others see and one that they do not": {"type T struct{ A, n int }\n\nfunc A(t T) any { return t.A }\n\nfunc N(t T) any { return t.n }", "type T struct{ A, n uint8 }\n\nfunc A(t T) any { return t.A }\n\nfunc N(t T) any { return t.n }",
			"T.A of a by A\nT of a by N\n", true},
		"a struct that is an alias now":                                          {"type t struct{ m, n int }" + order, "type t = struct{ m, n int }" + order, "t of a by ByName,ByPlace,Taken\n", true},
		"an exported field that a literal of another package gives by its place": {"type T struct{ A int }\n\nfunc Taken(T) {}", "type T struct{ A uint8 }\n\nfunc Taken(T) {}", "", true},
		"such a one of a struct that is an alias now":                            {"type T struct{ A int }\n\nfunc Taken(T) {}", "type T = struct{ A uint8 }\n\nfunc Taken(T) {}", "T of a by Taken\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			use := "package use\n\nimport \"example.com/shop/a\"\n\nvar V = a.T{1}\n"
			got, _ := usesAfter(t, map[string]string{"go.mod": goModOfShop, "a/a.go": "package a\n\n" + test.was + "\n", "use/use.go": use}, map[string]string{"a/a.go": "package a\n\n" + test.is + "\n"})

			if names := reachedIn(got); names != test.want || got.IsFollowed != test.isFollowed {
				t.Errorf("that it is followed is %t, and what changed is reached\n%s\nwant %t and\n%s", got.IsFollowed, names, test.isFollowed, test.want)
			}
		})
	}
}

// The field alone leads on from a type that a struct of another package has in it.
func TestATypeInAFieldOfAnotherPackageReachesWhoUsesTheField(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod": goModOfShop, "a/a.go": "package a\n\ntype elem int\n\ntype List []elem\n",
		"use/use.go": "package use\n\nimport \"example.com/shop/a\"\n\ntype kept struct{ in a.List; n int }\n\nfunc In() int { return len(kept{}.in) }\n\nfunc N() int { return kept{}.n }\n",
		"in/in.go":   "package in\n\nimport \"example.com/shop/use\"\n\nvar V = use.In()\n", "in/a_test.go": "package in\n",
		"n/n.go": "package n\n\nimport \"example.com/shop/use\"\n\nvar V = use.N()\n", "n/a_test.go": "package n\n",
	}

	got, _ := usesAfter(t, files, map[string]string{"a/a.go": "package a\n\ntype elem uint8\n\ntype List []elem\n"})

	wantTests(t, got, "in example.com/shop/in from .: 2 away by In of use\nwithout a example.com/shop/a\n")
}

// The names of a are those that another package reaches it by: a type, for a part of it that is not told by itself.
func TestAChangeIsFollowedByWhatIsPassedInAnotherPackage(t *testing.T) {
	t.Parallel()
	const a = "package a\n\ntype base struct{}\n\nfunc (base) M() int { return 1 }\n\ntype other struct{}\n\nfunc (other) M() int { return 2 }\n\n%s\n\nfunc New() (x User) { return }\n"
	const own = "\n\nfunc (User) M() int { return 3 }"
	const calls = "package use\n\nimport \"example.com/shop/a\"\n\nfunc Use() int { return a.New().M() }\n"
	const far = "far example.com/shop/far from .: 2 away by Use of use\n"
	for name, test := range map[string]struct{ was, is, use, tests string }{
		"a method that is new over a promoted one": {"type User struct{ base }", "type User struct{ base }" + own, calls, "use example.com/shop/use from .: 1 away by User of a\n" + far},
		"a method that is gone from over one":      {"type User struct{ base }" + own, "type User struct{ base }", calls, "use example.com/shop/use from .: uses User.M of a\n"},
		"a field that is embedded, a pointer now":  {"type User struct{ Base }\n\ntype Base struct{}\n\nfunc (Base) M() int { return 1 }", "type User struct{ *Base }\n\ntype Base struct{}\n\nfunc (Base) M() int { return 1 }", calls, "use example.com/shop/use from .: 1 away by User of a\n" + far},
		"another type that is embedded":            {"type User struct{ base }", "type User struct{ other }", calls, "use example.com/shop/use from .: 1 away by User of a\n" + far},
		"a method of a type with no name for others": {"func in() int { return 1 }\n\ntype User = hidden\n\ntype hidden struct{}\n\nfunc (hidden) M() int { return in() }",
			"func in() int { return 2 }\n\ntype User = hidden\n\ntype hidden struct{}\n\nfunc (hidden) M() int { return in() }", calls, "use example.com/shop/use from .: 1 away by hidden.M of a\n" + far},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _ := usesAfter(t, map[string]string{
				"go.mod": goModOfShop, "a/a.go": fmt.Sprintf(a, test.was), "use/use.go": test.use, "use/a_test.go": "package use\n",
				"far/far.go": "package far\n\nimport \"example.com/shop/use\"\n\nvar V = use.Use()\n", "far/a_test.go": "package far\n",
			}, map[string]string{"a/a.go": fmt.Sprintf(a, test.is)})

			wantTests(t, got, test.tests+"without a example.com/shop/a\n")
			if name == "a method of a type with no name for others" {
				if names, want := reachedIn(got), "in of a by hidden.M\n"; names != want {
					t.Errorf("what changed is reached by %q, want %q", names, want)
				}
			}
		})
	}
}
