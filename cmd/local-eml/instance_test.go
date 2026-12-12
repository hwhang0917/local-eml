package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/paths"
)

func TestClaimInstanceIsExclusive(t *testing.T) {
	p := paths.At(t.TempDir())
	release, err := claimInstance(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := claimInstance(p); !errors.Is(err, errInstanceLocked) {
		t.Fatalf("second claim: %v, want errInstanceLocked", err)
	}
	writeInstance(p, 7890)
	if got := recordedPort(p); got != 7890 {
		t.Fatalf("recordedPort = %d, want 7890", got)
	}
	release()
	if got := recordedPort(p); got != 0 {
		t.Fatalf("recordedPort after release = %d, want 0", got)
	}
	release2, err := claimInstance(p)
	if err != nil {
		t.Fatalf("claim after release: %v", err)
	}
	release2()
}

// A server that crashed leaves its record behind but not its lock; the port
// may belong to anything by now.
func TestRecordedPortIgnoresStaleRecord(t *testing.T) {
	p := paths.At(t.TempDir())
	writeInstance(p, 7890)
	if got := recordedPort(p); got != 0 {
		t.Fatalf("stale record: %d, want 0", got)
	}
	if _, err := os.Stat(instanceFile(p)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale record must be removed, stat err = %v", err)
	}
}

func TestRecordedPortRejectsGarbage(t *testing.T) {
	p := paths.At(t.TempDir())
	release, err := claimInstance(p)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	for _, body := range []string{"", "123", "1 0", "1 70000", "a b", "1 2 3"} {
		if err := os.WriteFile(instanceFile(p), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := recordedPort(p); got != 0 {
			t.Fatalf("recordedPort(%q) = %d, want 0", body, got)
		}
	}
}

func TestProbeHealthReportsWindows(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok","app":"local-eml","version":"1.0.0","windows":2}`))
	}))
	defer ts.Close()
	port := ts.Listener.Addr().(*net.TCPAddr).Port
	if n, ok := probeHealth(port); !ok || n != 2 {
		t.Fatalf("probeHealth = %d, %v; want 2, true", n, ok)
	}
}

func TestIsAppTitle(t *testing.T) {
	for title, want := range map[string]bool{
		"Local Eml":                            true,
		"Local Eml | Library":                  true,
		"Local Eml | Re: hi - Microsoft​ Edge": true,
		"Local Eml - Google Chrome":            false,
		"Local Eml - Claude":                   false,
		"Local Eml | Library - Google Chrome":  true,
		"Local Email settings":                 false,
		"Re: Local Eml":                        false,
		"":                                     false,
	} {
		if got := isAppTitle(title); got != want {
			t.Errorf("isAppTitle(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestTrayTextFor(t *testing.T) {
	for locale, want := range map[string]string{
		"ko-KR": "종료", "ko_KR.UTF-8": "종료", "ja-JP": "終了", "ja": "終了",
		"zh-CN": "退出", "zh_CN.UTF-8": "退出", "zh-Hans-CN": "退出", "zh-TW": "退出",
		"en-US": "Exit", "fr-FR": "Exit", "": "Exit", "C.UTF-8": "Exit",
	} {
		if got := trayTextFor(locale).exit; got != want {
			t.Errorf("trayTextFor(%q).exit = %q, want %q", locale, got, want)
		}
	}
	for lang, text := range trayTexts {
		if text.tooltip == "" || text.tooltipTemp == "" || text.open == "" || text.exit == "" || text.confirmExit == "" || text.cancel == "" || text.confirmCloseAll == "" || text.closeAll == "" {
			t.Errorf("%s tray text has an empty string: %+v", lang, text)
		}
	}
}

// idleRun drives watchIdle with a fast tick and reports why it shut down, or
// "" when it was still running after d.
func idleRun(t *testing.T, d time.Duration, lastSeen *atomic.Int64, streams func() int) string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reason := make(chan string, 1)
	// closeGrace/every and idleGrace/every set the number of quiet checks.
	every := closeGrace / 4
	go watchIdleEvery(ctx, time.Millisecond, every, lastSeen, streams, func(r string) { reason <- r })
	select {
	case r := <-reason:
		return r
	case <-time.After(d):
		return ""
	}
}

func TestWatchIdle(t *testing.T) {
	t.Run("stays up while a window is open", func(t *testing.T) {
		if r := idleRun(t, 150*time.Millisecond, &atomic.Int64{}, func() int { return 1 }); r != "" {
			t.Fatalf("shut down with a window open: %q", r)
		}
	})
	t.Run("closes soon after the last window", func(t *testing.T) {
		var open atomic.Int32
		open.Store(1)
		time.AfterFunc(20*time.Millisecond, func() { open.Store(0) })
		if r := idleRun(t, 2*time.Second, &atomic.Int64{}, func() int { return int(open.Load()) }); r != "last window closed" {
			t.Fatalf("reason = %q, want last window closed", r)
		}
	})
	t.Run("a ping cancels the countdown", func(t *testing.T) {
		lastSeen := &atomic.Int64{}
		var open atomic.Int32
		open.Store(1)
		time.AfterFunc(10*time.Millisecond, func() { open.Store(0) })
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			for {
				select {
				case <-stop:
					return
				case <-time.After(time.Millisecond):
					lastSeen.Add(1)
				}
			}
		}()
		if r := idleRun(t, 150*time.Millisecond, lastSeen, func() int { return int(open.Load()) }); r != "" {
			t.Fatalf("shut down despite pings: %q", r)
		}
	})
	t.Run("never-opened server waits for the long grace", func(t *testing.T) {
		// closeGrace is 4 checks here and idleGrace 12: after 6 the server
		// must still be up, and it must stop on its own later.
		lastSeen := &atomic.Int64{}
		if r := idleRun(t, 6*time.Millisecond, lastSeen, func() int { return 0 }); r != "" {
			t.Fatalf("shut down before the idle grace: %q", r)
		}
		if r := idleRun(t, 2*time.Second, lastSeen, func() int { return 0 }); r != "no client pings" {
			t.Fatalf("reason = %q, want no client pings", r)
		}
	})
}

// A launch that arrives while the old server is letting go takes over once
// the lock is free, instead of giving up.
func TestClaimOrFindWaitsForRelease(t *testing.T) {
	p := paths.At(t.TempDir())
	release, err := claimInstance(p)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, release)
	release2, port, err := claimOrFind(p, 5*time.Second, func() int { return 0 })
	if err != nil || port != 0 {
		t.Fatalf("claimOrFind = port %d, err %v; want the lock", port, err)
	}
	release2()
}

