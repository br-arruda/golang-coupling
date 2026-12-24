package main

import (
	"errors"
	"io"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/analysis"
	"github.com/br-arruda/golang-coupling/internal/output"
	"github.com/br-arruda/golang-coupling/internal/review"
)

// addReview declares the flag of the review of a change.
func (r *request) addReview(flags *pflag.FlagSet) {
	flags.Func("changed-since", "print what changed from `REF` in what each package declares, and whether other packages\n"+
		"can see it: REF is as for --baseline (default: the report)", func(revision string) error {
		if revision == "" {
			return errors.New("it takes a revision of git: a commit, a branch or a tag")
		}
		r.changedSince = revision
		return nil
	})
}

// reviewOf is what writes the review of a change, as a text or as a document.
func reviewOf(asked *request) (func(io.Writer) error, error) {
	revision, err := analysis.RevisionOf(asked.analysis, asked.changedSince)
	if err != nil {
		return nil, err
	}
	var found *review.Review
	err = inTemporaryDirectory(func(directory string) (err error) {
		found, err = revision.Review(directory)
		return err
	})
	if err != nil {
		return nil, err
	}
	review := output.Review{Review: found, Path: asked.path, All: asked.all, BlindSpots: asked.blindSpots}
	if asked.json {
		return output.ReviewJSON{Review: review, Version: ownVersion()}.Write, nil
	}
	return review.Write, nil
}
