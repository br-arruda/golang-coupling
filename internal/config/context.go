package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// Context is what a project declares for whoever changes it, in .coupling-context.toml. It is of no analysis: nothing that is
// judged rests on it.
type Context struct {
	// Rules are those of the file, in its order.
	Rules []Rule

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

// ContextFile is the name of the file that is looked for when none is named.
const ContextFile = ".coupling-context.toml"

// LoadContext reads the context that applies to the analyzed path: the named file or, when file is empty, the nearest one from that
// path upward. With no file to read, it has no rule.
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
	if context.Rules, err = rulesIn(file, open); err != nil {
		return nil, fmt.Errorf("the context file %s %w", legible.Name(file), err)
	}
	return context, nil
}

// Selects says whether a rule is one of the package in this directory, given as an absolute path.
func (c *Context) Selects(rule Rule, directory string) bool {
	return patterns(rule.Packages).selects(c.nameOf(directory))
}

// Unmatched are the patterns of the rules that select none of the packages in these directories, given as absolute paths, each with
// the id of its rule as the key. As for a configuration, one that starts outside the analyzed path is not among them.
func (c *Context) Unmatched(directories []string) []Pattern {
	names := c.namesOf(directories)
	var unmatched []Pattern
	for _, rule := range c.Rules {
		for _, pattern := range rule.Packages {
			if each := (Pattern{Key: rule.ID, Pattern: pattern}); c.selectsNone(each, names) {
				unmatched = append(unmatched, each)
			}
		}
	}
	return unmatched
}

// rulesIn reads the rules of a file. Its errors, and those of what it calls, go on from the name of the file.
func rulesIn(file string, open reader) ([]Rule, error) {
	content, err := contentOf(file, open)
	if err != nil {
		return nil, err
	}
	document, err := documentOf(content)
	if err != nil {
		return nil, err
	}
	if err := isOfThisCommand(document); err != nil {
		return nil, err
	}
	tables, areTables := tablesOf(document["rules"])
	if !areTables {
		return nil, errors.New("has a value that is not valid: rules takes the tables [[rules]]")
	}
	var rules []Rule
	for at, table := range tables {
		rule, err := ruleOf(table, at+1)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(rules, func(each Rule) bool { return each.ID == rule.ID }) {
			return nil, fmt.Errorf("has more than one rule with the id %s", legible.Name(rule.ID))
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

// ofTheOriginal are the sections that the context of cargo-coupling has and that this command does not follow. A person who writes
// one has to know it.
var ofTheOriginal = []string{"components", "decisions", "relationships", "scenarios"}

// isOfThisCommand is the error of a document that is of another version or that has more than the rules. The version comes first, as
// the keys of another one are not known.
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
		case key != "version" && key != "rules":
			unknown = append(unknown, legible.Name(key))
		}
	}
	if len(sections) > 0 {
		return fmt.Errorf("has %s, and this command reads only [[rules]]", inASentence(sections))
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

// tablesOf are those of a key, and false when it has something else. A key that is not there has none.
func tablesOf(value any) ([]map[string]any, bool) {
	if value == nil {
		return nil, true
	}
	all, isList := value.([]any)
	var tables []map[string]any
	for _, each := range all {
		table, isTable := each.(map[string]any)
		if !isTable {
			return nil, false
		}
		tables = append(tables, table)
	}
	return tables, isList
}

// ruleOf reads a rule, which is told by its number until it has an id.
func ruleOf(table map[string]any, number int) (Rule, error) {
	where := " in the rule number " + strconv.Itoa(number)
	id, isText := textIn(table, "id")
	if isText && id != "" {
		where = " in the rule " + legible.Name(id)
	}
	if _, isThere := table["modules"]; isThere {
		return Rule{}, fmt.Errorf("has the key modules%s: its packages go in packages", where)
	}
	var unknown []string
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if !slices.Contains([]string{"id", "packages", "description", "verification"}, key) {
			unknown = append(unknown, legible.Name(key))
		}
	}
	if err := unknownIn(unknown, where); err != nil {
		return Rule{}, err
	}
	description, isAlsoText := textIn(table, "description")
	packages, areTexts := textsIn(table, "packages")
	verification, areAlsoTexts := textsIn(table, "verification")
	for _, each := range []struct {
		isRight bool
		takes   string
	}{{isText, "id takes a text"}, {isAlsoText, "description takes a text"}, {areTexts, "packages takes a list of texts"}, {areAlsoTexts, "verification takes a list of texts"}} {
		if !each.isRight {
			return Rule{}, fmt.Errorf("has a value that is not valid%s: %s", where, each.takes)
		}
	}
	rule := Rule{ID: id, Packages: packages, Description: description, Verification: verification}
	if err := rule.lacks(); err != nil {
		return Rule{}, fmt.Errorf("%w%s", err, where)
	}
	for _, pattern := range packages {
		if !doublestar.ValidatePattern(pattern) {
			return Rule{}, fmt.Errorf("has a pattern that is not valid%s: %s", where, legible.Name(pattern))
		}
	}
	return rule, nil
}

// lacks is the error of what a rule needs and does not have, or has with nothing in it.
func (r Rule) lacks() error {
	switch {
	case isBlank(r.ID):
		return errors.New("has an id that is missing or empty")
	case isBlank(r.Description):
		return errors.New("has a description that is missing or empty")
	case len(r.Packages) == 0:
		return errors.New("has no packages")
	case slices.ContainsFunc(r.Packages, isBlank):
		return errors.New("has an empty text among the packages")
	case slices.ContainsFunc(r.Verification, isBlank):
		return errors.New("has an empty text among the checks of verification")
	default:
		return nil
	}
}

func isBlank(text string) bool { return strings.TrimSpace(text) == "" }

// textIn is the text of a key, empty when the key is not there, and false when it has something else.
func textIn(table map[string]any, key string) (string, bool) {
	value, isThere := table[key]
	text, isText := value.(string)
	return text, isText || !isThere
}

// textsIn are the texts of a key, as textIn.
func textsIn(table map[string]any, key string) ([]string, bool) {
	value, isThere := table[key]
	all, isList := value.([]any)
	var texts []string
	for _, each := range all {
		text, isText := each.(string)
		if !isText {
			return nil, false
		}
		texts = append(texts, text)
	}
	return texts, isList || !isThere
}
