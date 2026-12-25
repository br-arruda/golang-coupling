package output

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/review"
)

func TestAnObjectOrAListThatFitsInALineIsWrittenInOne(t *testing.T) {
	type entry struct {
		Name  string   `json:"name"`
		Lines []int    `json:"lines"`
		None  []string `json:"none"`
	}
	long := strings.Repeat("x", widest-20)
	document := struct {
		Empty struct{} `json:"empty"`
		All   []entry  `json:"all"`
	}{All: []entry{{Name: `a "{" [`, Lines: []int{1, 2}, None: []string{}}, {Name: long, Lines: []int{3}}}}

	var text strings.Builder
	if err := writeFolded(&text, document); err != nil {
		t.Fatal(err)
	}

	want := `{
  "empty": {},
  "all": [
    {"name": "a \"{\" [", "lines": [1, 2], "none": []},
    {
      "name": "` + long + `",
      "lines": [3],
      "none": null
    }
  ]
}
`
	if text.String() != want {
		t.Errorf("the document is\n%s\nwant\n%s", text.String(), want)
	}
}

func TestTheIssuesOfAPackageInFocusAreThoseOfItAloneAndThoseWithOtherPackages(t *testing.T) {
	order, store, api := in("internal/order").ImportPath, in("internal/store").ImportPath, in("internal/api").ImportPath
	document := Agent{
		Review: Review{Review: &review.Review{}}, Focus: &review.Focus{Package: review.Package{ImportPath: store}}, Project: shop(),
		Report: balance.Report{Issues: []balance.Issue{
			{Kind: balance.CascadingChangeRisk, Severity: balance.High, Source: order, Target: store},
			{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: store, Target: api},
			{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: store, Target: store},
			{Kind: balance.HighAfferentCoupling, Severity: balance.Medium, Source: "31 dependents", Target: store},
			{Kind: balance.GlobalComplexity, Severity: balance.Medium, Source: order, Target: api},
			{Kind: balance.GodPackage, Severity: balance.Low, Source: store, Target: "130 functions, 12 types"},
		}},
	}.issuesInFocus()

	ends := func(list cutList[agentIssue]) (told []string) {
		for _, each := range list.Entries {
			told = append(told, each.Source+" -> "+each.Target)
		}
		return told
	}
	if got, want := ends(document.Itself), []string{"./internal/store -> ./internal/store", "31 dependents -> ./internal/store", "./internal/store -> 130 functions, 12 types"}; !slices.Equal(got, want) {
		t.Errorf("of the package alone are %q, want %q", got, want)
	}
	if got, want := ends(document.Others), []string{"./internal/order -> ./internal/store", "./internal/store -> ./internal/api"}; !slices.Equal(got, want) {
		t.Errorf("with others are %q, want %q", got, want)
	}
}
