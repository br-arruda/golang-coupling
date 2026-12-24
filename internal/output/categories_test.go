package output

import (
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestEveryListedIssueIsToldUnderItsKind(t *testing.T) {
	order, store, tax := in("internal/order").ImportPath, in("internal/store").ImportPath, in("internal/order/tax").ImportPath
	issues := []balance.Issue{
		{Kind: balance.HiddenCoupling, Severity: balance.High, Source: order, Target: store, Description: "D1.", Action: "A1."},
		{Kind: balance.GodPackage, Severity: balance.Medium, Source: store, Target: "130 functions, 12 types", Description: "D2 of a/** and b/**.", Action: "A2."},
		{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: tax, Target: store, Description: "D3.", Action: "A1."},
		{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: store, Target: store, Description: "D4.", Action: "A4 of *T."},
		{Kind: balance.HiddenCoupling, Severity: balance.Low, Source: order, Target: tax, Description: "D5.", Action: "A1."},
	}

	expect(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: issues}}}, backquoted(`
## Issues by Category

### Hidden Coupling (3 instances)

> `+balance.HiddenCoupling.Why()+`

- 🟠 **High** './internal/order' → './internal/store'
  - **Issue**: D1.
  - **Action**: A1.
- 🟡 **Medium** './internal/order/tax' → './internal/store'
  - **Issue**: D3.
  - **Action**: A1.
- ⚪ **Low** './internal/order' → './internal/order/tax'
  - **Issue**: D5.
  - **Action**: A1.

### Accidental Volatility (1 instance)

> `+balance.AccidentalVolatility.Why()+`

- 🟡 **Medium** './internal/store'
  - **Issue**: D4.
  - **Action**: A4 of \*T.

### God Package (1 instance)

> `+balance.GodPackage.Why()+`

- 🟡 **Medium** './internal/store' → '130 functions, 12 types'
  - **Issue**: D2 of a/\*\* and b/\*\*.
  - **Action**: A2.
`))
}

func TestACategoryLeavesNoInstanceOut(t *testing.T) {
	report := Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: issuesOf(balance.Medium, 12)}}}

	if got := written(t, report); strings.Count(got, "\n- 🟡 **Medium** ") != 12 {
		t.Errorf("the report is\n%s\nwant 12 instances in it", got)
	}
}

func TestWhatIsInTheCodeIsToldApartFromWhatRestsOnTheHistory(t *testing.T) {
	core, hot, mild := in("internal/core"), in("internal/hot"), in("internal/mild")
	quiet, writer := in("internal/quiet"), in("internal/writer")
	project := analyzed(module)
	for pkg, evidence := range map[coupling.Package]coupling.VolatilityEvidence{
		core:   {Subdomain: coupling.Core, HistoryRead: true, Commits: 40},
		hot:    {HistoryRead: true, Commits: 40},
		mild:   {Override: coupling.MediumVolatility},
		quiet:  {HistoryRead: true},
		writer: {Override: coupling.HighVolatility, HistoryRead: true},
	} {
		project.AddPackage(pkg)
		project.Describe(pkg, coupling.Traits{Directory: directoryOf(pkg), Volatility: evidence})
	}
	refer(project, quiet, core, coupling.Linkname)       // declared volatile
	refer(project, quiet, hot, coupling.Linkname)        // volatile by its commits
	refer(project, core, hot, coupling.UnsafeConversion) // the same: what the source is counts only for a write
	refer(project, writer, quiet, coupling.VariableWrite)
	refer(project, writer, hot, coupling.VariableWrite)
	refer(project, hot, quiet, coupling.VariableWrite) // volatile by the commits of the source
	refer(project, mild, hot, coupling.VariableWrite)  // what the source declares is not what makes it volatile
	issues := slices.Concat(balance.StrongCouplings(project), []balance.Issue{
		{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: hot.ImportPath, Target: hot.ImportPath},
		{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: core.ImportPath, Target: writer.ImportPath},
	})

	expect(t, Report{Summary: Summary{Project: project, Report: balance.Report{Issues: issues}}}, backquoted(`
## Issue Triage

### Structural — in the code until it is changed (3)

- **Cascading Change Risk** './internal/quiet' → './internal/core'
- **Cascading Change Risk** './internal/writer' → './internal/hot'
- **Cascading Change Risk** './internal/writer' → './internal/quiet'

### From the history — may leave with the commits of the window (6)

- **Cascading Change Risk** './internal/core' → './internal/hot'
- **Cascading Change Risk** './internal/hot' → './internal/quiet'
- **Cascading Change Risk** './internal/mild' → './internal/hot'
- **Cascading Change Risk** './internal/quiet' → './internal/hot'
- **Accidental Volatility** './internal/hot'
- **Hidden Coupling** './internal/core' → './internal/writer'

> Expected-by-design patterns (entrypoint fan-out, stable central abstractions) are downgraded to Low.

## Issues by Category
`))
}

func TestAGroupOfTheTriageWithNoIssueIsToldToo(t *testing.T) {
	report := Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: issuesOf(balance.Medium, 1)}}}

	expect(t, report, "\n### Structural — in the code until it is changed (1)\n")
	expect(t, report, "\n\n### From the history — may leave with the commits of the window (0)\n\n> Expected")
}

func TestTheTriageSaysHowManyLowIssuesItLeavesOut(t *testing.T) {
	for left, want := range map[int]string{
		0: "downgraded to Low.\n",
		1: "downgraded to Low. 1 Low issue is not listed here — see --all.\n",
		7: "downgraded to Low. 7 Low issues are not listed here — see --all.\n",
	} {
		expect(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: issuesOf(balance.Medium, 1), LowLeftOut: left}}}, want)
	}
}

func TestWithNoIssueListedThereIsNoTriageAndNoCategory(t *testing.T) {
	got := written(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{LowLeftOut: 3}}})

	for _, title := range []string{"## Issue Triage", "## Issues by Category"} {
		if strings.Contains(got, title) {
			t.Errorf("the report of a project with no issue has %q:\n%s", title, got)
		}
	}
}
