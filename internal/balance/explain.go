package balance

import "slices"

// Cap says what is missing for a grade better than a B, in the words of the reason, and is empty when nothing is, or when
// the issues make the grade worse than that.
func (r Report) Cap() string {
	on := evidence{r.InternalCouplings, r.UnknownVolatility, r.NotCheckedOut}
	if r.Grade != GradeB || on.certifies() {
		return ""
	}
	return on.shortage()
}

// FilesTogether gives, of the pairs of files that changed together, the one that a hidden coupling is about, with the file
// of its source first; false for any other issue and when the pair is not among these.
func (i Issue) FilesTogether(together []CoChange) (CoChange, bool) {
	var about []CoChange
	for _, change := range together {
		change = change.inOrder()
		if i.Kind == HiddenCoupling && change.severity() > 0 &&
			change.First.ImportPath == i.Source && change.Second.ImportPath == i.Target {
			about = append(about, change)
		}
	}
	if len(about) == 0 {
		return CoChange{}, false
	}
	return slices.MinFunc(about, compareFiles), true
}

// IsStrong says whether the file that changed less did so with the other at least half of the times.
func (c CoChange) IsStrong() bool { return c.Ratio >= minRatioTogether }
