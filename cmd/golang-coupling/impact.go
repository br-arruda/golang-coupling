package main

import (
	"errors"
	"io"

	"github.com/spf13/pflag"

	"github.com/br-arruda/golang-coupling/internal/coupling"
	"github.com/br-arruda/golang-coupling/internal/output"
)

// addImpact declares the flags of the impact.
func (r *request) addImpact(flags *pflag.FlagSet) {
	flags.Func("impact", "print what a change of this `PACKAGE` would reach (default: the report); it is named as\n"+
		"the report names it, by its import path or by the end of either", func(name string) error {
		if name == "" {
			return errors.New("it takes the name of a package")
		}
		r.impact = name
		return nil
	})
	flags.Var(number{1, func(n int) { r.maxDepth = n }}, "max-depth",
		"with --impact, look up to `N` steps away from the package (default: no limit)")
}

// impactOf is what writes the impact of a change of this package, as a text or as a document.
func impactOf(asked *request, summary output.Summary, changed coupling.Package) func(io.Writer) error {
	impact := output.Impact{Summary: summary, Of: changed, MaxDepth: asked.maxDepth, All: asked.all}
	if asked.json {
		return output.ImpactJSON{Impact: impact, Version: ownVersion()}.Write
	}
	return impact.Write
}
