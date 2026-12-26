package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Context is what a project declares for whoever changes it, in .coupling-context.toml. It is of no analysis: nothing that is
// judged rests on it.
type Context struct {
	// Rules, Decisions and Components are those of the file, in its order.
	Rules      []Rule
	Decisions  []Decision
	Components []Component

	place
}

// Rule is one that some packages share, and that the code may not show.
type Rule struct {
	// ID is of no other rule of the file.
	ID string
	// Packages are the patterns of the directories of those that share it.
	Packages    []string
	Description string
	// Verification is what the project says that verifies the rule, and may be empty.
	Verification []string
}

// Decision is one that the project took about some packages, and that a person wants to see again when what it rests on changes.
type Decision struct {
	// ID is of no other decision of the file.
	ID string
	// Packages are as those of a rule.
	Packages []string
	Reason   string
	// ReviewOn is what brings it back, never empty, each once.
	ReviewOn []Trigger
	// Evidence is what the person points to, and Rejected are the options that they did not take. Both may be empty.
	Evidence, Rejected []string
}

// Component is some packages with their owners, which go over those that CodeOwners has.
type Component struct {
	// Name is of no other component of the file.
	Name string
	// Packages are as those of a rule.
	Packages []string
	// Owners are never empty.
	Owners []string
}

// Trigger is what brings a decision back to who reviews a change, as the file writes it.
type Trigger string

// The triggers.
const (
	// Changed is for a package of the decision with a declaration that is not as it was.
	Changed Trigger = "changed"
	// NewIssue and WorsenedIssue are for an issue about one of its packages that the comparison with the revision tells so.
	NewIssue      Trigger = "new-issue"
	WorsenedIssue Trigger = "worsened-issue"
	// CrossTeam is for a changed name that a file of other owners uses, when the name or the use is of one of its packages.
	CrossTeam Trigger = "cross-team"
)

// Triggers are all of them.
var Triggers = []Trigger{Changed, NewIssue, WorsenedIssue, CrossTeam}

// ContextFile is the name of the file that is looked for when none is named. It is not one of Names: no analysis reads the file, so a
// change of it alone must not cost a second analysis.
const ContextFile = ".coupling-context.toml"

// LoadContext reads the context that applies to the analyzed path: the named file or, when file is empty, the nearest one from that
// path upward. With no file to read, it has nothing.
func LoadContext(analyzed, file string) (*Context, error) {
	directory, err := directoryOf(analyzed)
	if err != nil {
		return nil, err
	}
	open := readerOf(file)
	if file, err = locate(directory, file, ContextFile); err != nil {
		return nil, err
	}
	context := &Context{place: place{directory, file}}
	if file == "" {
		return context, nil
	}
	if err = context.read(open); err != nil {
		return nil, fmt.Errorf("the context file %s %w", legible.Name(file), err)
	}
	return context, nil
}

// Selects says whether these patterns, of a rule or of a decision, select the package in this directory, given as an absolute path.
func (c *Context) Selects(packages []string, directory string) bool {
	return patterns(packages).selects(c.nameOf(directory))
}

// OwnersOf are the owners of the package in this directory, given as an absolute path, by the first component that selects it. It is false
// when none does.
func (c *Context) OwnersOf(directory string) ([]string, bool) {
	for _, each := range c.Components {
		if c.Selects(each.Packages, directory) {
			return each.Owners, true
		}
	}
	return nil, false
}

// Unmatched are the patterns that select none of the packages in these directories, given as absolute paths, each with the id of its
// rule or of its decision, or the name of its component, as the key. As for a configuration, one that starts outside the analyzed path is not among them.
func (c *Context) Unmatched(directories []string) []Pattern {
	names := c.namesOf(directories)
	var unmatched []Pattern
	add := func(id string, packages []string) {
		for _, pattern := range packages {
			if each := (Pattern{Key: id, Pattern: pattern}); c.selectsNone(each, names) {
				unmatched = append(unmatched, each)
			}
		}
	}
	for _, rule := range c.Rules {
		add(rule.ID, rule.Packages)
	}
	for _, decision := range c.Decisions {
		add(decision.ID, decision.Packages)
	}
	for _, component := range c.Components {
		add(component.Name, component.Packages)
	}
	return unmatched
}

