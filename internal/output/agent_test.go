package output

import (
	"strings"
	"testing"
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
