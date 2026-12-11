package main

import (
	"runtime/debug"
	"time"
)

// Set by the release, Makefile and demo builds:
//
//	-X main.commit=<full git SHA> -X main.buildDate=<RFC 3339, UTC>
//
// A plain `go build` inside a git checkout leaves them empty; buildInfo then
// falls back to what the Go toolchain stamps (the commit and its time).
var (
	commit    string
	buildDate string
)

// buildInfo returns the commit this binary was built from and when it was
// built. Either can be empty, as in `go run` or a build from a source tarball.
func buildInfo() (string, time.Time) {
	return resolveBuildInfo(commit, buildDate, debug.ReadBuildInfo)
}

func resolveBuildInfo(sha, date string, read func() (*debug.BuildInfo, bool)) (string, time.Time) {
	built, _ := time.Parse(time.RFC3339, date)
	if sha != "" && !built.IsZero() {
		return sha, built.UTC()
	}
	if bi, ok := read(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if sha == "" {
					sha = s.Value
				}
			case "vcs.time":
				if built.IsZero() {
					built, _ = time.Parse(time.RFC3339, s.Value)
				}
			}
		}
	}
	if built.IsZero() {
		return sha, time.Time{}
	}
	return sha, built.UTC()
}

// versionLine is what `local-eml version` prints, e.g.
// "local-eml v0.20.0 (a1b2c3d, 2026-12-11)".
func versionLine() string {
	line := "local-eml v" + version
	sha, built := buildInfo()
	if len(sha) > 7 {
		sha = sha[:7]
	}
	extra := sha
	if !built.IsZero() {
		if extra != "" {
			extra += ", "
		}
		extra += built.Format("2006-01-02")
	}
	if extra != "" {
		line += " (" + extra + ")"
	}
	return line
}
