package output

import (
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/config"
	"github.com/br-arruda/golang-coupling/internal/legible"
	"github.com/br-arruda/golang-coupling/internal/ownership"
	"github.com/br-arruda/golang-coupling/internal/review"
)

const (
	// noteOfOwners is said wherever the owners are.
	noteOfOwners = "That a use is in a file of other owners is no issue, and is no coupling by itself."
	// limitOfOwners is said where the owners of a file are known.
	limitOfOwners = "The owners are those that the files of this checkout declare. GitHub takes the file of the branch that a pull request goes to, and asks only who can write to the repository. " +
		"One owner in common is enough for two files to be of the same, as GitHub asks for the approval of one, and a person and a team that has them read as two."
)

// ownedSay says whether there is something of the owners to tell: a changed name with a use, or a change of what declares them.
func (r Review) ownedSay() bool {
	return r.Owners != nil && r.Owners.IsAnyKnown() && (len(r.Owners.Names) > 0 || r.Owners.HasChanged || r.Owners.ContextHasChanged || r.Owners.Removed != "")
}

// namesOfOwners writes the owners of one file.
func namesOfOwners(owners []string) string {
	return strings.Join(listOf(owners, func(each string) string { return legible.Name(legible.Cut(each)) }), ", ")
}

// owners tells who is to be told of the change, and is nothing when no file declares an owner.
func (r Review) owners() string {
	if !r.ownedSay() {
		return ""
	}
	told := r.Owners
	from, crosses := "By "+legible.Name(told.File), ""
	switch {
	case told.ContextFile != "" && told.Lack == "":
		from = "By " + legible.Name(told.ContextFile) + ", and by " + legible.Name(told.File) + " where that one says nothing"
	case told.ContextFile != "":
		from = "By " + legible.Name(told.ContextFile)
	}
	var changed []string
	if told.ContextHasChanged {
		changed = append(changed, legible.Name(told.ContextFile))
	}
	if told.HasChanged {
		changed = append(changed, legible.Name(told.File))
	}
	isOfNow := ""
	if len(changed) > 0 {
		isOfNow = "This change has " + strings.Join(changed, " and ") + " too: the owners are those of now."
	}
	has := func(answer ownership.Answer) bool {
		return slices.ContainsFunc(told.Names, func(name ownership.Name) bool {
			return slices.ContainsFunc(name.Uses, func(each ownership.Use) bool { return each.Answer == answer })
		})
	}
	switch {
	case len(told.ToTell) > 0 || len(told.Names) == 0 || !has(ownership.Other) && has(ownership.NotKnown):
	case has(ownership.Other):
		crosses = "Who owns code that uses a changed name owns a changed file too."
	default:
		crosses = "Every use that was found of a changed name is in a file of its owners, or of nobody."
	}
	return linesOf("Declared Owners:", from+". "+noteOfOwners, isOfNow, r.removedOwners(), crosses) +
		listBelow("Who owns code that uses a changed name, and no changed file:", r.firstLines(listOf(told.ToTell, func(each review.Owned) string {
			return "- " + namesOfOwners(each.Owners) + ": " + r.first(listOf(each.Packages, func(is review.Neighbour) string { return directoryName(is.Directory) }))
		}))...)
}

func (r Review) removedOwners() string {
	if r.Owners.Removed == "" {
		return ""
	}
	return "This change removed " + legible.Name(r.Owners.Removed) + ", which declared owners before it."
}

// crossing is one line of a package: the names that files of these owners use.
type crossing struct {
	title  string
	owners string
	names  []string
	places []review.Neighbour
}

// crossings tell for a package the changed names that files of others use, or of which that is not known. The names that cross to the same
// owners are together, as those of a type that changed are many.
func (r Review) crossings(pkg review.Package) string {
	if r.Owners == nil || !r.Owners.IsAnyKnown() {
		return ""
	}
	var all []crossing
	var titles []string
	add := func(title, owners, name string, places []review.Neighbour) {
		at := slices.IndexFunc(all, func(each crossing) bool { return each.title == title && each.owners == owners })
		if at < 0 {
			at = len(all)
			all = append(all, crossing{title: title, owners: owners})
		}
		all[at].names = append(all[at].names, name)
		for _, each := range places {
			if !slices.Contains(all[at].places, each) {
				all[at].places = append(all[at].places, each)
			}
		}
		if !slices.Contains(titles, title) {
			titles = append(titles, title)
		}
	}
	unknown := map[string][]string{} // the names, by a file whose owners are not known
	var files []string
	for _, declaration := range pkg.Declarations {
		name := r.Owners.NameOf(declaration)
		if name == nil {
			continue
		}
		if !name.IsKnown {
			if unknown[name.File] == nil {
				files = append(files, name.File)
			}
			unknown[name.File] = append(unknown[name.File], name.Name)
			continue
		}
		of := "Of nobody"
		if len(name.Owners) > 0 {
			of = "Of " + namesOfOwners(name.Owners)
		}
		for _, use := range name.Uses {
			switch use.Answer {
			case ownership.Other:
				add(of+", and used by files of other owners:", namesOfOwners(use.Owners)+", in ", name.Name, use.Packages)
			case ownership.NotKnown:
				add(of+", and used by files whose owners are not known:", "", name.Name, use.Packages)
			case ownership.NoOwner, ownership.Same:
			}
		}
	}
	var parts []string
	for _, title := range titles {
		var lines []string
		for _, each := range all {
			if each.title == title {
				places := listOf(each.places, func(is review.Neighbour) string { return directoryName(is.Directory) })
				lines = append(lines, "- "+each.owners+r.firstOf(places)+": "+r.first(each.names))
			}
		}
		parts = append(parts, listBelow(title, r.firstLines(lines)...))
	}
	for _, file := range files {
		parts = append(parts, "  Who owns "+legible.Name(file)+" is not known, so neither is whether files of others use "+r.first(unknown[file])+".\n")
	}
	return strings.Join(parts, "")
}

