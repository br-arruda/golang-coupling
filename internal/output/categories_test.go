package output

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/balance"
	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestEachIssueIsToldInFullOnlyOnce(t *testing.T) {
	order, store, tax := in("internal/order").ImportPath, in("internal/store").ImportPath, in("internal/order/tax").ImportPath
	issues := []balance.Issue{
		{Kind: balance.HiddenCoupling, Severity: balance.High, Source: order, Target: store, Description: "D1.", Action: "A1 of *T."},
		{Kind: balance.GodPackage, Severity: balance.Medium, Source: store, Target: "130 functions, 12 types", Description: "D2.", Action: "A2."},
		{Kind: balance.HiddenCoupling, Severity: balance.Medium, Source: tax, Target: store, Description: "D3.", Action: "A1 of *T."},
		{Kind: balance.AccidentalVolatility, Severity: balance.Medium, Source: store, Target: store, Description: "D4.", Action: "A4."},
		{Kind: balance.GodPackage, Severity: balance.Medium, Source: order, Target: "140 functions, 3 types", Description: "D5.", Action: "A2."},
		{Kind: balance.GodPackage, Severity: balance.Medium, Source: tax, Target: "1 functions, 70 types", Description: "D6 of a/** and b/**.", Action: "A6 of *T."},
		{Kind: balance.HiddenCoupling, Severity: balance.Low, Source: order, Target: tax, Description: "D7.", Action: "A1 of *T."},
	}

	expect(t, Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: issues}}}, backquoted(`
## Issues by Category

### Hidden Coupling (3 instances)

> `+balance.HiddenCoupling.Why()+` This is a diagnostic: a place to look into, and no verdict. It does not count for the grade.

**Action**: A1 of \*T.

- 🟠 **High** './internal/order' → './internal/store' — told above as priority 1
- 🟡 **Medium** './internal/order/tax' → './internal/store' — told above as priority 3
- ⚪ **Low** './internal/order' → './internal/order/tax'
  - **Issue**: D7.

### God Package (3 instances)

> `+balance.GodPackage.Why()+`

- 🟡 **Medium** './internal/store' → '130 functions, 12 types' — told above as priority 2
- 🟡 **Medium** './internal/order' → '140 functions, 3 types' — told above as priority 5
- 🟡 **Medium** './internal/order/tax' → '1 functions, 70 types'
  - **Issue**: D6 of a/\*\* and b/\*\*.
  - **Action**: A6 of \*T.

### Accidental Volatility (1 instance)

> `+balance.AccidentalVolatility.Why()+` This is a diagnostic: a place to look into, and no verdict. It does not count for the grade.

**Action**: A4.

- 🟡 **Medium** './internal/store' — told above as priority 4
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

Of these, 2 are diagnostics: places to look into, and no verdict.

> An issue is Low when it is expected by design (the many dependencies of an entrypoint), when what it is about is stable, as it hardly changed in the window or the project declares it so (a large package, one with many dependencies, what the others use of a package with many dependents, the target of a strong coupling, its source too when that writes a variable of the target, or the variable alone when no commit changed it), or when it is a Primitive Obsession, always Low because only a person can say whether its parameters hide a meaning.

## Issues by Category
`))
}

func TestAHubThatKeepsChangingIsLowForWhatTheOthersUse(t *testing.T) {
	project, hub := analyzed(module), in("flags")
	project.AddPackage(hub)
	for user := range 21 {
		project.AddPackage(in(fmt.Sprintf("user%02d", user)))
		refer(project, in(fmt.Sprintf("user%02d", user)), hub, coupling.Call)
	}
	project.Describe(hub, coupling.Traits{
		Volatility: coupling.VolatilityEvidence{HistoryRead: true, Commits: 426},
		Used:       coupling.UseEvidence{Read: true, Changes: make([]coupling.UseChange, 4)},
	})
	issues := balance.Structure(project, balance.Limits{Dependencies: 30, Dependents: 20})
	if len(issues) != 1 || issues[0].Severity != balance.Low {
		t.Fatalf("the issues are %+v, want one that is Low", issues)
	}

	got := written(t, Report{Summary: Summary{Project: project, Report: balance.Report{Issues: issues}}})

	_, legend, _ := strings.Cut(got, "\n> An issue is Low when ")
	legend, _, _ = strings.Cut(legend, "\n")
	if !strings.Contains(legend, "what the others use of a package with many dependents,") || strings.Contains(legend, "dependencies or dependents") {
		t.Errorf("of a package that 426 commits changed, 4 of them in what the others use, what is Low is said to be\n%s", legend)
	}
}

func TestAGroupOfTheTriageWithNoIssueIsToldToo(t *testing.T) {
	report := Report{Summary: Summary{Project: shop(), Report: balance.Report{Issues: issuesOf(balance.Medium, 1)}}}

	expect(t, report, "\n### Structural — in the code until it is changed (1)\n")
	expect(t, report, "\n\n### From the history — may leave with the commits of the window (0)\n\n> An issue is Low when")
}

func TestTheTriageSaysHowManyLowIssuesItLeavesOut(t *testing.T) {
	for left, want := range map[int]string{
		0: "hide a meaning.\n",
		1: "hide a meaning. 1 Low issue is not listed here — see --all.\n",
		7: "hide a meaning. 7 Low issues are not listed here — see --all.\n",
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
