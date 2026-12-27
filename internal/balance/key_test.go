package balance

import "testing"

func TestTheKeyOfAnIssueHasNoCount(t *testing.T) {
	for _, test := range []struct {
		issue Issue
		want  Key
	}{
		{Issue{Kind: CascadingChangeRisk, Source: a, Target: b}, Key{CascadingChangeRisk, a, b}},
		{Issue{Kind: HighAfferentCoupling, Source: "274 dependents", Target: a}, Key{HighAfferentCoupling, "dependents", a}},
		{Issue{Kind: HighEfferentCoupling, Source: a, Target: "39 dependencies"}, Key{HighEfferentCoupling, a, "dependencies"}},
		{Issue{Kind: GodPackage, Source: a, Target: "145 functions, 39 types"}, Key{GodPackage, a, "functions, types"}},
		{Issue{Kind: PrimitiveObsession, Source: a, Target: "Store.Save: 3 of 4 parameters"}, Key{PrimitiveObsession, a, "Store.Save"}},
		{Issue{Kind: HiddenCoupling, Source: "example.com/2fa", Target: "example.com/a/v2"},
			Key{HiddenCoupling, "example.com/2fa", "example.com/a/v2"}},
	} {
		if got := test.issue.Key(); got != test.want {
			t.Errorf("the key of %+v is %+v, want %+v", test.issue, got, test.want)
		}
	}
}

func TestTheKeyOfAnIssueStaysWhenAnythingElseOfItChanges(t *testing.T) {
	before := Issue{Kind: GodPackage, Severity: Medium, Source: a, Target: "130 functions, 12 types", Description: "x", Action: "x", Score: 0.5}
	after := Issue{Kind: GodPackage, Severity: High, Source: a, Target: "260 functions, 13 types", Description: "y", Action: "y", Score: 0.1}

	if before.Key() != after.Key() {
		t.Errorf("the key was %+v and is %+v, want the same", before.Key(), after.Key())
	}
}
