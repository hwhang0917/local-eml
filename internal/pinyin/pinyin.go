// Package pinyin turns Chinese characters into what people type to find them:
// pinyin initials (北京 → bj) and full pinyin (北京 → beijing). It is the
// Chinese counterpart of the Korean 초성 fold in internal/store/chosung.go.
//
// Unlike 초성, which is arithmetic on the Hangul code point, a character's
// pronunciation has to be looked up, and many characters have several:
// 重 is zhòng in 重要 but chóng in 重庆, 行 is xíng in 行程 but háng in 银行.
// Three sources settle it:
//
//   - data/phrase-pinyin.txt.gz: 47k words with their readings
//     (mozillazg/phrase-pinyin-data, MIT). A run of characters is read
//     longest word first, so 重庆 is chongqing and 银行 is yinhang.
//   - github.com/mozillazg/go-pinyin: every reading of a single character,
//     for characters no word covers.
//   - data/TSCharacters.txt.gz: traditional to simplified (OpenCC,
//     Apache-2.0), so 銀行 and 重慶 find their words too.
//
// A character outside any word gets its most common reading, plus a variant
// with each other reading swapped in one at a time (at most four per run).
// That catches surnames read differently from the everyday word (单 is shan
// as a surname, dan otherwise), without the explosion of trying every
// combination.
package pinyin

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
	"unicode/utf8"

	gopinyin "github.com/mozillazg/go-pinyin"
)

//go:embed data/phrase-pinyin.txt.gz
var phraseData []byte

//go:embed data/TSCharacters.txt.gz
var tsData []byte

// maxVariants caps the extra readings one run gets for its polyphones.
const maxVariants = 4

type tables struct {
	phrases map[string][]string // simplified word → toneless syllables
	maxLen  int                 // longest word, in characters
	ts      map[rune]rune       // traditional → simplified
}

// The tables take about 8 MB and 50 ms to build, so they are only built the
// first time a message actually has Chinese characters in it.
var load = sync.OnceValue(func() *tables {
	t := &tables{phrases: map[string][]string{}, ts: map[rune]rune{}}
	eachLine(phraseData, func(line string) {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		word, reading, ok := strings.Cut(line, ":")
		if !ok {
			return
		}
		word = strings.TrimSpace(word)
		if _, dup := t.phrases[word]; dup {
			return
		}
		syl := strings.Fields(reading)
		if len(syl) != utf8.RuneCountInString(word) {
			return
		}
		for i := range syl {
			syl[i] = toneless(syl[i])
		}
		t.phrases[word] = syl
		t.maxLen = max(t.maxLen, len(syl))
	})
	eachLine(tsData, func(line string) {
		if strings.HasPrefix(line, "#") {
			return
		}
		trad, simp, ok := strings.Cut(line, "\t")
		if !ok || utf8.RuneCountInString(trad) != 1 {
			return
		}
		f := strings.Fields(simp)
		if len(f) == 0 {
			return
		}
		tr, _ := utf8.DecodeRuneInString(trad)
		sr, _ := utf8.DecodeRuneInString(f[0])
		t.ts[tr] = sr
	})
	return t
})

func eachLine(gz []byte, f func(string)) {
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		panic("pinyin: embedded data: " + err.Error())
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f(sc.Text())
	}
	if err := sc.Err(); err != nil {
		panic("pinyin: embedded data: " + err.Error())
	}
}

var toneFold = strings.NewReplacer(
	"ā", "a", "á", "a", "ǎ", "a", "à", "a",
	"ē", "e", "é", "e", "ě", "e", "è", "e", "ê", "e",
	"ī", "i", "í", "i", "ǐ", "i", "ì", "i",
	"ō", "o", "ó", "o", "ǒ", "o", "ò", "o",
	"ū", "u", "ú", "u", "ǔ", "u", "ù", "u",
	"ǖ", "v", "ǘ", "v", "ǚ", "v", "ǜ", "v", "ü", "v",
	"ń", "n", "ň", "n", "ǹ", "n", "ḿ", "m",
)

