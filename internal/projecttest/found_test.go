package projecttest_test

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/projecttest"
)

// Find gives the rule the paths as the system writes them, and a rule that reads only one of the two ways leaves out nothing
// on the other system, where the test then reads the file and says something else.
func TestARuleOfTheTestsLeavesOutAFileOnEverySystem(t *testing.T) {
	for file, want := range map[string]bool{
		`/home/me/shop/kit/left.go`: true, `C:\Users\me\shop\kit\left.go`: true, `C:/Users/me/shop\kit\left.go`: true, "left.go": true,
		`/home/me/shop/kit/not-left.go`: false, `C:\Users\me\shop\kit\not-left.go`: false, `C:\Users\left.go\kit.go`: false, `/home/left.go/kit.go`: false,
	} {
		if got := projecttest.LeavingOut("left.go")(file); got != want {
			t.Errorf("%s is left out: %t, want %t", file, got, want)
		}
	}
}
