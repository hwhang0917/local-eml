package store

import (
	"slices"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/japanese"
	"github.com/hwhang0917/local-eml/internal/pinyin"
)

// The attachment browser takes the Library's search syntax (searchquery.go),
// read for files instead of messages:
//
//	from:test ext:pdf,xls larger:5M
//
//	plain words, filename:   the file's name (never the message's text)
//	ext:                     the file's extension; a comma means "or"
//	larger:  smaller:        the file's size, not the message's
//	type:pdf,image           one of AttachmentKinds; this page only
//
// Every other operator (from:, subject:, after:, is: ...) picks the message
// the file came in, with exactly the Library's meaning.
//
// A file inside a zip counts too: a zip is listed when one file in it meets
// every file condition. That needs a word or an ext: to look for, since a
// size alone (smaller:100K) would otherwise list nearly every zip. An
// excluded word or extension also rules out a zip by its own name.

// typeOperator is the attachment browser's own operator; the Library reads
// type:x as plain text.
const typeOperator = "type"

func isAttachmentOperator(key string) bool {
	return key == typeOperator || searchOperators[key] != nil
}

// attachmentSearch is a parsed attachment search.
type attachmentSearch struct {
	// conds are WHERE predicates over attachments a and emails e.
	conds []string
	args  []any
	// entryCond is the same test for zip_entries z; "" when the search has
	// nothing to look for inside zips.
	entryCond string
	entryArgs []any
	// kinds are the type: choices; nil means any. Kept out of conds so the
	// type picker can count the others.
	kinds []string
}

// fileConds collects conditions on one file, whose columns have the prefix
// alias and whose name is in nameCol.
type fileConds struct {
	alias, nameCol string
	conds          []string
	args           []any
}

func (f *fileConds) add(negate bool, cond string, args ...any) {
	if negate {
		cond = "NOT " + cond
	}
	f.conds = append(f.conds, cond)
	f.args = append(f.args, args...)
}

func (f *fileConds) sql() string { return strings.Join(f.conds, " AND ") }

// addName matches a word anywhere in the name, as filename: does in the
// Library: case and accents folded, 초성, and readings when sound is set.
func (f *fileConds) addName(c searchClause, sound bool) {
	if hasJamo(c.value) {
		f.add(c.negate, `(IFNULL(`+f.alias+`.chosung, '') LIKE ?)`, "%"+toChosung(c.value)+"%")
		return
	}
	cond := `IFNULL(` + f.alias + `.name_fold LIKE ? ESCAPE '\', ` + f.alias + `.` + f.nameCol + ` LIKE ? ESCAPE '\')`
	args := []any{likeContains(fold(c.value)), likeContains(c.value)}
	if sound && !c.negate {
		if pinyin.IsQuery(c.value) {
			cond += ` OR ` + f.alias + `.reading LIKE ?`
			args = append(args, "%"+strings.ToLower(c.value)+"%")
		}
		if q, ok := japanese.Query(c.value); ok {
			cond += ` OR ` + f.alias + `.reading_ja LIKE ?`
			args = append(args, "%"+q+"%")
		}
	}
	f.add(c.negate, "("+cond+")", args...)
}

func (f *fileConds) addExt(c searchClause) {
	if cond, args := extMatch(f.alias+"."+f.nameCol, c.value); cond != "" {
		f.add(c.negate, cond, args...)
	}
}

func (f *fileConds) addSize(c searchClause) {
	n, ok := parseSize(c.value)
	if !ok {
		return
	}
	op := ">="
	if c.field == "smaller" {
		op = "<"
	}
	f.add(c.negate, `(`+f.alias+`.size_bytes `+op+` ?)`, n)
}

// extMatch tests a file name column against a list of extensions. cond is ""
// when the list has none in it yet.
func extMatch(col, list string) (cond string, args []any) {
	for _, e := range splitList(list) {
		if e = strings.TrimLeft(e, "*."); e == "" {
			continue
		}
		args = append(args, "%."+escapeLike(e))
	}
	if len(args) == 0 {
		return "", nil
	}
	one := col + ` LIKE ? ESCAPE '\'`
	return "(" + one + strings.Repeat(" OR "+one, len(args)-1) + ")", args
}

