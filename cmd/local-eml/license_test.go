package main

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/web"
)

func TestRunLicenseRejectsUnknownArgs(t *testing.T) {
	for _, args := range [][]string{{"--bogus"}, {"--third-party", "extra"}} {
		if got := runLicense(args); got != 2 {
			t.Errorf("runLicense(%v) = %d, want 2", args, got)
		}
	}
}

// The web build writes both files; CI's Go job runs without it, so this only
// checks them when they are there.
func TestEmbeddedLicenseTexts(t *testing.T) {
	for name, want := range map[string]string{
		"LICENSE.txt":             "GNU GENERAL PUBLIC LICENSE",
		"THIRD_PARTY_NOTICES.txt": "Local Eml - third-party notices",
	} {
		b, err := fs.ReadFile(web.DistFS, "dist/"+name)
		if err != nil {
			t.Logf("%s not built, skipping", name)
			continue
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s does not contain %q", name, want)
		}
	}
}
