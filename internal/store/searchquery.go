package store

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hwhang0917/local-eml/internal/redact"
)

// Search syntax. The search box takes plain words plus a few Gmail-style
// operators, so one line can say "the receipt from Amazon in 2019 with a PDF":
//
//	amazon receipt filename:pdf after:2019 before:2020
//
// Plain words match the subject, sender, recipients, body and attachment file
// names; every word must match somewhere (AND). "Quoted words" match as an
// exact phrase. A leading - excludes. Operators:
//
//	from:  to:  cc:  subject:  filename:   text in that field only
//	ext:pdf,xls                             a file with one of these extensions
//	with:a@x.com  with:@x.com               an address (or domain) in From, To or Cc
//	from:me  to:me  cc:me  with:me          the user's own addresses
//	has:attachment                          messages with attachments
//	is:starred  is:unread  is:read          message state
//	is:signed                               PGP or S/MIME signed mail
//	category:red  category:Work  category:none
//	                                        a category by colour or name
//	after:  before:  on:  until:            YYYY, YYYY-MM or YYYY-MM-DD
//	larger:  smaller:                       size, e.g. 500K, 2M, 1G
//	by:sound                                plain words also match by
//	                                        pronunciation (pinyin: bj finds 北京)
//	folder:12  folder:inbox  folder:sent  folder:none  folder:별표
//	                                        a folder (by id; an account's or
//	                                        file's top folder takes all of it),
//	                                        every inbox or sent folder, Unsorted,
//	                                        or every folder with that name
//
// Anything that doesn't parse as an operator (an unknown key, a bad date, an
// empty value while the person is still typing) is searched as plain text or
// dropped, never an error: a half-typed query should not blank the library.

type searchClause struct {
	// field is "" for a plain term, else the operator key.
	field  string
	value  string
	phrase bool
	negate bool
}

// searchOperators are the keys parseSearch recognises, each with the
// condition it adds. Anything else with a colon (a URL, a time like 10:30)
// stays a plain term.
var searchOperators = map[string]func(*condBuilder, searchClause){
	"from":     (*condBuilder).addFromOrSubject,
	"subject":  (*condBuilder).addFromOrSubject,
	"to":       (*condBuilder).addTo,
	"cc":       (*condBuilder).addCc,
	"filename": (*condBuilder).addFilename,
	"ext":      (*condBuilder).addExt,
	"with":     (*condBuilder).addWith,
	"has":      (*condBuilder).addHas,
	"is":       (*condBuilder).addIs,
	"category": (*condBuilder).addCategory,
	"folder":   (*condBuilder).addFolder,
	"after":    (*condBuilder).addPeriod,
	"before":   (*condBuilder).addPeriod,
	"on":       (*condBuilder).addPeriod,
	"until":    (*condBuilder).addPeriod,
	"larger":   (*condBuilder).addSize,
	"by":       (*condBuilder).addBy,
	"smaller":  (*condBuilder).addSize,
}

// operatorAliases are other spellings of an operator.
var operatorAliases = map[string]string{"extension": "ext"}

func isSearchOperator(key string) bool { return searchOperators[key] != nil }

// parseSearch splits a raw query into clauses. Keys are case-insensitive.
func parseSearch(raw string) []searchClause {
	return parseClauses(raw, isSearchOperator)
}

// parseClauses is parseSearch with the caller's own set of operators.
func parseClauses(raw string, known func(key string) bool) []searchClause {
	var out []searchClause
	rs := []rune(raw)
	i := 0
	for i < len(rs) {
		for i < len(rs) && unicode.IsSpace(rs[i]) {
			i++
		}
		if i >= len(rs) {
			break
		}
		c := searchClause{}
		// A lone "-" or one before a space is a literal, not a negation.
		if rs[i] == '-' && i+1 < len(rs) && !unicode.IsSpace(rs[i+1]) {
			c.negate = true
			i++
		}
		// Operator key: letters up to a colon, if the key is one we know.
		j := i
		for j < len(rs) && unicode.IsLetter(rs[j]) {
			j++
		}
		if j < len(rs) && rs[j] == ':' && j > i {
			key := strings.ToLower(string(rs[i:j]))
			if to, ok := operatorAliases[key]; ok {
				key = to
			}
			if known(key) {
				c.field = key
				i = j + 1
			}
		}
		if i < len(rs) && rs[i] == '"' {
			end := i + 1
			for end < len(rs) && rs[end] != '"' {
				end++
			}
			c.value = string(rs[i+1 : end])
			c.phrase = true
			i = end + 1
		} else {
			end := i
			for end < len(rs) && !unicode.IsSpace(rs[end]) {
				end++
			}
			c.value = string(rs[i:end])
			i = end
		}
		c.value = strings.TrimSpace(c.value)
		if c.value == "" {
			continue
		}
		out = append(out, c)
	}
	return out
}