// splitList reads a comma-separated value (pdf,xls), lower-cased, without
// empty or repeated items.
func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(strings.ToLower(v), ",") {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// attachmentFileClause reports whether a clause describes the file rather
// than the message it came in.
func attachmentFileClause(c searchClause) bool {
	switch c.field {
	case "", "filename", "ext", "larger", "smaller", typeOperator:
		return true
	}
	return false
}

// mailStateClause reports whether a clause only tests columns that emails has
// and attachments doesn't (sent_at, starred, read, signature, category_id).
// Those are tested on the joined row, which is about a third faster than
// first collecting the ids of every message after some year.
func mailStateClause(c searchClause) bool {
	switch c.field {
	case "after", "before", "on", "until", "is", "category":
		return true
	}
	return false
}

// parseAttachmentSearch reads a raw query plus the separate name filter, a
// phrase that must appear in the file name. masked is ListOptions.MaskSecrets.
func parseAttachmentSearch(raw, name string, loc *time.Location, masked bool, me []string) attachmentSearch {
	clauses := parseClauses(raw, isAttachmentOperator)
	if name = strings.TrimSpace(name); name != "" {
		clauses = append(clauses, searchClause{field: "filename", value: name, phrase: true})
	}
	// Like the Library, agents don't search by reading.
	sound := !masked && slices.ContainsFunc(clauses, searchClause.isSound)

	var out attachmentSearch
	var mail, state []searchClause
	att := &fileConds{alias: "a", nameCol: "filename"}
	entry := &fileConds{alias: "z", nameCol: "name"}
	excluded := &fileConds{alias: "a", nameCol: "filename"}
	lookInside := false
	for _, c := range clauses {
		if mailStateClause(c) {
			state = append(state, c)
			continue
		}
		if !attachmentFileClause(c) {
			mail = append(mail, c)
			continue
		}
		own := att
		if c.negate && c.field != "larger" && c.field != "smaller" {
			own = excluded
		}
		switch c.field {
		case typeOperator:
			out.addKinds(c)
		case "larger", "smaller":
			own.addSize(c)
			entry.addSize(c)
		case "ext":
			had := len(entry.conds)
			own.addExt(c)
			entry.addExt(c)
			lookInside = lookInside || (!c.negate && len(entry.conds) > had)
		default:
			own.addName(c, sound)
			entry.addName(c, sound)
			lookInside = lookInside || !c.negate
		}
	}

	if conds, args := clauseConds(state, loc, masked, me); len(conds) > 0 {
		out.add(strings.Join(conds, " AND "), args...)
	}
	if conds, args := clauseConds(mail, loc, masked, me); len(conds) > 0 {
		out.add(`a.email_id IN (SELECT id FROM emails WHERE `+strings.Join(conds, " AND ")+`)`, args...)
	}
	if len(excluded.conds) > 0 {
		out.add(excluded.sql(), excluded.args...)
	}
	switch {
	case lookInside:
		out.entryCond, out.entryArgs = entry.sql(), entry.args
		out.add(`((`+att.sql()+`) OR (a.entry_count > 0 AND EXISTS (SELECT 1 FROM zip_entries z
			WHERE z.email_id = a.email_id AND z.att_idx = a.idx AND `+out.entryCond+`)))`,
			append(slices.Clone(att.args), entry.args...)...)
	case len(att.conds) > 0:
		out.add(att.sql(), att.args...)
	}
	return out
}

func (a *attachmentSearch) add(cond string, args ...any) {
	a.conds = append(a.conds, cond)
	a.args = append(a.args, args...)
}

// addKinds narrows the type: choices. Names that aren't a kind are ignored,
// so a half-typed one doesn't blank the list.
func (a *attachmentSearch) addKinds(c searchClause) {
	var named []string
	for _, k := range splitList(c.value) {
		if slices.Contains(AttachmentKinds, k) {
			named = append(named, k)
		}
	}
	if len(named) > 0 {
		a.restrictKinds(func(k string) bool { return slices.Contains(named, k) != c.negate })
	}
}

// restrictKinds keeps only the kinds that pass, out of those still allowed.
func (a *attachmentSearch) restrictKinds(keep func(string) bool) {
	from := a.kinds
	if from == nil {
		from = AttachmentKinds
	}
	left := []string{}
	for _, k := range from {
		if keep(k) {
			left = append(left, k)
		}
	}
	a.kinds = left
}

// AttachmentQueryReadsText reports whether an attachment search matches
// message text (from:, to:, cc: or subject:), which for agents depends on the
// secret scan.
func AttachmentQueryReadsText(raw string) bool {
	return slices.ContainsFunc(parseClauses(raw, isAttachmentOperator), func(c searchClause) bool {
		return c.field != "" && c.readsText()
	})
}
