package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/ziplist"
)

// AttachmentMeta is what the attachments table keeps about one part. Index is
// the part's position among the parsed message's attachments.
type AttachmentMeta struct {
	Index       int
	Filename    string
	ContentType string
	Size        int64
	// Zip is the archive's file list; nil for anything that isn't a zip.
	Zip *ZipMeta
}

// ZipMeta is what the zip_entries table keeps about one zip attachment.
type ZipMeta struct {
	// Readable is false when the archive's file list couldn't be read
	// (damaged, or not really a zip). It is then recorded as such, so the
	// backfill doesn't retry it on every start.
	Readable bool
	Entries  []ZipEntry
}

// ZipEntry is one file inside a zip attachment. Folders aren't stored: their
// files carry the full path.
type ZipEntry struct {
	Name string `json:"name"`
	// Pos is the file's position among the zip's files (ziplist.Entry.Pos).
	// Only read back: it is written from the order of ZipMeta.Entries.
	Pos       int   `json:"pos"`
	Size      int64 `json:"size"`
	Encrypted bool  `json:"encrypted"`
	// ContentType is guessed from the name when read back; it isn't stored.
	ContentType string `json:"content_type,omitempty"`
}

// Attachment is one row of the attachment browser: the part plus enough of
// its message to sort, filter and link back to it.
type Attachment struct {
	EmailSHA256  string `json:"email_sha256"`
	EmailSubject string `json:"email_subject"`
	EmailFrom    string `json:"email_from"`
	// SentAt is the message's date; zero when it had no parseable Date header.
	SentAt      int64  `json:"sent_at"`
	Index       int    `json:"index"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Kind        string `json:"kind"`
	// EntryCount is how many files a zip holds; omitted for other kinds and
	// for zips whose file list couldn't be read.
	EntryCount int `json:"entry_count,omitempty"`
	// EntryMatches are the zip's files that match the search, at most
	// MaxEntryMatches of them. Set only when it has something to look for
	// inside zips (see attachmentquery.go).
	EntryMatches []ZipEntry `json:"entry_matches,omitempty"`
	// EntryMatchCount counts every match, including any past MaxEntryMatches.
	EntryMatchCount int `json:"entry_match_count,omitempty"`
	emailID         int64
}

// MaxEntryMatches caps the matching zip entries returned per attachment.
const MaxEntryMatches = 20

// Attachment kinds: a coarse grouping for the type filter. A part is one kind
// only; the first match in kindRules order wins, and anything unmatched is
// KindOther.
const (
	KindImage       = "image"
	KindPDF         = "pdf"
	KindDocument    = "document"
	KindSpreadsheet = "spreadsheet"
	KindArchive     = "archive"
	KindMedia       = "media"
	KindOther       = "other"
)

// AttachmentKinds lists every kind in display order.
var AttachmentKinds = []string{
	KindImage, KindPDF, KindDocument, KindSpreadsheet, KindArchive, KindMedia, KindOther,
}

// kindRules classify by declared type first and file extension second: plenty
// of senders label everything application/octet-stream, and the extension is
// then the only clue. Kept as data so the SQL below and the tests agree.
var kindRules = []struct {
	kind     string
	prefixes []string // content_type prefixes
	types    []string // exact content types
	exts     []string // lowercase extensions without the dot
}{
	{kind: KindPDF, types: []string{"application/pdf"}, exts: []string{"pdf"}},
	{
		kind:     KindImage,
		prefixes: []string{"image/"},
		exts:     []string{"png", "jpg", "jpeg", "gif", "webp", "bmp", "heic", "heif", "tif", "tiff", "svg"},
	},
	{
		kind:     KindMedia,
		prefixes: []string{"audio/", "video/"},
		exts:     []string{"mp3", "m4a", "wav", "ogg", "flac", "aac", "mp4", "mov", "m4v", "avi", "mkv", "webm"},
	},
	{
		kind: KindSpreadsheet,
		types: []string{
			"application/vnd.ms-excel",
			"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			"application/vnd.oasis.opendocument.spreadsheet",
			"text/csv",
		},
		exts: []string{"xls", "xlsx", "xlsm", "csv", "ods", "numbers", "cell"},
	},
	{
		kind: KindDocument,
		types: []string{
			"application/msword",
			"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			"application/vnd.ms-powerpoint",
			"application/vnd.openxmlformats-officedocument.presentationml.presentation",
			"application/vnd.oasis.opendocument.text",
			"application/vnd.oasis.opendocument.presentation",
			"application/rtf",
			"application/x-hwp",
			"application/haansofthwp",
			"application/vnd.hancom.hwp",
			"application/vnd.hancom.hwpx",
			"text/plain",
			"text/markdown",
		},
		exts: []string{
			"doc", "docx", "odt", "rtf", "txt", "md", "pages",
			"ppt", "pptx", "odp", "key", "show",
			"hwp", "hwpx",
		},
	},
	{
		kind: KindArchive,
		types: []string{
			"application/zip",
			"application/x-zip-compressed",
			"application/x-7z-compressed",
			"application/x-rar-compressed",
			"application/vnd.rar",
			"application/gzip",
			"application/x-gzip",
			"application/x-tar",
		},
		exts: []string{"zip", "7z", "rar", "gz", "tgz", "tar", "bz2", "xz", "alz", "egg"},
	},
}

// kindExpr is a SQL CASE that classifies an attachments row (aliased a) the
// same way AttachmentKind does. It fills attachments.kind for older rows and
// whenever kindRules change (see syncAttachmentKinds); queries read the stored
// column, because evaluating this CASE on every row of every request made the
// attachment browser take most of a second on a 100k-message library.
var kindExpr = func() string {
	var b strings.Builder
	b.WriteString("CASE")
	for _, r := range kindRules {
		conds := []string{}
		for _, p := range r.prefixes {
			conds = append(conds, fmt.Sprintf("a.content_type LIKE '%s%%'", p))
		}
		if len(r.types) > 0 {
			conds = append(conds, "a.content_type IN ('"+strings.Join(r.types, "','")+"')")
		}
		for _, e := range r.exts {
			conds = append(conds, fmt.Sprintf("lower(a.filename) LIKE '%%.%s'", e))
		}
		fmt.Fprintf(&b, " WHEN %s THEN '%s'", strings.Join(conds, " OR "), r.kind)
	}
	fmt.Fprintf(&b, " ELSE '%s' END", KindOther)
	return b.String()
}()

// kindRulesKey is the settings row holding a fingerprint of the kindRules
// that filled attachments.kind.
const kindRulesKey = "attachment_kind_rules"

// kindRulesSig fingerprints kindRules, so editing them reclassifies every
// stored attachment on the next start.
var kindRulesSig = func() string {
	sum := sha256.Sum256([]byte(kindExpr))
	return hex.EncodeToString(sum[:8])
}()

// syncAttachmentKinds fills attachments.kind: every row when kindRules
// changed since it last ran, otherwise only rows that have none yet (mail
// recorded before the column existed). One UPDATE either way.
func (s *Store) syncAttachmentKinds(ctx context.Context) error {
	stored, err := s.GetSetting(ctx, kindRulesKey)
	if err != nil {
		return err
	}
	q := `UPDATE attachments AS a SET kind = ` + kindExpr
	if stored == kindRulesSig {
		q += ` WHERE a.kind IS NULL`
	}
	if _, err := s.DB.ExecContext(ctx, q); err != nil {
		return err
	}
	if stored != kindRulesSig {
		return s.SetSetting(ctx, kindRulesKey, kindRulesSig)
	}
	return nil
}

// AttachmentKind classifies one part; the Go twin of kindExpr.
func AttachmentKind(contentType, filename string) string {
	ct := strings.ToLower(contentType)
	name := strings.ToLower(filename)
	for _, r := range kindRules {
		for _, p := range r.prefixes {
			if strings.HasPrefix(ct, p) {
				return r.kind
			}
		}
		for _, t := range r.types {
			if ct == t {
				return r.kind
			}
		}
		for _, e := range r.exts {
			if strings.HasSuffix(name, "."+e) {
				return r.kind
			}
		}
	}
	return KindOther
}

func insertAttachments(ctx context.Context, tx *sql.Tx, emailID int64, atts []AttachmentMeta) error {
	if len(atts) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT OR REPLACE INTO attachments (email_id, idx, filename, content_type, size_bytes, kind,
			chosung, reading, name_fold)
		VALUES (?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, a := range atts {
		ch, rd := fileReadings(a.Filename)
		if _, err := stmt.ExecContext(ctx, emailID, a.Index, a.Filename,
			strings.ToLower(a.ContentType), a.Size, AttachmentKind(a.ContentType, a.Filename), ch, rd, fold(a.Filename)); err != nil {
			return err
		}
		if a.Zip != nil {
			if err := setZipEntries(ctx, tx, emailID, a.Index, a.Zip); err != nil {
				return err
			}
		}
	}
	return nil
}

// setZipEntries replaces the stored file list of one zip attachment and
// records its entry_count (-1 when the list couldn't be read).
func setZipEntries(ctx context.Context, tx *sql.Tx, emailID int64, idx int, z *ZipMeta) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM zip_entries WHERE email_id = ? AND att_idx = ?`, emailID, idx); err != nil {
		return err
	}
	count := -1
	if z.Readable {
		count = len(z.Entries)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE attachments SET entry_count = ? WHERE email_id = ? AND idx = ?`, count, emailID, idx); err != nil {
		return err
	}
	if len(z.Entries) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO zip_entries (email_id, att_idx, pos, name, size_bytes, encrypted, chosung, reading, name_fold)
		VALUES (?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, e := range z.Entries {
		ch, rd := fileReadings(e.Name)
		if _, err := stmt.ExecContext(ctx, emailID, idx, i, e.Name, e.Size, e.Encrypted, ch, rd, fold(e.Name)); err != nil {
			return err
		}
	}
	return nil
}

// ZipBackfillRow is one zip attachment whose file list was never read.
type ZipBackfillRow struct {
	EmailID int64
	SHA256  string
	Index   int
}

// ListUnscannedZips finds zip attachments recorded before zip contents were
// indexed. The where clause mirrors ziplist.IsZip.
func (s *Store) ListUnscannedZips(ctx context.Context) ([]ZipBackfillRow, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (ZipBackfillRow, error) {
		var r ZipBackfillRow
		err := rs.Scan(&r.EmailID, &r.SHA256, &r.Index)
		return r, err
	}, `SELECT a.email_id, e.sha256, a.idx FROM attachments a JOIN emails e ON e.id = a.email_id
		WHERE a.entry_count IS NULL AND (lower(a.filename) LIKE '%.zip'
			OR (a.filename NOT LIKE '%.%' AND a.content_type IN
				('application/zip', 'application/x-zip-compressed', 'application/x-zip')))
		ORDER BY a.email_id, a.idx`)
}

// SetZipEntries records the file list of one existing zip attachment, for
// the backfill.
func (s *Store) SetZipEntries(ctx context.Context, emailID int64, idx int, z *ZipMeta) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := setZipEntries(ctx, tx, emailID, idx, z); err != nil {
		return err
	}
	return tx.Commit()
}

// SetEmailAttachments records the attachments of an existing row, for the
// backfill. Rows already there are replaced, so a re-run is harmless.
func (s *Store) SetEmailAttachments(ctx context.Context, emailID int64, atts []AttachmentMeta) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertAttachments(ctx, tx, emailID, atts); err != nil {
		return err
	}
	return tx.Commit()
}

// ListEmailsMissingAttachments returns rows that claim attachments but have
// none recorded: everything imported before the table existed.
func (s *Store) ListEmailsMissingAttachments(ctx context.Context) ([]BackfillRow, error) {
	return s.listBackfillRows(ctx, `attachment_count > 0
		AND NOT EXISTS (SELECT 1 FROM attachments a WHERE a.email_id = emails.id)`)
}

// AttachmentListOptions filters and orders ListAttachments.
type AttachmentListOptions struct {
	// Query is a search in the syntax of attachmentquery.go. It combines with
	// the fields below; everything has to match.
	Query string
	// MaskSecrets matches words of the message against masked text, as
	// ListOptions.MaskSecrets does.
	MaskSecrets bool
	// Name matches anywhere in the filename.
	Name string
	// Kind is one of AttachmentKinds, or "" for all.
	Kind string
	// Sender matches anywhere in the message's From header.
	Sender string
	// SenderAddr is one exact From address (the contact page's files).
	SenderAddr string
	// From and To bound the message's sent_at (unix seconds); 0 is unbounded.
	From, To int64
	Sort     string // name | type | size | date | sender
	Order    string // asc | desc
	Limit    int
	Offset   int
}

// AttachmentList is one page of attachments plus totals over every match.
type AttachmentList struct {
	Items      []Attachment `json:"items"`
	Total      int          `json:"total"`
	TotalBytes int64        `json:"total_bytes"`
	// Kinds counts matches per kind ignoring the Kind filter, so the type
	// picker can show what each choice would give.
	Kinds map[string]int `json:"kinds"`
}

// attachmentSortCols map each sort to the expression ListAttachments sorts
// by, over the attachments (a) and emails (e) join, and its collation.
var attachmentSortCols = map[string]struct{ expr, collate string }{
	"name":   {"a.filename", " COLLATE NOCASE"},
	"type":   {"a.kind", ""},
	"size":   {"a.size_bytes", ""},
	"date":   {"COALESCE(e.sent_at, 0)", ""},
	"sender": {"COALESCE(e.from_addr, '')", " COLLATE NOCASE"},
}

// ListAttachments pages through the attachments of every visible message.
// Quarantined mail is left out: the server refuses its attachments anyway.
func (s *Store) ListAttachments(ctx context.Context, opts AttachmentListOptions) (*AttachmentList, error) {
	opts.Limit = ClampPageSize(opts.Limit)
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	sortCol, ok := attachmentSortCols[opts.Sort]
	if !ok {
		sortCol = attachmentSortCols["date"]
	}
	order := sqlOrder(opts.Order)

	conds := []string{"e." + notQuarantined}
	args := []any{}
	var me []string
	if QueryMentionsMe(opts.Query) {
		var err error
		if me, _, err = s.MyAddresses(ctx); err != nil {
			return nil, err
		}
	}
	search := parseAttachmentSearch(opts.Query, opts.Name, time.Local, opts.MaskSecrets, me)
	if opts.Kind != "" {
		search.restrictKinds(func(k string) bool { return k == opts.Kind })
	}
	conds = append(conds, search.conds...)
	args = append(args, search.args...)
	if snd := strings.TrimSpace(opts.Sender); snd != "" {
		conds = append(conds, `e.from_addr LIKE ? ESCAPE '\'`)
		args = append(args, likeContains(snd))
	}
	if addr := strings.ToLower(strings.TrimSpace(opts.SenderAddr)); addr != "" {
		conds = append(conds, `a.email_id IN (SELECT email_id FROM email_addrs WHERE addr = ? AND role = 0)`)
		args = append(args, addr)
	}
	if opts.From > 0 {
		conds = append(conds, `e.sent_at >= ?`)
		args = append(args, opts.From)
	}
	if opts.To > 0 {
		conds = append(conds, `e.sent_at <= ?`)
		args = append(args, opts.To)
	}
	base := `FROM attachments a JOIN emails e ON e.id = a.email_id WHERE ` + strings.Join(conds, " AND ")

	out := &AttachmentList{Kinds: map[string]int{}}
	for _, k := range AttachmentKinds {
		out.Kinds[k] = 0
	}
	counts, err := s.attachmentKindCounts(ctx, base, args, len(conds) == 1)
	if err != nil {
		return nil, err
	}
	for kind, c := range counts {
		out.Kinds[kind] = c.n
		if search.kinds == nil || slices.Contains(search.kinds, kind) {
			out.Total += c.n
			out.TotalBytes += c.bytes
		}
	}

	// The page is picked by sorting just the row keys, and only those rows
	// are then read in full: sorting whole rows (subjects, names, hashes)
	// made far pages of a large library several times slower. Ties fall
	// back to newest message, then part order, so paging is stable.
	orderBy := func(p string) string {
		return p + `sk` + sortCol.collate + ` ` + order + `, ` + p + `sent_at DESC, ` + p + `email_id DESC, ` + p + `idx ASC`
	}
	pageQ := `SELECT a.id AS aid, ` + sortCol.expr + ` AS sk, COALESCE(e.sent_at, 0) AS sent_at,
		a.email_id AS email_id, a.idx AS idx ` + base
	listArgs := append([]any{}, args...)
	if search.kinds != nil {
		pageQ += ` AND a.kind IN (` + strings.TrimSuffix(strings.Repeat("?,", len(search.kinds)), ",") + `)`
		for _, k := range search.kinds {
			listArgs = append(listArgs, k)
		}
	}
	pageQ += ` ORDER BY ` + orderBy("") + ` LIMIT ? OFFSET ?`
	listArgs = append(listArgs, opts.Limit, opts.Offset)
	listQ := `SELECT e.sha256, COALESCE(e.subject, ''), COALESCE(e.from_addr, ''), p.sent_at, a.email_id, a.idx,
		a.filename, a.content_type, a.size_bytes, a.kind, MAX(COALESCE(a.entry_count, 0), 0)
		FROM (` + pageQ + `) p JOIN attachments a ON a.id = p.aid JOIN emails e ON e.id = a.email_id
		ORDER BY ` + orderBy("p.")

	items, err := queryAll(ctx, s.DB, func(rs rowScanner) (Attachment, error) {
		var a Attachment
		err := rs.Scan(&a.EmailSHA256, &a.EmailSubject, &a.EmailFrom, &a.SentAt, &a.emailID, &a.Index,
			&a.Filename, &a.ContentType, &a.Size, &a.Kind, &a.EntryCount)
		return a, err
	}, listQ, listArgs...)
	if err != nil {
		return nil, err
	}
	if search.entryCond != "" {
		for i := range items {
			if items[i].EntryCount == 0 {
				continue
			}
			m, total, err := s.matchZipEntries(ctx, items[i].emailID, items[i].Index, search)
			if err != nil {
				return nil, err
			}
			items[i].EntryMatches, items[i].EntryMatchCount = m, total
		}
	}
	out.Items = items
	return out, nil
}