// notReadWords say what the form of a line that was not read is.
var notReadWords = map[config.WhyNotRead]string{
	config.Negation:       "a negation, which GitHub does not read either",
	config.CharacterRange: "a range of characters, which GitHub does not read either",
	config.EscapedHash:    "a \"#\" after a backslash, which GitHub does not read either",
	config.EmptyElement:   "a part of its path is empty, has only dots or ends in a backslash",
	config.NoOwnerName:    "a name on it is neither @user, @organization/team nor an email",
}

// ownersNotKnown are the lines of what keeps an owner from being known.
func (r Review) ownersNotKnown() string {
	told := r.Owners
	if told == nil || len(told.Names) == 0 && !told.HasChanged && told.Removed == "" {
		return ""
	}
	if says := told.Says(legible.Name); says != "" {
		if removed := r.removedOwners(); removed != "" && !told.IsAnyKnown() {
			says += " " + removed
		}
		return "  " + says + "\n"
	}
	return listBelow("Lines of "+legible.Name(r.Owners.File)+" in a form that is not read, so who owns the files that one may stand for is not known:",
		r.firstLines(listOf(r.Owners.NotRead, func(each config.NotReadLine) string {
			return "- " + numbered(each.Line, "line %d", "line %d") + ": " + legible.Words(legible.Cut(each.Pattern)) + " (" + notReadWords[each.Why] + ")"
		}))...)
}

// ownersDocuments are the owners of a change or, for a package in focus, of what it has: a list has a limit where it is for an agent.
type ownersDocuments[Owned, Files, Lines any] struct {
	// File is empty when there is none, and the one that could not be read when that is why nothing is known.
	File       string `json:"file"`
	HasChanged bool   `json:"file_has_changed"`
	// Removed and ContextFile are absent when there is none, and Lack when File was read.
	Removed     string `json:"removed_file,omitempty"`
	ContextFile string `json:"context_file,omitempty"`
	// ContextHasChanged is absent when it is false.
	ContextHasChanged bool           `json:"context_file_has_changed,omitempty"`
	Lack              ownership.Lack `json:"not_known_because,omitempty"`
	Note              string         `json:"note"`
	// ToTell are the others that own files with a use, and no changed file.
	ToTell  Owned `json:"to_tell"`
	Unknown Files `json:"files_not_known"`
	NotRead Lines `json:"lines_not_read"`
}

type ownedDocument struct {
	Owners   []string        `json:"owners"`
	Packages []namedDocument `json:"packages"`
}

type notReadLine struct {
	Line    int               `json:"line"`
	Pattern string            `json:"pattern"`
	Why     config.WhyNotRead `json:"why"`
}

func notReadLineOf(each config.NotReadLine) notReadLine {
	return notReadLine{each.Line, legible.Cut(each.Pattern), each.Why}
}

func ownedOf(each review.Owned) ownedDocument {
	return ownedDocument{listOf(each.Owners, same), listOf(each.Packages, neighbourNamed)}
}

// ownersBy has the lists as the functions write them, and is nil when nobody looked for the owners.
func ownersBy[Owned, Files, Lines any](told *ownership.Told, name func(string) string, owned func([]review.Owned) Owned, files func([]string) Files, lines func([]config.NotReadLine) Lines) *ownersDocuments[Owned, Files, Lines] {
	if told == nil {
		return nil
	}
	note := told.Says(name)
	if told.IsAnyKnown() {
		note = strings.TrimSpace(noteOfOwners + " " + note)
	}
	return &ownersDocuments[Owned, Files, Lines]{
		told.File, told.HasChanged, told.Removed, told.ContextFile, told.ContextHasChanged, told.Lack, note, owned(told.ToTell), files(told.Unknown), lines(told.NotRead),
	}
}

func (r Review) ownersDocument() *ownersDocuments[[]ownedDocument, []string, []notReadLine] {
	return ownersBy(r.Owners, legible.Name,
		func(all []review.Owned) []ownedDocument { return listOf(all, ownedOf) },
		func(all []string) []string { return listOf(all, same) },
		func(all []config.NotReadLine) []notReadLine { return listOf(all, notReadLineOf) })
}

