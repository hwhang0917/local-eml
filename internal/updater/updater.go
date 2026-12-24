// Package updater checks GitHub for newer Local Eml releases and replaces the
// running binary in place. Before an update is downloaded, its SHA-256 from the
// release's SHA256SUMS file must appear in a Sigstore-signed build provenance
// statement from release.yml for that tag (attest.go); the download is then
// checked against that SHA-256 before being swapped over the live executable.
// On Linux and macOS the swap uses os.Rename, which is atomic even while the binary is
// mapped — the kernel keeps the old inode alive for the running process and
// the next launch picks up the new file. On Windows the live binary can't be
// overwritten while open, so we rename the old one aside first.
//
// The package never restarts the process itself; the caller decides when to
// exit (typically after telling the service manager to bring us back up).
package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/netguard"
)

const (
	releasesAPI    = "https://api.github.com/repos/hwhang0917/local-eml/releases/latest"
	checksumsName  = "SHA256SUMS"
	httpUserAgent  = "local-eml-updater"
	httpListMaxAge = 30 * time.Second
	httpDLTimeout  = 5 * time.Minute
	// maxSmallBody caps httpGet responses; SHA256SUMS is a few hundred bytes.
	maxSmallBody = 1 << 20
)

type Release struct {
	Tag    string  `json:"tag_name"`
	URL    string  `json:"html_url"`
	Body   string  `json:"body"`
	Assets []Asset `json:"assets"`
}

type Asset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

// LatestRelease returns the latest published Local Eml release on GitHub.
func LatestRelease(ctx context.Context) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", httpUserAgent)

	client := netguard.Client(httpListMaxAge)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases api: %s", res.Status)
	}
	var rel Release
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode release: %w", err)
	}
	return &rel, nil
}

// IsNewer reports whether latestTag is strictly greater than currentTag in
// semver order. Either input may carry a leading "v". A pre-release suffix
// ("0.18.0-rc.1") sorts below its release, so someone running an RC is offered
// the final 0.18.0, and rc.2 is newer than rc.1. Non-semver inputs (e.g. "dev"
// during a development build) return false so the caller treats "I'm not sure"
// the same as "no update available."
func IsNewer(currentTag, latestTag string) bool {
	cv, ok1 := parseSemver(currentTag)
	lv, ok2 := parseSemver(latestTag)
	if !ok1 || !ok2 {
		return false
	}
	return compareSemver(lv, cv) > 0
}

type semver struct {
	core [3]int
	pre  []string // dot-separated pre-release identifiers; nil for a release
}

func parseSemver(tag string) (semver, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(tag), "v")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i] // build metadata never affects precedence
	}
	var v semver
	if i := strings.IndexByte(s, '-'); i >= 0 {
		v.pre = strings.Split(s[i+1:], ".")
		s = s[:i]
		for _, id := range v.pre {
			if id == "" {
				return semver{}, false
			}
		}
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semver{}, false
		}
		v.core[i] = n
	}
	return v, true
}

// compareSemver returns -1, 0 or 1 following semver 2.0.0 precedence.
func compareSemver(a, b semver) int {
	for i := range a.core {
		if a.core[i] != b.core[i] {
			return cmpInt(a.core[i], b.core[i])
		}
	}
	switch {
	case a.pre == nil && b.pre == nil:
		return 0
	case a.pre == nil:
		return 1 // 0.18.0 > 0.18.0-rc.1
	case b.pre == nil:
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		if c := comparePreID(a.pre[i], b.pre[i]); c != 0 {
			return c
		}
	}
	return cmpInt(len(a.pre), len(b.pre))
}

