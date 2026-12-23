package server

import (
	"errors"
	"io"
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
	p, _, ok := s.attachmentParam(w, r)
	if !ok {
		return
	}
	list, err := ziplist.List(p.Content)
	if err != nil {
		http.Error(w, "not a readable zip archive", http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleZipEntry serves one file from inside a zip attachment, with the same
// headers as an attachment of its own. {pos} is the pos of the listing. The
// file is decompressed straight into the response, never to disk.
func (s *Server) handleZipEntry(w http.ResponseWriter, r *http.Request) {
	f, ok := s.openZipEntry(w, r)
	if !ok {
		return
	}
	defer f.Close()
	setFileHeaders(w, r, f.ContentType, f.Name)
	if _, err := io.Copy(w, f); err != nil {
		// Too late for an error status. Dropping the connection makes the
		// browser report a failure instead of keeping a cut-off file.
		panic(http.ErrAbortHandler)
	}
}

// handleZipEntryText is handleAttachmentText for a file inside a zip.
func (s *Server) handleZipEntryText(w http.ResponseWriter, r *http.Request) {
	f, ok := s.openZipEntry(w, r)
	if !ok {
		return
	}
	defer f.Close()
	content, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "the file can't be unpacked", http.StatusUnprocessableEntity)
		return
	}
	writeFileText(w, f.Name, f.ContentType, content)
}

// openZipEntry opens the file the {sha}, {idx} and {pos} URL parameters name.
// When it can't, it has already answered the request and ok is false.
func (s *Server) openZipEntry(w http.ResponseWriter, r *http.Request) (f *ziplist.File, ok bool) {
	pos, err := strconv.Atoi(chi.URLParam(r, "pos"))
	if err != nil {
		http.Error(w, "invalid position", http.StatusBadRequest)
		return nil, false
	}
	p, _, ok := s.attachmentParam(w, r)
	if !ok {
		return nil, false
	}
	f, err = ziplist.Open(p.Content, pos)
	switch {
	case errors.Is(err, ziplist.ErrNoFile):
		http.Error(w, "no such file in the zip", http.StatusNotFound)
	case errors.Is(err, ziplist.ErrEncrypted):
		http.Error(w, "the file is password-protected", http.StatusLocked)
	case errors.Is(err, ziplist.ErrTooLarge):
		http.Error(w, "the file is too large to unpack here", http.StatusRequestEntityTooLarge)
	case err != nil:
		http.Error(w, "the file can't be unpacked", http.StatusUnprocessableEntity)
	}
	return f, err == nil
}
