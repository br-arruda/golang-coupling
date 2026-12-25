package source_test

import (
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/source"
)

// The name Gone may have been anything: a type, a function, a constant or a variable. A use only reads it when nothing in the file
// can write a variable, or convert a type, of that name.
func TestAUseOfALostNameOnlyReadsItWhereTheFileShowsThatNothingElseIsDone(t *testing.T) {
	for name, test := range map[string]struct {
		code  string
		reads bool
	}{
		"a call":                               {"func f() { store.Gone() }", true},
		"a call with a value":                  {"func f(a int) { store.Gone(a, 1) }", true},
		"a call with one value from outside":   {"func f(c outside.T) { store.Gone(c) }", true},
		"a call of a generic function":         {"func f() { store.Gone[int]() }", true},
		"a value that is given":                {"func f() { println(store.Gone) }", true},
		"a value that is kept":                 {"var x = store.Gone + 1", true},
		"a function that is given":             {"func f() { outside.F(store.Gone) }", true},
		"what is in it by its place":           {"func f() { println(store.Gone[1]) }", true},
		"what it points to":                    {"func f() { println(*store.Gone) }", true},
		"its elements, one after the other":    {"func f() { for _, v := range store.Gone { println(v) } }", true},
		"a type in a declaration":              {"var x map[store.Gone][]*store.Gone", true},
		"a type of a parameter":                {"func f(x *store.Gone) (y store.Gone) { return }", true},
		"a type in an assertion":               {"func f(x any) { _ = x.(store.Gone); _ = x.(*store.Gone) }", true},
		"a type that is embedded":              {"type T struct{ *store.Gone }", true},
		"an alias":                             {"type T = store.Gone", true},
		"a type that is defined by it":         {"type T store.Gone", true},
		"a type argument":                      {"var x store.Box[store.Gone]", true},
		"a literal":                            {"var x = store.Gone{A: 1}", true},
		"the address of a literal":             {"var x = &store.Gone{A: 1}", true},
		"a method of a literal":                {"func f() { store.Gone{}.Do() }", true},
		"a conversion of what is no pointer":   {"func f(a int) { _ = store.Gone(a) }", true},
		"a conversion of a pointer":            {"func f(a *int) { _ = (*store.Gone)(a) }", true},
		"with a dot":                           {"import . \"example.com/a/store\"\n\nfunc f() { println(Gone) }", true},
		"a field of a type that is there":      {"func f(i *store.Item) { i.Gone = 1 }", true},
		"a method of a type that is there":     {"func f(i *store.Item) { i.Gone(1) }", true},
		"an address of a field":                {"func f(i *store.Item) any { return &i.Gone }", true},
		"unsafe in another declaration":        {"func f() { store.Gone() }\n\nfunc g(a *int) unsafe.Pointer { return unsafe.Pointer(a) }", true},
		"unsafe beside it":                     {"func f(a *int) { store.Gone(unsafe.Pointer(a), 1) }", true},
		"a call with what outside gives":       {"func f() { store.Gone(outside.F()) }", true},
		"a write":                              {"func f() { store.Gone = 1 }", false},
		"a write of one of many":               {"func f() { _, store.Gone = 1, 2 }", false},
		"a write by an operation":              {"func f() { store.Gone += 1 }", false},
		"a write by a count":                   {"func f() { store.Gone++ }", false},
		"a write by a loop":                    {"func f() { for store.Gone = range 3 {} }", false},
		"a write of what is in it":             {"func f() { store.Gone.A.B = 1 }", false},
		"a write of an element":                {"func f() { store.Gone[1] = 1 }", false},
		"a write of what it points to":         {"func f() { *store.Gone = 1 }", false},
		"a write through its address":          {"func f() { *&store.Gone = 1 }", false},
		"a write in parentheses":               {"func f() { (store.Gone) = 1 }", false},
		"elements put in it":                   {"func f() { copy(store.Gone, []int{1}) }", false},
		"elements put in a part":               {"func f() { copy(store.Gone[1:], []int{1}) }", false},
		"elements taken out":                   {"func f() { delete(store.Gone, 1); }", false},
		"all elements taken out":               {"func f() { clear(store.Gone) }", false},
		"a write with a dot":                   {"import . \"example.com/a/store\"\n\nfunc f() { Gone = 1 }", false},
		"its address":                          {"func f() { outside.F(&store.Gone) }", false},
		"its address in parentheses":           {"func f() { outside.F(&(store.Gone)) }", false},
		"the address of a part":                {"func f() { outside.F(&store.Gone.A[1]) }", false},
		"a slice of it, which may be an array": {"func f() { outside.F(store.Gone[:]) }", false},
		"a method, which may take its address": {"func f() { store.Gone.Do() }", false},
		"a method of an element":               {"func f() { store.Gone[0].Do() }", false},
		"a method that is given":               {"func f() { outside.F(store.Gone.Do) }", false},
		"a field, which may be a method":       {"var x = store.Gone.A", false},
		"a conversion through unsafe":          {"func f(a *int) { _ = (*store.Gone)(unsafe.Pointer(a)) }", false},
		"a conversion through unsafe, by a type that may be a pointer":              {"func f(a *int) { _ = store.Gone(unsafe.Pointer(a)) }", false},
		"a conversion through unsafe, of a pointer to a pointer":                    {"func f(a *int) { _ = **(**store.Gone)(unsafe.Pointer(&a)) }", false},
		"a conversion of a variable that is an unsafe pointer":                      {"func f(a unsafe.Pointer) { _ = (*store.Gone)(a) }", false},
		"a conversion through another lost name, which may be an unsafe pointer":    {"func f(a *int) { _ = (*store.Gone)(store.Lost(a)) }", false},
		"a conversion through a variable of a lost type":                            {"func f(a *int) { var p store.Lost = a; _ = (*store.Gone)(p) }", false},
		"a conversion through a type of this package, which is of a lost one":       {"type own = store.Lost\n\nfunc f(a *int) { _ = (*store.Gone)(own(a)) }", false},
		"a conversion through a type of a package of the project that is not there": {"import \"example.com/a/absent\"\n\nfunc f(a *int) { _ = (*store.Gone)(absent.P(a)) }", false},
		"a conversion of a variable that a lost function gives":                     {"var x = store.Lost()\n\nfunc f() { _ = (*store.Gone)(x) }", false},
		"a call with one value, in a function that has another lost name":           {"func f() { store.Gone(store.Lost()) }", false},
		"with a dot, a conversion through another name that nothing declares":       {"import . \"example.com/a/store\"\n\nfunc f(a *int) { _ = (*Gone)(Lost(a)) }", false},
		"with a dot, a call with a value from outside":                              {"import . \"example.com/a/store\"\n\nfunc f(c outside.T) { Gone(c) }", true},
	} {
		t.Run(name, func(t *testing.T) {
			reading := readUse(t, test.code)

			count := 0
			for _, each := range reading.Lost {
				if each.Reference.Name != "Gone" && each.Reference.Name != "Item.Gone" {
					continue
				}
				if count++; each.OnlyReads != test.reads {
					t.Errorf("%s\ntells %+v, want one that only reads: %t", test.code, each, test.reads)
				}
			}
			if count == 0 {
				t.Errorf("%s\nloses nothing: %+v", test.code, reading.Lost)
			}
		})
	}
}