// toneless drops tone marks and writes ü as v, the way it is typed.
func toneless(s string) string { return toneFold.Replace(s) }

// IsHan reports whether r is a Chinese character (CJK ideograph).
func IsHan(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0xF900 && r <= 0xFAFF) || (r >= 0x20000 && r <= 0x323AF)
}

// HasHan reports whether s contains a Chinese character.
func HasHan(s string) bool {
	for _, r := range s {
		if IsHan(r) {
			return true
		}
	}
	return false
}

// Fold returns the searchable readings of s: for every run of Chinese
// characters, its initials and its full pinyin, then the polyphone variants,
// all space-separated and lowercase ("关于北京出差" → "gybjcc guanyubeijingchuchai …").
// Text that isn't Chinese is left out, so a Latin search never matches it
// here by accident. It returns "" when s has no Chinese characters.
func Fold(s string) string {
	if !HasHan(s) {
		return ""
	}
	t := load()
	var out []string
	for _, run := range hanRuns(s) {
		out = append(out, t.foldRun(run)...)
	}
	return strings.Join(out, " ")
}

func hanRuns(s string) [][]rune {
	var runs [][]rune
	var cur []rune
	for _, r := range s {
		if IsHan(r) {
			cur = append(cur, r)
		} else if len(cur) > 0 {
			runs = append(runs, cur)
			cur = nil
		}
	}
	if len(cur) > 0 {
		runs = append(runs, cur)
	}
	return runs
}

var args = gopinyin.NewArgs()

var heteronym = func() gopinyin.Args {
	a := gopinyin.NewArgs()
	a.Heteronym = true
	return a
}()

// foldRun reads one run: the main reading's initials and full pinyin, then
// those of up to maxVariants single-character swaps.
func (t *tables) foldRun(run []rune) []string {
	simp := make([]rune, len(run))
	for i, r := range run {
		if s, ok := t.ts[r]; ok {
			simp[i] = s
		} else {
			simp[i] = r
		}
	}
	syl := make([]string, len(simp))
	inWord := make([]bool, len(simp))
	for i := 0; i < len(simp); {
		n := t.longestWord(simp[i:])
		if n > 0 {
			copy(syl[i:], t.phrases[string(simp[i:i+n])])
			for k := i; k < i+n; k++ {
				inWord[k] = true
			}
			i += n
			continue
		}
		if p := gopinyin.SinglePinyin(simp[i], args); len(p) > 0 {
			syl[i] = toneless(p[0])
		}
		i++
	}
	out := []string{initials(syl), strings.Join(syl, "")}
	seen := map[string]bool{out[1]: true}
	for i, r := range simp {
		if inWord[i] {
			continue
		}
		for _, alt := range gopinyin.SinglePinyin(r, heteronym) {
			if len(out) >= 2+2*maxVariants {
				return out
			}
			alt = toneless(alt)
			v := append([]string(nil), syl...)
			v[i] = alt
			full := strings.Join(v, "")
			if seen[full] {
				continue
			}
			seen[full] = true
			out = append(out, initials(v), full)
		}
	}
	return out
}

func (t *tables) longestWord(rs []rune) int {
	for n := min(t.maxLen, len(rs)); n >= 2; n-- {
		if _, ok := t.phrases[string(rs[:n])]; ok {
			return n
		}
	}
	return 0
}

func initials(syl []string) string {
	var b strings.Builder
	for _, s := range syl {
		if s != "" {
			b.WriteByte(s[0])
		}
	}
	return b.String()
}

// IsQuery reports whether a search term could be pinyin: only Latin letters,
// at least two of them. One letter would match nearly everything.
func IsQuery(term string) bool {
	if len(term) < 2 {
		return false
	}
	for i := 0; i < len(term); i++ {
		c := term[i] | 0x20
		if c < 'a' || c > 'z' {
			return false
		}
	}
	return true
}
