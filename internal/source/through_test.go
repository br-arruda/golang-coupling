package source_test

import (
	"cmp"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/discovery"
	"github.com/br-arruda/golang-coupling/internal/source"
)

// The type of a variable may be in what its first value names, and not in its own declaration.
func TestAWriteTellsWhatTheVariableIsSetFrom(t *testing.T) {
	for value, want := range map[string]string{
		"New()":                           "hub.S function hub.New",
		"(New())":                         "hub.S function hub.New",
		"*New()":                          "hub.S function hub.New",
		"New().F":                         "hub.S function hub.New",
		"New().Do()":                      "function hub.New method hub.S.Do",
		"New":                             "function hub.New",
		"build()":                         "function hub.build",
		"build() + 1":                     "function hub.build",
		"-build()":                        "function hub.build",
		"1 << build()":                    "",
		"build() == 1":                    "",
		"far.New()":                       "far.F function far.New",
		"far.New().Do()":                  "function far.New method far.F.Do",
		"Pick(New())":                     "hub.S function hub.New function hub.Pick",
		"Pick[int](build())":              "function hub.Pick",
		"Keep(New())":                     "function hub.Keep",
		"append(all(), New())":            "hub.S function hub.all",
		"append(plain.All, 1)":            "variable hub.plain",
		"max(1, build())":                 "function hub.build",
		"len(all())":                      "",
		"all()[0]":                        "hub.S function hub.all",
		"all()[1:]":                       "hub.S function hub.all",
		"hook()()":                        "function hub.hook",
		"doer.Make()":                     "hub.I variable hub.doer",
		"free.Make()":                     "variable hub.free",
		"Open.In":                         "variable hub.Open",
		"plain.In":                        "variable hub.plain",
		"y":                               "function hub.build variable hub.y",
		"typed":                           "hub.S variable hub.typed",
		"loop()":                          "function hub.loop",
		"limit":                           "constant hub.limit",
		"far.Limit":                       "constant far.Limit",
		"S{F: build()}":                   "hub.S",
		"&S{}":                            "hub.S",
		"int64(build())":                  "",
		"any(build()).(S)":                "hub.S",
		"new(S)":                          "hub.S",
		"func() int { return build() }":   "",
		"func() int { return build() }()": "",
		"outside.New()":                   "",
		"outside.New(New())":              "hub.S function hub.New", // which may give what it gets
		"outside.New(limit, build())":     "",
		"outside.T{F: New()}":             "",
		"outside.New().F(New)":            "hub.S function hub.New",
		"[]outside.T{}[count(New())]":     "",
		"Pick(outside.New())":             "function hub.Pick",
		"Wrap(outside.New())":             "hub.Box function hub.Wrap",
		"Box[outside.T]{}":                "hub.Box",
		"new(Box[outside.T])":             "hub.Box",
		"[outside.N]S{}":                  "hub.S",
		"map[outside.K]*S{}":              "hub.S",
		"3":                               "",
		"nil":                             "",
	} {
		t.Run(value, func(t *testing.T) {
			if got := setFrom(t, "var X = "+value, "hub.X = hub.X"); got != want {
				t.Errorf("X = %s is set from %q, want %q", value, got, want)
			}
		})
	}
	for declared, want := range map[string]string{
		"var X S = *New()":         "hub.S",
		"var Y, X = two()":         "function hub.two",
		"var Y, X = 1, build()":    "function hub.build",
		"var Y, X = build(), 1":    "",
		"var X, Y = tied[build()]": "hub.S variable hub.tied",
		"var Y, X = tied[build()]": "",
		"var X = Y\n\nvar Y = X.F": "variable hub.Y",
	} {
		if got := setFrom(t, declared, "hub.X = hub.X"); got != want {
			t.Errorf("with %s, X is set from %q, want %q", declared, got, want)
		}
	}
}

