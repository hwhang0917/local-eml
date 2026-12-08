package main

import (
	"testing"

	"github.com/hwhang0917/local-eml/internal/prefs"
)

func TestEnvOnOff(t *testing.T) {
	for v, want := range map[string][2]bool{ // {off, on}
		"":      {false, false},
		"maybe": {false, false},
		"off":   {true, false},
		" OFF ": {true, false},
		"0":     {true, false},
		"no":    {true, false},
		"on":    {false, true},
		"1":     {false, true},
		"TRUE":  {false, true},
	} {
		if envOff(v) != want[0] || envOn(v) != want[1] {
			t.Errorf("%q: off=%v on=%v, want %v", v, envOff(v), envOn(v), want)
		}
	}
}

// The Settings switch decides unless LOCAL_EML_MMAP is set, which wins both
// ways; mapping is on when nothing says otherwise.
func TestMmapChoice(t *testing.T) {
	off := prefs.Prefs{DatabaseMmapOff: true}
	for _, c := range []struct {
		env         string
		pref        prefs.Prefs
		on, fromEnv bool
	}{
		{"", prefs.Prefs{}, true, false},
		{"", off, false, false},
		{"off", prefs.Prefs{}, false, true},
		{"on", off, true, true},
		{"junk", off, false, false},
	} {
		on, fromEnv := mmapChoice(c.env, c.pref)
		if on != c.on || fromEnv != c.fromEnv {
			t.Errorf("env %q pref %+v: on=%v fromEnv=%v, want %v %v", c.env, c.pref, on, fromEnv, c.on, c.fromEnv)
		}
	}
}
