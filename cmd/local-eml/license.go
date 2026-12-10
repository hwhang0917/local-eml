package main

import (
	"fmt"
	"io/fs"
	"os"

	"github.com/hwhang0917/local-eml/web"
)

// legalNotice is the short notice GPL-3.0 asks an interactive program to
// show: copyright, no warranty, and where the full terms are.
const legalNotice = `Copyright (C) 2026 hwhang0917
License GPLv3: GNU GPL version 3 <https://www.gnu.org/licenses/gpl-3.0.html>.
This is free software: you are free to change and redistribute it.
There is NO WARRANTY, to the extent permitted by law.
Source code: https://github.com/hwhang0917/local-eml`

// runLicense prints the project's license, or with --third-party the notices
// of every npm package and Go module built in. Both files come from the
// embedded web build, so any copy of the binary carries them.
func runLicense(args []string) int {
	name, what := "LICENSE.txt", "license"
	switch {
	case len(args) == 0:
	case len(args) == 1 && (args[0] == "--third-party" || args[0] == "-third-party"):
		name, what = "THIRD_PARTY_NOTICES.txt", "third-party notices"
	default:
		fmt.Fprintln(os.Stderr, "usage: local-eml license [--third-party]")
		return 2
	}
	b, err := fs.ReadFile(web.DistFS, "dist/"+name)
	if err != nil {
		// Only a development build made without `make web-build` lacks them.
		fmt.Fprintf(os.Stderr, "local-eml: this build has no %s (built without the web UI)\n", what)
		fmt.Fprintln(os.Stderr, legalNotice)
		return 1
	}
	if name == "LICENSE.txt" {
		fmt.Printf("local-eml v%s\n%s\n\n", version, legalNotice)
	}
	_, _ = os.Stdout.Write(b)
	return 0
}