// setFrom is what a write of a variable of hub depends on, the types first.
func setFrom(t *testing.T, declared, statement string) string {
	t.Helper()
	root := write(t, map[string]string{
		"go.mod": "module m\n",
		"hub/hub.go": `package hub

import (
	"example.org/outside"
	"m/far"
)

var _, _ = outside.K, far.Limit

type S struct{ F int }
type I interface{ Make() int }

func (S) Do() int { return 0 }

func New() *S                { return nil }
func build() int             { return 0 }
func all() []*S              { return nil }
func hook() func() int       { return nil }
func loop() int              { return 0 }
func two() (int, int)        { return 0, 0 }
func Pick[T any](t T) T      { return t }
func Keep(*S) int            { return 0 }
func count(*S) int           { return 0 }
func Wrap[T any](T) *Box[T]  { return nil }

type Box[V any] struct{ In V }

var doer I
var plain struct{ In int; All []int }
var Open struct{ In int }
var free interface{ Make() int }
var y = build()
var typed S = *New()
var tied map[int]S

const limit = 3

` + declared + "\n",
		"far/far.go": "package far\n\ntype F struct{}\n\nfunc (F) Do() int { return 0 }\n\nfunc New() F { return F{} }\n\nconst Limit = 3\n",
		"use/use.go": "package use\n\nimport \"m/hub\"\n\nfunc f() { " + statement + " }\n",
	})
	project := source.Read(find(t, root)).Project
	var names []string
	for _, c := range project.Couplings() {
		if c.Source.ImportPath != "m/use" {
			continue
		}
		for _, each := range project.WrittenTypes(c) {
			names = append(names, strings.TrimSpace(string(each.Gives)+" "+strings.TrimPrefix(each.Package.ImportPath, "m/")+"."+each.Name))
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, " "), strings.Count(b, " ")), cmp.Compare(a, b))
	})
	return strings.Join(names, " ")
}

