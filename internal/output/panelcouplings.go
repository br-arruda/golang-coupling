package output

import (
	"cmp"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// panelCoupling is what ties a package of the list to another, or to a module outside the project, each told by its place.
// No two of them tie the same pair. What the history shows is no coupling of the code: it has only the pair and its issue.
type panelCoupling struct {
	Source int  `json:"source"`
	Target *int `json:"target,omitempty"`
	Module *int `json:"module,omitempty"`
	// Strength, Distance and Volatility are names of the levels. The volatility is absent when it is not known, and a module
	// has only a strength, as nothing else is known of what is outside the project.
	Strength       string `json:"strength,omitempty"`
	Distance       string `json:"distance,omitempty"`
	Volatility     string `json:"volatility,omitempty"`
	Classification string `json:"classification,omitempty"`
	Score          string `json:"score,omitempty"`
	References     int    `json:"references,omitempty"`
	// History says that no code ties the two, and that the same commits changed them.
	History bool `json:"history,omitempty"`
	Issue   *int `json:"issue,omitempty"`
}

type panelModule struct {
	Path string `json:"path"`
	// Name is what the terminal prints for the module, where it is another text.
	Name     string `json:"name,omitempty"`
	Versions string `json:"versions"`
}

// panelLevels are the names that a coupling may have, with what each says, in the order in which a person reads them: the
// classifications from the worst.
type panelLevels struct {
	Classifications []panelLevel `json:"classification"`
	Strengths       []panelLevel `json:"strength"`
	Distances       []panelLevel `json:"distance"`
	// Volatilities has at the end the words for one that is not known, which is no level.
	Volatilities []panelLevel `json:"volatility"`
	// Issues are the kinds that a pair of packages may have.
	Issues []panelLevel `json:"issue"`
}

type panelLevel struct {
	Name    string `json:"name"`
	Meaning string `json:"meaning"`
}

func levelsOfPanel() panelLevels {
	named := func(levels []string, meanings map[string]string) []panelLevel {
		return listOf(levels, func(name string) panelLevel { return panelLevel{name, meanings[name]} })
	}
	strongestFirst := slices.Clone(strengths.levels)
	slices.Reverse(strongestFirst)
	return panelLevels{
		Classifications: listOf(worstFirst, func(each classification) panelLevel { return panelLevel{nameWithoutSign(each), meanings[each.name]} }),
		Strengths:       named(strongestFirst, reliance),
		Distances:       named(distances.levels, places),
		Volatilities:    append(named([]string{"High", "Medium", "Low"}, effects), panelLevel{"Not known", "Nobody knows how much it changes, so it weighs as High"}),
		Issues: []panelLevel{
			{string(balance.CascadingChangeRisk), "Strong and far, and what it relies on is volatile, so that its changes reach who relies on it"},
			{string(balance.GlobalComplexity), "Strong and far, and what it relies on is not known to be volatile"},
			{string(balance.HiddenCoupling), "No code ties the two, and the same commits changed them: what the history shows, which may be a chance"},
		},
	}
}

// worstFirst are the classifications by the score that they leave, and then by how little is known.
var worstFirst = func() []classification {
	reversed := slices.Clone(classifications)
	slices.Reverse(reversed)
	slices.SortStableFunc(reversed, func(a, b classification) int { return cmp.Compare(rankOf(a), rankOf(b)) })
	return reversed
}()

func rankOf(each classification) int {
	switch {
	case each.painful:
		return 0
	case each.is == coupling.NotClassified:
		return 1
	default:
		return 2
	}
}

// meanings are in words, for who does not know the marks of the other texts.
var meanings = map[string]string{
	"❌ Pain Zone":         "Strong and far, and what it relies on is volatile",
	"❔ Not Classified":    "Strong and far, and nobody knows how volatile what it relies on is",
	"🔍 Global Complexity": "Strong and far, and what it relies on changes at times",
	"🤔 Acceptable":        "Strong and far, and what it relies on is stable",
	"✅ High Cohesion":     "Strong and near",
	"✅ Loose Coupling":    "Weak, wherever the two are",
}

// nameWithoutSign leaves out the sign before the name, which a page has in its own way.
func nameWithoutSign(each classification) string {
	_, name, _ := strings.Cut(each.name, " ")
	return name
}

// tiesOf gives the couplings between the packages of the list, then what only the history ties, and then the modules outside the
// project, with these. The first have the lowest score, as it is written, and of those with the same one an issue: a Low one leaves
// the best score.
func (p Panel) tiesOf(packages []panelPackage) ([]panelCoupling, []panelModule) {
	places := map[string]int{}
	for place, pkg := range packages {
		places[pkg.is.ImportPath] = place
	}
	issues, hidden := map[tie]int{}, []panelCoupling(nil)
	for place, issue := range p.Report.Issues {
		switch issue.Kind {
		case balance.GlobalComplexity, balance.CascadingChangeRisk:
			issues[tie{issue.Source, issue.Target}] = place
		case balance.HiddenCoupling:
			target := places[issue.Target]
			hidden = append(hidden, panelCoupling{Source: places[issue.Source], Target: &target, History: true, Issue: &place})
		}
	}
	orderOf := func(c coupling.Coupling) int {
		if _, has := issues[tie{c.Source.ImportPath, c.Target.ImportPath}]; has {
			return 0
		}
		return 1
	}
	inside, _ := p.couplings()
	slices.SortStableFunc(inside, func(a, b coupling.Coupling) int {
		return cmp.Or(cmp.Compare(scoreText(a.Score()), scoreText(b.Score())), cmp.Compare(orderOf(a), orderOf(b)),
			cmp.Compare(b.Strength.Value(), a.Strength.Value()), cmp.Compare(len(b.References), len(a.References)))
	})
	all := listOf(inside, func(c coupling.Coupling) panelCoupling {
		target := places[c.Target.ImportPath]
		told := panelCoupling{
			Source: places[c.Source.ImportPath], Target: &target,
			Strength: strengths.levelOf(c), Distance: distances.levelOf(c), Classification: nameWithoutSign(classificationOf(c)),
			Score: scoreText(c.Score()), References: len(c.References),
		}
		if c.Volatility.Known() {
			told.Volatility = string(c.Volatility)
		}
		if place, has := issues[tie{c.Source.ImportPath, c.Target.ImportPath}]; has {
			told.Issue = &place
		}
		return told
	})
	all = append(all, hidden...)
	return append(all, p.usesOfModules(places)...), listOf(p.Outside.Modules, func(module balance.OutsideModule) panelModule {
		return panelModule{textOf(module.Path), nameIfOther(module.Path), versionsOf(module)}
	})
}

// usesOfModules come from the module that the most packages use, as --deps lists them.
func (p Panel) usesOfModules(places map[string]int) []panelCoupling {
	var all []panelCoupling
	for place, module := range p.Outside.Modules {
		for _, each := range module.Uses {
			all = append(all, panelCoupling{
				Source: places[each.User.ImportPath], Module: &place, Strength: string(each.Strength), References: each.References,
			})
		}
	}
	return all
}
