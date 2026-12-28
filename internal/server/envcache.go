package server

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/jhillyerd/enmime"
	"golang.org/x/sync/singleflight"

	"github.com/hwhang0917/local-eml/internal/parser"
)

// envCache keeps the last few parsed messages. Opening one email in the
// viewer asks for its HTML, then every inline cid: image, then perhaps an
// attachment preview, and each request used to parse the whole .eml again:
// a 6 MB message with 12 inline images was parsed 13 times, about 0.8 s of
// CPU, most of it while the browser fetched the images in parallel. Now
// those requests share one parse; concurrent ones wait for it rather than
// starting their own.
//
// Blobs are named by their SHA-256, so a cached envelope can't go stale; the
// key still carries size and mtime, and every lookup stats the file, so a
// deleted blob is a 404 at once. Callers only read the envelope.
//
// The zero value is ready to use.
type envCache struct {
	mu      sync.Mutex
	entries []envEntry // most recently used first
	flight  singleflight.Group
}

type envEntry struct {
	key  string
	size int64
	env  *enmime.Envelope
	used time.Time
}

const (
	// envCacheEntries is enough for a viewer and an agent reading at once.
	envCacheEntries = 4
	// envCacheBytes bounds the cache by file size. A parsed envelope holds
	// the decoded parts, which take about as much as the file (base64 is
	// larger than what it encodes), so memory stays near this figure.
	envCacheBytes = 64 << 20
	// envCacheTTL drops an entry nobody asked for in a while, so an idle app
	// doesn't keep tens of MB of mail in memory.
	envCacheTTL = 2 * time.Minute
)

// envParse is parser.Open; tests count calls through it.
var envParse = parser.Open

// open returns the parsed message stored at path. os errors come back as
// they are, so callers can tell a missing file apart.
func (c *envCache) open(path string) (*enmime.Envelope, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s\x00%d\x00%d", path, info.Size(), info.ModTime().UnixNano())
	now := time.Now()

	c.mu.Lock()
	for i, e := range c.entries {
		if e.key == key && now.Sub(e.used) < envCacheTTL {
			e.used = now
			copy(c.entries[1:i+1], c.entries[:i])
			c.entries[0] = e
			c.mu.Unlock()
			return e.env, nil
		}
	}
	c.mu.Unlock()

	v, err, _ := c.flight.Do(key, func() (any, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		env, err := envParse(f)
		if err != nil {
			return nil, err
		}
		c.put(envEntry{key: key, size: info.Size(), env: env, used: time.Now()})
		return env, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*enmime.Envelope), nil
}

// put adds e in front, then drops expired entries and the least recently
// used ones until the count and size limits hold. A message larger than the
// budget isn't kept at all; one that fits may push every other entry out.
// The largest messages are the ones a second parse costs most: a 41 MB mail
// takes over a second each time, and the viewer asks for it several times.
func (c *envCache) put(e envEntry) {
	if e.size > envCacheBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := []envEntry{e}
	total := e.size
	for _, old := range c.entries {
		if old.key == e.key || e.used.Sub(old.used) >= envCacheTTL {
			continue
		}
		if len(kept) >= envCacheEntries || total+old.size > envCacheBytes {
			break
		}
		kept = append(kept, old)
		total += old.size
	}
	c.entries = kept
}
