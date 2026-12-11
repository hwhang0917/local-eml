package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/hwhang0917/local-eml/internal/japanese"
	"github.com/hwhang0917/local-eml/internal/netguard"
)

// The Japanese pack: a dictionary the user downloads from Settings → Search
// so by:sound can read kanji (tokyo finds 東京). Downloading, adding readings
// to the mail already there and to mail that arrives later, and removing it
// all happen here; the reading itself is package japanese and the column is
// store.BackfillJapanese.
//
// The dictionary takes about 90 MB of memory, so it is loaded only while
// readings are being written and dropped as soon as none are left.

// japaneseRun is the pack's background work. At most one download and one
// indexing pass run at a time.
type japaneseRun struct {
	mu sync.Mutex
	// ctx outlives requests; StartJapanese sets it to the server's.
	ctx context.Context

	downloading bool
	received    int64
	stopDL      context.CancelFunc

	indexing bool
	done     int
	total    int
	again    bool // more mail came in during a pass
	stopIdx  context.CancelFunc

	// err is the last failure, shown until the next attempt.
	err string

	// load replaces japanese.Load in tests.
	load func(path string) (*japanese.Reader, error)
}

type japaneseStatus struct {
	// Available is false where nothing can be downloaded (the demo).
	Available   bool   `json:"available"`
	Installed   bool   `json:"installed"`
	Version     string `json:"version"`
	Size        int64  `json:"size"`
	Downloading bool   `json:"downloading"`
	Received    int64  `json:"received"`
	Indexing    bool   `json:"indexing"`
	Done        int    `json:"done"`
	Total       int    `json:"total"`
	// Read is how many messages have a Japanese reading.
	Read  int    `json:"read"`
	Error string `json:"error,omitempty"`
}

func (s *Server) packsDir() string { return s.Importer.Paths.Packs() }

func (s *Server) japaneseStatus(ctx context.Context) (japaneseStatus, error) {
	j := &s.japanese
	j.mu.Lock()
	st := japaneseStatus{
		Available:   !s.Demo,
		Version:     japanese.PackVersion,
		Size:        japanese.PackSize,
		Downloading: j.downloading,
		Received:    j.received,
		Indexing:    j.indexing,
		Done:        j.done,
		Total:       j.total,
		Error:       j.err,
	}
	j.mu.Unlock()
	st.Installed = japanese.Installed(s.packsDir())
	if st.Installed && !st.Indexing {
		n, err := s.Store.JapaneseRead(ctx)
		if err != nil {
			return st, err
		}
		st.Read = n
	}
	return st, nil
}

// StartJapanese adds readings to any mail still without them, if the pack is
// installed. Call it once at startup; ctx ends the background work.
func (s *Server) StartJapanese(ctx context.Context) {
	s.japanese.mu.Lock()
	s.japanese.ctx = ctx
	s.japanese.mu.Unlock()
	s.kickJapanese()
}

func (s *Server) japaneseCtx() context.Context {
	if s.japanese.ctx != nil {
		return s.japanese.ctx
	}
	return context.Background()
}

// kickJapanese starts an indexing pass, or asks the running one to look
// again when it finishes. It does nothing without the pack.
func (s *Server) kickJapanese() {
	if !japanese.Installed(s.packsDir()) {
		return
	}
	j := &s.japanese
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.indexing {
		j.again = true
		return
	}
	ctx, cancel := context.WithCancel(s.japaneseCtx())
	j.indexing, j.again, j.done, j.total, j.stopIdx = true, false, 0, 0, cancel
	go s.indexJapanese(ctx, cancel)
}

func (s *Server) indexJapanese(ctx context.Context, cancel context.CancelFunc) {
	defer cancel()
	if s.japanesePasses(ctx) {
		// The dictionary is unreachable now; hand its memory back to the OS
		// rather than wait for the next collection.
		debug.FreeOSMemory()
	}
}