// read reads the file. Its errors, and those of what it calls, go on from the name of the file.
func (c *Context) read(open reader) error {
	content, err := contentOf(c.file, open)
	if err != nil {
		return err
	}
	document, err := documentOf(content)
	if err != nil {
		return err
	}
	if err := isOfThisCommand(document); err != nil {
		return err
	}
	if c.Rules, err = entriesOf(document, tables{key: "rules", kind: "rule", name: "id"}, ruleOf); err != nil {
		return err
	}
	if c.Decisions, err = entriesOf(document, tables{key: "decisions", kind: "decision", name: "id"}, decisionOf); err != nil {
		return err
	}
	c.Components, err = entriesOf(document, tables{key: "components", kind: "component", name: "name"}, componentOf)
	return err
}

// ofTheOriginal are the sections that the context of cargo-coupling has and that this command does not follow. A person who writes
// one has to know it.
var ofTheOriginal = []string{"relationships", "scenarios"}

// isOfThisCommand is the error of a document that is of another version or that has more than what this command reads. The version
// comes first, as the keys of another one are not known.
func isOfThisCommand(document map[string]any) error {
	version, isThere := document["version"]
	if !isThere {
		return errors.New("has no version: write version = 1, the one that this command reads")
	}
	number, isNumber := version.(int64)
	switch {
	case !isNumber:
		return errors.New("has a version that is no whole number, and this command reads only version = 1")
	case number != 1:
		return fmt.Errorf("has version = %d, and this command reads only version = 1", number)
	}
	var unknown, sections []string
	for _, key := range slices.Sorted(maps.Keys(document)) {
		switch {
		case slices.Contains(ofTheOriginal, key):
			sections = append(sections, "[["+key+"]]")
		case !slices.Contains([]string{"version", "rules", "decisions", "components"}, key):
			unknown = append(unknown, legible.Name(key))
		}
	}
	if len(sections) > 0 {
		return fmt.Errorf("has %s, and this command reads only [[rules]], [[decisions]] and [[components]]", inASentence(sections))
	}
	return unknownIn(unknown, "")
}

func inASentence(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// unknownIn is the error of the keys that are not known, nil when there is none.
func unknownIn(keys []string, where string) error {
	switch len(keys) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("has the unknown key %s%s", keys[0], where)
	default:
		return fmt.Errorf("has the unknown keys %s%s", strings.Join(keys, ", "), where)
	}
}

func ruleOf(from *entry) Rule {
	return Rule{
		ID: from.id(), Packages: from.packages(), Description: from.neededText("description"), Verification: from.fullTexts("verification", "checks of verification"),
	}
}

func decisionOf(from *entry) Decision {
	decision := Decision{
		ID: from.id(), Packages: from.packages(), Reason: from.neededText("reason"),
		Evidence: from.fullTexts("evidence", "evidence"), Rejected: from.fullTexts("rejected_options", "options of rejected_options"),
	}
	triggers := from.fullTexts("review_on", "triggers of review_on")
	for _, each := range triggers {
		trigger := Trigger(each)
		if !slices.Contains(Triggers, trigger) {
			from.fail("has the trigger %s, which is not known,%s: %s", legible.Name(each), from.where, takesTriggers)
		}
		if !slices.Contains(decision.ReviewOn, trigger) {
			decision.ReviewOn = append(decision.ReviewOn, trigger)
		}
	}
	if len(triggers) == 0 {
		from.fail("has no trigger%s, so nothing would bring it back: %s", from.where, takesTriggers)
	}
	return decision
}

const takesTriggers = "review_on takes changed, new-issue, worsened-issue and cross-team"

// ofComponents are the keys that a component of cargo-coupling has and that this command does not follow.
var ofComponents = []string{"build_unit", "business_value", "effort_days", "frozen_reason", "planned_changes", "release_unit", "test_unit"}

func componentOf(from *entry) Component {
	component := Component{Name: from.id(), Packages: from.packages(), Owners: from.fullTexts("owners", "owners")}
	var others []string
	for _, key := range ofComponents {
		if _, isThere := from.values[key]; isThere {
			others, from.read = append(others, key), append(from.read, key)
		}
	}
	if len(others) > 0 {
		word := "key"
		if len(others) > 1 {
			word = "keys"
		}
		from.fail("has the %s %s%s, and this command reads only name, packages and owners", word, inASentence(others), from.where)
	}
	if len(component.Owners) == 0 {
		from.fail("has no owner%s, and nothing else of a component is read", from.where)
	}
	return component
}
