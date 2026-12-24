package main

import "runtime/debug"

// Set at build time with -ldflags "-X main.version=...".
var version string

// versionOf answers the version set at link time; without one, the version Go recorded for the module,
// which is the tag for a "go install ...@vX.Y.Z".
func versionOf(linked string, info *debug.BuildInfo) string {
	if linked != "" {
		return linked
	}
	if info != nil && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}
