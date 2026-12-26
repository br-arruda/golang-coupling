package manifest

import (
	"strings"
	"testing"
)

const platform = "linux/amd64 with cgo"

func TestEveryAnalysisListsWhatNoRunCanSee(t *testing.T) {
	want := []struct {
		name string
		says []string
	}{
		{"dynamic-connascence", []string{"runs", "order", "timing", "values"}},
		{"implicit-functional-coupling", []string{"no reference", "history shows only a part"}},
		{"distance-axes", []string{"teams", "deployed"}},
		{"local-complexity", []string{"cohesion inside a package", "neighbouring packages that share little or nothing", "are not looked for"}},
		{"untyped-access", []string{"Reflection", "`unsafe`", "names no type", "`C`", "assembly"}},
		{"interface-satisfaction", []string{"with no declaration", "method added to the interface", "stops satisfying", "no reference", "not reported"}},
		{"domain-or-integration-type", []string{"struct", "domain", "integration", "Model"}},
		{"indirect-writes", []string{"address", "method with a pointer receiver"}},
		{"changes-behind-a-declaration", []string{"depend on", "variable that others write", "use today", "behaviour behind the same declaration",
			"since removed", "replaced by another with a different text"}},
		{"other-platforms", []string{platform, "other systems"}},
		{"tests-and-generated-files", []string{"Test files", "generated files", "no sources", "imports of the test files", "no hidden coupling"}},
	}

	got := New(Facts{Platform: platform}).BlindSpots

	if len(got) != len(want) {
		t.Fatalf("%d blind spots are listed, want %d: %v", len(got), len(want), got)
	}
	for i, spot := range got {
		if spot.Name != want[i].name {
			t.Errorf("the blind spot %d is %q, want %q", i, spot.Name, want[i].name)
		}
		if !strings.HasSuffix(spot.Description, ".") {
			t.Errorf("the description of %s is no whole sentence: %q", spot.Name, spot.Description)
		}
		for _, words := range want[i].says {
			if !strings.Contains(spot.Description, words) {
				t.Errorf("the description of %s does not say %q: %q", spot.Name, words, spot.Description)
			}
		}
	}
}
