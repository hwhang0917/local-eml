package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/hwhang0917/local-eml/internal/ziplist"
)

// handleZipEntries lists what's inside a zip attachment, read from the
// archive's table of contents: nothing is extracted, so password-protected
// archives list fine (their files are marked encrypted). An archive whose
// table of contents can't be read answers 422.
func (s *Server) handleZipEntries(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	idx, err := strconv.Atoi(chi.URLParam(r, "idx"))
	if err != nil {
		http.Error(w, "invalid index", http.StatusBadRequest)
		return
	}
	if s.refuseIfFlagged(w, r, sha) {
		return
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return
	}
	if idx < 0 || idx >= len(env.Attachments) {
		http.Error(w, "out of range", http.StatusNotFound)
		return
	}
	list, err := ziplist.List(env.Attachments[idx].Content)
	if err != nil {
		http.Error(w, "not a readable zip archive", http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
