package store

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Name matching for FindPeople: how well a half-remembered name ("Thomas?
// Tomas?") fits the names and address of one contact. Every check works on
// folded words (see fold), so Tomás, TOMAS and tomas are the same word.

// How a guessed word matched a contact's word, best first. The score orders
// the results; the label tells the agent why a contact is on the list.
const (
	matchExact    = "exact"
	matchNickname = "nickname"
	matchPrefix   = "starts with"
	matchSound    = "sounds like"
	matchSpelling = "similar spelling"
	matchPart     = "contains"
)

var matchScores = map[string]float64{
	matchExact:    1.0,
	matchNickname: 0.9,
	matchPrefix:   0.8,
	matchSound:    0.75,
	matchSpelling: 0.7,
	matchPart:     0.6,
}

// nicknameGroups are common English given names with their usual short
// forms. A word may sit in more than one group (chris, alex, pat): two words
// are nicknames of each other when they share any group. Spelling variants
// across languages (Thomas, Tomas, Tomasz) are left to soundKey.
var nicknameGroups = []string{
	"abigail abby abbie gail",
	"albert al bert bertie",
	"alexander alex alec alexis sasha sandy xander",
	"alexandra alex alexa sandra sandy sasha lexi",
	"alfred alf alfie fred freddie",
	"allison alison ally allie",
	"amanda mandy manda",
	"andrew andy drew",
	"angela angie",
	"anthony antony tony",
	"arthur art artie",
	"barbara barb babs barbie",
	"benjamin ben benny benji",
	"bradley brad",
	"catherine katherine kathryn katharine cathy kathy kate katie kat cate kitty",
	"charles charlie chuck chas chaz",
	"charlotte charlie lottie",
	"christina christine kristina kristine chris tina chrissy kristy",
	"christopher chris kit topher",
	"daniel dan danny",
	"david dave davy davey",
	"deborah debra deb debbie",
	"donald don donnie",
	"dorothy dot dottie dolly",
	"douglas doug",
	"edward ed eddie ted teddy ned",
	"eleanor elinor ellie nell nellie",
	"elizabeth elisabeth liz lizzie beth betty betsy eliza libby lisa",
	"emily em emmy",
	"eugene gene",
	"francis frank frankie fran",
	"franklin frank frankie",
	"frederick frederic fred freddie freddy",
	"gerald gerry jerry",
	"gregory greg",
	"henry harry hank hal",
	"isabella isabel isabelle izzy bella",
	"jacob jake",
	"jacqueline jackie",
	"james jim jimmy jamie",
	"jeffrey geoffrey jeff geoff",
	"jennifer jen jenny jenn",
	"john jack johnny jon",
	"jonathan jon jonny jonathon nathan",
	"joseph joe joey",
	"josephine jo josie",
	"joshua josh",
	"judith judy",
	"kenneth ken kenny",
	"kimberly kimberley kim",
	"lawrence laurence larry",
	"leonard leo len lenny",
	"madeline madeleine maddie maddy",
	"margaret maggie meg peggy marge greta margie",
	"matthew matt matty",
	"michael mike mikey mick mickey",
	"nathaniel nathan nate nat",
	"nicholas nicolas nick nicky",
	"pamela pam",
	"patricia pat patty trish tricia",
	"patrick pat paddy",
	"peter pete",
	"philip phillip phil",
	"raymond ray",
	"rebecca becky becca",
	"richard rick ricky rich richie dick",
	"robert rob robbie bob bobby bert",
	"ronald ron ronnie",
	"samantha sam sammy",
	"samuel sam sammy",
	"stephanie steph",
	"stephen steven steve stevie",
	"susan suzanne sue susie suzy",
	"teresa theresa terry tess tessa",
	"theodore ted teddy theo",
	"thomas tom tommy thom",
	"timothy tim timmy",
	"valerie val",
	"victoria vicky vickie tori",
	"vincent vince vinny",
	"walter walt wally",
	"william will bill billy willy liam",
	"zachary zach zack",
}

// nicknames maps each word to the groups it is in.
var nicknames = func() map[string][]int {
	m := map[string][]int{}
	for i, g := range nicknameGroups {
		for _, w := range strings.Fields(g) {
			m[w] = append(m[w], i)
		}
	}
	return m
}()

func sameNickname(a, b string) bool {
	for _, i := range nicknames[a] {
		for _, j := range nicknames[b] {
			if i == j {
				return true
			}
		}
	}
	return false
}

// soundReplacer spells common letter groups by their sound, longest first,
// so Thomas, Tomas and Tomasz, or Stephen and Steven, come out alike.
var soundReplacer = strings.NewReplacer(
	"sch", "s", "tch", "c", "chr", "kr",
	"ph", "f", "th", "t", "ck", "k", "gh", "g", "dg", "j", "qu", "kw",
	"cz", "c", "sz", "s", "sh", "s", "ch", "c",
	"ce", "se", "ci", "si", "cy", "sy",
	"x", "ks", "z", "s", "q", "k", "v", "f", "d", "t",
)

// soundKey is a rough Latin-script pronunciation key, in the spirit of
// Soundex and Metaphone but kept small: letters that sound alike are merged,
// vowels after the first letter and h, w, y are dropped, and doubled
// letters collapse. A first vowel stays as it is (Anna is not Ian); Ellen
// and Allen still meet as a typo.
// It returns "" for words that aren't plain Latin letters after folding.
func soundKey(w string) string {
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return ""
		}
	}
	for _, p := range []string{"kn", "gn", "pn", "wr", "ps"} {
		if strings.HasPrefix(w, p) && len(w) > 2 {
			w = w[1:]
			break
		}
	}
	w = soundReplacer.Replace(w)
	var b strings.Builder
	var last byte
	for i := 0; i < len(w); i++ {
		c := w[i]
		if c == 'c' {
			c = 'k' // the soft c's are already s
		}
		if i == 0 {
			b.WriteByte(c)
			last = c
			continue
		}
		if strings.IndexByte("aeiouyhw", c) >= 0 || c == last {
			continue
		}
		b.WriteByte(c)
		last = c
	}
	return b.String()
}

