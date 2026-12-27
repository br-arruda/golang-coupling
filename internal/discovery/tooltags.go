package discovery

import "slices"

// The tags that Go sets by itself for the platform of the analysis, with no -tags and nothing in its environment. They are
// written here, for the Go of go.mod: what go/build gives when the program runs, build.Default.ToolTags, follows GOEXPERIMENT,
// GOARCH and GOAMD64 of the machine, and what Go knows of its experiments is internal to it. A test compares them with the go
// command.
var (
	// alwaysSet are those that a build for the platform has whatever GOEXPERIMENT and GOAMD64 say.
	alwaysSet = []string{"amd64.v1", "goexperiment.regabiargs", "goexperiment.regabiwrappers"}
	// onByDefault are those of the experiments that Go turns on, and that GOEXPERIMENT turns off with a "no" before the name.
	onByDefault = []string{
		"goexperiment.dwarf5", "goexperiment.greenteagc", "goexperiment.jsonv2", "goexperiment.randomizedheapbase64",
		"goexperiment.sizespecializedmalloc",
	}
)

// turnedOff starts the tag of an experiment that is on by default where a file needs it off, as its constraint writes it.
const turnedOff = "!"

// toolTags are those that Go sets by itself for the platform, without the experiments that these tags turn off.
func toolTags(tags []string) []string {
	return slices.DeleteFunc(slices.Concat(alwaysSet, onByDefault), func(tag string) bool {
		return slices.Contains(tags, turnedOff+tag)
	})
}

// choiceOf is what a build may choose of a tag that Go reads: to set it, or to turn it off where Go sets it by itself. It is
// false for one that every build for the platform has.
func choiceOf(tag string) (choice string, isOne bool) {
	switch {
	case slices.Contains(alwaysSet, tag):
		return "", false
	case slices.Contains(onByDefault, tag):
		return turnedOff + tag, true
	case tag == "boringcrypto":
		return "goexperiment.boringcrypto", true // the only name by which Go takes it: the other is an old one, for a file
	}
	return tag, true
}
