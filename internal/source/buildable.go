package source

import (
	"bytes"
	"go/build"
	"go/build/constraint"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxFreeTags is how many tags of a file are tried in every combination. The files that Go projects have name one or two.
const maxFreeTags = 8

// canBeBuilt says whether some choice of tags builds a file for the platform of the analysis. One that no choice builds, as one
// for another system, declares nothing that the code that is built uses: that code would not compile. The system, the
// architecture, cgo, the compiler and the version of Go are those of the platform, and any other tag is one that a build of the
// project may set. What cannot be told is taken as built by some choice; of a file that is not there only the name tells.
func canBeBuilt(file string) bool {
	tags, isKnown := tagsFor(file)
	return !isKnown || tags != nil
}

// tagsFor are the fewest tags that build a file for the platform of the analysis: none for one that is built with no tag, and
// nil for one that no choice of tags builds. It is false for a file of which that cannot be told.
func tagsFor(file string) (tags []string, isKnown bool) {
	text, err := os.ReadFile(file)
	if err != nil {
		text = []byte("package any\n")
	}
	free := freeTags(text)
	if len(free) > maxFreeTags {
		return nil, false
	}
	for choice := range 1 << len(free) {
		chosen := []string{}
		for i, tag := range free {
			if choice&(1<<i) != 0 {
				chosen = append(chosen, tag)
			}
		}
		builds, err := platformWith(chosen, text).MatchFile(filepath.Dir(file), filepath.Base(file))
		if err != nil {
			return nil, false
		}
		if builds && (tags == nil || len(chosen) < len(tags)) {
			tags = chosen
		}
	}
	return tags, true
}

// platformWith is the platform of the analysis with these tags, for which every file has this text.
func platformWith(tags []string, text []byte) *build.Context {
	with := platform
	with.BuildTags = tags
	with.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(text)), nil }
	return &with
}

// freeTags are the tags in the constraints of a file that a build for the platform may set, each once.
func freeTags(text []byte) []string {
	var tags []string
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "package ") {
			break // no constraint comes after it
		}
		if !constraint.IsGoBuild(line) && !constraint.IsPlusBuild(line) {
			continue
		}
		expression, err := constraint.Parse(line)
		if err != nil {
			continue // MatchFile says so too
		}
		expression.Eval(func(tag string) bool { // it asks for each tag, whatever the answers are
			if !isOfAnotherPlatform(tag) && !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
			return true
		})
	}
	return tags
}

// isOfAnotherPlatform says whether Go gives a meaning to a tag that is not true for the platform: another system or architecture,
// another compiler, or a Go that is newer. Go has its list of the systems for itself, and tells them by the name of a file.
func isOfAnotherPlatform(tag string) bool {
	switch {
	case tag == "gccgo":
		return true
	case strings.HasPrefix(tag, "go1."):
		return !slices.Contains(platform.ReleaseTags, tag)
	case strings.ContainsAny(tag, "_."): // which no system has, and which would end the name of the file with another word
		return false
	}
	builds, err := platformWith(nil, []byte("package any\n")).MatchFile(".", "a_"+tag+".go")
	return err == nil && !builds
}