// ownedName has the owners of the file that declares a name, and those of its uses. It is absent when no file declares an owner.
type ownedName struct {
	Owners  []string   `json:"owners"`
	IsKnown bool       `json:"are_known"`
	Uses    []ownedUse `json:"uses"`
}

type ownedUse struct {
	Answer ownership.Answer `json:"answer"`
	ownedDocument
	Files []string `json:"files"`
}

func (r Review) ownedNameOf(declaration review.Declaration) *ownedName {
	if r.Owners == nil || !r.Owners.IsAnyKnown() {
		return nil
	}
	name := r.Owners.NameOf(declaration)
	if name == nil {
		return nil
	}
	return &ownedName{listOf(name.Owners, same), name.IsKnown, listOf(name.Uses, func(each ownership.Use) ownedUse {
		return ownedUse{each.Answer, ownedOf(review.Owned{Owners: each.Owners, Packages: each.Packages}), each.Files}
	})}
}

type agentOwned struct {
	Owners   cutList[string] `json:"owners"`
	Packages cutList[string] `json:"packages"`
}

func agentOwnedOf(limit int, each review.Owned) agentOwned {
	return agentOwned{cutAt(maxAgentOwners, each.Owners, legible.Cut), cutAt(limit, each.Packages, whereOf)}
}

func (a Agent) owners() *ownersDocuments[cutList[agentOwned], cutList[string], cutList[notReadLine]] {
	return ownersBy(a.Review.Owners, legible.Quoted,
		func(all []review.Owned) cutList[agentOwned] {
			return cutAt(maxAgentEntries, all, func(each review.Owned) agentOwned { return agentOwnedOf(maxAgentSharing, each) })
		},
		func(all []string) cutList[string] { return cutAt(maxAgentEntries, all, same) },
		func(all []config.NotReadLine) cutList[notReadLine] { return cutAt(maxAgentEntries, all, notReadLineOf) })
}

// agentOwnedName is ownedName with a limit on each list, and with no file: the users have those.
type agentOwnedName struct {
	Owners  cutList[string]        `json:"owners"`
	IsKnown bool                   `json:"are_known"`
	Uses    cutList[agentOwnedUse] `json:"uses"`
}

type agentOwnedUse struct {
	Answer ownership.Answer `json:"answer"`
	agentOwned
}

func (a Agent) ownedNameOf(declaration review.Declaration) *agentOwnedName {
	if a.Review.ownedNameOf(declaration) == nil {
		return nil
	}
	name := a.Review.Owners.NameOf(declaration)
	return &agentOwnedName{cutAt(maxAgentOwners, name.Owners, legible.Cut), name.IsKnown, cutAt(maxAgentOwners, name.Uses, func(each ownership.Use) agentOwnedUse {
		return agentOwnedUse{each.Answer, agentOwnedOf(maxAgentUsers, review.Owned{Owners: each.Owners, Packages: each.Packages})}
	})}
}

// howToReadOwners is told to an agent only where a file declares an owner.
const howToReadOwners = "In owners is who a file of the project says that owns its files: the names are of whoever wrote it, and nobody was looked up nor asked. In to_tell are those that own code that uses " +
	"a name that changed, or a name of the package in focus, and no file of the change or of that package. An answer that is not-known is not the same as one that is same."

// crossed tells for a decision that files of others use a changed name.
func (r Review) crossed(of review.Crossed) string {
	owners := "nobody"
	if len(of.Owners) > 0 {
		owners = namesOfOwners(of.Owners)
	}
	others := listOf(of.Others, func(each review.Owned) string {
		return "of " + namesOfOwners(each.Owners) + " in " + r.first(listOf(each.Packages, func(is review.Neighbour) string { return directoryName(is.Directory) }))
	})
	return of.Name + " of " + directoryName(of.Directory) + ", of " + owners + ", is used by files " + strings.Join(others, "; ")
}

type crossedDocument struct {
	Name      string          `json:"name"`
	Directory string          `json:"directory"`
	Owners    []string        `json:"owners"`
	Others    []ownedDocument `json:"used_by"`
}

func crossedOf(of review.Crossed) crossedDocument {
	return crossedDocument{of.Name, of.Directory, listOf(of.Owners, same), listOf(of.Others, ownedOf)}
}

type agentCrossed struct {
	Name      string              `json:"name"`
	Directory string              `json:"directory"`
	Owners    cutList[string]     `json:"owners"`
	Others    cutList[agentOwned] `json:"used_by"`
}

func agentCrossedOf(of review.Crossed) agentCrossed {
	return agentCrossed{of.Name, of.Directory, cutAt(maxAgentOwners, of.Owners, legible.Cut), cutAt(maxAgentOwners, of.Others, func(each review.Owned) agentOwned {
		return agentOwnedOf(maxAgentUsers, each)
	})}
}