// HasTextTerms reports whether a query matches message text (words or
// from/to/cc/subject), as opposed to only dates, flags and sizes.
func HasTextTerms(raw string) bool {
	return slices.ContainsFunc(parseSearch(raw), searchClause.readsText)
}

func (c searchClause) readsText() bool {
	switch c.field {
	case "", "from", "to", "cc", "subject":
		return true
	}
	return false
}

// searchConds turns a raw query into WHERE predicates on emails (never a
// JOIN, see listWhere). Dates are read in loc, as the date picker's are.
//
// With masked set, every condition that reads message text matches masked
// text for messages that have secrets (see addText).
func searchConds(raw string, loc *time.Location, masked bool, me []string) ([]string, []any) {
	return clauseConds(parseSearch(raw), loc, masked, me)
}

// clauseConds is searchConds for a query already parsed.
func clauseConds(clauses []searchClause, loc *time.Location, masked bool, me []string) ([]string, []any) {
	b := &condBuilder{loc: loc, masked: masked, me: me}
	for _, c := range clauses {
		b.sound = b.sound || c.isSound()
	}
	for _, c := range clauses {
		switch {
		case c.mentionsMe():
			b.addMe(c)
		case c.field == "":
			b.addPlainTerm(c)
		default:
			searchOperators[c.field](b, c)
		}
	}
	return b.conds, b.args
}

// condBuilder collects the WHERE predicates of one search.
type condBuilder struct {
	loc    *time.Location
	masked bool
	me     []string
	// sound: the query has by:sound, so Latin words also match readings.
	sound bool

	conds []string
	args  []any
}

func (b *condBuilder) add(negate bool, cond string, args ...any) {
	if negate {
		cond = "NOT " + cond
	}
	b.conds = append(b.conds, cond)
	b.args = append(b.args, args...)
}

// textMatch is one test on message text, in the two forms addText needs.
type textMatch struct {
	// cond reads emails_fts or emails columns.
	cond string
	args []any
	// maskedRowids is the same test on emails_fts_masked, as a SELECT of rowids.
	maskedRowids string
	maskedArgs   []any
	// extra is a condition no secret can reach (attachment names), kept as is
	// in both modes; it may be "".
	extra     string
	extraArgs []any
}

// ftsMatch is a full-text MATCH of q, on the plain and the masked index.
func ftsMatch(q string) textMatch {
	return textMatch{
		cond:         `id IN (SELECT rowid FROM emails_fts WHERE emails_fts MATCH ?)`,
		args:         []any{q},
		maskedRowids: `SELECT rowid FROM emails_fts_masked WHERE emails_fts_masked MATCH ?`,
		maskedArgs:   []any{q},
	}
}

// addText adds a condition on message text. When masking, a message with
// secrets is matched on its masked text instead, and one not yet scanned by
// this redact.Version is not matched on text at all.
func (b *condBuilder) addText(negate bool, m textMatch) {
	if !b.masked {
		cond := m.cond
		if m.extra != "" {
			cond = "(" + cond + " OR " + m.extra + ")"
		}
		b.add(negate, cond, append(m.args, m.extraArgs...)...)
		return
	}
	full := fmt.Sprintf(`((IFNULL(secret_scan, 0) = %d AND ((secret_count = 0 AND %s) OR id IN (%s)))`,
		redact.Version, m.cond, m.maskedRowids)
	if m.extra != "" {
		full += " OR " + m.extra
	}
	b.add(negate, full+")", append(append(m.args, m.maskedArgs...), m.extraArgs...)...)
}

// addChosung matches initial consonants (ㄴㅅ finds 남산), which the FTS index
// can't do. A plain word (files set) also matches attachment and zip entry
// names, as an ordinary word does.
func (b *condBuilder) addChosung(c searchClause, files bool) {
	ch := "%" + toChosung(c.value) + "%"
	m := textMatch{
		cond:         `chosung_text LIKE ?`,
		args:         []any{ch},
		maskedRowids: `SELECT rowid FROM emails_fts_masked WHERE chosung LIKE ?`,
		maskedArgs:   []any{ch},
	}
	if files {
		m.extra = fileSoundMatch("chosung")
		m.extraArgs = []any{ch, ch}
	}
	b.addText(c.negate, m)
}