// japanesePasses writes readings until none are missing, loading the
// dictionary on first need, and reports whether it loaded it.
func (s *Server) japanesePasses(ctx context.Context) (loaded bool) {
	j := &s.japanese
	var rd *japanese.Reader
	for {
		pending, err := s.Store.JapanesePending(ctx)
		if err == nil && pending > 0 {
			if rd == nil {
				start := time.Now()
				load := japanese.Load
				if j.load != nil {
					load = j.load
				}
				rd, err = load(japanese.Path(s.packsDir()))
				if err == nil {
					slog.Info("japanese dictionary loaded", "took", time.Since(start).Round(time.Millisecond))
				}
			}
			if err == nil {
				j.mu.Lock()
				j.done, j.total = 0, pending
				j.mu.Unlock()
				start := time.Now()
				var n int
				n, err = s.Store.BackfillJapanese(ctx, rd, func(done int) {
					j.mu.Lock()
					j.done = done
					j.mu.Unlock()
				})
				if n > 0 {
					slog.Info("japanese readings added", "rows", n, "took", time.Since(start).Round(time.Millisecond))
				}
			}
		}
		j.mu.Lock()
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("japanese readings", "err", err)
			j.err = err.Error()
		}
		if err == nil && j.again && ctx.Err() == nil {
			j.again = false
			j.mu.Unlock()
			continue
		}
		j.indexing, j.again, j.stopIdx = false, false, nil
		j.mu.Unlock()
		return rd != nil
	}
}

// POST /api/search/japanese downloads the pack, then adds readings. It
// answers at once; the page polls GET /api/search-settings for progress.
func (s *Server) handleInstallJapanese(w http.ResponseWriter, r *http.Request) {
	if err := netguard.Check(); err != nil {
		http.Error(w, offlineMessage, http.StatusConflict)
		return
	}
	j := &s.japanese
	j.mu.Lock()
	if !j.downloading && !japanese.Installed(s.packsDir()) {
		ctx, cancel := context.WithCancel(s.japaneseCtx())
		j.downloading, j.received, j.err, j.stopDL = true, 0, "", cancel
		go s.downloadJapanese(ctx, cancel)
	}
	j.mu.Unlock()
	s.writeJapaneseStatus(w, r, http.StatusAccepted)
}

func (s *Server) downloadJapanese(ctx context.Context, cancel context.CancelFunc) {
	defer cancel()
	j := &s.japanese
	start := time.Now()
	err := japanese.Download(ctx, s.packsDir(), func(got int64) {
		j.mu.Lock()
		j.received = got
		j.mu.Unlock()
	})
	j.mu.Lock()
	j.downloading, j.stopDL = false, nil
	switch {
	case errors.Is(err, context.Canceled):
	case err != nil:
		slog.Warn("japanese pack download", "err", err)
		j.err = err.Error()
	default:
		slog.Info("japanese pack installed", "pack", japanese.PackVersion, "took", time.Since(start).Round(time.Millisecond))
	}
	j.mu.Unlock()
	if err == nil {
		s.kickJapanese()
	}
}

// stopJapaneseDownload cancels a download in progress, if any.
func (s *Server) stopJapaneseDownload() {
	s.japanese.mu.Lock()
	if s.japanese.stopDL != nil {
		s.japanese.stopDL()
	}
	s.japanese.mu.Unlock()
}

// DELETE /api/search/japanese/download cancels a download.
func (s *Server) handleCancelJapanese(w http.ResponseWriter, r *http.Request) {
	s.stopJapaneseDownload()
	s.waitJapanese(func(j *japaneseRun) bool { return !j.downloading })
	s.writeJapaneseStatus(w, r, http.StatusOK)
}

// DELETE /api/search/japanese removes the pack and every Japanese reading.
// Mail is untouched.
func (s *Server) handleRemoveJapanese(w http.ResponseWriter, r *http.Request) {
	j := &s.japanese
	j.mu.Lock()
	if j.stopDL != nil {
		j.stopDL()
	}
	if j.stopIdx != nil {
		j.stopIdx()
	}
	j.mu.Unlock()
	s.waitJapanese(func(j *japaneseRun) bool { return !j.downloading && !j.indexing })
	if err := japanese.Remove(s.packsDir()); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.Store.ClearJapanese(r.Context()); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	j.mu.Lock()
	j.err = ""
	j.mu.Unlock()
	slog.Info("japanese pack removed")
	s.writeJapaneseStatus(w, r, http.StatusOK)
}

// waitJapanese waits briefly for cancelled work to wind down, so the answer
// shows the state after it.
func (s *Server) waitJapanese(stopped func(*japaneseRun) bool) {
	for range 100 {
		s.japanese.mu.Lock()
		ok := stopped(&s.japanese)
		s.japanese.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *Server) writeJapaneseStatus(w http.ResponseWriter, r *http.Request, code int) {
	st, err := s.japaneseStatus(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, code, st)
}
