package main

import (
	"runtime/debug"
	"testing"
	"time"
)

func TestResolveBuildInfo(t *testing.T) {
	vcs := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "vcsvcsvcs"},
			{Key: "vcs.time", Value: "2026-12-01T10:00:00Z"},
		}}, true
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	cases := []struct {
		name, sha, date string
		read            func() (*debug.BuildInfo, bool)
		wantSHA         string
		wantDate        string
	}{
		{"ldflags win", "abc1234def", "2026-12-11T04:00:00Z", vcs, "abc1234def", "2026-12-11T04:00:00Z"},
		{"vcs fallback", "", "", vcs, "vcsvcsvcs", "2026-12-01T10:00:00Z"},
		{"partial ldflags", "abc1234def", "", vcs, "abc1234def", "2026-12-01T10:00:00Z"},
		{"bad date falls back", "", "yesterday", vcs, "vcsvcsvcs", "2026-12-01T10:00:00Z"},
		{"nothing", "", "", none, "", ""},
		{"offset normalized to UTC", "x", "2026-12-11T13:00:00+09:00", none, "x", "2026-12-11T04:00:00Z"},
	}
	for _, c := range cases {
		sha, built := resolveBuildInfo(c.sha, c.date, c.read)
		got := ""
		if !built.IsZero() {
			got = built.Format(time.RFC3339)
		}
		if sha != c.wantSHA || got != c.wantDate {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, sha, got, c.wantSHA, c.wantDate)
		}
	}
}
