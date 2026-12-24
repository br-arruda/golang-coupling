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
		"the report names it, by its import path or by the end of either;\n"+
		"it does not go with --baseline, --summary, --check, --max-deps nor --max-dependents", func(name string) error {
		if name == "" {
			return errors.New("it takes the name of a package")
		}
		r.impact = name
		return nil
	})
	flags.Var(number{1, func(n int) { r.maxDepth = n }}, "max-depth",
		"with --impact, look up to `N` steps away from the package (default: no limit)")
}

// checkImpact refuses what an impact cannot go with, and its limit where none is asked for.
func (r *request) checkImpact(flags *pflag.FlagSet) error {
	if r.impact == "" {
		if flags.Changed("max-depth") {
			return errors.New("--max-depth goes only with --impact")
		}
		return nil
	}
	const alone = "it prints the impact alone"
	return refuse("impact", []other{
		{"baseline", flags.Changed("baseline"), alone},
		{"summary", r.summary, alone},
		{"check", r.check, alone},
		{"max-deps", flags.Changed("max-deps"), alone},
		{"max-dependents", flags.Changed("max-dependents"), alone},
	})
}

// impactOf is what writes the impact of a change of this package, as a text or as a document.
func impactOf(asked *request, summary output.Summary, changed coupling.Package) func(io.Writer) error {
	impact := output.Impact{Summary: summary, Of: changed, MaxDepth: asked.maxDepth, All: asked.all}
	if asked.json {
		return output.ImpactJSON{Impact: impact, Version: ownVersion()}.Write
	}
	return impact.Write
}
