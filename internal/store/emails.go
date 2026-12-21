package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/risk"
)

type Email struct {
	ID              int64     `json:"id"`
	SHA256          string    `json:"sha256"`
	Filename        string    `json:"filename"`
	Subject         string    `json:"subject"`
	FromAddr        string    `json:"from"`
	ToAddrs         []string  `json:"to"`
	CcAddrs         []string  `json:"cc"`
	MessageID       string    `json:"message_id"`
	ThreadID        string    `json:"thread_id,omitempty"`
	SentAt          time.Time `json:"sent_at"`
	ReceivedAt      time.Time `json:"received_at"`
	SizeBytes       int64     `json:"size_bytes"`
	HasAttachments  bool      `json:"has_attachments"`
	AttachmentCount int       `json:"attachment_count"`
	ImportedAt      time.Time `json:"imported_at"`
	Starred         bool      `json:"starred"`
	// Read is only shown by the SPA while read tracking is on; new rows are unread.
	Read bool `json:"read"`
	// Flag is "" or one of FlagSpam / FlagPhishing / FlagSafe.
	Flag string `json:"flag"`
	// Risk lists phishing findings (see internal/risk); nil until assessed.
	Risk []risk.Reason `json:"risk"`
	// Signature is "pgp", "pgp-inline" or "smime" for signed mail (see
	// internal/mailsig); empty when unsigned or not looked at yet.
	Signature string `json:"signature,omitempty"`
	// ThreadCount is only populated by grouped listings: how many messages the
	// row's conversation holds (1 for a singleton).
	ThreadCount int `json:"thread_count,omitempty"`
	// Nil when uncategorized. A pointer so the JSON omits the field entirely
	// rather than shipping a 0 the SPA would have to special-case.
	CategoryID *int64 `json:"category_id,omitempty"`
}

type EmailRow struct {
	Email
	BodyText string
	// Attachments fill the attachments table alongside the row.
	Attachments []AttachmentMeta
	// FolderID, when set, files the message in that folder in the same
	// transaction (see folders.go), so filing costs an import no extra commit.
	FolderID int64
}

var ErrDuplicate = errors.New("email already exists")

func (s *Store) InsertEmail(ctx context.Context, e EmailRow) (int64, error) {
	to, _ := json.Marshal(stringsOrEmpty(e.ToAddrs))
	cc, _ := json.Marshal(stringsOrEmpty(e.CcAddrs))
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	// Ids come from the high-water mark rather than SQLite's max(id)+1 so a
	// deleted row's number is never handed out again — see email_id_seq in the
	// schema for why the contentless FTS index depends on that.
	id, err := nextEmailID(ctx, tx)
	if err != nil {
		return 0, err
	}

	chosung := toChosung(e.Subject + " " + e.FromAddr)
	reading := readingText(e.Subject, e.FromAddr)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO emails (id, sha256, filename, subject, from_addr, to_addrs, cc_addrs,
			message_id, thread_id, sent_at, received_at, size_bytes, has_attachments,
			attachment_count, imported_at, chosung_text, reading_text, risk, signature)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, e.SHA256, e.Filename, e.Subject, e.FromAddr, string(to), string(cc),
		e.MessageID, nullIfEmpty(e.ThreadID), unixOrZero(e.SentAt), unixOrZero(e.ReceivedAt),
		e.SizeBytes, e.HasAttachments, e.AttachmentCount, time.Now().Unix(), chosung, reading, riskJSON(e.Risk),
		e.Signature,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO emails_fts (rowid, subject, from_addr, to_addrs, body_text)
		VALUES (?,?,?,?,?)`,
		id, e.Subject, e.FromAddr, string(to), e.BodyText,
	); err != nil {
		return 0, err
	}

	if err := insertCJK(ctx, tx, id, e.Subject, e.FromAddr, e.ToAddrs, e.BodyText); err != nil {
		return 0, err
	}
	if err := insertFold(ctx, tx, id, e.Subject, e.FromAddr, e.ToAddrs, e.BodyText); err != nil {
		return 0, err
	}

	if err := writeSecretScan(ctx, tx, id,
		maskFields(e.Subject, e.FromAddr, e.ToAddrs, e.CcAddrs, e.BodyText)); err != nil {
		return 0, err
	}

	if err := insertAttachments(ctx, tx, id, e.Attachments); err != nil {
		return 0, err
	}

	if err := insertEmailAddrs(ctx, tx, id, messageAddrs(e.FromAddr, e.ToAddrs, e.CcAddrs)); err != nil {
		return 0, err
	}

	if e.FolderID > 0 {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO email_folders (email_id, folder_id) VALUES (?, ?)`, id, e.FolderID); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if reading != "" || filesHaveHan(e.Attachments) {
		s.readings.mark()
	}
	return id, nil
}

