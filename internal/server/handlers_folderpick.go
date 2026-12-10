package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/folderpick"
)

// pickFolder is the OS folder window; a test swaps it out.
var pickFolder = folderpick.Pick

// folderPickerAvailable is whether this computer can show it.
var folderPickerAvailable = folderpick.Available

// GET /api/folder-picker
//
// Whether Browse buttons should show: the server can open the operating
// system's folder window for the person at this computer.
func (s *Server) handleFolderPickerState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"available": !s.Demo && folderPickerAvailable(s.RunningInteractive)})
}

// POST /api/folder-picker  {"title", "start"}
//
// Opens the folder window and waits for the person. 200 {"path"} when they
// pick one, 204 when they close it. One window at a time.
func (s *Server) handlePickFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string `json:"title"`
		Start string `json:"start"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !s.folderPickMu.TryLock() {
		http.Error(w, "a folder window is already open", http.StatusConflict)
		return
	}
	defer s.folderPickMu.Unlock()
	title := strings.TrimSpace(body.Title)
	if title == "" {
		title = "Choose a folder"
	}
	// The request ends if the tab goes away; the window shouldn't outlive it
	// by long either.
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()
	path, err := pickFolder(ctx, s.RunningInteractive, title, strings.TrimSpace(body.Start))
	switch {
	case errors.Is(err, folderpick.ErrCancelled):
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, folderpick.ErrUnavailable):
		http.Error(w, err.Error(), http.StatusNotImplemented)
	case err != nil:
		slog.Warn("folder picker failed", "err", err.Error())
		http.Error(w, err.Error(), http.StatusInternalServerError)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"path": path})
	}
}
