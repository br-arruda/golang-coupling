package output

import (
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/manifest"
)

func TestTheDocumentOfTheHotspotsHasEachPackageWithItsWeightItsReachAndAllItsIssues(t *testing.T) {
	project := shop()
	hotspots := hotspotsOf(project, documentOfShop().Report.Issues...)
	hotspots.Count = 1
	hotspots.Manifest = manifest.Manifest{Notes: []manifest.Note{{Name: "type-errors", Text: "One has <errors>."}}}

	got := onOneLine(t, written(t, HotspotsJSON{Hotspots: hotspots, Version: "1.2.3"}))

	risk, large := hotspots.Report.Issues[0], hotspots.Report.Issues[len(hotspots.Report.Issues)-1]
	want := onOneLine(t, `{"schema_version":1,"analyzer_version":"1.2.3","scoring_version":"1","hotspots":[
		{"package":{"import_path":"example.com/shop/internal/store","directory":"internal/store"},"issues_weight":4,"total_affected":6,"issues":[
			{"id":"`+identifierOf(risk.Key())+`","issue_type":"Cascading Change Risk","severity":"High",
				"source":"example.com/shop/internal/order","target":"example.com/shop/internal/store",
				"description":"`+risk.Description+`","counts_for_grade":true},
			{"id":"`+identifierOf(large.Key())+`","issue_type":"God Package","severity":"Low",
				"source":"example.com/shop/internal/store","target":"130 functions, 12 types",
				"description":"`+large.Description+`","counts_for_grade":false}]}],
		"analysis_manifest":{"blind_spots":[],"notes":[{"area":"type-errors","description":"One has <errors>."}]}}`)
	if got != want {
		t.Errorf("the document is\n%s\nwant\n%s", got, want)
	}
}

func TestTheWholeDocumentHasTheTenHotspotsThatTheirOwnHas(t *testing.T) {
	hotspots := manyHotspots(12)

	alone := onOneLine(t, written(t, HotspotsJSON{Hotspots: hotspots}))
	list := field(t, JSON{Summary: hotspots.Summary}, "hotspots")

	if count := strings.Count(list, `"issues_weight":2,"total_affected":0`); count != 10 {
		t.Errorf("the document has %d hotspots, want 10:\n%s", count, list)
	}
	if !strings.Contains(alone, `"hotspots":`+list+`,"analysis_manifest"`) {
		t.Errorf("the document of the hotspots alone is\n%s\nwant in it\n%s", alone, list)
	}
	wantField(t, JSON{Summary: Summary{Project: shop()}}, "hotspots", "[]")
}
