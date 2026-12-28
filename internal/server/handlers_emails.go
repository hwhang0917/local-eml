package server

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jhillyerd/enmime"

	"github.com/hwhang0917/local-eml/internal/exporter"
	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/mailsig"
	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/parser"
	"github.com/hwhang0917/local-eml/internal/sanitize"
	"github.com/hwhang0917/local-eml/internal/store"
)

func (s *Server) handleListEmails(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := listFilters(q)
	opts.Sort = q.Get("sort")
	opts.Order = q.Get("order")
	opts.Limit = store.ClampPageSize(intParam(q.Get("limit"), store.DefaultPageSize))
	opts.Offset = intParam(q.Get("offset"), 0)
	opts.GroupThreads = q.Get("group") == "thread"
	emails, total, err := s.Store.ListEmails(r.Context(), opts)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resp := map[string]any{
		"total":  total,
		"limit":  opts.Limit,
		"offset": opts.Offset,
		"items":  emails,
	}
	// sound_extra: how many more a by:sound search would find. Only the first
	// page asks, so paging doesn't repeat the count. The library uses
	// /api/emails/sound-extra instead, so the list doesn't wait for it.
	if opts.Offset == 0 && q.Get("sound_extra") == "1" {
		if n, err := s.Store.ExtraBySound(r.Context(), opts, total); err == nil && n > 0 {
			resp["sound_extra"] = n
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleSoundExtra answers GET /api/emails/sound-extra: how many more
// messages the search would find with by:sound, for the library's "N more by
// pronunciation" line. It takes the list's own filters and sort. The library
// asks after the list is on screen, so the results never wait for this
// second search (about 0.3 s at 100k messages). The list request has just
// cached the search's matches, so counting them again here is cheap.
func (s *Server) handleSoundExtra(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := listFilters(q)
	opts.Sort = q.Get("sort")
	opts.Order = q.Get("order")
	opts.GroupThreads = q.Get("group") == "thread"
	opts.Limit = 1
	extra := 0
	if store.HasSoundTerms(opts.Query) && !store.HasSoundOperator(opts.Query) {
		_, total, err := s.Store.ListEmails(r.Context(), opts)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if extra, err = s.Store.ExtraBySound(r.Context(), opts, total); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"extra": extra})
}

// listFilters reads the library's filters (search box, starred, unread,
// category, date range) the way the list, and an export of it, both take them.
func listFilters(q url.Values) store.ListOptions {
	opts := store.ListOptions{
		Query:       q.Get("q"),
		StarredOnly: q.Get("starred") == "1",
		UnreadOnly:  q.Get("unread") == "1",
		FlaggedOnly: q.Get("flagged") == "1",
		From:        dayStart(q.Get("from")),
		To:          dayEnd(q.Get("to")),
	}
	// "none" selects uncategorized mail; a bare id selects that category.
	// Anything else falls through to "any", matching how dayStart treats junk —
	// a half-typed filter should not blank the library.
	if cat := q.Get("category"); cat == "none" {
		opts.Uncategorized = true
	} else if id, err := strconv.ParseInt(cat, 10, 64); err == nil && id > 0 {
		opts.CategoryID = &id
	}
	return opts
}

// handleEmailThread lists the conversation the message belongs to, oldest
// first. A message with no thread id is a conversation of one.
func (s *Server) handleEmailThread(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	e, err := s.Store.GetEmailBySHA(r.Context(), sha)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if e.ThreadID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"items": []store.Email{*e}})
		return
	}
	items, err := s.Store.ListThread(r.Context(), e.ThreadID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// emailResponse reports the two ways the database and the blob store can drift
// apart, so the viewer can offer a repair instead of a bare 404.
type emailResponse struct {
	*store.Email
	BlobMissing bool `json:"blob_missing,omitempty"`
	NotIndexed  bool `json:"not_indexed,omitempty"`
	// Folders is where the message is filed (empty: Unsorted), and Copies
	// the other stored copies of the same email, for the folder view.
	Folders []store.EmailFolder `json:"folders"`
	Copies  []store.EmailCopy   `json:"copies"`
}

func (s *Server) handleGetEmail(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	onDisk := s.blobExists(sha)

	e, err := s.Store.GetEmailBySHA(r.Context(), sha)
	if err == nil {
		resp := emailResponse{Email: e, BlobMissing: !onDisk}
		if resp.Folders, err = s.Store.EmailFolders(r.Context(), sha); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if resp.Copies, err = s.Store.OtherCopies(r.Context(), sha); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if !onDisk {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	// On disk but unknown to the database — readable, so serve it and let the
	// viewer offer to index it.
	unindexed, err := s.parseBlobMetadata(sha)
	if err != nil {
		http.Error(w, "parse: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, emailResponse{Email: unindexed, NotIndexed: true})
}

func (s *Server) blobExists(sha string) bool {
	_, err := os.Stat(s.Importer.Paths.BlobFor(sha))
	return err == nil
}

func (s *Server) parseBlobMetadata(sha string) (*store.Email, error) {
	path := s.Importer.Paths.BlobFor(sha)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	parsed, err := parser.Parse(f)
	if err != nil {
		return nil, err
	}
	var size int64
	if info, err := f.Stat(); err == nil {
		size = info.Size()
	}
	return &store.Email{
		SHA256:          sha,
		Filename:        sha + ".eml",
		Subject:         parsed.Subject,
		FromAddr:        parsed.From,
		ToAddrs:         parsed.To,
		CcAddrs:         parsed.Cc,
		MessageID:       parsed.MessageID,
		SentAt:          parsed.Date,
		SizeBytes:       size,
		HasAttachments:  parsed.AttachmentCount > 0,
		AttachmentCount: parsed.AttachmentCount,
		Signature:       parsed.Signature,
	}, nil
}

// handleDeleteEmail clears a row whose message file has gone missing. It
// refuses while the file is still there: this is a repair for dangling
// metadata, not a way to delete mail.
// handleEmailSignature checks the message's signature. S/MIME is verified
// offline against the certificate inside the mail and the bundled list of
// email certificate authorities; PGP is only reported as signed. It re-reads
// the blob instead of trusting the stored kind, so an unindexed message gets
// an answer too.
func (s *Server) handleEmailSignature(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return
	}
	kind := mailsig.Detect(env)
	switch kind {
	case "":
		writeJSON(w, http.StatusOK, map[string]any{"kind": ""})
		return
	case mailsig.KindPGP, mailsig.KindPGPInline:
		writeJSON(w, http.StatusOK, &mailsig.Result{Kind: kind, Status: mailsig.StatusNotChecked, Reason: mailsig.ReasonPGP})
		return
	}
	raw, err := os.ReadFile(s.Importer.Paths.BlobFor(sha))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	var sent time.Time
	if dh := env.GetHeader("Date"); dh != "" {
		if t, err := mail.ParseDate(dh); err == nil {
			sent = t
		}
	}
	writeJSON(w, http.StatusOK, mailsig.VerifySMIME(raw, env.GetHeader("From"), sent))
}

func (s *Server) handleDeleteEmail(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	if s.blobExists(sha) {
		http.Error(w, "message file is still on disk", http.StatusConflict)
		return
	}
	if err := s.Store.DeleteEmailBySHA(r.Context(), sha); err != nil {
		writeStoreErr(w, err, store.ErrEmailNotFound)
		return
	}
	slog.Info("deleted email with missing blob", slog.String("sha256", sha))
	w.WriteHeader(http.StatusNoContent)
}

// handleIndexEmail adds an existing blob to the database. ImportFile already
// hashes, de-duplicates, parses and inserts, and its copy step is a no-op when
// the source is already the blob it would write.
func (s *Server) handleIndexEmail(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	path := s.Importer.Paths.BlobFor(sha)
	if !s.blobExists(sha) {
		http.Error(w, "no message file on disk", http.StatusNotFound)
		return
	}
	// Blobs are named by content hash. Importing a file whose contents hash to
	// something else would index it under its real hash and leave this one
	// behind as a second, unreferenced copy, so refuse instead.
	sum, err := importer.HashFile(path)
	if err != nil {
		http.Error(w, "hash: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if sum != sha {
		http.Error(w, "file contents do not match its name (expected "+sum+")", http.StatusConflict)
		return
	}
	// Asking for this one message by hand outranks an earlier "don't bring back".
	if err := s.Store.UnblockEmail(r.Context(), sha); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	res, err := s.Importer.ImportFile(r.Context(), path, sha+".eml")
	if err != nil {
		http.Error(w, "index: "+err.Error(), http.StatusInternalServerError)
		return
	}
	slog.Info("indexed orphaned blob",
		slog.String("sha256", res.SHA256), slog.Bool("duplicate", res.Duplicate))
	writeJSON(w, http.StatusOK, map[string]any{
		"sha256":    res.SHA256,
		"email_id":  res.EmailID,
		"duplicate": res.Duplicate,
	})
}

func (s *Server) handleEmailRaw(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	f, err := os.Open(s.Importer.Paths.BlobFor(sha))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "message/rfc822")
	// ?download=1 is the viewer's download button falling back to a plain
	// browser download: name the file after the subject instead of "raw".
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment",
			map[string]string{"filename": exporter.EmailFileName(s.subjectFor(r, sha), sha)}))
	}
	_, _ = io.Copy(w, f)
}

// subjectFor is a message's subject from the database, or parsed from its
// blob when the database doesn't know it.
func (s *Server) subjectFor(r *http.Request, sha string) string {
	if s.Store != nil {
		if e, err := s.Store.GetEmailBySHA(r.Context(), sha); err == nil {
			return e.Subject
		}
	}
	if e, err := s.parseBlobMetadata(sha); err == nil {
		return e.Subject
	}
	return ""
}

type partInfo struct {
	Index       int    `json:"index"`
	ContentID   string `json:"content_id,omitempty"`
	ContentType string `json:"content_type"`
	Filename    string `json:"filename,omitempty"`
	Size        int    `json:"size"`
}

func (s *Server) handleEmailParts(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"has_text":    env.Text != "",
		"has_html":    env.HTML != "",
		"inlines":     partsManifest(env.Inlines),
		"attachments": partsManifest(env.Attachments),
	})
}

