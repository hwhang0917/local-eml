package server

import (
	"errors"
	"log/slog"
	"net/http"
	"os"

	"github.com/hwhang0917/local-eml/internal/store"
)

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

// handleRenameFolder sets the name the folder view shows for a folder, or
// for a whole account or file when the id is its top folder. An empty label
// goes back to the original name. Only the library's bookkeeping changes:
// the imported file and the mail server keep their names.
func (s *Server) handleRenameFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	err := s.Store.RenameFolder(r.Context(), id, body.Label)
	if errors.Is(err, store.ErrFolderNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteFolder removes an imported file's folder (with its subfolders
// and the mail only they hold) from the library. Messages also filed
// elsewhere stay; accounts answer 409, since their next sync would bring
// everything back. The imported file itself is never touched.
func (s *Server) handleDeleteFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	res, err := s.Store.DeleteFolder(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrFolderNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	case errors.Is(err, store.ErrFolderIsAccount):
		http.Error(w, err.Error(), http.StatusConflict)
		return
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Rows went first, as in a bulk delete, so a failed file removal leaves
	// an unreferenced blob, never a row pointing at nothing.
	for _, sha := range res.Deleted {
		if err := os.Remove(s.Importer.Paths.BlobFor(sha)); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("delete email blob", slog.String("sha256", sha), slog.Any("err", err))
		}
	}
	slog.Info("deleted folder", slog.Int64("folder", id), slog.Int("emails", len(res.Deleted)),
		slog.Int64("kept", res.Kept), slog.Int64("folders", res.Folders))
	writeJSON(w, http.StatusOK, struct {
		Deleted int   `json:"deleted"`
		Kept    int64 `json:"kept"`
		Folders int64 `json:"folders"`
	}{len(res.Deleted), res.Kept, res.Folders})
}