func nextEmailID(ctx context.Context, tx *sql.Tx) (int64, error) {
	// MAX against the live table too, so a database written before the sequence
	// existed cannot hand out an id that is already taken.
	if _, err := tx.ExecContext(ctx, `
		UPDATE email_id_seq
		SET next_id = MAX(next_id, (SELECT IFNULL(MAX(id), 0) + 1 FROM emails))
		WHERE id = 1`); err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx,
		`SELECT next_id FROM email_id_seq WHERE id = 1`).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE email_id_seq SET next_id = ? WHERE id = 1`, id+1); err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteEmailBySHA removes the row for a message whose blob has gone missing.
// The contentless FTS index cannot be updated (see email_id_seq in the schema),
// so its entry is left behind; it resolves to no row and its id is never
// reissued, so searches stay correct.
func (s *Store) DeleteEmailBySHA(ctx context.Context, sha string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM emails WHERE sha256 = ?`, sha)
	if err != nil {
		return err
	}
	return requireRow(res, ErrEmailNotFound)
}

func (s *Store) EmailExists(ctx context.Context, sha string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM emails WHERE sha256 = ?`, sha).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) GetEmailBySHA(ctx context.Context, sha string) (*Email, error) {
	row := s.DB.QueryRowContext(ctx,
		`SELECT `+emailCols+` FROM emails WHERE sha256 = ?`, sha)
	return scanEmail(row)
}

// ListThread returns every email sharing threadID, oldest first.
func (s *Store) ListThread(ctx context.Context, threadID string) ([]Email, error) {
	return queryAll(ctx, s.DB, scanEmailValue,
		`SELECT `+emailCols+` FROM emails WHERE thread_id = ? AND `+notQuarantined+
			` ORDER BY sent_at ASC, id ASC`, threadID)
}

var ErrEmailNotFound = errors.New("email not found")

type ExportEntry struct {
	SHA256   string
	Filename string
}

func (s *Store) AllExportEntries(ctx context.Context) ([]ExportEntry, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (ExportEntry, error) {
		var e ExportEntry
		err := rs.Scan(&e.SHA256, &e.Filename)
		return e, err
	}, `SELECT sha256, COALESCE(filename, '') FROM emails ORDER BY sent_at DESC, id DESC`)
}

// EmailAttachmentRow is the minimal projection the attachment-count backfill
// needs to decide whether a row must be re-parsed and rewritten.
type EmailAttachmentRow struct {
	ID              int64
	SHA256          string
	AttachmentCount int
}

func (s *Store) ListEmailAttachmentCounts(ctx context.Context) ([]EmailAttachmentRow, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (EmailAttachmentRow, error) {
		var r EmailAttachmentRow
		err := rs.Scan(&r.ID, &r.SHA256, &r.AttachmentCount)
		return r, err
	}, `SELECT id, sha256, COALESCE(attachment_count, 0) FROM emails`)
}

func (s *Store) SetEmailAttachmentCount(ctx context.Context, id int64, count int) error {
	_, err := s.DB.ExecContext(ctx,
		`UPDATE emails SET has_attachments = ?, attachment_count = ? WHERE id = ?`,
		count > 0, count, id)
	return err
}

// BackfillRow is the minimal projection a blob re-parse backfill needs.
type BackfillRow struct {
	ID     int64
	SHA256 string
}

// ListEmailsMissingThreadID returns rows imported before conversations existed.
func (s *Store) ListEmailsMissingThreadID(ctx context.Context) ([]BackfillRow, error) {
	return s.listBackfillRows(ctx, `thread_id IS NULL`)
}

// ListEmailsMissingRisk returns rows the phishing heuristics never saw.
func (s *Store) ListEmailsMissingRisk(ctx context.Context) ([]BackfillRow, error) {
	return s.listBackfillRows(ctx, `risk IS NULL`)
}

// ListEmailsMissingSignature returns rows imported before signed mail was
// recognised.
func (s *Store) ListEmailsMissingSignature(ctx context.Context) ([]BackfillRow, error) {
	return s.listBackfillRows(ctx, `signature IS NULL`)
}

// SetEmailSignature records the kind of signature a row carries ("" for
// none), so the startup repair doesn't look at it again.
func (s *Store) SetEmailSignature(ctx context.Context, id int64, kind string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE emails SET signature = ? WHERE id = ?`, kind, id)
	return err
}

