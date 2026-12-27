package config_test

import "testing"

func TestNoPatternSelectsAPackageInAnotherVolume(t *testing.T) {
	for _, pattern := range []string{"Z:/proj/internal/*", "Z:/**", "**", "*", "**/web", "../**"} {
		settings := configured(t, "[subdomains]\ncore = ['"+pattern+"']\n")

		if _, ok := settings.Subdomain(`Z:\proj\internal\web`); ok {
			t.Errorf("%q selects a package in another volume", pattern)
		}
	}
}