// addMe handles from:me, to:me, cc:me and with:me, which stand for the
// user's own addresses (Settings > My addresses), as in Gmail.
func (b *condBuilder) addMe(c searchClause) {
	if len(b.me) == 0 {
		b.add(c.negate, `(0)`)
		return
	}
	args := []any{}
	for _, a := range b.me {
		args = append(args, a)
	}
	b.add(c.negate, `(id IN (SELECT email_id FROM email_addrs WHERE role IN (`+meRoles[c.field]+`)
				AND addr IN (`+strings.TrimSuffix(strings.Repeat("?,", len(b.me)), ",")+`)))`, args...)
}

func (b *condBuilder) addPlainTerm(c searchClause) {
	if hasJamo(c.value) {
		b.addChosung(c, true)
		return
	}
	m := withFold(withCJK(ftsMatch(ftsPhrase(c.value, c.phrase)), c.value, "",
		"subject", "from_addr", "to_addrs", "body_text"), c.value, "", c.phrase)
	m.extra, m.extraArgs = fileNameMatch(c.value)
	b.soundMatch(&m, c)
	b.addText(c.negate, m)
}

func (b *condBuilder) addFromOrSubject(c searchClause) {
	if hasJamo(c.value) {
		b.addChosung(c, false)
		return
	}
	col := "from_addr"
	if c.field == "subject" {
		col = "subject"
	}
	b.addText(c.negate, withFold(withCJK(ftsMatch(col+" : "+ftsPhrase(c.value, c.phrase)),
		c.value, col, col), c.value, col, c.phrase))
}

// addTo also covers Cc, like Gmail. Cc isn't in the FTS index, so it's a
// substring match on the stored JSON list.
func (b *condBuilder) addTo(c searchClause) {
	q, l := "to_addrs : "+ftsPhrase(c.value, c.phrase), likeContains(c.value)
	b.addText(c.negate, withFold(withCJK(textMatch{
		cond: `(id IN (SELECT rowid FROM emails_fts WHERE emails_fts MATCH ?)
				OR cc_addrs LIKE ? ESCAPE '\')`,
		args: []any{q, l},
		maskedRowids: `SELECT rowid FROM emails_fts_masked WHERE emails_fts_masked MATCH ?
				UNION SELECT rowid FROM emails_fts_masked WHERE cc_addrs LIKE ? ESCAPE '\'`,
		maskedArgs: []any{q, l},
	}, c.value, "to_addrs", "to_addrs"), c.value, "to_addrs", c.phrase))
}

func (b *condBuilder) addCc(c searchClause) {
	l := likeContains(c.value)
	b.addText(c.negate, textMatch{
		cond:         `cc_addrs LIKE ? ESCAPE '\'`,
		args:         []any{l},
		maskedRowids: `SELECT rowid FROM emails_fts_masked WHERE cc_addrs LIKE ? ESCAPE '\'`,
		maskedArgs:   []any{l},
	})
}

// addFilename counts files inside zip attachments too.
func (b *condBuilder) addFilename(c searchClause) {
	if hasJamo(c.value) {
		ch := "%" + toChosung(c.value) + "%"
		b.add(c.negate, "("+fileSoundMatch("chosung")+")", ch, ch)
		return
	}
	cond, args := fileNameMatch(c.value)
	b.add(c.negate, "("+cond+")", args...)
}

// addExt matches the end of a file's name: ext:xls is .xls and not .xlsx.
// Files inside zip attachments count, as they do for filename:.
func (b *condBuilder) addExt(c searchClause) {
	att, args := extMatch("filename", c.value)
	if att == "" {
		return
	}
	entry, _ := extMatch("name", c.value)
	b.add(c.negate, `(id IN (SELECT email_id FROM attachments WHERE `+att+`)
				OR id IN (SELECT email_id FROM zip_entries WHERE `+entry+`))`, append(args, args...)...)
}

// fileNameMatch matches messages with an attachment or zip entry whose name
// contains term with case and accents folded (Café.pdf for cafe, MÜLLER.pdf
// for müller). A name the backfill hasn't folded yet is matched as typed,
// case-insensitive for A–Z only, as LIKE is.
func fileNameMatch(term string) (string, []any) {
	f, l := likeContains(fold(term)), likeContains(term)
	return fileFoldMatch, []any{f, l, f, l}
}

