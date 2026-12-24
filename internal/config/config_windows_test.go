package config_test

import (
	"testing"

	"github.com/br-arruda/golang-coupling/internal/coupling"
)

func TestAPackageInAnotherVolumeIsSeenByItsWholePath(t *testing.T) {
	settings := configured(t, "[subdomains]\ncore = ['Z:/proj/internal/*']\n")

	if got, ok := settings.Subdomain(`Z:\proj\internal\web`); got != coupling.Core || !ok {
		t.Errorf("subdomain of a package in another volume: %q, %t; want %q", got, ok, coupling.Core)
	}
}
