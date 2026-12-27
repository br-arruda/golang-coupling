package manifest

import "slices"

// NameAll gives all the names of a note that is not of the facts and that writes only the first of them.
func (m *Manifest) NameAll(note string, names []string) {
	if len(names) > maxNames {
		m.Names[note] = slices.Sorted(slices.Values(names))
	}
}

// namesOf are all the names, sorted, of the notes that write only the first of them, by the name of the note.
func namesOf(facts Facts) map[string][]string {
	all := map[string][]string{
		"files-not-checked-out":         directoriesOf(facts.NotCheckedOut),
		"repositories-of-another-owner": namesOfRefused(refusedFor(facts, true)),
		"sparse-checkout-not-asked":     namesOfRefused(sparseNotAsked(facts)),
		"repositories-refused":          namesOfRefused(refusedFor(facts, false)),
		"submodules-not-checked-out":    facts.Submodules,
		"submodules-unused":             facts.SubmodulesUnused,
		"files-in-submodules":           facts.InSubmodules,
		"packages-not-read":             facts.PackagesNotRead,
		"packages-behind-a-go-mod":      facts.BehindGoMod,
		"directories-not-searched":      facts.NotSearched,
		"modules-not-found":             facts.ModulesNotFound,
		"packages-published":            facts.Published,
		"modules-unused":                facts.ModulesUnused,
		"files-not-built":               facts.NotBuilt,
		"files-behind-tags":             facts.BehindTags,
		"files-excluded":                facts.Excluded,
		"packages-excluded-not-found":   facts.ExcludedNotFound,
		"files-unreadable":              facts.Unreadable,
		"directories-unreadable":        facts.Closed,
		"directories-of-many-packages":  facts.Mixed,
		"module-files-not-parsed":       facts.NotParsed,
		"module-files-not-used":         facts.NotParsedUnused,
		"modules-for-a-newer-go":        facts.ForNewerGo,
		"files-in-no-module":            facts.OutsideModules,
		"test-support":                  facts.TestSupport,
		"test-support-not-known":        facts.MayBeTestSupport,
		"test-support-sharing-a-path":   facts.SharingPath,
		"imports-of-a-shared-path":      facts.Undecided,
		"modules-outside":               facts.Outside,
		"type-errors":                   facts.TypeErrors,
		"names-of-tests":                facts.NeedTests,
		"programs-in-one-directory":     facts.ManyPrograms,
		"types-not-checked":             facts.Unchecked,
		"import-cycles":                 facts.ImportCycles,
		"package-names-untied":          facts.Untied,
		"names-alone-untied":            facts.UntiedAlone,
		"names-not-found":               facts.Missing,
		"patterns-unmatched":            facts.Unmatched,
		"rules-unmatched":               facts.RulesUnmatched,
		"rules-removed":                 facts.RulesRemoved,
		"volatility-unknown":            facts.UnknownVolatility,
		"commits-from-elsewhere":        namesOfArrivals(facts.Arrivals),
		"files-from-elsewhere":          namesOfArrivals(facts.ArrivalsNotCounted),
	}
	for note, names := range all {
		if len(names) <= maxNames {
			delete(all, note)
			continue
		}
		all[note] = slices.Sorted(slices.Values(names))
	}
	return all
}