func TestClaimOrFindReportsRunningServer(t *testing.T) {
	p := paths.At(t.TempDir())
	release, err := claimInstance(p)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, port, err := claimOrFind(p, 5*time.Second, func() int { return 7878 })
	if !errors.Is(err, errInstanceLocked) || port != 7878 {
		t.Fatalf("claimOrFind = port %d, err %v; want 7878, errInstanceLocked", port, err)
	}
}

func TestFocusOrOpen(t *testing.T) {
	t.Run("focuses the open window", func(t *testing.T) {
		stamp := filepath.Join(t.TempDir(), "stamp")
		opened := 0
		focusOrOpenWith(stamp, func() bool { return true }, func() { opened++ })
		if opened != 0 {
			t.Fatal("opened a window although one could be focused")
		}
	})
	t.Run("opens when there is none", func(t *testing.T) {
		stamp := filepath.Join(t.TempDir(), "stamp")
		opened := 0
		focusOrOpenWith(stamp, func() bool { return false }, func() { opened++ })
		if opened != 1 {
			t.Fatalf("opened = %d, want 1", opened)
		}
	})
	t.Run("waits for a window another launch is opening", func(t *testing.T) {
		stamp := filepath.Join(t.TempDir(), "stamp")
		var appeared atomic.Bool
		focus := func() bool { return appeared.Load() }
		opened := 0
		focusOrOpenWith(stamp, focus, func() { opened++ }) // first launch
		time.AfterFunc(300*time.Millisecond, func() { appeared.Store(true) })
		focusOrOpenWith(stamp, focus, func() { opened++ }) // second, before the window shows
		if opened != 1 {
			t.Fatalf("opened = %d, want 1", opened)
		}
	})
	t.Run("ignores a stale stamp", func(t *testing.T) {
		stamp := filepath.Join(t.TempDir(), "stamp")
		if err := os.WriteFile(stamp, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(stamp, old, old); err != nil {
			t.Fatal(err)
		}
		opened := 0
		focusOrOpenWith(stamp, func() bool { return false }, func() { opened++ })
		if opened != 1 {
			t.Fatalf("opened = %d, want 1", opened)
		}
	})
}

// The Settings switch for temporary launches gives way to a server already
// running on the library (the service): the user asked for the library, and
// the service's Settings page can't turn the switch off. --ephemeral and
// LOCAL_EML_EPHEMERAL still always get a temporary session.
func TestLaunchTemporary(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // launchLog writes under the library
	on := func() bool { return true }
	off := func() bool { return false }
	running := func() int { return 7878 }
	none := func() int { return 0 }
	noProbe := func() int { t.Helper(); t.Fatal("library server probed needlessly"); return 0 }
	cases := []struct {
		name          string
		asked         bool
		pref          func() bool
		libraryServer func() int
		want          bool
	}{
		{"plain launch", false, off, noProbe, false},
		{"switch on, nothing running", false, on, none, true},
		{"switch on, service running", false, on, running, false},
		{"--ephemeral, service running", true, on, noProbe, true},
		{"--ephemeral, switch off", true, off, noProbe, true},
	}
	for _, c := range cases {
		if got := launchTemporary(c.asked, c.pref, c.libraryServer); got != c.want {
			t.Errorf("%s: launchTemporary = %v, want %v", c.name, got, c.want)
		}
	}
}

// libraryServer finds the server that holds the library's lock on whatever
// port it wrote down, and only when that port answers as local-eml.
func TestLibraryServer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	p, err := paths.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.Base, 0o700); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok","app":"local-eml","version":"test"}`))
	}))
	defer ts.Close()
	port := ts.Listener.Addr().(*net.TCPAddr).Port

	if got := libraryServer(); got != 0 {
		t.Fatalf("no server yet: libraryServer = %d, want 0", got)
	}
	release, err := claimInstance(p)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	writeInstance(p, port)
	if got := libraryServer(); got != port {
		t.Fatalf("libraryServer = %d, want %d", got, port)
	}
	ts.Close()
	if got := libraryServer(); got != 0 {
		t.Fatalf("server gone: libraryServer = %d, want 0", got)
	}
}
