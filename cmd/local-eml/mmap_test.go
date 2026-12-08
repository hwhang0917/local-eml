package main

import "testing"

func TestEnvOff(t *testing.T) {
	for v, want := range map[string]bool{
		"":      false,
		"on":    false,
		"1":     false,
		"off":   true,
		" OFF ": true,
		"0":     true,
		"false": true,
		"no":    true,
	} {
		if got := envOff(v); got != want {
			t.Errorf("envOff(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestMmapOffReadsEnv(t *testing.T) {
	t.Setenv(mmapEnv, "off")
	if !mmapOff() {
		t.Error("LOCAL_EML_MMAP=off did not turn mapping off")
	}
	t.Setenv(mmapEnv, "")
	if mmapOff() {
		t.Error("mapping off without the variable")
	}
}