// addWith takes a whole address, or @domain for everyone there. It reads the
// address table, which holds no message text, so masking has nothing to hide
// here.
func (b *condBuilder) addWith(c searchClause) {
	v := strings.ToLower(strings.Trim(c.value, "<>"))
	if strings.HasPrefix(v, "@") {
		b.add(c.negate, `(id IN (SELECT email_id FROM email_addrs WHERE addr LIKE ? ESCAPE '\'))`,
			strings.TrimSuffix(likeContains(v), "%"))
		return
	}
	b.add(c.negate, `(id IN (SELECT email_id FROM email_addrs WHERE addr = ?))`, v)
}

// minHasAttachmentPrefix is the shortest spelling has: accepts: has:attach,
// has:attachment and has:attachments all work.
const minHasAttachmentPrefix = len("attach")

func (b *condBuilder) addHas(c searchClause) {
	if v := strings.ToLower(c.value); len(v) >= minHasAttachmentPrefix && strings.HasPrefix("attachments", v) {
		b.add(c.negate, `(has_attachments = 1)`)
	}
}

func (b *condBuilder) addIs(c searchClause) {
	switch strings.ToLower(c.value) {
	case "starred":
		b.add(c.negate, `(starred = 1)`)
	case "unread":
		b.add(c.negate, `(read = 0)`)
	case "read":
		b.add(c.negate, `(read = 1)`)
	case "signed":
		// signature is NULL until the startup repair reaches the row; such
		// a row counts as unsigned for now, both ways round.
		b.add(c.negate, `(IFNULL(signature, '') <> '')`)
	}
}

// addCategory matches by colour or name. The library's category button
// writes the colour, which survives a rename; a name typed by hand works too.
func (b *condBuilder) addCategory(c searchClause) {
	if strings.EqualFold(c.value, "none") {
		b.add(c.negate, `(category_id IS NULL)`)
		return
	}
	b.add(c.negate, `(category_id IN (SELECT id FROM categories WHERE color = lower(?) OR (name <> '' AND lower(name) = lower(?))))`,
		c.value, c.value)
}

// addFolder reads the folder tables (see folders.go), which hold no message
// text. An id takes that folder's own mail, as a mail program shows a folder;
// the source's own folder (path ”) takes the whole account or file. Unknown
// values match nothing rather than everything, so a stale link shows an
// empty list.
func (b *condBuilder) addFolder(c searchClause) {
	v := strings.ToLower(c.value)
	switch v {
	case "none":
		b.add(c.negate, `(id NOT IN (SELECT email_id FROM email_folders))`)
		return
	case RoleInbox, RoleSent:
		b.add(c.negate, `(id IN (SELECT ef.email_id FROM email_folders ef
			JOIN folders f ON f.id = ef.folder_id WHERE f.role = ?))`, v)
		return
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		b.addFolderName(c)
		return
	}
	if id <= 0 {
		b.add(c.negate, `(0)`)
		return
	}
	b.add(c.negate, `(id IN (SELECT ef.email_id FROM email_folders ef
		JOIN folders f ON f.id = ef.folder_id
		JOIN folders p ON p.source_id = f.source_id
		WHERE p.id = ? AND (p.path = '' OR f.id = p.id)))`, id)
}

// addFolderName finds folders by name: folder:별표 or folder:"Sent Items".
// A folder matches by the name it was given in the folder view, its own
// name (the last part of its path) or its whole path (folder:Takeout/메일/별표);
// an account or file matches by its shown name and takes all of its mail.
// Every folder of that name counts, in any account or file. Case is ignored
// for ASCII letters.
func (b *condBuilder) addFolderName(c searchClause) {
	v := strings.ToLower(strings.Trim(strings.TrimSpace(c.value), "/"))
	if v == "" {
		b.add(c.negate, `(0)`)
		return
	}
	b.add(c.negate, `(id IN (SELECT ef.email_id FROM email_folders ef
		JOIN folders f ON f.id = ef.folder_id
		JOIN mail_sources m ON m.id = f.source_id
		WHERE (f.path <> '' AND (lower(f.label) = ? OR lower(f.path) = ?
		       OR lower(f.path) LIKE ? ESCAPE '\'))
		   OR lower(m.label) = ? OR (m.label = '' AND lower(m.name) = ?)))`,
		v, v, "%/"+escapeLike(v), v, v)
}

