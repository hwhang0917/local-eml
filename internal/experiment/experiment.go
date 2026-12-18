// Package experiment turns features on that ship in the app but aren't
// released to everyone yet.
//
// An experimental feature is built in and tested like any other, but stays
// hidden unless the LOCAL_EML_EXPERIMENTAL environment variable names it:
//
//	LOCAL_EML_EXPERIMENTAL=gmail-oauth local-eml serve
//
// Several names are separated by commas or spaces; "all" turns on every
// experiment. Releasing a feature is a one-line change: set it to true in
// released below, and it is on for everyone whatever the variable says.
package experiment

import (
	"os"
	"sort"
	"strings"
)

// Env is the environment variable that lists the experiments to turn on.
const Env = "LOCAL_EML_EXPERIMENTAL"

// Experimental features.
const (
	// GmailOAuth is "Sign in with Google" for mail import, read-only over
	// the Gmail API. It waits on Google's verification of the restricted
	// gmail.readonly scope; until then only the test users of the Google
	// Cloud project can sign in.
	GmailOAuth = "gmail-oauth"
)

// released says, for every experimental feature, whether it is on for
// everyone. Flip a value to true to release that feature.
var released = map[string]bool{
	GmailOAuth: false,
}

// Enabled reports whether a feature is on: released, or named in Env.
func Enabled(name string) bool {
	rel, known := released[name]
	if !known {
		return false
	}
	if rel {
		return true
	}
	for _, v := range requested() {
		if v == name || v == "all" {
			return true
		}
	}
	return false
}

// Released reports whether a feature is on for everyone.
func Released(name string) bool { return released[name] }

// Active lists the features turned on through Env that aren't released
// yet, sorted, for the startup log and Settings → About.
func Active() []string {
	var out []string
	for name, rel := range released {
		if !rel && Enabled(name) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func requested() []string {
	return strings.FieldsFunc(strings.ToLower(os.Getenv(Env)), func(r rune) bool {
		return r == ',' || r == ' ' || r == ';' || r == '\t'
	})
}
