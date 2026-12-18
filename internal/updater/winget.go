package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// wingetManifestsAPI lists the versions of our package in the winget
// community repository. A release reaches `winget upgrade` only after
// Microsoft merges its New-version PR there, which can take hours or days
// after the GitHub release, so a winget copy must compare against this list
// rather than the newest GitHub release. Swapped out in tests.
var wingetManifestsAPI = "https://api.github.com/repos/microsoft/winget-pkgs/contents/manifests/h/hwhang0917/LocalEml"

// releaseTagAPI fetches one release by tag. Swapped out in tests.
var releaseTagAPI = "https://api.github.com/repos/hwhang0917/local-eml/releases/tags/"

// WingetLatest returns the newest version winget offers, as a tag ("v0.21.0").
// Pre-release folders are ignored, matching LatestRelease, which never
// returns a pre-release.
func WingetLatest(ctx context.Context) (string, error) {
	body, err := githubAPIGet(ctx, wingetManifestsAPI)
	if err != nil {
		return "", fmt.Errorf("winget manifests: %w", err)
	}
	var entries []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := json.Unmarshal(body, &entries); err != nil {
		return "", fmt.Errorf("decode winget manifests: %w", err)
	}
	best := ""
	for _, e := range entries {
		if e.Type != "dir" {
			continue
		}
		tag := "v" + strings.TrimPrefix(e.Name, "v")
		v, ok := parseSemver(tag)
		if !ok || v.pre != nil {
			continue
		}
		if best == "" || IsNewer(best, tag) {
			best = tag
		}
	}
	if best == "" {
		return "", fmt.Errorf("winget manifests: no versions listed")
	}
	return best, nil
}

// ReleaseByTag returns the GitHub release published under tag.
func ReleaseByTag(ctx context.Context, tag string) (*Release, error) {
	body, err := githubAPIGet(ctx, releaseTagAPI+tag)
	if err != nil {
		return nil, fmt.Errorf("github release %s: %w", tag, err)
	}
	var rel Release
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, fmt.Errorf("decode release: %w", err)
	}
	return &rel, nil
}

func githubAPIGet(ctx context.Context, url string) ([]byte, error) {
	return httpGetWith(ctx, url, httpListMaxAge, func(r *http.Request) {
		r.Header.Set("Accept", "application/vnd.github+json")
	})
}