// A type that is there may be converted through one that is not, which may have been an unsafe pointer.
func TestAConversionThroughALostNameMayBeOneThroughUnsafe(t *testing.T) {
	for name, test := range map[string]struct {
		code string
		may  bool
	}{
		"through a lost name":                                                                              {"func f(a *int) { _ = (*store.Item)(store.Lost(a)) }", true},
		"through unsafe and a lost name":                                                                   {"func f(a *int) { _ = (*store.Item)(unsafe.Pointer(store.Lost(a))) }", true},
		"through a variable of a lost type":                                                                {"func f(a *int) { var p store.Lost = a; _ = (*store.Item)(p) }", true},
		"through a type that is a pointer":                                                                 {"func f(a *int) { _ = store.Ref(store.Lost(a)) }", true},
		"through a variable of the package, by a lost function":                                            {"var x = store.NewT()\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(x)) }", true},
		"through a variable of the package of a lost type":                                                 {"var x store.Lost\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(x)) }", true},
		"through a field of a type of the package":                                                         {"type own struct{ at store.Lost }\n\nfunc f(o own) { _ = (*store.Item)(unsafe.Pointer(o.at)) }", true},
		"through a function of the package":                                                                {"func own() store.Lost { panic(0) }\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(own())) }", true},
		"through an element of a slice of the package":                                                     {"var all []store.Lost\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(all[0])) }", true},
		"through a field that an embedded lost type has":                                                   {"type own struct{ store.Lost }\n\nfunc f(o own) { _ = (*store.Item)(unsafe.Pointer(o.At)) }", true},
		"through a parameter of a lost type":                                                               {"func f(p store.Lost) { _ = (*store.Item)(unsafe.Pointer(p)) }", true},
		"through what a loop gives":                                                                        {"var all []store.Lost\n\nfunc f() { for _, x := range all { _ = (*store.Item)(unsafe.Pointer(x)) } }", true},
		"through a field that is gone":                                                                     {"func f(b store.Box[int]) { _ = (*store.Item)(unsafe.Pointer(b.Gone)) }", true},
		"of a variable of the package that is from outside":                                                {"var x = outside.F()\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(x)) }", false},
		"of a field that a type from outside may have":                                                     {"type own struct{ outside.T }\n\nfunc f(o own) { _ = (*store.Item)(unsafe.Pointer(o.At)) }", false},
		"of a value from outside, beside a lost name":                                                      {"var y = store.NewT()\n\nvar x = outside.F()\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(x)) }", false},
		"through a method of an interface that embeds a lost one":                                          {"type own interface{ store.Lost }\n\nfunc f(o own) { _ = (*store.Item)(o.At()) }", true},
		"of what an interface that embeds one from outside gives":                                          {"type own interface{ outside.T }\n\nfunc f(o own) { _ = (*store.Item)(o.At()) }", false},
		"of a value from outside, to a type of the same package that is one from outside":                  {"type own outside.T\n\nfunc f(o outside.T) { _ = own(o); _ = (*store.Item)(o) }", false},
		"of a value from outside, beside a type that the check of Go passed over":                          {"func f() { o := outside.Of(); _ = o.(*store.Box[int]); _ = map[string]store.Ref{outside.Key: store.Ref(o.At)} }", false},
		"through a variable that has the type of another":                                                  {"var base = store.NewT()\n\nvar x = base\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(x)) }", true},
		"through a type of the package that is a lost one":                                                 {"type own2 = store.Lost\n\nvar x own2\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(x)) }", true},
		"through a method of an interface that embeds one of a package that is not there":                  {"import \"example.com/a/absent\"\n\ntype own interface{ absent.I }\n\nfunc f(o own) { _ = (*store.Item)(o.At()) }", true},
		"through a method of an interface that embeds one of a package that is not there, by another name": {"import a \"example.com/a/absent\"\n\ntype own interface{ a.I }\n\nfunc f(o own) { _ = (*store.Item)(o.At()) }", true},
		"of a method of a type that is defined by one from outside":                                        {"type own outside.T\n\nfunc f(o own) { _ = (*store.Item)(o.At()) }", false},
		"through a variable of an element of another":                                                      {"var all []store.Lost\n\nvar x = all[0]\n\nfunc f() { _ = (*store.Item)(unsafe.Pointer(x)) }", true},
		"through a variable of a type that may be of a package that is not there":                          {"import (\n\t\"example.com/a/absent\"\n\t\"example.org/other\"\n)\n\nvar x foo.P\n\nvar y bar.Q\n\nfunc f() { _ = (*store.Item)(x) }", true},
		"through a type of a name that may be of a package that is not there":                              {"import (\n\t\"example.com/a/absent\"\n\t\"example.org/other\"\n)\n\nfunc f(p foo.P, q bar.Q) { outside.F(); _ = (*store.Item)(p) }", true},
		"through a type of this package that was not found":                                                {"func f(p own) { _ = (*store.Item)(p) }", true},
		"of a pointer that is known, beside a value of a lost type":                                        {"func f(a *int, p store.Lost) { _ = p; _ = (*store.Item)(a) }", false},
		"of a pointer that is known":                                                                       {"func f(a *int) { store.Lost(); _ = (*store.Item)(a) }", false},
		"of a value from outside, with no lost name":                                                       {"func f() { _ = (*store.Item)(outside.F()) }", false},
		"of a type that is only named":                                                                     {"func f(i *store.Item) { store.Lost(i) }", false},
		"of a type in a conversion that is shown whole":                                                    {"func f(a *int) { _ = (*store.Item)(unsafe.Pointer(a)) }", false},
		"of a pointer that is given back its type":                                                         {"func f(i *store.Item) { _ = (*store.Item)(unsafe.Pointer(i)) }", false},
		"of a value from outside, beside a lost name that is only read":                                    {"func f(s string) store.Ref { if s == store.Gone { return nil }; n, _ := outside.Parse(s); return store.Ref(n) }", false},
		"of a value from outside that is given a lost name":                                                {"func f() { n := outside.Parse(store.Gone); _ = store.Ref(n) }", false},
		"of a variable of the package from outside that is given a lost name":                              {"var n = outside.Parse(store.Gone)\n\nfunc f() { _ = store.Ref(n) }", false},
		"of a variable of the package from outside that is given a value of a lost type":                   {"var g = store.NewT()\n\nvar n = outside.Parse(g, g.At)\n\nfunc f() { _ = store.Ref(n) }", false},
		"of a value from outside at the place that a lost name tells":                                      {"func f(m outside.M) { _ = store.Ref(m[store.Gone]) }", false},
		"of an element, at the place that a lost name tells":                                               {"func f(m map[string]outside.T) { n := m[store.Gone]; _ = store.Ref(n) }", false},
		"of a literal from outside with a lost name in it":                                                 {"func f() { n := outside.T{A: store.Gone}; _ = store.Ref(n) }", false},
		"of a value from outside that is one of a type of its own":                                         {"func f() { n := outside.F(store.Gone).(outside.T); _ = store.Ref(n) }", false},
		"of a value from outside, beside one of a lost type":                                               {"func f() { p, n := store.NewT(), outside.F(); _ = p; _ = store.Ref(n) }", false},
		"of a value from outside, in a function that takes one of a lost type":                             {"func f(p store.Lost, n outside.T) { _ = p; _ = store.Ref(n) }", false},
		"of a name from outside, with a dot":                                                               {"import . \"math\"\n\nfunc f() store.Ref { _ = 1; return store.Ref(Sqrt(4)) }", false},
		"of a name from outside, with a dot of the project too":                                            {"import (\n\t. \"math\"\n\t. \"example.com/a/store\"\n)\n\nfunc f() any { return Ref(Sqrt(4)) }", false},
		"of what a literal from outside gives, with a dot":                                                 {"import . \"example.com/a/store\"\n\nfunc f() any { return Ref((&outside.C{Timeout: 1, Jar: nil}).Do(1)) }", false},
		"through a variable of a function that a lost one gives":                                           {"func f() { x := store.NewT(); y := x; _ = store.Ref(y) }", true},
		"through a variable of a loop over a lost one":                                                     {"func f() { for _, x := range store.All { _ = store.Ref(x) } }", true},
		"through a value that is asserted to be of a lost type":                                            {"func f(a any) { x, _ := a.(store.Lost); _ = store.Ref(x) }", true},
		"through a value that a switch tells to be of a lost type":                                         {"func f(a any) { switch x := a.(type) { case store.Lost: _ = store.Ref(x) } }", true},
		"through a function that is written there":                                                         {"func f() { x := func() store.Lost { panic(0) }; _ = store.Ref(x()) }", true},
		"through a function of the project that gives what it is given":                                    {"func own[T any](x T) T { return x }\n\nfunc f() { _ = store.Ref(own(store.NewT())) }", true},
		"through a lost name, with a dot":                                                                  {"import . \"example.com/a/store\"\n\nfunc f() any { x := NewT(); return Ref(x) }", true},
		"of an unsafe pointer that comes by a lost name":                                                   {"func f(a *int) { var p unsafe.Pointer = unsafe.Pointer(store.Lost(a)); _ = (*store.Item)(p) }", true},
	} {
		t.Run(name, func(t *testing.T) {
			reading := readUse(t, test.code)

			if got := len(reading.MayConvert) > 0; got != test.may {
				t.Errorf("%s\nmay convert %+v, want any: %t", test.code, reading.MayConvert, test.may)
			}
		})
	}
}

