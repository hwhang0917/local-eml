package japanese

import (
	"strings"
	"unicode"
)

// Kana and romaji helpers. None of this needs the dictionary: it turns kana
// (and what a user types for kana) into one canonical romaji spelling.

func isKanji(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) || (r >= 0xF900 && r <= 0xFAFF) || r == '々' || (r >= 0x20000 && r <= 0x2FA1F)
}
func isHira(r rune) bool { return r >= 0x3041 && r <= 0x3096 }
func isKata(r rune) bool { return (r >= 0x30A1 && r <= 0x30F6) || r == 'ー' }
func isKana(r rune) bool { return isHira(r) || isKata(r) }

func kataToHira(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x30A1 && r <= 0x30F6 {
			return r - 0x60
		}
		return r
	}, s)
}

// vowel row of a hiragana (a,i,u,e,o) or 0.
var rowOf = map[rune]byte{}

func init() {
	rows := map[byte]string{
		'a': "あかさたなはまやらわがざだばぱぁゃゎ",
		'i': "いきしちにひみりぎじぢびぴぃ",
		'u': "うくすつぬふむゆるぐずづぶぷぅゅゔ",
		'e': "えけせてねへめれげぜでべぺぇ",
		'o': "おこそとのほもよろをごぞどぼぽぉょ",
	}
	for v, s := range rows {
		for _, r := range s {
			rowOf[r] = v
		}
	}
}

// foldLong drops vowel-lengthening kana so とうきょう, ときょ (typed "tokyo")
// and おおさか/おさか compare equal. Applied to both the index and the query.
func foldLong(h string) string {
	var out []rune
	var prev byte
	for _, r := range h {
		if r == 'ー' {
			continue
		}
		if (r == 'う' && (prev == 'o' || prev == 'u')) || (r == 'お' && prev == 'o') || (r == 'い' && prev == 'e') {
			continue
		}
		if r == 'っ' { // small tsu often typed or not; keep but fold to nothing for leniency
			continue
		}
		out = append(out, r)
		if v, ok := rowOf[r]; ok {
			prev = v
		} else {
			prev = 0
		}
	}
	return string(out)
}

// romajiToHira converts what a user types (Hepburn, kunrei or wapuro) into
// hiragana, the way an IME does. Unknown letters are dropped from the result
// and reported via ok=false.
var romaTable = map[string]string{}

func init() {
	base := map[string]string{
		"a": "あ", "i": "い", "u": "う", "e": "え", "o": "お",
		"ka": "か", "ki": "き", "ku": "く", "ke": "け", "ko": "こ",
		"sa": "さ", "si": "し", "shi": "し", "su": "す", "se": "せ", "so": "そ",
		"ta": "た", "ti": "ち", "chi": "ち", "tu": "つ", "tsu": "つ", "te": "て", "to": "と",
		"na": "な", "ni": "に", "nu": "ぬ", "ne": "ね", "no": "の",
		"ha": "は", "hi": "ひ", "hu": "ふ", "fu": "ふ", "he": "へ", "ho": "ほ",
		"ma": "ま", "mi": "み", "mu": "む", "me": "め", "mo": "も",
		"ya": "や", "yu": "ゆ", "yo": "よ",
		"ra": "ら", "ri": "り", "ru": "る", "re": "れ", "ro": "ろ",
		"la": "ら", "li": "り", "lu": "る", "le": "れ", "lo": "ろ",
		"wa": "わ", "wo": "を", "nn": "ん", "n'": "ん",
		"ga": "が", "gi": "ぎ", "gu": "ぐ", "ge": "げ", "go": "ご",
		"za": "ざ", "zi": "じ", "ji": "じ", "zu": "ず", "ze": "ぜ", "zo": "ぞ",
		"da": "だ", "di": "ぢ", "du": "づ", "de": "で", "do": "ど",
		"ba": "ば", "bi": "び", "bu": "ぶ", "be": "べ", "bo": "ぼ",
		"pa": "ぱ", "pi": "ぴ", "pu": "ぷ", "pe": "ぺ", "po": "ぽ",
		"va": "ゔぁ", "vi": "ゔぃ", "vu": "ゔ", "ve": "ゔぇ", "vo": "ゔぉ",
		"fa": "ふぁ", "fi": "ふぃ", "fe": "ふぇ", "fo": "ふぉ",
		"je": "じぇ", "che": "ちぇ", "she": "しぇ", "ti'": "てぃ", "thi": "てぃ", "dhi": "でぃ",
		"tsa": "つぁ", "we": "うぇ", "wi": "うぃ",
	}
	for k, v := range base {
		romaTable[k] = v
	}
	// youon: kya, sha/sya, cha/tya/cya, ja/zya/jya ...
	yo := map[string]string{"ka": "き", "sa": "し", "ta": "ち", "na": "に", "ha": "ひ", "ma": "み", "ra": "り", "ga": "ぎ", "za": "じ", "ba": "び", "pa": "ぴ", "da": "ぢ"}
	small := map[string]string{"a": "ゃ", "u": "ゅ", "o": "ょ", "e": "ぇ"}
	for c, k := range yo {
		for v, sm := range small {
			romaTable[c[:1]+"y"+v] = k + sm
		}
	}
	for v, sm := range small {
		romaTable["sh"+v] = "し" + sm
		romaTable["ch"+v] = "ち" + sm
		romaTable["cy"+v] = "ち" + sm
		romaTable["j"+v] = "じ" + sm
		romaTable["jy"+v] = "じ" + sm
	}
	romaTable["she"] = "しぇ"
	romaTable["je"] = "じぇ"
	romaTable["che"] = "ちぇ"
}

