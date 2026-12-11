package server

import (
	"net/http"
)

// Settings → Search. The "N more by pronunciation" line under the results is
// always offered: it only appears when a search could find more, and one click
// takes it back, so there is nothing to switch off. A "search_sound" value
// left by an older version is ignored.

type searchSettings struct {
	// Japanese is the optional reading pack.
	Japanese *japaneseStatus `json:"japanese"`
}

func (s *Server) handleGetSearchSettings(w http.ResponseWriter, r *http.Request) {
	ja, err := s.japaneseStatus(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, searchSettings{Japanese: &ja})
}
