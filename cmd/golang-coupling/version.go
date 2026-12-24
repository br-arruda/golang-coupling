package main

import (
	"fmt"
	"regexp"
	"runtime/debug"
)

// Set at build time with -ldflags "-X main.version=...".
var version string

// development is the version of a build that is no release.
const development = "devel"

// madeByGo are the versions that Go makes up for a build that is of no tag: one with the date and the commit, and one that
// says that the tree had changes. They follow the tag that comes before the commit, which may be of the original in Rust.
var madeByGo = regexp.MustCompile(`[-.][0-9]{14}-([0-9a-f]{12})(\+|$)|\+dirty$`)

// versionOf answers the version set at link time; without one, the version Go recorded for the module when it is a tag, as
// for a "go install ...@vX.Y.Z"; and for any other build, the commit that it was made from.
func versionOf(linked string, info *debug.BuildInfo) string {
	if linked != "" {
		return linked
	}
	if info == nil {
		return development
	}
	recorded := info.Main.Version
	if recorded != "" && recorded != "(devel)" && !madeByGo.MatchString(recorded) {
		return recorded
	}
	return development + commitOf(info)
}

// commitOf is the commit of a build, with whether the tree had changes, or nothing when Go recorded none.
func commitOf(info *debug.BuildInfo) string {
	commit, changes := setting(info, "vcs.revision"), ""
	if made := madeByGo.FindStringSubmatch(info.Main.Version); commit == "" && made != nil {
		commit = made[1] // a "go install ...@branch" has the commit only here
	}
	if commit == "" {
		return ""
	}
	if setting(info, "vcs.modified") == "true" {
		changes = ", modified"
	}
	return fmt.Sprintf(" (commit %s%s)", commit[:min(12, len(commit))], changes)
}

func setting(info *debug.BuildInfo, key string) string {
	for _, each := range info.Settings {
		if each.Key == key {
			return each.Value
		}
	}
	return ""
}
