package churn_test

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/churn"
)

// located is the place of a directory that is there.
func located(t *testing.T, directory string) *churn.Place {
	t.Helper()
	place, err := churn.Locate(directory)
	if err != nil {
		t.Fatal(err)
	}
	return place
}

// everything takes each directory for a part of the project.
func everything(string) bool { return true }
