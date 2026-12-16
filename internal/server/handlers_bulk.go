package server

import (
	"errors"
	"log/slog"
	"net/http"
	"os"

	"github.com/hwhang0917/local-eml/internal/store"
)

// maxBulkSHAs bounds one bulk request. A page lists at most 500 rows; the
// headroom is for clients that select across a couple of pages.
const maxBulkSHAs = 2000

const (
	bulkRead   = "read"
	bulkUnread = "unread"
	bulkDelete = "delete"
	// bulkCategory sets CategoryID on every message, or clears the category
	// when it is null.
	bulkCategory = "category"
)

type bulkPayload struct {
	Action  string   `json:"action"`
	SHA256s []string `json:"sha256s"`
	// Threads widens each sha to its whole conversation, for rows the
	// library shows grouped.
	Threads bool `json:"threads"`
	// FolderID, instead of SHA256s, acts on every message the folder view
	// lists for that folder (its own mail; the whole account or file for a
	// top folder), however many. Not for delete: that is DELETE
	// /api/folders/{id}, which also handles mail filed in two places.
	FolderID int64 `json:"folder_id"`
	// CategoryID is read only for the "category" action; null clears.
	CategoryID *int64 `json:"category_id"`
}

type bulkResult struct {
	Affected int64 `json:"affected"`
	// Changed lists the messages a read or unread action actually flipped.
	// Undo flips exactly these back; the rest already had that state.
	Changed []string `json:"changed,omitempty"`
	// Previous groups the messages a category action actually changed by the
	// category each had before, for undo.
	Previous []store.PriorCategory `json:"previous,omitempty"`
}

// handleBulkEmails applies one action to many messages: the library's
// checkbox selection. Shas that no longer exist are skipped, not errors.
func (s *Server) handleBulkEmails(w http.ResponseWriter, r *http.Request) {
	var p bulkPayload
	if !decodeJSON(w, r, &p) {
		return
	}
	switch p.Action {
	case bulkRead, bulkUnread, bulkDelete, bulkCategory:
	default:
		http.Error(w, `action must be "read", "unread", "delete" or "category"`, http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	if p.FolderID != 0 {
		if len(p.SHA256s) > 0 || p.Action == bulkDelete {
			http.Error(w, "folder_id goes without sha256s, and not with delete", http.StatusBadRequest)
			return
		}
		shas, err := s.Store.FolderSHAs(ctx, p.FolderID)
		if errors.Is(err, store.ErrFolderNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		p.SHA256s, p.Threads = shas, false
		if len(shas) == 0 {
			writeJSON(w, http.StatusOK, bulkResult{})
			return
		}
	} else if len(p.SHA256s) == 0 || len(p.SHA256s) > maxBulkSHAs {
		http.Error(w, "sha256s must list 1 to 2000 messages", http.StatusBadRequest)
		return
	}
	for _, sha := range p.SHA256s {
		if !validSHA(sha) {
			http.Error(w, "invalid sha", http.StatusBadRequest)
			return
		}
	}

	shas := p.SHA256s
	if p.Threads {
		var err error
		if shas, err = s.Store.ExpandThreads(ctx, shas); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	var res bulkResult
	switch p.Action {
	case bulkRead, bulkUnread:
		var err error
		if res.Affected, res.Changed, err = s.Store.SetEmailsRead(ctx, shas, p.Action == bulkRead); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	case bulkCategory:
		var err error
		res.Affected, res.Previous, err = s.Store.SetEmailsCategory(ctx, shas, p.CategoryID)
		if errors.Is(err, store.ErrCategoryNotFound) {
			http.Error(w, "unknown category", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	case bulkDelete:
		deleted, err := s.Store.DeleteEmailsBySHA(ctx, shas)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Rows go first so a failed file removal leaves an unreferenced blob,
		// never a row pointing at nothing.
		for _, sha := range deleted {
			if err := os.Remove(s.Importer.Paths.BlobFor(sha)); err != nil && !errors.Is(err, os.ErrNotExist) {
				slog.Warn("delete email blob", slog.String("sha256", sha), slog.Any("err", err))
			}
		}
		res.Affected = int64(len(deleted))
		slog.Info("bulk deleted emails", slog.Int64("count", res.Affected))
	}
	writeJSON(w, http.StatusOK, res)
}
