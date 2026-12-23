package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/hwhang0917/local-eml/internal/textextract"
)

// The "Read as text" view puts everything on one page, so it stops where a
// browser or a screen reader would start to struggle. The rest is a download.
const (
	textViewMaxChars = 1_000_000
	textViewMaxRows  = 1000
	textViewMaxCols  = 100
)

type attachmentText struct {
	Sections []textextract.Section `json:"sections"`
	// Truncated means the file holds more than the sections show.
	Truncated bool `json:"truncated"`
}

// handleAttachmentText returns the words of a PDF, Office or Hangul
// attachment for the "Read as text" view. The status says why there are none:
// 415 for a type without a reader, 423 for a password-protected file, 413 for
// one too large to read, and 422 for a damaged one.
func (s *Server) handleAttachmentText(w http.ResponseWriter, r *http.Request) {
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
	p := env.Attachments[idx]
	sections, truncated, err := textextract.Sections(p.FileName, p.ContentType, p.Content)
	switch {
	case errors.Is(err, textextract.ErrUnsupported):
		http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
		return
	case errors.Is(err, textextract.ErrProtected):
		http.Error(w, err.Error(), http.StatusLocked)
		return
	case errors.Is(err, textextract.ErrTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	case err != nil:
		http.Error(w, "the text of this file could not be read", http.StatusUnprocessableEntity)
		return
	}
	sections, cut := capSections(sections, textViewMaxChars)
	writeJSON(w, http.StatusOK, attachmentText{Sections: sections, Truncated: truncated || cut})
}

// capSections cuts a document to at most maxChars characters, and each sheet
// to the rows and columns the view can hold.
func capSections(in []textextract.Section, maxChars int) (out []textextract.Section, cut bool) {
	out = make([]textextract.Section, 0, len(in))
	left := maxChars
	for _, sec := range in {
		if left <= 0 {
			return out, true
		}
		if r := []rune(sec.Text); len(r) > left {
			sec.Text, left, cut = string(r[:left]), 0, true
		} else {
			left -= len(r)
		}
		if len(sec.Rows) > textViewMaxRows {
			sec.Rows, cut = sec.Rows[:textViewMaxRows], true
		}
		for i, row := range sec.Rows {
			if left <= 0 {
				sec.Rows, cut = sec.Rows[:i], true
				break
			}
			if len(row) > textViewMaxCols {
				row, cut = row[:textViewMaxCols], true
				sec.Rows[i] = row
			}
			for _, cell := range row {
				left -= len(cell) + 1
			}
		}
		out = append(out, sec)
	}
	return out, cut
}