func comparePreID(a, b string) int {
	an, aErr := strconv.Atoi(a)
	bn, bErr := strconv.Atoi(b)
	switch {
	case aErr == nil && bErr == nil:
		return cmpInt(an, bn) // rc.10 > rc.9
	case aErr == nil:
		return -1 // numeric identifiers sort below alphanumeric ones
	case bErr == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// AssetName returns the expected binary asset name for the running OS/arch.
func AssetName() string {
	name := fmt.Sprintf("local-eml-%s-%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// FindAsset returns the asset matching the running platform plus the SHA256SUMS
// asset, or an error explaining which one is missing.
func (r *Release) FindAsset() (binary, checksums *Asset, err error) {
	want := AssetName()
	for i, a := range r.Assets {
		switch a.Name {
		case want:
			binary = &r.Assets[i]
		case checksumsName:
			checksums = &r.Assets[i]
		}
	}
	if binary == nil {
		return nil, nil, fmt.Errorf("no asset %q in release %s", want, r.Tag)
	}
	if checksums == nil {
		return nil, nil, fmt.Errorf("no %s in release %s", checksumsName, r.Tag)
	}
	return binary, checksums, nil
}

// FetchChecksums downloads and parses a SHA256SUMS file ("sha  name" per line).
func FetchChecksums(ctx context.Context, url string) (map[string]string, error) {
	body, err := httpGet(ctx, url, 30*time.Second)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		out[fields[1]] = strings.ToLower(fields[0])
	}
	return out, nil
}

// Download fetches url into a temp file beside targetDir, verifies its size
// against expectedSize (the release API's Asset.Size) and its SHA256 against
// expectedSHA (lowercase hex), and returns the path of the verified temp file.
// The size cap stops an oversized response from filling the disk before the
// hash check can reject it. The caller owns deletion on failure (Swap handles
// it on success). onProgress, when not nil, is called with the bytes received
// so far as the download goes.
func Download(ctx context.Context, url, expectedSHA string, expectedSize int64, targetDir string, onProgress func(received int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", httpUserAgent)
	client := netguard.Client(httpDLTimeout)
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", url, res.Status)
	}
	f, err := os.CreateTemp(targetDir, ".update-*")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	h := sha256.New()
	var w io.Writer = io.MultiWriter(f, h)
	if onProgress != nil {
		w = &progressWriter{w: w, report: onProgress}
	}
	n, err := io.Copy(w, io.LimitReader(res.Body, expectedSize+1))
	if err == nil && n > expectedSize {
		err = fmt.Errorf("download exceeds expected size of %d bytes", expectedSize)
	}
	if err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, expectedSHA) {
		os.Remove(tmp)
		return "", fmt.Errorf("checksum mismatch: got %s, want %s", got, expectedSHA)
	}
	return tmp, nil
}

// progressWriter reports the running byte count after each write.
type progressWriter struct {
	w      io.Writer
	n      int64
	report func(int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.n += int64(n)
	p.report(p.n)
	return n, err
}

// Swap replaces currentPath with newPath using the platform's best strategy.
// On success the old binary is removed (Linux/macOS via in-place rename) or
// renamed aside as currentPath+".old" (Windows). The new file ends up with
// mode 0755 so the OS can execute it after restart.
func Swap(currentPath, newPath string) error {
	if err := os.Chmod(newPath, 0o755); err != nil {
		return fmt.Errorf("chmod new: %w", err)
	}
	if runtime.GOOS == "windows" {
		backup := currentPath + ".old"
		_ = os.Remove(backup) // residue from a prior update
		if err := os.Rename(currentPath, backup); err != nil {
			return fmt.Errorf("rename current to backup: %w", err)
		}
		if err := os.Rename(newPath, currentPath); err != nil {
			// Try to undo so we don't leave the user with no binary at all.
			_ = os.Rename(backup, currentPath)
			return fmt.Errorf("rename new to current: %w", err)
		}
		return nil
	}
	if err := os.Rename(newPath, currentPath); err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}

// bundleBinDir is where a macOS .app keeps its executable.
const bundleBinDir = ".app/Contents/MacOS/"

// Reseal re-signs the .app that path lives in, if any. Swapping the binary
// breaks the bundle's ad-hoc seal; codesign ships with macOS, so restoring it
// is cheap. Elsewhere, or outside a bundle, it does nothing.
func Reseal(path string) error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	i := strings.Index(path, bundleBinDir)
	if i < 0 {
		return nil
	}
	app := path[:i+len(".app")]
	out, err := exec.Command("codesign", "--force", "--sign", "-", app).CombinedOutput()
	if err != nil {
		return fmt.Errorf("codesign %s: %w: %s", app, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// CurrentBinary returns the absolute path of the running binary. Resolves
// symlinks so the swap targets the real on-disk file, not a launcher link.
func CurrentBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return exe, nil
	}
	return resolved, nil
}

func httpGet(ctx context.Context, url string, timeout time.Duration) ([]byte, error) {
	return httpGetWith(ctx, url, timeout, nil)
}

var errNotFound = errors.New("404 Not Found")

// httpGetWith is httpGet with a hook to set extra request headers.
func httpGetWith(ctx context.Context, url string, timeout time.Duration, prep func(*http.Request)) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", httpUserAgent)
	if prep != nil {
		prep(req)
	}
	client := netguard.Client(timeout)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("GET %s: %w", url, errNotFound)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSmallBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxSmallBody {
		return nil, fmt.Errorf("GET %s: response exceeds %d bytes", url, maxSmallBody)
	}
	return body, nil
}

// ErrNotInService is returned by Install handlers when the caller is running
// outside a managed service, so a graceful self-restart isn't available.
var ErrNotInService = errors.New("not running as a managed service; cannot self-restart")