// addPeriod handles the date operators. after: and on: start at the period's
// first second; before: ends just before it, so after:2019 before:2020 is
// exactly 2019. until: includes the period, which is what the date picker's
// end day means.
func (b *condBuilder) addPeriod(c searchClause) {
	start, end, ok := parsePeriod(c.value, b.loc)
	if !ok {
		return
	}
	switch c.field {
	case "after":
		b.add(c.negate, `sent_at >= ?`, start)
	case "before":
		b.add(c.negate, `(sent_at > 0 AND sent_at < ?)`, start)
	case "on":
		b.add(c.negate, `(sent_at >= ? AND sent_at < ?)`, start, end)
	case "until":
		b.add(c.negate, `(sent_at > 0 AND sent_at < ?)`, end)
	}
}

func (b *condBuilder) addSize(c searchClause) {
	n, ok := parseSize(c.value)
	if !ok {
		return
	}
	op := ">="
	if c.field == "smaller" {
		op = "<"
	}
	b.add(c.negate, `(size_bytes `+op+` ?)`, n)
}

// meRoles are the email_addrs roles each operator means with "me". to:
// covers Cc, as the plain to: operator does.
var meRoles = map[string]string{"from": "0", "to": "1, 2", "cc": "2", "with": "0, 1, 2"}

// mentionsMe reports whether the clause is from:me, to:me, cc:me or with:me.
func (c searchClause) mentionsMe() bool {
	_, ok := meRoles[c.field]
	return ok && !c.phrase && strings.EqualFold(c.value, "me")
}

// QueryMentionsMe reports whether a query uses from:me, to:me, cc:me or
// with:me, so callers only look the user's addresses up when needed.
func QueryMentionsMe(raw string) bool {
	return slices.ContainsFunc(parseSearch(raw), searchClause.mentionsMe)
}

// ftsPhrase quotes a term for FTS5. A bare word is a prefix match, as the
// search box always did; a quoted one must match exactly.
func ftsPhrase(v string, exact bool) string {
	q := `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	if !exact {
		q += "*"
	}
	return q
}

// likeContains builds a LIKE pattern matching v anywhere, with the wildcard
// characters in v taken literally (paired with ESCAPE '\').
func likeContains(v string) string {
	return "%" + escapeLike(v) + "%"
}

// parsePeriod reads YYYY, YYYY-MM or YYYY-MM-DD (slashes or dots also work)
// as a span of local time, returned as [start, end) unix seconds.
func parsePeriod(v string, loc *time.Location) (int64, int64, bool) {
	v = strings.NewReplacer("/", "-", ".", "-").Replace(v)
	parts := strings.Split(v, "-")
	nums := make([]int, len(parts))
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, 0, false
		}
		nums[i] = n
	}
	switch len(nums) {
	case 1:
		if nums[0] < 1970 || nums[0] > 9999 {
			return 0, 0, false
		}
		s := time.Date(nums[0], 1, 1, 0, 0, 0, 0, loc)
		return s.Unix(), s.AddDate(1, 0, 0).Unix(), true
	case 2:
		if nums[0] < 1970 || nums[1] < 1 || nums[1] > 12 {
			return 0, 0, false
		}
		s := time.Date(nums[0], time.Month(nums[1]), 1, 0, 0, 0, 0, loc)
		return s.Unix(), s.AddDate(0, 1, 0).Unix(), true
	case 3:
		if nums[0] < 1970 || nums[1] < 1 || nums[1] > 12 || nums[2] < 1 || nums[2] > 31 {
			return 0, 0, false
		}
		s := time.Date(nums[0], time.Month(nums[1]), nums[2], 0, 0, 0, 0, loc)
		// time.Date normalises Feb 31 to Mar 3; reject instead of surprising.
		if s.Day() != nums[2] {
			return 0, 0, false
		}
		return s.Unix(), s.AddDate(0, 0, 1).Unix(), true
	}
	return 0, 0, false
}

// parseSize reads a byte count with an optional K, M or G suffix (KB, MB, GB
// too), binary multiples as file managers show them.
func parseSize(v string) (int64, bool) {
	v = strings.ToUpper(strings.TrimSpace(v))
	v = strings.TrimSuffix(v, "B")
	mult := int64(1)
	switch {
	case strings.HasSuffix(v, "K"):
		mult, v = 1<<10, strings.TrimSuffix(v, "K")
	case strings.HasSuffix(v, "M"):
		mult, v = 1<<20, strings.TrimSuffix(v, "M")
	case strings.HasSuffix(v, "G"):
		mult, v = 1<<30, strings.TrimSuffix(v, "G")
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 {
		return 0, false
	}
	return int64(f * float64(mult)), true
}
