package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/pflag"
)

// choice is a flag that chooses what the command prints, or shows, in place of the report.
type choice struct {
	flag string
	// with are the choices before this one that it goes with. It goes with no other.
	with []string
	// refuses are the flags that choose nothing and that it does not go with.
	refuses []refusal
	// own are the flags that go only with it.
	own []string
}

// refusal is a flag that another one does not go with, and why.
type refusal struct{ flag, why string }

// choices are all of them. A new flag that chooses what is printed is one row, at the end: the command refuses it with every
// choice before it that the row does not name, and says so in the help of the flag.
var choices = []choice{
	{flag: "summary"},
	{flag: "json"},
	{flag: "baseline", with: []string{"json"}, refuses: []refusal{
		{"no-git", "git has the revision"},
		{"min-grade", "its gate looks only at what is new or rose in severity"},
		{"max-critical", "its gate looks only at what is new or rose in severity"},
	}},
	{flag: "check", with: []string{"baseline"}, own: []string{"min-grade", "max-critical", "fail-on"}, refuses: []refusal{
		{"no-git", "a gate does not pass on what it was asked not to look at"},
		{"all", "it prints the gate alone"},
	}},
	{flag: "impact", with: []string{"json"}, own: []string{"max-depth"}, refuses: []refusal{
		{"max-deps", "it prints the impact alone"},
		{"max-dependents", "it prints the impact alone"},
	}},
	{flag: "trace", refuses: []refusal{
		{"all", "it lists every place"},
		{"max-deps", "it lists no issue"},
		{"max-dependents", "it lists no issue"},
		{"git-months", "it does not read the history"},
		{"no-git", "it does not read the history"},
	}},
	{flag: "ai", refuses: []refusal{{"all", "it gives the ten worst issues at most"}}},
	{flag: "hotspots", with: []string{"json"}, own: []string{"verbose"}},
	{flag: "deps", with: []string{"json"}, refuses: []refusal{
		{"max-deps", "it lists no issue"},
		{"max-dependents", "it lists no issue"},
		{"git-months", "it does not read the history"},
		{"no-git", "it does not read the history"},
	}},
	{flag: "history", with: []string{"json"}, refuses: []refusal{
		{"no-git", "git has the commits"},
		{"all", "it counts every issue, and lists none"},
	}},
	{flag: "changed-since", with: []string{"json"}, refuses: []refusal{
		{"no-git", "git has the revision"},
	}},
	{flag: "agent", with: []string{"changed-since"}, own: []string{"focus"}, refuses: []refusal{{"all", "each of its lists has a limit"}}},
	{flag: "web", own: []string{"port", "no-open"}, refuses: []refusal{
		{"output", "it shows the analysis in the browser"},
		{"all", "the panel lists every issue"},
		{"blind-spots", "the panel has everything"},
	}},
}

// ownRefuses are the flags that one which goes only with a choice does not go with, though the choice does.
var ownRefuses = map[string][]refusal{
	"verbose": {{"json", "the document has no explanation to add"}},
	"focus": {
		{"changed-since", "the document is of a change or of a package"},
		{"max-deps", "it lists no issue"},
		{"max-dependents", "it lists no issue"},
		{"git-months", "it does not read the history"},
		{"no-git", "it does not read the history"},
	},
}

// refusalsOf are the flags that the one at this place of the choices does not go with: the choices before it and its own.
func refusalsOf(place int) []refusal {
	var all []refusal
	for _, before := range choices[:place] {
		if !slices.Contains(choices[place].with, before.flag) {
			all = append(all, refusal{before.flag, "the command prints one of the two"})
		}
	}
	return append(all, choices[place].refuses...)
}

// refuse is the error of the first flags that do not go together, nil when all do.
func refuse(flags *pflag.FlagSet) error {
	for place, each := range choices {
		if !isAsked(flags, each.flag) {
			continue
		}
		if err := refuseAny(flags, each.flag, refusalsOf(place)); err != nil {
			return err
		}
	}
	for _, each := range choices {
		for _, own := range each.own {
			if !isAsked(flags, own) {
				continue
			}
			if !isAsked(flags, each.flag) {
				return fmt.Errorf("--%s goes only with --%s", own, each.flag)
			}
			if err := refuseAny(flags, own, ownRefuses[own]); err != nil {
				return err
			}
		}
	}
	return nil
}

// refuseAny is the error of the first of these flags that was given with the one that refuses them.
func refuseAny(flags *pflag.FlagSet, name string, refused []refusal) error {
	for _, other := range refused {
		if isAsked(flags, other.flag) {
			return fmt.Errorf("--%s does not go with --%s: %s", name, other.flag, other.why)
		}
	}
	return nil
}

// isAsked says whether the person gave the flag, and not only to turn it off.
func isAsked(flags *pflag.FlagSet, name string) bool {
	flag := flags.Lookup(name)
	return flag.Changed && (flag.Value.Type() != "bool" || flag.Value.String() == "true")
}

// tellRefusals adds to the help of each flag what it does not go with.
func tellRefusals(flags *pflag.FlagSet) {
	for place, each := range choices {
		tellRefused(flags.Lookup(each.flag), refusalsOf(place))
		for _, own := range each.own {
			tellRefused(flags.Lookup(own), ownRefuses[own])
		}
	}
}

func tellRefused(flag *pflag.Flag, refused []refusal) {
	var names []string
	for _, other := range refused {
		names = append(names, "--"+other.flag)
	}
	if last := len(names) - 1; last >= 0 {
		told := names[last]
		if last > 0 {
			told = strings.Join(names[:last], ", ") + " nor " + told
		}
		flag.Usage += ";\n" + wrapped("it does not go with "+told)
	}
}

// helpWidth is how long a line of the description of a flag may be.
const helpWidth = 88

// wrapped breaks a sentence of the help into lines, between two words.
func wrapped(sentence string) string {
	var lines []string
	line := ""
	for word := range strings.FieldsSeq(sentence) {
		if line != "" && len(line)+1+len(word) > helpWidth {
			lines = append(lines, line)
			line = ""
		}
		line = strings.TrimPrefix(line+" "+word, " ")
	}
	return strings.Join(append(lines, line), "\n")
}