func isVowel(c byte) bool { return strings.IndexByte("aiueo", c) >= 0 }

func romajiToHira(q string) (string, bool) {
	q = strings.ToLower(q)
	var b strings.Builder
	ok := true
	for i := 0; i < len(q); {
		c := q[i]
		if c == '-' {
			b.WriteString("ー")
			i++
			continue
		}
		if c < 'a' || c > 'z' {
			if c != '\'' {
				ok = false
			}
			i++
			continue
		}
		// sokuon: doubled consonant (not n)
		if i+1 < len(q) && q[i+1] == c && !isVowel(c) && c != 'n' {
			b.WriteString("っ")
			i++
			continue
		}
		if c == 't' && i+2 < len(q) && q[i+1] == 'c' && q[i+2] == 'h' { // tchi
			b.WriteString("っ")
			i++
			continue
		}
		matched := false
		for l := 3; l >= 1; l-- {
			if i+l <= len(q) {
				if k, found := romaTable[q[i:i+l]]; found {
					b.WriteString(k)
					i += l
					matched = true
					break
				}
			}
		}
		if matched {
			continue
		}
		if c == 'n' || c == 'm' && i+1 < len(q) && strings.IndexByte("bmp", q[i+1]) >= 0 {
			b.WriteString("ん")
			i++
			continue
		}
		ok = false
		i++
	}
	return b.String(), ok
}

func isASCIIWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r > unicode.MaxASCII || !(unicode.IsLetter(r) || r == '\'' || r == '-') {
			return false
		}
	}
	return true
}

// hiraToRomaji gives a canonical romaji (shortest spelling per kana, ん→n,
// long vowels and っ already folded). Index and query both go through it, so
// Hepburn/kunrei/wapuro spellings and the n/n' ambiguity compare equal.
var hiraRoma map[string]string

func init() {
	hiraRoma = map[string]string{}
	for k, v := range romaTable {
		if strings.ContainsAny(k, "'") || k[0] == 'l' {
			continue
		}
		if old, ok := hiraRoma[v]; !ok || len(k) < len(old) || (len(k) == len(old) && k < old) {
			hiraRoma[v] = k
		}
	}
	hiraRoma["ん"] = "n"
	for _, sm := range "ぁぃぅぇぉゃゅょ" {
		if _, ok := hiraRoma[string(sm)]; !ok {
			hiraRoma[string(sm)] = ""
		}
	}
}

func hiraToRomaji(h string) string {
	rs := []rune(h)
	var b strings.Builder
	for i := 0; i < len(rs); {
		if i+1 < len(rs) {
			if r, ok := hiraRoma[string(rs[i:i+2])]; ok {
				b.WriteString(r)
				i += 2
				continue
			}
		}
		if r, ok := hiraRoma[string(rs[i])]; ok {
			b.WriteString(r)
		} else {
			b.WriteRune(rs[i])
		}
		i++
	}
	return b.String()
}
