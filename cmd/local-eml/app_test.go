package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestTouchHealth(t *testing.T) {
	lastSeen := &atomic.Int64{}
	h := touchHealth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), lastSeen)

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/emails", nil))
	if lastSeen.Load() != 0 {
		t.Fatal("non-healthz request must not touch lastSeen")
	}

	before := time.Now().UnixNano()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if lastSeen.Load() < before {
		t.Fatal("healthz request must stamp lastSeen")
	}
}

func TestServeArgs(t *testing.T) {
	if got := serveArgs(defaultPort); len(got) != 1 || got[0] != "serve" {
		t.Fatalf("default port must register bare serve, got %v", got)
	}
	if got := serveArgs(9000); len(got) != 3 || got[1] != "--port" || got[2] != "9000" {
		t.Fatalf("custom port must be passed through, got %v", got)
	}
}

func TestIsAppLaunch(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, true}, // double-click: Explorer passes no arguments
		{[]string{"app"}, true},
		{[]string{"--ephemeral"}, true}, // a "temporary session" shortcut
		{[]string{"-ephemeral"}, true},
		{[]string{"-psn_0_4219"}, true}, // macOS LaunchServices launching the .app
		{[]string{"serve"}, false},
		{[]string{"install", "--yes"}, false},
		{[]string{"version"}, false},
	} {
		if got := isAppLaunch(tc.args); got != tc.want {
			t.Errorf("isAppLaunch(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestBackgroundServe(t *testing.T) {
	if got := backgroundArgs(defaultPort); len(got) != 2 || got[0] != "serve" || got[1] != backgroundFlag {
		t.Fatalf("backgroundArgs = %v", got)
	}
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{backgroundArgs(defaultPort), true},
		{backgroundArgs(9000), true},
		{[]string{"serve"}, false},
		{[]string{"serve", "--port", "9000"}, false},
		{[]string{"install", backgroundFlag}, false},
		{nil, false},
	} {
		if got := isBackgroundServe(tc.args); got != tc.want {
			t.Errorf("isBackgroundServe(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestDemoFromEnv(t *testing.T) {
	for _, tc := range []struct {
		env  string
		want demoMode
	}{
		{"", demoMode{}},
		{"0", demoMode{}},
		{"1", demoMode{on: true}},
		{"true", demoMode{on: true}},
		{"own", demoMode{on: true, ownFiles: true}},
		{" App ", demoMode{on: true, ownFiles: true, webApp: true}},
	} {
		t.Setenv(demoEnv, tc.env)
		if got := demoFromEnv(); got != tc.want {
			t.Errorf("%s=%q: got %+v, want %+v", demoEnv, tc.env, got, tc.want)
		}
	}
}