type kindCount struct {
	n     int
	bytes int64
}

// attachmentKindCounts counts the attachments matching base per kind, for
// the type picker. unfiltered means base only hides quarantined mail: the
// counts then come from the kind index alone, less the attachments of
// quarantined mail (few, found through the partial flag index), which skips
// joining every attachment to its email. Otherwise the join is needed; the
// unary + keeps SQLite from walking the kind index to save a sort, which
// would visit emails in random order.
func (s *Store) attachmentKindCounts(ctx context.Context, base string, args []any, unfiltered bool) (map[string]kindCount, error) {
	out := map[string]kindCount{}
	add := func(sign int, q string, args ...any) error {
		rows, err := s.DB.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var kind string
			var c kindCount
			if err := rows.Scan(&kind, &c.n, &c.bytes); err != nil {
				return err
			}
			cur := out[kind]
			cur.n += sign * c.n
			cur.bytes += int64(sign) * c.bytes
			out[kind] = cur
		}
		return rows.Err()
	}
	if !unfiltered {
		return out, add(1, `SELECT +a.kind, COUNT(*), IFNULL(SUM(a.size_bytes), 0) `+base+` GROUP BY +a.kind`, args...)
	}
	if err := add(1, `SELECT kind, COUNT(*), IFNULL(SUM(size_bytes), 0) FROM attachments GROUP BY kind`); err != nil {
		return nil, err
	}
	err := add(-1, `SELECT kind, COUNT(*), IFNULL(SUM(size_bytes), 0) FROM attachments
		WHERE email_id IN (SELECT id FROM emails WHERE `+quarantined+`) GROUP BY kind`)
	return out, err
}

// matchZipEntries returns the files of one zip that match the search.
func (s *Store) matchZipEntries(ctx context.Context, emailID int64, idx int, search attachmentSearch) ([]ZipEntry, int, error) {
	from := ` FROM zip_entries z WHERE z.email_id = ? AND z.att_idx = ? AND ` + search.entryCond
	args := append([]any{emailID, idx}, search.entryArgs...)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}
	m, err := queryAll(ctx, s.DB, func(rs rowScanner) (ZipEntry, error) {
		var e ZipEntry
		err := rs.Scan(&e.Name, &e.Pos, &e.Size, &e.Encrypted)
		e.ContentType = ziplist.TypeByName(e.Name)
		return e, err
	}, `SELECT z.name, z.pos, z.size_bytes, z.encrypted`+from+` ORDER BY z.pos LIMIT ?`,
		append(args, MaxEntryMatches)...)
	return m, total, err
}

// escapeLike makes s match literally inside a LIKE pattern with ESCAPE '\'.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
