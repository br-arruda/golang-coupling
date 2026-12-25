package web

// analyzed is what the graph is made of: some fields of the document of the panel, and so nothing that a page does not have.
type analyzed struct {
	Project  string
	Packages []struct {
		Path, Name string
		NotRead    bool `json:"not_read"`
	}
	Directories []struct {
		Path    string
		Entries []struct{ Directory *int }
	}
	Couplings []tie
	Modules   []struct{ Path string }
	Levels    map[string][]struct{ Name string }
	Issues    []struct {
		ID       string
		Kind     string `json:"issue_type"`
		Severity string
	}
}

// tie is a coupling of the document, or a pair that only the history ties. It is told by places in the lists of the document.
type tie struct {
	Source, Target int
	Module         *int
	Strength       string
	Distance       string
	Volatility     string
	Classification string
	Score          string
	References     int
	History        bool
	Issue          *int
}
