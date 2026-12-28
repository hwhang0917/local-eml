package server

import (
	"context"
	"errors"
	"fmt"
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
	// Block is read only for the "delete" action: imports and syncs then skip
	// the deleted messages instead of bringing them back.
	Block bool `json:"block"`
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

// bulkAction applies one action to the given messages.
type bulkAction func(s *Server, ctx context.Context, shas []string, p bulkPayload) (bulkResult, error)

var bulkActions = map[string]bulkAction{
	bulkRead:     markRead(true),
	bulkUnread:   markRead(false),
	bulkCategory: setCategory,
	bulkDelete:   deleteEmails,
}

// handleBulkEmails applies one action to many messages: the library's
// checkbox selection. Shas that no longer exist are skipped, not errors.
func (s *Server) handleBulkEmails(w http.ResponseWriter, r *http.Request) {
	var p bulkPayload
	if !decodeJSON(w, r, &p) {
		return
	}
	apply, known := bulkActions[p.Action]
	if !known {
		http.Error(w, `action must be "read", "unread", "delete" or "category"`, http.StatusBadRequest)
		return
	}
	shas, ok := s.bulkTargets(w, r, p)
	if !ok {
		return
	}
	if len(shas) == 0 { // only an empty folder lists none
		writeJSON(w, http.StatusOK, bulkResult{})
		return
	}
	res, err := apply(s, r.Context(), shas, p)
	if errors.Is(err, store.ErrCategoryNotFound) {
		http.Error(w, "unknown category", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// bulkTargets returns the messages a bulk request acts on: a folder's mail,
// or the listed shas widened to their threads when asked. On a bad request
// it has already written the error, so the caller just returns.
func (s *Server) bulkTargets(w http.ResponseWriter, r *http.Request, p bulkPayload) ([]string, bool) {
	if p.FolderID != 0 {
		return s.folderTargets(w, r, p)
	}
	if len(p.SHA256s) == 0 || len(p.SHA256s) > maxBulkSHAs {
		http.Error(w, fmt.Sprintf("sha256s must list 1 to %d messages", maxBulkSHAs), http.StatusBadRequest)
		return nil, false
	}
	if !allValidSHAs(p.SHA256s) {
		http.Error(w, "invalid sha", http.StatusBadRequest)
		return nil, false
	}
	if !p.Threads {
		return p.SHA256s, true
	}
	shas, err := s.Store.ExpandThreads(r.Context(), p.SHA256s)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, false
	}
	return shas, true
}

// folderTargets lists every message the folder view shows for p.FolderID.
// Threads are ignored: the folder already names every message.
func (s *Server) folderTargets(w http.ResponseWriter, r *http.Request, p bulkPayload) ([]string, bool) {
	if len(p.SHA256s) > 0 || p.Action == bulkDelete {
		http.Error(w, "folder_id goes without sha256s, and not with delete", http.StatusBadRequest)
		return nil, false
	}
	shas, err := s.Store.FolderSHAs(r.Context(), p.FolderID)
	if errors.Is(err, store.ErrFolderNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return nil, false
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, false
	}
	return shas, true
}

func allValidSHAs(shas []string) bool {
	for _, sha := range shas {
		if !validSHA(sha) {
			return false
		}
	}
	return true
}

func markRead(read bool) bulkAction {
	return func(s *Server, ctx context.Context, shas []string, _ bulkPayload) (bulkResult, error) {
		affected, changed, err := s.Store.SetEmailsRead(ctx, shas, read)
		return bulkResult{Affected: affected, Changed: changed}, err
	}
}

func setCategory(s *Server, ctx context.Context, shas []string, p bulkPayload) (bulkResult, error) {
	affected, previous, err := s.Store.SetEmailsCategory(ctx, shas, p.CategoryID)
	return bulkResult{Affected: affected, Previous: previous}, err
}

func deleteEmails(s *Server, ctx context.Context, shas []string, p bulkPayload) (bulkResult, error) {
	deleted, err := s.Store.DeleteEmailsBySHA(ctx, shas, p.Block)
	if err != nil {
		return bulkResult{}, err
	}
	// Rows go first so a failed file removal leaves an unreferenced blob,
	// never a row pointing at nothing.
	for _, sha := range deleted {
		if err := os.Remove(s.Importer.Paths.BlobFor(sha)); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("delete email blob", slog.String("sha256", sha), slog.Any("err", err))
		}
	}
	slog.Info("bulk deleted emails", slog.Int("count", len(deleted)), slog.Bool("blocked", p.Block))
	return bulkResult{Affected: int64(len(deleted))}, nil
}
