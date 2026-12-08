package server

import "net/http"

// handleFolderTree serves the folder view's sidebar: every account and
// imported file with its folders and counts, plus the Unsorted count.
func (s *Server) handleFolderTree(w http.ResponseWriter, r *http.Request) {
	tree, err := s.Store.FolderTree(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, tree)
}
