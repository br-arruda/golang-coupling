package balance

import (
	"strings"
	"testing"
)

func TestEachKindIsExplainedToWhoeverDoesNotKnowTheModel(t *testing.T) {
	meanings := map[string]Kind{}
	for kind, words := range map[Kind]struct{ meaning, check, example string }{
		GlobalComplexity:     {"distant packages", "Compare", "e.g., config.SetLimit(10) in place of config.Limit = 10"},
		CascadingChangeRisk:  {"change often", "expected", "e.g., pricing.SetDiscount(0.5)"},
		HighEfferentCoupling: {"depends on too many", "wires", "e.g., cmd/server/main.go wires what internal/server, internal/store and internal/api each do"},
		HighAfferentCoupling: {"depend on this one", "stable", "e.g., "},
		GodPackage:           {"functions or types", "different reasons", "e.g., net/http leaves cookies to net/http/cookiejar"},
		PrimitiveObsession:   {"basic types", "signature", "e.g., "},
		HiddenCoupling:       {"do not refer to each other", "commits", "e.g., "},
		AccidentalVolatility: {"Supporting or Generic", "subdomain", ""},
	} {
		got := kind.Explanation()

		if !strings.Contains(got.Meaning, words.meaning) || !strings.Contains(got.Check, words.check) {
			t.Errorf("%s means %q and asks to check %q, want in them %q and %q", kind, got.Meaning, got.Check, words.meaning, words.check)
		}
		if !strings.HasPrefix(got.Example, words.example) || (words.example == "") != (got.Example == "") {
			t.Errorf("%s has the example %q, want %q", kind, got.Example, words.example)
		}
		if len(got.Reasons) < 2 || len(got.Reasons) > 3 || strings.Join(got.Reasons, " ") != kind.Why() {
			t.Errorf("%s has the reasons %q, want two or three that make %q", kind, got.Reasons, kind.Why())
		}
		if other, repeated := meanings[got.Meaning]; repeated {
			t.Errorf("%s and %s mean the same: %q", kind, other, got.Meaning)
		}
		meanings[got.Meaning] = kind
	}
}

// A commit reaches the dependents of a package only when it changes what the package exports (ADR-005), which is what its
// issue is weighed by: one that 426 commits changed is Low when 4 of them did that.
func TestWhyManyDependentsMatterIsWhatThePackageExports(t *testing.T) {
	const want = "A change of what it exports may break any of its dependents."
	if why := HighAfferentCoupling.Why(); !strings.HasSuffix(why, " "+want) || strings.Contains(why, "Any modification") {
		t.Errorf("many dependents matter because %q, want it to end with %q and to speak of no other change", why, want)
	}
}
