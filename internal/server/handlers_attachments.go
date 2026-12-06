package server

import (
	"net/http"
	"slices"

	"github.com/hwhang0917/local-eml/internal/store"
)

// handleListAttachments backs the attachment browser: every attachment of
// every visible message, one page at a time. Opening or downloading one goes
// through the per-message attachment endpoint, so quarantine and inline
// rules stay in one place.
func (s *Server) handleListAttachments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := q.Get("kind")
	if !slices.Contains(store.AttachmentKinds, kind) {
		kind = "" // unknown kinds mean "all", like a junk date filter
	}
	opts := store.AttachmentListOptions{
		Name:       q.Get("q"),
		Kind:       kind,
		Sender:     q.Get("sender"),
		SenderAddr: q.Get("sender_addr"),
		From:       dayStart(q.Get("from")),
		To:         dayEnd(q.Get("to")),
		Sort:       q.Get("sort"),
		Order:      q.Get("order"),
		Limit:      store.ClampPageSize(intParam(q.Get("limit"), store.DefaultPageSize)),
		Offset:     intParam(q.Get("offset"), 0),
	}
	list, err := s.Store.ListAttachments(r.Context(), opts)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total":       list.Total,
		"total_bytes": list.TotalBytes,
		"kinds":       list.Kinds,
		"limit":       opts.Limit,
		"offset":      opts.Offset,
		"items":       list.Items,
	})
}