func TestANameInFrontOfADotIsLostOnlyWhenNoImportExplainsIt(t *testing.T) {
	for name, test := range map[string]struct {
		code string
		want []string
	}{
		"the name of a package from outside":                        {"func f() any { outside.F(); return Item{} }", nil},
		"the names of two packages from outside that no path tells": {"import (\n\t\"example.org/one\"\n\t\"example.org/two\"\n)\n\nfunc f() any { outside.F(); foo.F(); bar.F(); return Item{} }", nil},
		"a variable that is gone":                                   {"func f() { outside.F(); Gone.X = 1 }", []string{"Gone"}},
	} {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, each := range readUse(t, "import . \"example.com/a/store\"\n\n"+test.code).Lost {
				got = append(got, each.Reference.Name)
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("%s\nloses %q, want %q", test.code, got, test.want)
			}
		})
	}
}

func readUse(t *testing.T, code string) *source.Reading {
	t.Helper()
	root := write(t, map[string]string{
		"go.mod":         "module example.com/a\n",
		"store/store.go": "package store\n\ntype Item struct{ ID int }\n\ntype Ref *Item\n\ntype Box[T any] struct{ In T }\n",
		"use/tagged.go":  "//go:build odd\n\npackage use\n\nimport \"unsafe\"\n\ntype own = unsafe.Pointer\n",
		"use/use.go":     "package use\n\nimport (\n\t\"unsafe\"\n\n\t\"example.com/a/store\"\n\n\t\"example.org/outside\"\n)\n\n" + code + "\n",
	})
	return source.Read(find(t, root))
}
