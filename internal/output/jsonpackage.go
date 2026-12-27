package output

import (
	"strings"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// packageDocument is a package of the project. The pointers are nil, and their fields absent, for what is not known: a
// zero there is a number that was counted.
type packageDocument struct {
	ImportPath string             `json:"import_path"`
	Directory  string             `json:"directory,omitempty"`
	Subdomain  coupling.Subdomain `json:"subdomain,omitempty"`
	Volatility volatilityDocument `json:"volatility"`
	Functions  *int               `json:"functions,omitempty"`
	// Methods and Statements are those of its own code, by which a package that is large only by its types is a vocabulary or not.
	Methods    *int `json:"methods,omitempty"`
	Types      *int `json:"types,omitempty"`
	Statements *int `json:"statements,omitempty"`
	// Out and In are how many other packages of the project it depends on, and how many depend on it.
	Out int `json:"couplings_out"`
	In  int `json:"couplings_in"`
	// Score is the mean of those of the couplings that start at the package and stay in the project.
	Score *rounded `json:"balance_score,omitempty"`
}

type volatilityDocument struct {
	Level   coupling.Volatility `json:"level"`
	Basis   coupling.Basis      `json:"basis"`
	History *commitsDocument    `json:"history,omitempty"`
	// Arrival is inferred. It is absent where the level is the same with these commits and without them.
	Arrival *arrivalDocument `json:"files_from_elsewhere,omitempty"`
}

// arrivalDocument is a package with files that came from other directories within the window of the history.
type arrivalDocument struct {
	Inferred bool `json:"is_inferred"`
	// Files is how many the package has, tests left out, and From where some of them came from.
	Files int              `json:"files_of_package"`
	From  []originDocument `json:"came_from"`
	// Without is what the package has without any of the commits that changed these files where they were, and WithAll with all of them. What
	// it has beside this document is with those of the files that are counted.
	Without arrivalCount `json:"without_theirs"`
	WithAll arrivalCount `json:"with_all_of_theirs"`
}

// arrivalCount has the level "Unknown" when these commits are not enough to tell.
type arrivalCount struct {
	Commits int                 `json:"commits"`
	Days    int                 `json:"days"`
	Level   coupling.Volatility `json:"level"`
}

// originDocument has every file that came from the directory, with the path that it had.
type originDocument struct {
	Directory string                `json:"directory"`
	Files     []arrivedFileDocument `json:"files"`
}

type arrivedFileDocument struct {
	Path string `json:"file_path"`
	Was  string `json:"file_path_there"`
	// HasSameText is false where the name of the file and its lines tell that it is the same, or all but its package clause.
	HasSameText bool `json:"has_same_text"`
	// IsCounted says that the volatility counts the commits that it had there.
	IsCounted bool `json:"is_counted"`
}

type commitsDocument struct {
	// Commits has no wide one.
	Commits int `json:"commits"`
	// Days are those, in UTC, on which the commits were made.
	Days int `json:"days"`
	// Wide is how many wide commits changed the package besides, and Used how many of all these changed a declaration that
	// another package uses today. Both are absent for a package of which nobody looked at that, and Used where the earlier
	// versions of its files could not be read, so that all these commits count. Where something of how others use the
	// package was not found in what was read, Used is how many changed any declaration that it offers.
	Wide *int `json:"wide_commits,omitempty"`
	Used *int `json:"commits_changing_what_others_use,omitempty"`
	// Cut says that the history lacks commits, so that there may be more than these, and more days.
	Cut bool `json:"is_cut"`
}

func (j JSON) packages(inside []coupling.Coupling) []packageDocument {
	scores := map[coupling.Package][]float64{}
	for _, c := range inside {
		scores[c.Source] = append(scores[c.Source], c.Score())
	}
	return listOf(j.Project.Packages(), func(pkg coupling.Package) packageDocument {
		traits, described := j.Project.Traits(pkg)
		told := packageDocument{
			ImportPath: pkg.ImportPath,
			Directory:  j.directoryOf(pkg),
			Subdomain:  traits.Volatility.Subdomain,
			Volatility: volatilityDocumentOf(traits),
			Out:        len(j.Project.Dependencies(pkg)),
			In:         len(j.Project.Dependents(pkg)),
			Score:      mean(scores[pkg]),
		}
		if described {
			told.Functions, told.Methods = &traits.Functions, &traits.Methods
			told.Types, told.Statements = &traits.Types, &traits.Statements
		}
		return told
	})
}

// directoryOf is the one of a package from the analyzed directory, written as in the paths of the files, or empty when it
// is not known.
func (s Summary) directoryOf(pkg coupling.Package) string {
	name := s.Project.DisplayName(pkg)
	if name == pkg.ImportPath {
		return ""
	}
	return strings.TrimPrefix(name, "./")
}

func volatilityDocumentOf(traits coupling.Traits) volatilityDocument {
	evidence := traits.Volatility
	told := volatilityDocument{Level: evidence.Volatility(), Basis: evidence.Basis(), Arrival: arrivalDocumentOf(traits.Arrival)}
	if evidence.HistoryRead {
		told.History = &commitsDocument{Commits: evidence.Commits, Days: evidence.Days, Cut: evidence.HistoryCut}
		if traits.Used.Read || traits.Used.Unreadable {
			told.History.Wide = &traits.Used.Wide
		}
		if traits.Used.Read {
			used := len(traits.Used.Changes)
			told.History.Used = &used
		}
	}
	return told
}

func arrivalDocumentOf(arrival *coupling.Arrival) *arrivalDocument {
	if arrival == nil {
		return nil
	}
	countOf := func(evidence coupling.VolatilityEvidence) arrivalCount {
		return arrivalCount{evidence.Commits, evidence.Days, evidence.Volatility()}
	}
	return &arrivalDocument{
		Inferred: true, Files: arrival.Files, Without: countOf(arrival.Without), WithAll: countOf(arrival.WithAll),
		From: listOf(arrival.From, func(each coupling.Origin) originDocument {
			return originDocument{strings.TrimPrefix(each.Directory, "./"), listOf(each.Files, func(file coupling.ArrivedFile) arrivedFileDocument {
				return arrivedFileDocument{file.Path, file.Was, !file.IsChanged, file.IsCounted}
			})}
		}),
	}
}

// mean is nil for no number, which has none.
func mean(numbers []float64) *rounded {
	if len(numbers) == 0 {
		return nil
	}
	total := 0.0
	for _, number := range numbers {
		total += number
	}
	result := rounded(total / float64(len(numbers)))
	return &result
}
