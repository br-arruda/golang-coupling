package config

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/br-arruda/golang-coupling/internal/legible"
)

// entry is one of the tables of a key, as [[rules]]. What reads it keeps the first error, and goes on.
type entry struct {
	values map[string]any
	// name is the key of the text that no other table has, as "id".
	name string
	// where is the table in a sentence. It is told by its number until it has an id.
	where string
	// read are the keys that were asked for: any other one is not known.
	read []string
	err  error
}

// tables are those of a key of the document, each of which is of this kind and has under this name a text that no other of them has.
type tables struct{ key, kind, name string }

func entriesOf[Entry any](document map[string]any, in tables, of func(*entry) Entry) ([]Entry, error) {
	all, areTables := tablesOf(document[in.key])
	if !areTables {
		return nil, fmt.Errorf("has a value that is not valid: %[1]s takes the tables [[%[1]s]]", in.key)
	}
	var entries []Entry
	ids := map[string]bool{}
	for at, values := range all {
		from := &entry{values: values, name: in.name, where: " in the " + in.kind + " number " + strconv.Itoa(at+1)}
		id, isText := values[in.name].(string)
		if isText && id != "" {
			from.where = " in the " + in.kind + " " + legible.Name(id)
		}
		read := of(from)
		if err := from.wrong(); err != nil {
			return nil, err
		}
		if ids[id] {
			return nil, fmt.Errorf("has more than one %s with the %s %s", in.kind, in.name, legible.Name(id))
		}
		ids[id], entries = true, append(entries, read)
	}
	return entries, nil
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

// wrong is the error of the table, once it was read. A key that is not known comes first, as it may be another one with a mistake.
func (e *entry) wrong() error {
	if _, isThere := e.values["modules"]; isThere {
		return fmt.Errorf("has the key modules%s: its packages go in packages", e.where)
	}
	var unknown []string
	for _, key := range slices.Sorted(maps.Keys(e.values)) {
		if !slices.Contains(e.read, key) {
			unknown = append(unknown, legible.Name(key))
		}
	}
	return cmp.Or(unknownIn(unknown, e.where), e.err)
}

func (e *entry) fail(says string, with ...any) {
	if e.err == nil {
		e.err = fmt.Errorf(says, with...)
	}
}

// text is the one of a key, empty when the key is not there.
func (e *entry) text(key string) string {
	e.read = append(e.read, key)
	value, isThere := e.values[key]
	text, isText := value.(string)
	if isThere && !isText {
		e.fail("has a value that is not valid%s: %s takes a text", e.where, key)
	}
	return text
}

// texts are those of a key, none when the key is not there.
func (e *entry) texts(key string) []string {
	e.read = append(e.read, key)
	value, isThere := e.values[key]
	all, areTexts := value.([]any)
	var texts []string
	for _, each := range all {
		text, isText := each.(string)
		areTexts, texts = areTexts && isText, append(texts, text)
	}
	if isThere && !areTexts {
		e.fail("has a value that is not valid%s: %s takes a list of texts", e.where, key)
	}
	return texts
}

// id is the text that names the table, which it needs.
func (e *entry) id() string {
	id, article := e.text(e.name), "a"
	if e.name == "id" {
		article = "an"
	}
	if isBlank(id) {
		e.fail("has %s %s that is missing or empty%s", article, e.name, e.where)
	}
	return id
}

// neededText is a text that the table needs.
func (e *entry) neededText(key string) string {
	text := e.text(key)
	if isBlank(text) {
		e.fail("has a %s that is missing or empty%s", key, e.where)
	}
	return text
}

// packages are the patterns of the packages that the table is about, of which it needs one.
func (e *entry) packages() []string {
	packages := e.fullTexts("packages", "packages")
	if len(packages) == 0 {
		e.fail("has no packages%s", e.where)
	}
	for _, pattern := range packages {
		if !doublestar.ValidatePattern(pattern) {
			e.fail("has a pattern that is not valid%s: %s", e.where, legible.Name(pattern))
		}
	}
	return packages
}

// fullTexts are the texts of a key, none of which may be empty. They are called so in the error.
func (e *entry) fullTexts(key, called string) []string {
	texts := e.texts(key)
	if slices.ContainsFunc(texts, isBlank) {
		e.fail("has an empty text among the %s%s", called, e.where)
	}
	return texts
}

func isBlank(text string) bool { return strings.TrimSpace(text) == "" }
