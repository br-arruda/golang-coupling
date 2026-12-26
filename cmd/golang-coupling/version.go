package main

import (
	"cmp"
	"regexp"
	"runtime/debug"
	"strings"
)

// Set at build time with -ldflags "-X main.version=...".
var version string

// development is the version of a build that is no release.
const development = "devel"

// madeByGo are the versions that Go makes up for a build that is of no tag: one with the date and the commit, and one that
// says that the tree had changes. They follow the tag that comes before the commit, which may be of the original in Rust.
var madeByGo = regexp.MustCompile(`[-.]([0-9]{4})([0-9]{2})([0-9]{2})[0-9]{6}-([0-9a-f]{12})(\+|$)|\+dirty$`)

// versionOf answers the version set at link time; without one, the version Go recorded for the module when it is a tag, as
// for a "go install ...@vX.Y.Z"; and for any other build, the commit that it was made from. It is the same for every build
// of a version, so it is what a document has.
func versionOf(linked string, info *debug.BuildInfo) string {
	if known := releaseOf(linked, info); known != "" {
		return known
	}
	made := commitOf(info)
	made.date = ""
	return development + made.String()
}

// identityOf is the version for a person, who may ask which commit it is: with the commit and its date where the build has
// them. One from "go install ...@vX.Y.Z" has neither.
func identityOf(linked string, info *debug.BuildInfo) string {
	return cmp.Or(releaseOf(linked, info), development) + commitOf(info).String()
}

// releaseOf is the version of a build that is of a tag, and empty for any other.
func releaseOf(linked string, info *debug.BuildInfo) string {
	switch {
	case linked != "":
		return linked
	case info == nil || info.Main.Version == "(devel)" || madeByGo.MatchString(info.Main.Version):
		return ""
	default:
		return info.Main.Version
	}
}

// commit is the one that a build was made from. What is not known of it is empty.
type commit struct {
	name, date string
	// modified says that the tree had changes.
	modified bool
}

func commitOf(info *debug.BuildInfo) commit {
	if info == nil {
		return commit{}
	}
	if name := setting(info, "vcs.revision"); name != "" {
		day, _, _ := strings.Cut(setting(info, "vcs.time"), "T")
		return commit{name: name[:min(12, len(name))], date: day, modified: setting(info, "vcs.modified") == "true"}
	}
	// A "go install ...@branch" has the commit only here.
	if made := madeByGo.FindStringSubmatch(info.Main.Version); made != nil && made[4] != "" {
		return commit{name: made[4], date: strings.Join(made[1:4], "-")}
	}
	return commit{}
}

// String is what follows a version, or nothing when the commit is not known.
func (c commit) String() string {
	if c.name == "" {
		return ""
	}
	text := " (commit " + c.name
	if c.date != "" {
		text += " of " + c.date
	}
	if c.modified {
		text += ", modified"
	}
	return text + ")"
}

func setting(info *debug.BuildInfo, key string) string {
	for _, each := range info.Settings {
		if each.Key == key {
			return each.Value
		}
	}
	return ""
}
