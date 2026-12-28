package server

import (
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jhillyerd/enmime"

	"github.com/hwhang0917/local-eml/internal/parser"
)

// countParses swaps envParse for a counting wrapper for the rest of the test.
func countParses(t *testing.T) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	prev := envParse
	envParse = func(r io.Reader) (*enmime.Envelope, error) {
		n.Add(1)
		return parser.Open(r)
	}
	t.Cleanup(func() { envParse = prev })
	return &n
}

// The viewer's HTML, image and attachment requests for one message share a
// single parse, even when they arrive together.
func TestEnvCacheParsesOncePerMessage(t *testing.T) {
	parses := countParses(t)
	s, sha := newCIDTestServer(t)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			env, err := s.openEnvelope(sha)
			if err != nil || len(env.Inlines) == 0 {
				t.Errorf("openEnvelope: %v", err)
			}
		}()
	}
	wg.Wait()
	if _, err := s.openEnvelope(sha); err != nil {
		t.Fatal(err)
	}
	if n := parses.Load(); n != 1 {
		t.Errorf("parsed %d times, want 1", n)
	}
}

// A blob that disappears is a 404 at once, not a cached envelope.
func TestEnvCacheMissingBlobIsNotFound(t *testing.T) {
	s, sha := newCIDTestServer(t)
	if _, err := s.openEnvelope(sha); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.Importer.Paths.BlobFor(sha)); err != nil {
		t.Fatal(err)
	}
	_, err := s.openEnvelope(sha)
	if e, ok := err.(*envErr); !ok || e.status != 404 {
		t.Fatalf("err = %v, want a 404 envErr", err)
	}
}

// The cache holds at most envCacheEntries messages, dropping the least
// recently used.
func TestEnvCacheEvictsLeastRecentlyUsed(t *testing.T) {
	parses := countParses(t)
	s, _ := newCIDTestServer(t)
	shas := []string{}
	for _, c := range "bcdef" {
		sha := strings.Repeat(string(c), 64)
		writeBlobAs(t, s.Importer.Paths, sha, cidFixture)
		shas = append(shas, sha)
	}
	for _, sha := range shas { // 5 messages into a 4-entry cache
		if _, err := s.openEnvelope(sha); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.openEnvelope(shas[4]); err != nil { // still cached
		t.Fatal(err)
	}
	if n := parses.Load(); n != 5 {
		t.Fatalf("parses = %d, want 5", n)
	}
	if _, err := s.openEnvelope(shas[0]); err != nil { // evicted
		t.Fatal(err)
	}
	if n := parses.Load(); n != 6 {
		t.Errorf("parses = %d, want 6 after reopening the evicted message", n)
	}
}

// A message that fits the budget is kept even when it takes nearly all of
// it, at the cost of the other entries; one over the budget is not.
func TestEnvCacheKeepsAMessageUpToTheWholeBudget(t *testing.T) {
	var c envCache
	now := time.Now()
	c.put(envEntry{key: "small", size: 1 << 20, used: now})
	c.put(envEntry{key: "large", size: envCacheBytes - 1, used: now})
	c.put(envEntry{key: "too large", size: envCacheBytes + 1, used: now})

	if len(c.entries) != 1 || c.entries[0].key != "large" {
		t.Errorf("entries = %+v, want only the large one", c.entries)
	}
}