func TestAWriteTellsTheTypesOfTheProjectThatItGoesThrough(t *testing.T) {
	for name, test := range map[string]struct {
		write string
		want  string // the types, and then the variables of hub whose types were not found
	}{
		"a field":                      {"hub.X.B = 2", "hub.S"},
		"a field in parentheses":       {"(hub.X).B++", "hub.S"},
		"a field of a field":           {"hub.X.In.C = 2", "hub.S hub.T"},
		"a field through a pointer":    {"hub.X.P.C = 2", "hub.S hub.T"},
		"what a pointer points to":     {"*hub.P = hub.S{}", "hub.S"},
		"a field through two pointers": {"(*hub.Twice).In.C = 2", "hub.S hub.T"},
		"a field of an element of an array that is pointed to":  {"hub.Array[0].In.C = 2", "hub.S hub.T"},
		"a type that is a list of itself":                       {"hub.Lists[0] = nil", "hub.R"},
		"a field of an element":                                 {"hub.List[0].B = 2", "hub.S"},
		"an element of a map":                                   {"hub.X.M[\"a\"] = nil", "hub.K hub.S hub.V"},
		"an element that is taken out":                          {"delete(hub.X.M, \"a\")", "hub.K hub.S hub.V"},
		"a field of an element of a slice":                      {"hub.List[1:][0].B = 2", "hub.S"},
		"a field through the address":                           {"(&hub.X).B = 2", "hub.S"},
		"a field in a loop":                                     {"for hub.X.B = range 3 {\n}", "hub.S"},
		"a field of what is embedded":                           {"hub.Outer.B = 2", "hub.O hub.S"},
		"a field of an alias":                                   {"hub.Other.B = 2", "hub.A hub.S"},
		"a field of a type made of another":                     {"hub.Made.B = 2", "hub.N hub.S"},
		"an element of a type made of a list":                   {"hub.Named[0].B = 2", "hub.L hub.S"},
		"a field of a generic type":                             {"hub.Boxed.Has.B = 2", "hub.Box hub.S"},
		"a field of a generic type that is not of its argument": {"hub.Boxed.N = 2", "hub.Box"},
		"a field of what an argument is":                        {"hub.Boxed.Has.In.C = 2", "hub.Box hub.S hub.T"},
		"an element of a generic list":                          {"hub.Many[0].B = 2", "hub.S hub.Some"},
		"an element of a generic map, by its key":               {"hub.Index[\"a\"].D = 2", "hub.Dict hub.K hub.V"},
		"a field of a generic type in a pointer":                {"hub.Within.In.N = 2", "hub.Box hub.Outside"},
		"a whole value of a generic type":                       {"hub.Boxed = hub.Box[hub.S]{}", "hub.Box hub.S"},
		"a field of a type with no name":                        {"hub.Plain.In.C = 2", "hub.T"},
		"a field that a function gives":                         {"hub.Given.B = 2", "hub.New hub.S"},
		"a type that is not exported":                           {"hub.Hidden.B = 2", "hub.hidden"},
		"a type of another package":                             {"hub.Far.In.C = 2", "far.F far.G"},
		"the whole variable":                                    {"hub.X = hub.S{}", "hub.S"},
		"a whole list of pointers":                              {"hub.Pointers = nil", "hub.S"},
		"a whole interface":                                     {"hub.Doer = nil", "hub.I"},
		"a type that leads to itself":                           {"hub.Node.Next.Next = nil", "hub.Tree"},
		"two variables":                                         {"hub.X.B, hub.Plain.In.C = 2, 2", "hub.S hub.T"},
		"where the check did not look":                          {"outside.Do(func(x outside.T) { hub.X.In.C = 2 })", "hub.S hub.T"},

		"nothing, for a type of Go":                                        {"hub.Count = 2", ""},
		"nothing, for a function, whose parameters are no part of the way": {"hub.Hook = nil", ""},
		"nothing, for a type from outside":                                 {"hub.Out.B = 2", ""},
		"nothing more after a type from outside":                           {"hub.X.Out.B = 2", "hub.S"},
		"nothing, for a variable that is only read":                        {"_ = hub.X.B", ""},
		"nothing, for a method that is called on it":                       {"hub.X.Set()", ""},

		"a type that was not found":                             {"hub.Gone2.B = 2", "| Gone2"},
		"a field of a type that was not found":                  {"hub.X.Gone.B = 2", "hub.S | X"},
		"a field that may be of a type that was not found":      {"hub.Holds.B = 2", "hub.H | Holds"},
		"a field of a field that may be of one":                 {"hub.X.Deep.B = 2", "hub.H hub.S | X"},
		"a field that was not found, after a type from outside": {"hub.ByOut[outside.A].Gone.B = 2", "hub.S | ByOut"},
		"a type that was not found in another package":          {"hub.Lost.B = 2", "far.Lost"},
		"a field of one that was not found in another":          {"hub.X.Lost.B = 2", "far.Lost hub.S"},
		"a variable that a function that was not found gives":   {"hub.Made2.B = 2", "| Made2"},
	} {
		t.Run(name, func(t *testing.T) {
			root := write(t, map[string]string{
				"go.mod": "module m\n",
				"hub/hub.go": `package hub

import (
	"example.org/outside"
	"m/far"
)

type K string
type V struct{ D int }
type T struct{ C int }
type S struct {
	B    int
	In   T
	P    *T
	M    map[K]*V
	Out  outside.T
	Gone Gone
	Lost far.Lost
	Deep H
}

func (S) Set() {}

type O struct{ *S }
type A = S
type N S
type L []S
type Box[E any] struct{ Has E; N int }
type Some[E any] []*E
type Dict[I comparable, E any] map[I]*E
type Outside[E any] struct{ In *Box[E] }
type hidden struct{ B int }
type I interface{ Do() }
type Tree struct{ Next *Tree }
type H struct{ Gone }
type R []R

var X S
var P *S
var Twice **S
var Array *[3]S
var Lists R
var ByOut map[outside.K]S
var List []S
var Outer O
var Other A
var Made N
var Named L
var Boxed Box[S]
var Many Some[S]
var Index Dict[K, V]
var Within Outside[S]
var Plain struct{ In T }
var Given = New()
var Hidden hidden
var Far far.F
var Pointers []*S
var Doer I
var Node Tree
var Count int
var Hook func(S) T
var Out outside.T
var Gone2 Gone
var Holds H
var Lost far.Lost
var Made2 = NewGone()

func New() *S { return nil }
`,
				"hub/left.go": "package hub\n\ntype Gone struct{ B int }\n",
				"far/far.go":  "package far\n\ntype F struct{ In G }\n\ntype G struct{ C int }\n",
				"far/left.go": "package far\n\ntype Lost struct{ B int }\n",
				"use/use.go":  "package use\n\nimport (\n\t\"example.org/outside\"\n\t\"m/hub\"\n)\n\nfunc f() {\n\t" + test.write + "\n}\n",
			})
			found, err := discovery.Find(root, leavingOut("left.go"))
			if err != nil {
				t.Fatal(err)
			}

			project := source.Read(found).Project

			var got []string
			for _, c := range project.Couplings() {
				if c.Source.ImportPath != "m/use" || !c.Internal() {
					continue
				}
				for _, each := range project.WrittenTypes(c) {
					got = append(got, strings.TrimPrefix(each.Package.ImportPath, "m/")+"."+each.Name)
				}
				traits, _ := project.Traits(c.Target)
				var unfound []string
				for _, each := range c.VariablesWritten() {
					if slices.Contains(traits.Unfound.Resting, each) {
						unfound = append(unfound, each)
					}
				}
				slices.Sort(got)
				if len(unfound) > 0 {
					got = append(append(got, "|"), unfound...)
				}
			}
			if text := strings.Join(got, " "); text != test.want {
				t.Errorf("%s goes through %q, want %q", test.write, text, test.want)
			}
		})
	}
}
