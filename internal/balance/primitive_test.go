package balance

import (
	"slices"
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

// serverWith puts in a project the package server with these functions, and another with none.
func serverWith(project *coupling.Project, signatures ...coupling.Signature) *coupling.Project {
	for _, directory := range []string{"other", "server"} {
		project.AddPackage(appPackage(directory))
	}
	project.Describe(appPackage("server"), coupling.Traits{Signatures: signatures})
	return project
}

func TestAFunctionWithMostlyParametersOfBasicTypesIsPrimitiveObsession(t *testing.T) {
	got := onlyIssue(t, PrimitiveObsessions(serverWith(coupling.NewProject(appModule),
		coupling.Signature{Name: "Client.Do", File: "server/client.go", Line: 12, Parameters: 5, Basic: 4},
	)))

	want := Issue{
		Kind: PrimitiveObsession, Severity: Low, Score: 0.7, TimesLimit: 4.0 / 3,
		Source:      appPackage("server").ImportPath,
		Target:      "Client.Do: 4 of 5 parameters",
		Description: "The function Client.Do at server/client.go:12 has 5 parameters, 4 of them of basic types.",
		Action: "Consider a defined type for each value that has a meaning of its own, as time.Duration in place of an int of " +
			"seconds, or a struct for those that travel together, as net.TCPAddr for an address and its port.",
	}
	if got != want {
		t.Errorf("found\n%+v, want\n%+v", got, want)
	}
}

func TestPrimitiveObsessionTakesThreeParametersOfBasicTypesThatAreThreeOfFive(t *testing.T) {
	for _, test := range []struct {
		parameters, basic int
		want              bool
	}{
		{2, 2, false}, {3, 2, false}, {4, 2, false}, {3, 3, true}, {4, 3, true}, {5, 3, true},
		{6, 3, false}, {6, 4, true}, {7, 4, false}, {10, 6, true}, {11, 6, false},
	} {
		found := PrimitiveObsessions(serverWith(coupling.NewProject(appModule), coupling.Signature{Name: "F", Parameters: test.parameters, Basic: test.basic}))

		if got := len(found) == 1; got != test.want {
			t.Errorf("%d of %d parameters are told: %t, want %t", test.basic, test.parameters, got, test.want)
		}
	}
}

func TestAFunctionThatHasNoNameToBeCalledByIsNoPrimitiveObsession(t *testing.T) {
	project := serverWith(coupling.NewProject(appModule),
		coupling.Signature{Name: "_", File: "server/assert.go", Line: 3, Parameters: 3, Basic: 3},
		coupling.Signature{Name: "_", File: "server/assert.go", Line: 5, Parameters: 4, Basic: 4},
		coupling.Signature{Name: "Client._", Parameters: 3, Basic: 3},
		coupling.Signature{Name: "Client.do_", Parameters: 3, Basic: 3},
	)

	if got, want := targetsOf(PrimitiveObsessions(project)), []string{"Client.do_: 3 of 3 parameters"}; !slices.Equal(got, want) {
		t.Errorf("the functions told are %q, want %q", got, want)
	}
}

func TestTheFunctionWithTheMostParametersOfBasicTypesComesFirst(t *testing.T) {
	project := serverWith(coupling.NewProject(appModule),
		coupling.Signature{Name: "A", Parameters: 3, Basic: 3},
		coupling.Signature{Name: "B", Parameters: 6, Basic: 4},
		coupling.Signature{Name: "C", Parameters: 10, Basic: 9},
		coupling.Signature{Name: "D", Parameters: 4, Basic: 4},
	)

	got := targetsOf(NewReport(project, PrimitiveObsessions(project), History{}, true).Issues)

	want := []string{"C: 9 of 10 parameters", "B: 4 of 6 parameters", "D: 4 of 4 parameters", "A: 3 of 3 parameters"}
	if !slices.Equal(got, want) {
		t.Errorf("the issues are %q, want %q", got, want)
	}
}

func targetsOf(issues []Issue) []string {
	targets := make([]string, len(issues))
	for i, issue := range issues {
		targets[i] = issue.Target
	}
	return targets
}

func TestEachFunctionWithPrimitiveObsessionIsToldAndNoneCountsForTheGrade(t *testing.T) {
	project := serverWith(projectWith(enoughCouplings),
		coupling.Signature{Name: "A.Do", Parameters: 3, Basic: 3},
		coupling.Signature{Name: "B.Do", Parameters: 3, Basic: 3},
		coupling.Signature{Name: "New", Parameters: 1, Basic: 1},
	)
	found := PrimitiveObsessions(project)

	all, some, none := NewReport(project, found, History{}, true), NewReport(project, found, History{}, false), NewReport(project, nil, History{}, true)

	targets := targetsOf(all.Issues)
	if want := []string{"A.Do: 3 of 3 parameters", "B.Do: 3 of 3 parameters"}; !slices.Equal(targets, want) || all.LowLeftOut != 0 {
		t.Errorf("all the issues are %q and %d left out, want %q and none", targets, all.LowLeftOut, want)
	}
	if len(some.Issues) != 0 || some.LowLeftOut != 2 {
		t.Errorf("with no Low issue the list has %v and %d left out, want none and 2", some.Issues, some.LowLeftOut)
	}
	if all.Grade != GradeA || all.Score != none.Score {
		t.Errorf("the grade is %v and the score %v, want A and that of no issue, %v", all.Grade, all.Score, none.Score)
	}
}
