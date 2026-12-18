package updater

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
	}{
		{"v0.2.0", "v0.3.0", true},
		{"0.2.0", "v0.3.0", true},
		{"v0.3.0", "v0.3.0", false},
		{"v0.3.1", "v0.3.0", false},
		{"v0.3.0", "v1.0.0", true},
		{"dev", "v0.3.0", false}, // non-semver current → never upgrade
		{"v0.3.0", "abc", false}, // non-semver latest → don't claim newer
		// Release candidates.
		{"v0.18.0-rc.1", "v0.18.0", true},  // RC users get offered the final
		{"v0.18.0", "v0.18.0-rc.1", false}, // never step back to an RC
		{"v0.17.0", "v0.18.0-rc.1", true},
		{"v0.18.0-rc.1", "v0.18.0-rc.2", true},
		{"v0.18.0-rc.2", "v0.18.0-rc.1", false},
		{"v0.18.0-rc.9", "v0.18.0-rc.10", true}, // numeric, not lexical
		{"v0.18.0-rc.1", "v0.18.0-rc.1", false},
		{"v0.18.0-rc.1", "v0.17.0", false},
		{"0.18.0-rc.1", "v0.18.1", true},
		{"v0.18.0-rc", "v0.18.0-rc.1", true}, // fewer identifiers sort first
		{"v0.18.0-", "v0.18.0", false},       // malformed suffix → not semver
	}
	for _, c := range cases {
		got := IsNewer(c.current, c.latest)
		if got != c.want {
			t.Errorf("IsNewer(%q,%q)=%v, want %v", c.current, c.latest, got, c.want)
		}
	}
}

func TestAssetName(t *testing.T) {
	name := AssetName()
	want := "local-eml-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	if name != want {
		t.Errorf("AssetName=%q want %q", name, want)
	}
}

func TestSwapInPlace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("rename-while-open semantics differ on Windows")
	}
	dir := t.TempDir()
	current := filepath.Join(dir, "bin")
	if err := writeFile(current, "OLD"); err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(dir, ".update-xyz")
	if err := writeFile(next, "NEW"); err != nil {
		t.Fatal(err)
	}
	if err := Swap(current, next); err != nil {
		t.Fatalf("Swap: %v", err)
	}
	got, err := readFile(current)
	if err != nil {
		t.Fatal(err)
	}
	if got != "NEW" {
		t.Errorf("got %q want NEW", got)
	}
}

func writeFile(p, s string) error {
	return os.WriteFile(p, []byte(s), 0o644)
}

func readFile(p string) (string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func TestDownloadVerifiesChecksum(t *testing.T) {
	payload := []byte("new binary bytes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bin":
			_, _ = w.Write(payload)
		case "/SHA256SUMS":
			sum := sha256.Sum256(payload)
			fmt.Fprintf(w, "%x  local-eml-linux-amd64\n%x  other\n", sum, sha256.Sum256([]byte("x")))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()

	sums, err := FetchChecksums(ctx, srv.URL+"/SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	want := sums["local-eml-linux-amd64"]
	if want == "" {
		t.Fatal("checksum for asset not parsed")
	}

	dir := t.TempDir()
	tmp, err := Download(ctx, srv.URL+"/bin", want, int64(len(payload)), dir, nil)
	if err != nil {
		t.Fatalf("matching checksum rejected: %v", err)
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatalf("verified file missing: %v", err)
	}

	if _, err := Download(ctx, srv.URL+"/bin", strings.Repeat("0", 64), int64(len(payload)), dir, nil); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("tampered download must be rejected, got err=%v", err)
	}
	if _, err := Download(ctx, srv.URL+"/bin", want, int64(len(payload))-1, dir, nil); err == nil || !strings.Contains(err.Error(), "exceeds expected size") {
		t.Fatalf("oversized download must be rejected, got err=%v", err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, ".update-*"))
	if len(left) != 1 {
		t.Fatalf("rejected download must be deleted; temp files left: %v", left)
	}
}

func TestDownloadReportsProgress(t *testing.T) {
	payload := []byte(strings.Repeat("local-eml ", 10000))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	sum := sha256.Sum256(payload)
	var last int64
	calls := 0
	tmp, err := Download(context.Background(), srv.URL, fmt.Sprintf("%x", sum), int64(len(payload)), t.TempDir(), func(got int64) {
		if got < last {
			t.Errorf("progress went backwards: %d after %d", got, last)
		}
		last = got
		calls++
	})
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(tmp)
	if calls == 0 || last != int64(len(payload)) {
		t.Fatalf("progress: %d calls, last %d, want %d", calls, last, len(payload))
	}
}

func TestWingetLatest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"name":"0.9.0","type":"dir"},{"name":"0.21.0","type":"dir"},{"name":"0.22.0-rc.1","type":"dir"},{"name":"0.10.1","type":"dir"},{"name":"README.md","type":"file"}]`))
	}))
	defer srv.Close()
	old := wingetManifestsAPI
	wingetManifestsAPI = srv.URL
	defer func() { wingetManifestsAPI = old }()

	got, err := WingetLatest(context.Background())
	if err != nil || got != "v0.21.0" {
		t.Fatalf("WingetLatest = %q, %v; want v0.21.0", got, err)
	}
}