func (s *Store) listBackfillRows(ctx context.Context, where string) ([]BackfillRow, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (BackfillRow, error) {
		var r BackfillRow
		err := rs.Scan(&r.ID, &r.SHA256)
		return r, err
	}, `SELECT id, sha256 FROM emails WHERE `+where)
}

func (s *Store) SetEmailThreadID(ctx context.Context, id int64, threadID string) error {
	_, err := s.DB.ExecContext(ctx,
		`UPDATE emails SET thread_id = ? WHERE id = ?`, nullIfEmpty(threadID), id)
	return err
}

func (s *Store) SetEmailStarred(ctx context.Context, sha string, starred bool) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE emails SET starred = ? WHERE sha256 = ?`, starred, sha)
	if err != nil {
		return err
	}
	return requireRow(res, ErrEmailNotFound)
}

func (s *Store) SetEmailRead(ctx context.Context, sha string, read bool) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE emails SET read = ? WHERE sha256 = ?`, read, sha)
	if err != nil {
		return err
	}
	return requireRow(res, ErrEmailNotFound)
}

// SetAllEmailsRead applies the first-time read-tracking choice to every row.
func (s *Store) SetAllEmailsRead(ctx context.Context, read bool) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE emails SET read = ?`, read)
	return err
}

type ListOptions struct {
	Query       string
	StarredOnly bool
	UnreadOnly  bool
	// FlaggedOnly lists spam/phishing instead of hiding it (settings page).
	FlaggedOnly bool
	Sort        string
	Order       string
	Limit       int
	Offset      int
	// From and To bound sent_at, in unix seconds; zero means unbounded. Both
	// ends are inclusive, so the caller decides where a day starts and ends.
	From int64
	To   int64
	// CategoryID restricts to one category; nil means any. Uncategorized wins
	// when both are set, since "no category" and "this category" can't both hold.
	CategoryID    *int64
	Uncategorized bool
	// GroupThreads collapses each conversation to its newest matching message,
	// with ThreadCount carrying the group size. Filters apply to members before
	// grouping, so a search shows every conversation containing a match.
	GroupThreads bool
	// MaskSecrets matches words against text with secrets masked (see
	// secrets.go), so a search can't reveal what an AI agent may not read.
	MaskSecrets bool
	// me is what from:me and friends match; filled by resolveMe.
	me []string
}

// resolveMe looks the user's own addresses up when the query needs them.
func (s *Store) resolveMe(ctx context.Context, opts *ListOptions) error {
	if !QueryMentionsMe(opts.Query) {
		return nil
	}
	me, _, err := s.MyAddresses(ctx)
	opts.me = me
	return err
}

// Page-size bounds for listings. Out-of-range requests fall back to the
// default rather than failing, so a stale link still shows something.
const (
	DefaultPageSize = 50
	MaxPageSize     = 500
)

// ClampPageSize is the limit ListEmails will actually use for a request.
func ClampPageSize(limit int) int {
	if limit <= 0 || limit > MaxPageSize {
		return DefaultPageSize
	}
	return limit
}

// emailCols is the projection scanEmail expects, in order.
const emailCols = `id, sha256, filename, subject, from_addr, to_addrs, cc_addrs,
	message_id, COALESCE(thread_id, '') AS thread_id, sent_at, received_at, size_bytes,
	has_attachments, attachment_count, imported_at, starred, category_id, flag, risk, read,
	COALESCE(signature, '') AS signature`

func (s *Store) ListEmails(ctx context.Context, opts ListOptions) ([]Email, int, error) {
	opts.Limit = ClampPageSize(opts.Limit)
	if err := s.resolveMe(ctx, &opts); err != nil {
		return nil, 0, err
	}
	sortCol := "sent_at"
	switch opts.Sort {
	case "from_addr", "subject", "size_bytes", "imported_at", "sent_at":
		sortCol = opts.Sort
	}
	order := sqlOrder(opts.Order)
	where, args := listWhere(opts)

	if opts.GroupThreads {
		return s.listGrouped(ctx, where, args, sortCol, order, opts.Limit, opts.Offset)
	}

	cacheable := usesSearchCache(where, opts)
	if cacheable {
		ids, ok, err := s.cachedSearch(ctx, where, args, sortCol, order)
		if err != nil {
			return nil, 0, err
		}
		if !ok && sortCol == "sent_at" {
			ids, err = s.fillSearch(ctx, where, args, sortCol, order)
			if err != nil {
				return nil, 0, err
			}
			ok = true
		}
		if ok {
			lo := min(max(opts.Offset, 0), len(ids))
			hi := min(lo+opts.Limit, len(ids))
			out, err := s.emailsByID(ctx, ids[lo:hi])
			if err != nil {
				return nil, 0, err
			}
			return out, len(ids), nil
		}
		// Served the old way below; the next page will find it cached.
		defer s.fillSearchLater(where, args, sortCol, order)
	}

	var total int
	var err error
	if where == "WHERE "+notQuarantined {
		// Nothing to filter on but quarantine: take the cheap count.
		total, err = countVisible(ctx, s.DB)
	} else {
		err = s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM emails "+where, args...).Scan(&total)
	}
	if err != nil {
		return nil, 0, err
	}
	out, err := queryAll(ctx, s.DB, scanEmailValue, `SELECT `+emailCols+` FROM emails `+where+
		` ORDER BY `+sortCol+` `+order+`, id `+order+` LIMIT ? OFFSET ?`, append(args, opts.Limit, opts.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// groupWalkMin is the number of conversations from which listGrouped walks
// the sort order instead of ranking every match; see there. A var so tests
// can drive both paths.
var groupWalkMin = 1000

// listGrouped lists conversations: each one shows as its newest matching
// message (ties broken by the higher id), with ThreadCount set to how many of
// its messages match. Messages without a thread key stand alone.
//
// It used to rank every match with window functions, carrying every column
// through the sort: 0.8 s for the whole archive at 100k messages. Now the
// count comes first and picks one of two page queries:
//
//   - Many conversations (the plain listing, a common word): walk the sort
//     order and keep a message when no newer message of its conversation also
//     matches. A page fills after a few dozen rows, so this stops early
//     (under 1 ms instead of 0.8 s for the plain listing). The filters repeat
//     inside NOT EXISTS, where their bare column names bind to the inner
//     emails AS n, the innermost table, so the same text tests the newer
//     message.
//   - Few conversations (a rare word, a negated common word): a walk would
//     read most of the archive to fill a page, so rank the matches instead,
//     on ids alone, then fetch only the page's rows.
func (s *Store) listGrouped(ctx context.Context, where string, args []any, sortCol, order string, limit, offset int) ([]Email, int, error) {
	and := andConds(where)
	// Standalone messages plus distinct conversations. Unfiltered, two
	// queries that each use an index win; with a search, one pass keeps the
	// search from running twice.
	countQ, countArgs := `SELECT COUNT(DISTINCT thread_id) + COUNT(*) - COUNT(thread_id)
		FROM emails `+where, args
	if where == "WHERE "+notQuarantined {
		countQ = `SELECT (SELECT COUNT(*) FROM emails WHERE thread_id IS NULL` + and + `)
			+ (SELECT COUNT(DISTINCT thread_id) FROM emails WHERE thread_id IS NOT NULL` + and + `)`
		countArgs = nil
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, countQ, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	var q string
	if total >= groupWalkMin {
		from := `emails`
		if sortCol == "sent_at" {
			// Left to itself the planner starts from the search's match list
			// and sorts all of it, which defeats stopping early.
			from = `emails INDEXED BY idx_emails_sent_at`
		}
		cond := `(thread_id IS NULL OR NOT EXISTS (
			SELECT 1 FROM emails AS n INDEXED BY idx_emails_thread
			WHERE n.thread_id = emails.thread_id
				AND (n.sent_at > emails.sent_at OR (n.sent_at = emails.sent_at AND n.id > emails.id))` + and + `))`
		if where == "" {
			where = "WHERE " + cond
		} else {
			where += " AND " + cond
		}
		q = `SELECT ` + emailCols + ` FROM ` + from + ` ` + where
	} else {
		q = `SELECT ` + emailCols + ` FROM emails WHERE id IN (
			SELECT id FROM (
				SELECT id, ROW_NUMBER() OVER (PARTITION BY COALESCE(thread_id, 'solo:' || id)
					ORDER BY sent_at DESC, id DESC) AS rn
				FROM emails ` + where + `
			) WHERE rn = 1)`
	}
	pageArgs := append([]any{}, args...)
	if total >= groupWalkMin {
		pageArgs = append(pageArgs, args...)
	}
	out, err := queryAll(ctx, s.DB, scanEmailValue,
		q+` ORDER BY `+sortCol+` `+order+` LIMIT ? OFFSET ?`, append(pageArgs, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	if err := s.fillThreadCounts(ctx, out, and, args); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// andConds turns listWhere's "WHERE a AND b" into " AND a AND b", to append
// to a query that has a WHERE of its own; "" stays "".
func andConds(where string) string {
	if where == "" {
		return ""
	}
	return " AND " + strings.TrimPrefix(where, "WHERE ")
}

// fillThreadCounts sets ThreadCount on a page of conversation heads: how
// many messages of each conversation match the same filters (and, from
// andConds), 1 for a message without one. One query for the page.
func (s *Store) fillThreadCounts(ctx context.Context, page []Email, and string, args []any) error {
	rowsOf := map[string][]int{}
	var tids []any
	for i := range page {
		page[i].ThreadCount = 1
		if t := page[i].ThreadID; t != "" {
			if _, seen := rowsOf[t]; !seen {
				tids = append(tids, t)
			}
			rowsOf[t] = append(rowsOf[t], i)
		}
	}
	if len(tids) == 0 {
		return nil
	}
	type threadCount struct {
		tid string
		n   int
	}
	counts, err := queryAll(ctx, s.DB, func(rs rowScanner) (threadCount, error) {
		var c threadCount
		err := rs.Scan(&c.tid, &c.n)
		return c, err
	}, `SELECT thread_id, COUNT(*) FROM emails WHERE thread_id IN (`+
		strings.TrimSuffix(strings.Repeat("?,", len(tids)), ",")+`)`+and+
		` GROUP BY thread_id`, append(tids, args...)...)
	if err != nil {
		return err
	}
	for _, c := range counts {
		for _, i := range rowsOf[c.tid] {
			page[i].ThreadCount = c.n
		}
	}
	return nil
}

// listWhere builds the WHERE clause both the count and the page query share.
// It must stay a plain predicate on emails, never a JOIN: a join would make
// the COUNT(*) double-count.
func listWhere(opts ListOptions) (string, []any) {
	args := []any{}
	conds := []string{}
	// The search box's words and operators (see searchquery.go).
	qConds, qArgs := searchConds(opts.Query, time.Local, opts.MaskSecrets, opts.me)
	conds = append(conds, qConds...)
	args = append(args, qArgs...)
	if opts.StarredOnly {
		conds = append(conds, `starred = 1`)
	}
	if opts.UnreadOnly {
		conds = append(conds, `read = 0`)
	}
	// Flagged mail never mixes with the library; it only appears when asked for.
	if opts.FlaggedOnly {
		conds = append(conds, quarantined)
	} else {
		conds = append(conds, notQuarantined)
	}
	if opts.Uncategorized {
		conds = append(conds, `category_id IS NULL`)
	} else if opts.CategoryID != nil {
		conds = append(conds, `category_id = ?`)
		args = append(args, *opts.CategoryID)
	}
	// Messages with no parseable Date header store sent_at = 0, so any bound
	// drops them — which is what a date filter should do.
	if opts.From > 0 {
		conds = append(conds, `sent_at >= ?`)
		args = append(args, opts.From)
	}
	if opts.To > 0 {
		conds = append(conds, `sent_at <= ?`)
		args = append(args, opts.To)
	}
	if len(conds) == 0 {
		return "", args
	}
	return "WHERE " + strings.Join(conds, " AND "), args
}

// scanEmailValue adapts scanEmail to queryAll.
func scanEmailValue(rs rowScanner) (Email, error) {
	e, err := scanEmail(rs)
	if err != nil {
		return Email{}, err
	}
	return *e, nil
}

func scanEmail(rs rowScanner) (*Email, error) {
	e := Email{}
	var to, cc string
	var sentAt, recvAt, importedAt int64
	var hasAtt, starred, read int
	var categoryID sql.NullInt64
	var riskJSON sql.NullString
	err := rs.Scan(&e.ID, &e.SHA256, &e.Filename, &e.Subject, &e.FromAddr,
		&to, &cc, &e.MessageID, &e.ThreadID, &sentAt, &recvAt, &e.SizeBytes,
		&hasAtt, &e.AttachmentCount, &importedAt, &starred, &categoryID, &e.Flag, &riskJSON, &read,
		&e.Signature)
	if err != nil {
		return nil, err
	}
	e.Starred = starred != 0
	e.Read = read != 0
	if riskJSON.Valid {
		_ = json.Unmarshal([]byte(riskJSON.String), &e.Risk)
	}
	if categoryID.Valid {
		id := categoryID.Int64
		e.CategoryID = &id
	}
	if to != "" {
		_ = json.Unmarshal([]byte(to), &e.ToAddrs)
	}
	if cc != "" {
		_ = json.Unmarshal([]byte(cc), &e.CcAddrs)
	}
	e.SentAt = timeFromUnix(sentAt)
	e.ReceivedAt = timeFromUnix(recvAt)
	e.ImportedAt = timeFromUnix(importedAt)
	e.HasAttachments = hasAtt != 0
	return &e, nil
}

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// timeFromUnix is the inverse of unixOrZero: 0 stays the zero time.
func timeFromUnix(secs int64) time.Time {
	if secs == 0 {
		return time.Time{}
	}
	return time.Unix(secs, 0).UTC()
}

// nullIfEmpty keeps "no thread" as NULL so the partial index stays small and
// the backfill's IS NULL filter means "never derived", not "derived as none".
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func stringsOrEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") ||
		strings.Contains(msg, "unique constraint")
}

// Email flags. Spam and phishing quarantine the message: hidden from the
// library and rendered as plain text only; the server refuses HTML, inline
// images and attachments for it. Safe is the user's veto of the phishing
// heuristic — the message is untouched, only the warning goes away.
const (
	FlagSpam     = "spam"
	FlagPhishing = "phishing"
	FlagSafe     = "safe"
)

// SQL predicates for the two flag classes; every listing must agree on them.
// The not-empty test inside quarantined adds nothing logically, but it is
// what lets SQLite use the partial index idx_emails_flag, whose WHERE is that
// same test: the planner cannot work out on its own that IN (...) implies it.
const (
	quarantineSet  = `('` + FlagSpam + `', '` + FlagPhishing + `')`
	quarantined    = `(flag != '' AND flag IN ` + quarantineSet + `)`
	notQuarantined = `flag NOT IN ` + quarantineSet
)

// countVisible counts every message that is not quarantined. A plain
// COUNT(*) ... WHERE notQuarantined reads every row of emails (24 ms at 100k
// messages); the total minus the few quarantined ones comes from SQLite's
// whole-table count and the partial flag index instead (well under 1 ms).
func countVisible(ctx context.Context, q queryRower) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM emails)
		- (SELECT COUNT(*) FROM emails WHERE `+quarantined+`)`).Scan(&n)
	return n, err
}

