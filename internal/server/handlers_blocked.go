package server

import (
	"log/slog"
	"net/http"
)

type blockedCount struct {
	Count int64 `json:"count"`
}

// handleGetBlockedEmails counts the deleted messages imports skip. There is
// nothing to list: only their hashes are kept.
func (s *Server) handleGetBlockedEmails(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.CountBlockedEmails(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, blockedCount{n})
}

// handleClearBlockedEmails forgets them all, so a later import can bring
// those messages back. It answers with how many were forgotten.
func (s *Server) handleClearBlockedEmails(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.UnblockAllEmails(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info("cleared blocked emails", slog.Int64("count", n))
	writeJSON(w, http.StatusOK, blockedCount{n})
}
