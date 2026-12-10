package netguard

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// outboundPattern matches the ways Go code opens a connection of its own.
// Anything that matches outside this package bypasses Offline mode.
var outboundPattern = regexp.MustCompile(
	`http\.Client\{|http\.DefaultClient|http\.DefaultTransport|` +
		`http\.(Get|Post|Head|PostForm)\(|` +
		`net\.Dial|net\.Dialer\{|tls\.Dial|` +
		`imapclient\.Dial|config\.LoadDefaultConfig|` +
		`smtp\.|websocket\.`)

// allowed lists the files that may match, and why each still goes through
// this package. Adding a line here is a promise that the new code does.
var allowed = map[string]string{
	"internal/importer/source_imap.go": "dialIMAP sets opts.Dialer = netguard.Dialer before every imapclient.Dial*",
	"internal/importer/source_s3.go":   "NewS3Client passes config.WithHTTPClient(netguard.Client(0))",
}

// TestNoOutboundConnectionsOutsideNetguard fails when a file outside this
// package opens a network connection without going through it. The docs
// page "Network connections" lists every connection the app makes; a new
// one needs a line there too.
func TestNoOutboundConnectionsOutsideNetguard(t *testing.T) {
	root := filepath.Join("..", "..")
	var bad []string
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if strings.HasPrefix(rel, "internal/netguard/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(src), "\n") {
				code := line
				if c := strings.Index(code, "//"); c >= 0 {
					code = code[:c]
				}
				if !outboundPattern.MatchString(code) {
					continue
				}
				if _, ok := allowed[rel]; ok && strings.Contains(string(src), "netguard.") {
					continue
				}
				bad = append(bad, rel+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(bad) > 0 {
		t.Errorf("network connections that bypass internal/netguard (Offline mode can't stop them):\n  %s\n"+
			"Build the client with netguard.Client, netguard.Dialer or netguard.LoopbackClient, "+
			"and list the connection on the docs page docs/site/network.md.",
			strings.Join(bad, "\n  "))
	}
	for f := range allowed {
		if _, err := os.Stat(filepath.Join(root, f)); err != nil {
			t.Errorf("allowed file %s is gone; drop it from the list", f)
		}
	}
}