// Quarantined reports whether flag hides the message and strips it to text.
func Quarantined(flag string) bool {
	return flag == FlagSpam || flag == FlagPhishing
}

var ErrInvalidFlag = errors.New("flag must be \"\", \"spam\", \"phishing\" or \"safe\"")

func (s *Store) SetEmailFlag(ctx context.Context, sha, flag string) error {
	switch flag {
	case "", FlagSpam, FlagPhishing, FlagSafe:
	default:
		return ErrInvalidFlag
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE emails SET flag = ? WHERE sha256 = ?`, flag, sha)
	if err != nil {
		return err
	}
	return requireRow(res, ErrEmailNotFound)
}

// riskJSON serialises findings for storage; a nil slice still stores "[]" so
// the row counts as assessed.
func riskJSON(rs []risk.Reason) string {
	if rs == nil {
		rs = []risk.Reason{}
	}
	b, _ := json.Marshal(rs)
	return string(b)
}

func (s *Store) SetEmailRisk(ctx context.Context, id int64, rs []risk.Reason) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE emails SET risk = ? WHERE id = ?`, riskJSON(rs), id)
	return err
}

// IntegrityRow is what a library verification needs: the hash the message
// was stored under, and enough to name it in a report.
type IntegrityRow struct {
	SHA256  string
	Subject string
	From    string
}

// ListIntegrityRows returns every message, oldest import first.
func (s *Store) ListIntegrityRows(ctx context.Context) ([]IntegrityRow, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (IntegrityRow, error) {
		var r IntegrityRow
		err := rs.Scan(&r.SHA256, &r.Subject, &r.From)
		return r, err
	}, `SELECT sha256, COALESCE(subject, ''), COALESCE(from_addr, '') FROM emails ORDER BY id`)
}