// editDistance is the optimal string alignment distance (Levenshtein plus
// swapping two neighbours), counted in runes.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev2 := make([]int, len(rb)+1)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}

// isLatinWord reports whether w (already folded) is plain a-z, the only
// script the sound and spelling checks are tuned for.
func isLatinWord(w string) bool {
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return w != ""
}

// matchWord says how the guessed word q matches the contact's word w, both
// folded, or "" when it doesn't.
func matchWord(q, w string) string {
	if q == w {
		return matchExact
	}
	qn, wn := utf8.RuneCountInString(q), utf8.RuneCountInString(w)
	if sameNickname(q, w) {
		return matchNickname
	}
	if qn >= 3 && strings.HasPrefix(w, q) {
		return matchPrefix
	}
	latin := isLatinWord(q) && isLatinWord(w)
	if latin && qn >= 3 && wn >= 3 {
		if k := soundKey(q); len(k) >= 2 && k == soundKey(w) {
			return matchSound
		}
	}
	if latin {
		allowed := 0
		switch {
		case qn >= 8:
			allowed = 2
		case qn >= 4:
			allowed = 1
		}
		if allowed > 0 && abs(qn-wn) <= allowed && editDistance(q, w) <= allowed {
			return matchSpelling
		}
	}
	// A name inside a longer word: tmueller, or 철수 in 김철수 (Korean and
	// Chinese names are written without spaces).
	if (latin && qn >= 4) || (!latin && qn >= 2) {
		if strings.Contains(w, q) {
			return matchPart
		}
	}
	return ""
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// nameWords splits s into folded words. In an address only the part before
// the @ counts, split at dots, dashes, underscores and digits.
func nameWords(s string) []string {
	return strings.FieldsFunc(fold(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.Is(unicode.Mn, r)
	})
}

func addressWords(addr string) []string {
	local, _, _ := strings.Cut(addr, "@")
	return nameWords(local)
}

// guessAlternatives splits what the user remembers into separate guesses:
// "Thomas? Tomas", "Thomas / Tomas" and "Thomas or Tomas" are two guesses.
// Titles such as Mr. and Dr. are dropped.
func guessAlternatives(s string) [][]string {
	s = strings.NewReplacer("?", ",", "/", ",", "|", ",", ";", ",").Replace(s)
	var out [][]string
	for _, part := range strings.Split(s, ",") {
		for _, alt := range splitOr(part) {
			var ws []string
			for _, w := range nameWords(alt) {
				if !nameTitles[w] {
					ws = append(ws, w)
				}
			}
			if len(ws) > 0 {
				out = append(out, ws)
			}
		}
	}
	return out
}

func splitOr(s string) []string {
	var out []string
	cur := []string{}
	for _, f := range strings.Fields(s) {
		if strings.EqualFold(f, "or") {
			out = append(out, strings.Join(cur, " "))
			cur = cur[:0]
			continue
		}
		cur = append(cur, f)
	}
	return append(out, strings.Join(cur, " "))
}

var nameTitles = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "miss": true, "dr": true, "prof": true, "sir": true,
}

// nameMatch is the best way one guess fits a contact.
type nameMatch struct {
	score float64
	why   string
}

// matchGuess scores one guess (its words) against a contact's words. Every
// guessed word must match some word of the contact; the score is the mean,
// so "Thomas Muller" beats "Thomas" alone for Thomas Müller.
func matchGuess(guess, words []string) (nameMatch, bool) {
	var total float64
	var whys []string
	for _, q := range guess {
		best, bestWhy, bestWord := 0.0, "", ""
		for _, w := range words {
			why := matchWord(q, w)
			if why == "" {
				continue
			}
			if sc := matchScores[why]; sc > best {
				best, bestWhy, bestWord = sc, why, w
			}
		}
		if best == 0 {
			return nameMatch{}, false
		}
		total += best
		if bestWhy == matchExact {
			whys = append(whys, q)
		} else {
			whys = append(whys, bestWord+" ("+bestWhy+" "+q+")")
		}
	}
	return nameMatch{score: total / float64(len(guess)), why: strings.Join(whys, ", ")}, true
}
