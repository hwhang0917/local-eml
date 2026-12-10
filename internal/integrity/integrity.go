// Package integrity checks that every message in the library is still the
// exact file that was imported.
//
// A message is stored under the SHA-256 of its bytes (eml/<sha256>.eml), and
// that hash is also its key in the database, so the hash recorded at import
// is the file's own name. Verifying a library means hashing each file again
// and comparing: a match proves the message has not changed by a single byte
// since it was imported.
package integrity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hwhang0917/local-eml/internal/store"
)

// Status of one message.
const (
	Unchanged = "unchanged"
	// Changed: the file's bytes no longer hash to the name it was stored under.
	Changed = "changed"
	// Missing: the database lists the message but its file is gone.
	Missing = "missing"
	// Unreadable: the file is there but could not be read (permissions, I/O).
	Unreadable = "unreadable"
)

// MaxListed caps how many problem messages a report names. The counts are
// always complete.
const MaxListed = 200

// Problem names one message that did not verify.
type Problem struct {
	SHA256  string `json:"sha256"`
	Subject string `json:"subject"`
	From    string `json:"from"`
	Status  string `json:"status"`
	// Actual is the hash the file has now, for a changed message.
	Actual string `json:"actual,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Report is the outcome of one verification.
type Report struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Total      int       `json:"total"`
	Unchanged  int       `json:"unchanged"`
	Changed    int       `json:"changed"`
	Missing    int       `json:"missing"`
	Unreadable int       `json:"unreadable"`
	// Problems lists up to MaxListed messages that did not verify.
	Problems []Problem `json:"problems"`
	// Cancelled is set when the run stopped before checking every message;
	// the counts then cover only the messages checked.
	Cancelled bool `json:"cancelled,omitempty"`
}

// OK reports whether every message checked is unchanged.
func (r Report) OK() bool {
	return r.Changed == 0 && r.Missing == 0 && r.Unreadable == 0
}

// Check hashes the file at path and compares it with sha, the hash it was
// stored under. It returns the status and, for a changed file, the hash the
// file has now.
func Check(path, sha string) (status, actual string, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Missing, "", nil
	}
	if err != nil {
		return Unreadable, "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return Unreadable, "", err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != sha {
		return Changed, got, nil
	}
	return Unchanged, "", nil
}

// Verify checks every row. blobFor maps a hash to its file. progress, if not
// nil, is called with the number of messages checked so far; calls may come
// from several goroutines but never run at the same time.
func Verify(ctx context.Context, rows []store.IntegrityRow, blobFor func(sha string) string, progress func(done int)) Report {
	rep := Report{StartedAt: time.Now(), Total: len(rows), Problems: []Problem{}}

	// Reading is the slow part; a few readers keep an SSD busy without
	// flooding a spinning disk or a network share.
	workers := min(runtime.NumCPU(), 4)
	jobs := make(chan int)
	var (
		mu   sync.Mutex
		done atomic.Int64
		wg   sync.WaitGroup
	)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				r := rows[i]
				status, actual, err := Check(blobFor(r.SHA256), r.SHA256)
				mu.Lock()
				switch status {
				case Unchanged:
					rep.Unchanged++
				case Changed:
					rep.Changed++
				case Missing:
					rep.Missing++
				case Unreadable:
					rep.Unreadable++
				}
				if status != Unchanged && len(rep.Problems) < MaxListed {
					p := Problem{SHA256: r.SHA256, Subject: r.Subject, From: r.From, Status: status, Actual: actual}
					if err != nil {
						p.Error = err.Error()
					}
					rep.Problems = append(rep.Problems, p)
				}
				n := int(done.Add(1))
				if progress != nil {
					progress(n)
				}
				mu.Unlock()
			}
		}()
	}

feed:
	for i := range rows {
		select {
		case jobs <- i:
		case <-ctx.Done():
			rep.Cancelled = true
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	rep.FinishedAt = time.Now()
	return rep
}
