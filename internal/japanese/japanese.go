// Package japanese reads Japanese text aloud for search by pronunciation:
// tokyo or とうきょう finds 東京.
//
// Kana can be read without help, but kanji need a dictionary. The IPA
// dictionary is 11.7 MB and takes about 90 MB of memory once loaded, so it is
// not built in: it is an optional pack the user downloads from Settings (see
// pack.go), loaded only while readings are being written.
//
// Readings and queries are both reduced to one canonical romaji spelling, so
// Hepburn, kunrei and wapuro spellings, kana and long vowels typed or not all
// compare equal: とうきょう, トーキョー, tokyo and toukyou all become "tokyo".
package japanese

import (
	"strings"

	"github.com/ikawaha/kagome-dict/dict"
	"github.com/ikawaha/kagome/v2/tokenizer"
	"golang.org/x/text/unicode/norm"
)

// Reader reads kanji through the dictionary. Its methods are safe for
// concurrent use.
type Reader struct{ t *tokenizer.Tokenizer }

// Load reads the dictionary pack at path.
func Load(path string) (*Reader, error) {
	d, err := dict.LoadDictFile(path)
	if err != nil {
		return nil, err
	}
	return FromDict(d)
}

// FromDict reads with a dictionary already in memory; tests use the one the
// IPA Go module embeds.
func FromDict(d *dict.Dict) (*Reader, error) {
	t, err := tokenizer.New(d, tokenizer.OmitBosEos())
	if err != nil {
		return nil, err
	}
	return &Reader{t}, nil
}

// HasJapanese reports whether s has any kanji or kana, i.e. anything Fold
// would read.
func HasJapanese(s string) bool {
	for _, r := range s {
		if isKanji(r) || isKana(r) || (r >= 0xFF66 && r <= 0xFF9D) {
			return true
		}
	}
	return false
}

// Fold returns the canonical romaji reading of each run of kanji and kana in
// s, space separated, or "" when s has none. A nil Reader reads kana only and
// leaves kanji as they are.
func (rd *Reader) Fold(s string) string {
	// Half-width katakana (ﾈｯﾄｼｮｯﾌﾟ, still common in shop mail) read like
	// full-width.
	s = norm.NFKC.String(s)
	var out []string
	for _, run := range runs(s) {
		out = append(out, hiraToRomaji(foldLong(rd.read(run))))
	}
	return strings.Join(out, " ")
}

// read returns the hiragana reading of one run.
func (rd *Reader) read(run string) string {
	hasKanji := false
	for _, r := range run {
		if isKanji(r) {
			hasKanji = true
			break
		}
	}
	if !hasKanji || rd == nil {
		return kataToHira(run)
	}
	var b strings.Builder
	for _, tk := range rd.t.Tokenize(run) {
		if r, ok := tk.Reading(); ok && r != "*" && r != "" {
			b.WriteString(kataToHira(r))
		} else {
			b.WriteString(kataToHira(tk.Surface))
		}
	}
	return b.String()
}

// runs splits s into its runs of kanji and kana.
func runs(s string) []string {
	var out []string
	var cur []rune
	for _, r := range s {
		if isKanji(r) || isKana(r) {
			cur = append(cur, r)
		} else if len(cur) > 0 {
			out = append(out, string(cur))
			cur = nil
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

// Query turns one search word, in romaji or kana, into the canonical form
// Fold writes, and reports whether it can be a Japanese reading at all:
// romaji that doesn't spell kana (beijing ends in a stray g) and words of
// under two letters once folded are refused, as are words with anything
// but letters or kana.
func Query(q string) (string, bool) {
	var h string
	if isASCIIWord(q) {
		var ok bool
		if h, ok = romajiToHira(q); !ok {
			return "", false
		}
	} else {
		q = norm.NFKC.String(q)
		for _, r := range q {
			if !isKana(r) {
				return "", false
			}
		}
		h = kataToHira(q)
	}
	out := hiraToRomaji(foldLong(h))
	if len(out) < 2 {
		return "", false
	}
	return out, true
}
