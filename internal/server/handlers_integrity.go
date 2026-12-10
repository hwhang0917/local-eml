package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"

	"github.com/hwhang0917/local-eml/internal/integrity"
	"github.com/hwhang0917/local-eml/internal/store"
)

// IntegrityLastSettingKey keeps the latest finished verification, so the
// Settings page can say when the library was last checked and what it found.
const IntegrityLastSettingKey = "integrity_last"

// integrityRun is the verification in progress, if any. Only one runs at a
// time; a second request while one runs just reports on it.
type integrityRun struct {
	mu      sync.Mutex
	running bool
	done    int
	total   int
}

type integrityStatus struct {
	Running bool `json:"running"`
	Done    int  `json:"done"`
	Total   int  `json:"total"`
	// Last is the latest finished verification, or null if there has been none.
	Last *integrity.Report `json:"last"`
}

func (s *Server) integrityStatus(ctx context.Context) (integrityStatus, error) {
	s.integrity.mu.Lock()
	st := integrityStatus{Running: s.integrity.running, Done: s.integrity.done, Total: s.integrity.total}
	s.integrity.mu.Unlock()
	raw, err := s.Store.GetSetting(ctx, IntegrityLastSettingKey)
	if err != nil || raw == "" {
		return st, err
	}
	var rep integrity.Report
	if err := json.Unmarshal([]byte(raw), &rep); err == nil {
		st.Last = &rep
	}
	return st, nil
}

func (s *Server) handleGetIntegrity(w http.ResponseWriter, r *http.Request) {
	st, err := s.integrityStatus(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleVerifyIntegrity starts re-hashing every message in the background
// and answers at once; the page polls GET /api/integrity for progress.
func (s *Server) handleVerifyIntegrity(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Store.ListIntegrityRows(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.integrity.mu.Lock()
	if !s.integrity.running {
		s.integrity.running, s.integrity.done, s.integrity.total = true, 0, len(rows)
		go s.runIntegrity(rows)
	}
	s.integrity.mu.Unlock()

	st, err := s.integrityStatus(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusAccepted, st)
}

func (s *Server) runIntegrity(rows []store.IntegrityRow) {
	ctx := context.Background()
	rep := integrity.Verify(ctx, rows, s.Importer.Paths.BlobFor, func(done int) {
		s.integrity.mu.Lock()
		s.integrity.done = done
		s.integrity.mu.Unlock()
	})
	slog.Info("library verified",
		slog.Int("total", rep.Total), slog.Int("unchanged", rep.Unchanged),
		slog.Int("changed", rep.Changed), slog.Int("missing", rep.Missing),
		slog.Int("unreadable", rep.Unreadable),
		slog.Duration("took", rep.FinishedAt.Sub(rep.StartedAt)))
	if raw, err := json.Marshal(rep); err == nil {
		if err := s.Store.SetSetting(ctx, IntegrityLastSettingKey, string(raw)); err != nil {
			slog.Error("save verification", slog.String("err", err.Error()))
		}
	}
	s.integrity.mu.Lock()
	s.integrity.running = false
	s.integrity.mu.Unlock()
}