func partsManifest(parts []*enmime.Part) []partInfo {
	out := make([]partInfo, 0, len(parts))
	for i, p := range parts {
		out = append(out, partInfo{
			Index:       i,
			ContentID:   contentID(p),
			ContentType: p.ContentType,
			Filename:    p.FileName,
			Size:        len(p.Content),
		})
	}
	return out
}

func (s *Server) handleEmailText(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok {
		return
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, env.Text)
}

func (s *Server) handleEmailHTML(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok || s.refuseIfFlagged(w, r, sha) {
		return
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return
	}
	if env.HTML == "" {
		http.Error(w, "no html part", http.StatusNotFound)
		return
	}
	// Offline mode keeps remote images blocked whatever the viewer asks.
	showRemote := r.URL.Query().Get("remote") == "1" && !netguard.Offline()
	out, err := sanitize.Sanitize(env.HTML, sanitize.Options{
		CIDBaseURL:    fmt.Sprintf("/api/emails/%s/cid/", sha),
		InlineBaseURL: fmt.Sprintf("/api/emails/%s/inline/", sha),
		CIDMediaType: func(cid string) string {
			if part := findPartByCID(env, cid); part != nil {
				return mediaType(part.ContentType)
			}
			return ""
		},
		ShowRemote: showRemote,
		Lang:       r.URL.Query().Get("lang"),
	})
	if errors.Is(err, sanitize.ErrBadMarkup) {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", csp(r.Host, sha, showRemote))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, out)
}

// csp is the policy for an email body. Images come from this message's own
// inline parts, not from 'self': style attributes survive sanitizing, and a
// background image pointed at /api/events or /api/exports/zip would otherwise
// make the reader's browser call the API with their session.
func csp(host, sha string, showRemote bool) string {
	base := "http://" + host + "/api/emails/" + sha
	imgSrc := "img-src " + base + "/cid/ " + base + "/inline/ data:"
	if showRemote {
		imgSrc += " http: https:"
	}
	return strings.Join([]string{
		"default-src 'none'",
		imgSrc,
		"style-src 'unsafe-inline'",
		// The app's own bundled fonts, for the reading font a user picks in
		// Settings (the viewer injects its @font-face rules). Same host and
		// path prefix only, like img-src above.
		"font-src data: http://" + host + "/assets/",
	}, "; ")
}

func (s *Server) handleEmailCID(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok || s.refuseIfFlagged(w, r, sha) {
		return
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return
	}
	part := findPartByCID(env, chi.URLParam(r, "cid"))
	if part == nil {
		http.Error(w, "cid not found", http.StatusNotFound)
		return
	}
	// Content-Type here comes straight from the message, so a crafted email
	// could declare an inline part as text/html and get it served from our own
	// origin. Inside the viewer the iframe sandbox contains that, but "open
	// image in new tab" is an unsandboxed top-level navigation — stored XSS
	// with full API access. This endpoint only ever backs <img src="cid:...">,
	// so images are the only thing worth serving.
	mt := mediaType(part.ContentType)
	if !strings.HasPrefix(mt, "image/") {
		http.Error(w, "cid part is not an image", http.StatusUnsupportedMediaType)
		return
	}
	writeInlineImage(w, mt, part.Content)
}

// handleEmailInlineImage serves a data: image the sanitizer moved out of the
// message's HTML, by its position among the document's data: images.
func (s *Server) handleEmailInlineImage(w http.ResponseWriter, r *http.Request) {
	sha, ok := shaParam(w, r)
	if !ok || s.refuseIfFlagged(w, r, sha) {
		return
	}
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil {
		http.Error(w, "invalid index", http.StatusBadRequest)
		return
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return
	}
	// The type is the message's own claim, like a cid part's; mediaType
	// drops one that isn't a well-formed image type.
	declared, content, ok := sanitize.InlineImage(env.HTML, n)
	mt := mediaType(declared)
	if !ok || !strings.HasPrefix(mt, "image/") {
		http.Error(w, "inline image not found", http.StatusNotFound)
		return
	}
	writeInlineImage(w, mt, content)
}

func writeInlineImage(w http.ResponseWriter, mt string, content []byte) {
	w.Header().Set("Content-Type", mt)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline")
	// image/svg+xml is a legitimate image that can also carry <script>. The
	// sandbox directive makes it inert if navigated to directly, without
	// breaking it as an <img> source.
	w.Header().Set("Content-Security-Policy", sandboxCSP)
	w.Header().Set("Cache-Control", "private, max-age=300")
	_, _ = w.Write(content)
}

func (s *Server) handleEmailAttachment(w http.ResponseWriter, r *http.Request) {
	p, idx, ok := s.attachmentParam(w, r)
	if !ok {
		return
	}
	filename := p.FileName
	if filename == "" {
		filename = fmt.Sprintf("attachment-%d", idx)
	}
	setFileHeaders(w, r, p.ContentType, filename)
	_, _ = w.Write(p.Content)
}

// attachmentParam finds the attachment the {sha} and {idx} URL parameters
// name. When it can't, or the message is flagged, it has already answered the
// request and ok is false.
func (s *Server) attachmentParam(w http.ResponseWriter, r *http.Request) (p *enmime.Part, idx int, ok bool) {
	sha, ok := shaParam(w, r)
	if !ok {
		return nil, 0, false
	}
	idx, err := strconv.Atoi(chi.URLParam(r, "idx"))
	if err != nil {
		http.Error(w, "invalid index", http.StatusBadRequest)
		return nil, 0, false
	}
	if s.refuseIfFlagged(w, r, sha) {
		return nil, 0, false
	}
	env, err := s.openEnvelope(sha)
	if err != nil {
		httpEnvErr(w, err)
		return nil, 0, false
	}
	if idx < 0 || idx >= len(env.Attachments) {
		http.Error(w, "out of range", http.StatusNotFound)
		return nil, 0, false
	}
	return env.Attachments[idx], idx, true
}

// setFileHeaders sets the headers for serving a file that came by mail: an
// attachment, or a file inside a zip attachment. It is a download unless the
// query asks for inline and the type is safe to show.
func setFileHeaders(w http.ResponseWriter, r *http.Request, contentType, filename string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	disposition := "attachment"
	// Inline rendering is opt-in and only for types a browser can display but
	// never execute in our origin. Anything else (HTML, …) stays a download no
	// matter what the query says.
	if r.URL.Query().Get("inline") == "1" {
		mt := mediaType(contentType)
		switch {
		case isSVG(mt, filename):
			// An SVG can carry scripts and remote references. The viewer only
			// uses it as an <img>, where neither works; sandboxCSP does the
			// same when the URL is opened directly. Browsers draw an <img> SVG
			// only under its exact type, which senders often get wrong.
			disposition = "inline"
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Header().Set("Content-Security-Policy", sandboxCSP)
		case inlineSafe(mt):
			disposition = "inline"
			w.Header().Set("Content-Security-Policy", inlineCSP(mt))
		}
	}
	// FormatMediaType RFC 2231-encodes non-ASCII names (filename*=utf-8''…);
	// writing raw UTF-8 into the header made browsers save Korean filenames
	// as Latin-1 mojibake.
	w.Header().Set("Content-Disposition",
		mime.FormatMediaType(disposition, map[string]string{"filename": filename}))
}

// sandboxCSP makes a part inert when navigated to directly, without breaking
// it as an <img> or <embed> source.
const sandboxCSP = "default-src 'none'; sandbox"

// inlineCSP is the lockdown for a part served inline. PDFs skip the sandbox
// directive — it disables Chrome's PDF viewer, which is the whole point of
// inline.
func inlineCSP(mt string) string {
	if mt == "application/pdf" {
		return "default-src 'none'"
	}
	return sandboxCSP
}

// mediaType is the lowercased type/subtype of a Content-Type header, or ""
// when the header does not parse.
func mediaType(contentType string) string {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	return strings.ToLower(mt)
}

// contentID is a part's Content-ID without the angle brackets.
func contentID(p *enmime.Part) string {
	return strings.Trim(p.Header.Get("Content-ID"), "<>")
}

// isSVG reports whether an attachment is an SVG, by its type or, when the
// sender gave no useful type, by its name (isSVG in attachmentPreview.ts).
func isSVG(mt, filename string) bool {
	return mt == "image/svg+xml" || mt == "image/svg" ||
		(mt == "application/octet-stream" && strings.HasSuffix(strings.ToLower(filename), ".svg"))
}

// inlineSafe reports whether a type can be served inline as the sender
// declared it. SVG can't: setFileHeaders has a case of its own for it.
func inlineSafe(mt string) bool {
	if strings.HasPrefix(mt, "image/") {
		return !strings.Contains(mt, "svg")
	}
	return strings.HasPrefix(mt, "audio/") || strings.HasPrefix(mt, "video/") ||
		mt == "application/pdf" || mt == "text/plain"
}

type envErr struct {
	status int
	err    error
}

func (e *envErr) Error() string { return e.err.Error() }

// openEnvelope parses the blob for sha, which the caller has already
// validated with shaParam. Recent parses are reused; see envCache.
func (s *Server) openEnvelope(sha string) (*enmime.Envelope, error) {
	env, err := s.envs.open(s.Importer.Paths.BlobFor(sha))
	switch {
	case os.IsNotExist(err):
		return nil, &envErr{status: http.StatusNotFound, err: fmt.Errorf("not found")}
	case isPathError(err):
		return nil, &envErr{status: http.StatusInternalServerError, err: err}
	case err != nil:
		return nil, &envErr{status: http.StatusInternalServerError, err: fmt.Errorf("parse: %w", err)}
	}
	return env, nil
}

func httpEnvErr(w http.ResponseWriter, err error) {
	if e, ok := err.(*envErr); ok {
		http.Error(w, e.err.Error(), e.status)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func findPartByCID(env *enmime.Envelope, cid string) *enmime.Part {
	target := strings.ToLower(strings.Trim(cid, "<>"))
	for _, parts := range [][]*enmime.Part{env.Inlines, env.OtherParts, env.Attachments} {
		for _, p := range parts {
			if strings.ToLower(contentID(p)) == target {
				return p
			}
		}
	}
	return nil
}

// dayStart and dayEnd turn a YYYY-MM-DD filter value into the first and last
// unix second of that day. The dates come from a browser <input type="date">,
// which has no timezone, and the browser and server are the same machine — so
// a day means a local day. Ending at 23:59:59 makes a from/to pair with the
// same date select that whole day rather than an empty instant. Unparseable
// input yields 0 (unbounded) rather than an error: a half-typed date should
// not blank the library.
func dayStart(v string) int64 {
	d, ok := parseDay(v)
	if !ok {
		return 0
	}
	return d.Unix()
}

func dayEnd(v string) int64 {
	d, ok := parseDay(v)
	if !ok {
		return 0
	}
	return d.AddDate(0, 0, 1).Add(-time.Second).Unix()
}

func parseDay(v string) (time.Time, bool) {
	d, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(v), time.Local)
	return d, err == nil
}

// isPathError reports an os-level failure (open, stat) as opposed to a parse
// error, which the viewer reports with a "parse:" prefix.
func isPathError(err error) bool {
	var pe *os.PathError
	return errors.As(err, &pe)
}
