// Package redact finds secrets in text (passwords, private keys, API keys,
// access tokens) and masks them, so the MCP tools can hand mail to an AI
// agent without handing over the credentials people mail each other.
//
// Detection combines three methods, from most to least precise:
//
//   - Known formats: pattern rules for credentials that announce themselves,
//     like AWS access key ids (AKIA...), GitHub tokens (ghp_...), private key
//     blocks and JWTs, in the spirit of gitleaks' rule set.
//   - Labeled values: whatever follows "password:", "api_key=", "비밀번호는"
//     or "パスワード：" on the same line.
//   - Random-looking strings: long tokens that mix letters and digits with
//     high Shannon entropy, even when no rule names them.
//
// Nothing catches everything: a password written in words ("the dog's name
// plus 2019") gets through. The aim is to stop the common, mechanical leaks
// without masking the order numbers and message ids people actually ask about.
package redact

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Version identifies the rule set. Stored scan results older than this are
// redone, so a rule added later also covers mail imported before it.
const Version = 1

// Prefix starts every mask, so a caller can count masks in a page of text.
const Prefix = "[REDACTED:"

// Finding is one detected secret, as byte offsets into the scanned text.
type Finding struct {
	Start, End int
	Kind       string
}

// Mask replaces every secret in s with "[REDACTED:kind]" and reports how many
// it replaced. Text without secrets comes back unchanged.
func Mask(s string) (string, int) {
	fs := Find(s)
	if len(fs) == 0 {
		return s, 0
	}
	var b strings.Builder
	b.Grow(len(s))
	last := 0
	for _, f := range fs {
		b.WriteString(s[last:f.Start])
		b.WriteString(Prefix + f.Kind + "]")
		last = f.End
	}
	b.WriteString(s[last:])
	return b.String(), len(fs)
}

// Count reports how many masks a piece of already-masked text carries.
func Count(s string) int { return strings.Count(s, Prefix) }

// Find returns the secrets in s, sorted and non-overlapping. Where two rules
// overlap, the spans merge and the earlier-listed (more specific) kind wins.
func Find(s string) []Finding {
	if s == "" {
		return nil
	}
	d := newDoc(s)
	var fs []Finding
	allowed := publicSpans(s)
	fs = append(fs, privateKeys(s)...)
	for _, r := range formatRules {
		d.linesWith(r.needles, r.fold, func(line string, off int) {
			for _, m := range r.re.FindAllStringSubmatchIndex(line, -1) {
				start, end := m[0], m[1]
				if r.group > 0 && m[2*r.group] >= 0 {
					start, end = m[2*r.group], m[2*r.group+1]
				}
				if r.check != nil && !r.check(line[start:end]) {
					continue
				}
				fs = append(fs, Finding{off + start, off + end, r.kind})
			}
		})
	}
	fs = append(fs, labeled(d)...)
	for _, f := range entropyTokens(s) {
		if !inside(allowed, f.Start, f.End) {
			fs = append(fs, f)
		}
	}
	return merge(fs)
}

// merge sorts findings and joins overlapping ones. The kind of a merged span
// is the one found first in rule order, which Find lists most specific first.
func merge(fs []Finding) []Finding {
	if len(fs) == 0 {
		return nil
	}
	rank := make(map[Finding]int, len(fs))
	for i, f := range fs {
		rank[f] = i
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].Start < fs[j].Start })
	out := []Finding{fs[0]}
	best := []int{rank[fs[0]]}
	for _, f := range fs[1:] {
		cur := &out[len(out)-1]
		if f.Start < cur.End {
			cur.End = max(cur.End, f.End)
			if r := rank[f]; r < best[len(best)-1] {
				cur.Kind, best[len(best)-1] = f.Kind, r
			}
			continue
		}
		out = append(out, f)
		best = append(best, rank[f])
	}
	return out
}

type span struct{ start, end int }

// doc is the text being scanned, split into lines. Go's regexp engine is
// slow on long input, so each rule runs only on the lines that contain one of
// its literal needles: most mail has no "AKIA" or "password" in it at all.
// Every rule but the private key blocks fits on one line.
type doc struct {
	s     string
	lower string // ASCII-only lower case, so byte offsets match s
	lines []span
}

func newDoc(s string) *doc {
	d := &doc{s: s}
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	d.lower = string(b)
	for start := 0; ; {
		i := strings.IndexByte(s[start:], '\n')
		if i < 0 {
			d.lines = append(d.lines, span{start, len(s)})
			break
		}
		d.lines = append(d.lines, span{start, start + i})
		start += i + 1
	}
	return d
}

// linesWith calls fn, in order, for each line holding any of the needles
// (matched case-insensitively when fold is set; needles are then lower case).
func (d *doc) linesWith(needles []string, fold bool, fn func(line string, off int)) {
	hay := d.s
	if fold {
		hay = d.lower
	}
	var hit []int
	for _, n := range needles {
		for i := 0; ; {
			j := strings.Index(hay[i:], n)
			if j < 0 {
				break
			}
			at := i + j
			li := sort.Search(len(d.lines), func(k int) bool { return d.lines[k].end >= at })
			hit = append(hit, li)
			i = d.lines[li].end + 1 // one call per line is enough
			if i >= len(hay) {
				break
			}
		}
	}
	if len(hit) == 0 {
		return
	}
	sort.Ints(hit)
	for k, li := range hit {
		if k > 0 && hit[k-1] == li {
			continue
		}
		sp := d.lines[li]
		fn(d.s[sp.start:sp.end], sp.start)
	}
}

func inside(spans []span, start, end int) bool {
	for _, sp := range spans {
		if start >= sp.start && end <= sp.end {
			return true
		}
	}
	return false
}

// --- Known formats -----------------------------------------------------------

type formatRule struct {
	kind string
	re   *regexp.Regexp
	// group, when set, masks only that submatch (the password inside a URL,
	// say) rather than the whole match.
	group int
	check func(string) bool
	// needles: the rule runs only on lines containing one of these.
	needles []string
	fold    bool
}

// formatRules are credentials recognisable by shape alone. Boundaries are
// written as (?:^|[^...]) groups where \b would let a match start mid-token.
var formatRules = []formatRule{
	{kind: "aws-access-key", re: regexp.MustCompile(`\b((?:AKIA|ASIA|ABIA|ACCA|A3T[A-Z0-9])[A-Z0-9]{16})\b`), group: 1, needles: []string{"AKIA", "ASIA", "ABIA", "ACCA", "A3T"}},
	{kind: "github-token", re: regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{36,255})\b`), group: 1, needles: []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_"}},
	{kind: "github-token", re: regexp.MustCompile(`\b(github_pat_[A-Za-z0-9_]{22,255})\b`), group: 1, needles: []string{"github_pat_"}},
	{kind: "gitlab-token", re: regexp.MustCompile(`\b(gl(?:pat|dt|ptt|rt|cbt|oas)-[A-Za-z0-9_-]{20,})`), group: 1, needles: []string{"gl"}},
	{kind: "slack-token", re: regexp.MustCompile(`\b(xox[abposre]-[A-Za-z0-9-]{10,})`), group: 1, needles: []string{"xox"}},
	{kind: "slack-webhook", re: regexp.MustCompile(`hooks\.slack\.com/(?:services|workflows)/([A-Za-z0-9+/_-]{20,})`), group: 1, needles: []string{"hooks.slack.com"}},
	{kind: "anthropic-key", re: regexp.MustCompile(`\b(sk-ant-[A-Za-z0-9_-]{20,})`), group: 1, needles: []string{"sk-ant-"}},
	{kind: "openai-key", re: regexp.MustCompile(`\b(sk-(?:proj-|svcacct-|admin-)?[A-Za-z0-9_-]{20,})`), group: 1,
		check: hasDigitAndLetter, needles: []string{"sk-"}},
	{kind: "stripe-key", re: regexp.MustCompile(`\b((?:sk|rk)_(?:live|test)_[A-Za-z0-9]{16,})`), group: 1, needles: []string{"_live_", "_test_"}},
	{kind: "google-api-key", re: regexp.MustCompile(`\b(AIza[0-9A-Za-z_-]{35})`), group: 1, needles: []string{"AIza"}},
	{kind: "google-oauth-secret", re: regexp.MustCompile(`\b(GOCSPX-[A-Za-z0-9_-]{28})`), group: 1, needles: []string{"GOCSPX-"}},
	{kind: "sendgrid-key", re: regexp.MustCompile(`\b(SG\.[A-Za-z0-9_-]{16,32}\.[A-Za-z0-9_-]{16,64})`), group: 1, needles: []string{"SG."}},
	{kind: "npm-token", re: regexp.MustCompile(`\b(npm_[A-Za-z0-9]{36})\b`), group: 1, needles: []string{"npm_"}},
	{kind: "pypi-token", re: regexp.MustCompile(`\b(pypi-AgE[A-Za-z0-9_-]{50,})`), group: 1, needles: []string{"pypi-"}},
	{kind: "huggingface-token", re: regexp.MustCompile(`\b(hf_[A-Za-z0-9]{34,})\b`), group: 1, needles: []string{"hf_"}},
	{kind: "telegram-bot-token", re: regexp.MustCompile(`\b([0-9]{8,10}:AA[A-Za-z0-9_-]{33})`), group: 1, needles: []string{":AA"}},
	{kind: "twilio-key", re: regexp.MustCompile(`\b(SK[0-9a-f]{32})\b`), group: 1, needles: []string{"SK"}},
	{kind: "local-eml-token", re: regexp.MustCompile(`\b(leml_mcp_[0-9a-f]{64})\b`), group: 1, needles: []string{"leml_mcp_"}},
	{kind: "azure-storage-key", re: regexp.MustCompile(`(?i)AccountKey=([A-Za-z0-9+/=]{40,})`), group: 1, needles: []string{"accountkey="}, fold: true},
	{kind: "jwt", re: regexp.MustCompile(`\b(eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,})`), group: 1, needles: []string{"eyJ"}},
	{kind: "bearer-token", re: regexp.MustCompile(`(?i)\b(?:bearer|token)\s+([A-Za-z0-9._~+/-]{20,}=*)`), group: 1,
		check: hasDigitAndLetter, needles: []string{"bearer", "token"}, fold: true},
	// user:password@host in any URL; only the password is masked.
	{kind: "url-password", re: regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9+.-]{1,20}://[^\s:/?#@]{1,64}:([^\s/?#@]{1,128})@`), group: 1, needles: []string{"://"}},
	// Credential-bearing query parameters: reset links, presigned URLs, keys.
	{kind: "url-token", re: regexp.MustCompile(`(?i)[?&#;](?:access_token|refresh_token|id_token|auth_?token|token|api_?key|apikey|key|client_secret|secret|password|passwd|pwd|sig|signature|x-amz-signature|x-amz-security-token|x-amz-credential|code|otp|session_?id|sessionid)=([^&\s#"'<>]+)`),
		group: 1, check: urlSecret, needles: []string{"token=", "key=", "secret=", "password=", "passwd=", "pwd=", "sig=", "signature=", "x-amz-", "code=", "otp=", "session"}, fold: true},
}

func hasDigitAndLetter(s string) bool {
	var d, l bool
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			d = true
		case r < utf8.RuneSelf && unicode.IsLetter(r):
			l = true
		}
	}
	return d && l
}

// urlSecret keeps short or plainly wordy parameter values (?code=KR,
// ?key=home) out of the masks.
func urlSecret(v string) bool {
	return len(v) >= 8 && (hasDigitAndLetter(v) || mixedCase(v))
}

func mixedCase(s string) bool {
	var up, lo bool
	for _, r := range s {
		up = up || (r >= 'A' && r <= 'Z')
		lo = lo || (r >= 'a' && r <= 'z')
	}
	return up && lo
}

// --- Private keys -------------------------------------------------------------

var (
	keyBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	keyEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	// A key body line: base64, or a PEM header like "Proc-Type: 4,ENCRYPTED",
	// optionally behind reply quote marks.
	keyLine = regexp.MustCompile(`^(?:>\s?)*(?:[A-Za-z0-9+/=]*|[A-Za-z][A-Za-z-]*: .*)\s*$`)
	// PuTTY's .ppk stores the private half after a "Private-Lines: N" header.
	puttyKey = regexp.MustCompile(`(?m)^(?:>\s?)*Private-Lines:\s*\d+\s*$`)
)

// privateKeys masks PEM private key blocks from BEGIN to END. A block whose
// END is missing (a truncated paste) is masked as far as its lines still look
// like key material.
func privateKeys(s string) []Finding {
	if !strings.Contains(s, "PRIVATE KEY") && !strings.Contains(s, "Private-Lines") {
		return nil
	}
	var out []Finding
	for _, m := range keyBegin.FindAllStringIndex(s, -1) {
		if len(out) > 0 && m[0] < out[len(out)-1].End {
			continue
		}
		start := m[0]
		if e := keyEnd.FindStringIndex(s[m[1]:]); e != nil {
			out = append(out, Finding{start, m[1] + e[1], "private-key"})
			continue
		}
		out = append(out, Finding{start, m[1] + keyBodyLen(s[m[1]:]), "private-key"})
	}
	for _, m := range puttyKey.FindAllStringIndex(s, -1) {
		out = append(out, Finding{m[0], m[1] + keyBodyLen(s[m[1]:]), "private-key"})
	}
	return out
}

// keyBodyLen measures the run of key-looking lines at the start of s, which
// begins right after a BEGIN marker or PuTTY header.
func keyBodyLen(s string) int {
	n := 0
	first := true
	for n < len(s) {
		line, _, found := strings.Cut(s[n:], "\n")
		if !first {
			if strings.TrimSpace(strings.TrimLeft(line, "> ")) == "" {
				// PEM puts one blank line between its headers and the body;
				// anything else blank ends the block.
				next, _, _ := strings.Cut(s[min(n+len(line)+1, len(s)):], "\n")
				if len(strings.TrimSpace(next)) < 40 || !keyLine.MatchString(next) {
					break
				}
			} else if !keyLine.MatchString(line) {
				break
			}
		}
		first = false
		n += len(line)
		if !found {
			break
		}
		n++
	}
	return len(strings.TrimRight(s[:n], " \t\r\n"))
}

// --- Labeled values -----------------------------------------------------------

var (
	// An ASCII keyword, possibly inside an identifier (DB_PASSWORD,
	// aws_secret_access_key, github.token), then a separator. The group
	// before it keeps "bypass" and "secretary" from counting.
	asciiLabel = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_.-])` +
		`((?:[A-Za-z0-9]+[_.-])*` +
		`(?:password|passwd|passphrase|passcode|pass[ -]?word|pass[ -]code|pass|pwd|pw|pin(?:[ -](?:code|number))?|` +
		`secret|client[_-]?secret|api[_ -]?key|apikey|access[_ -]?key|secret[_ -]?key|private[_ -]?key|` +
		`auth[_-]?token|access[_-]?token|refresh[_-]?token|token|otp|credentials?|` +
		`verification[ -]code|security[ -]code|one[ -]time[ -](?:password|passcode|code))` +
		`(?:[_.-][A-Za-z0-9]+)*)` +
		`["']?(?:[ \t]*\([^)\n]{0,30}\))?` +
		`([ \t]*[:=：][ \t]*|[ \t]+(?:is|was)(?:[ \t]*:)?[ \t]+|[ \t]+)`)
	// Korean, Japanese and Chinese labels. These languages attach particles
	// (비밀번호는, パスワードは) or just a space, so the separator may be weak.
	cjkLabel = regexp.MustCompile(`(비밀\s?번호|비번|암호|패스워드|인증\s?번호|인증\s?코드|보안\s?코드|일회용\s?비밀번호|토큰|시크릿|` +
		`パスワード|暗証番号|認証コード|確認コード|ワンタイムパスワード|合言葉|密码|口令|验证码)` +
		`(?:[ \t]*\([^)\n]{0,20}\))?` +
		`([ \t]*[:=：][ \t]*|(?:은|는|は|为|是)?[ \t]*(?::|：)?[ \t]*)`)
	// Labels only trusted with a ':' or '=' after them: too common as words.
	shortLabels = map[string]bool{"pass": true, "pw": true, "token": true, "otp": true,
		"secret": true, "credential": true, "credentials": true}
)

// bareLabel: labels that name a password even with only a space after them.
func bareLabel(label string) bool {
	for _, suf := range []string{"password", "passwd", "pass word", "passcode", "pwd", "pw", "pass", "pin"} {
		if strings.HasSuffix(label, suf) {
			return true
		}
	}
	return false
}

// bareValue: the word after a bare label must have a digit to count ("pw
// 1234" yes, "password reset" no), and must not be a date.
func bareValue(rest string) bool {
	word, _, _ := strings.Cut(rest, " ")
	word = strings.TrimRight(word, ".,!?")
	return len(word) >= 4 && strings.ContainsAny(word, "0123456789") && !dateLike.MatchString(word)
}

// notValues are words that follow "password:" in mail without being one.
var notValues = map[string]bool{
	"reset": true, "required": true, "optional": true, "none": true, "null": true, "nil": true,
	"n/a": true, "na": true, "changed": true, "expired": true, "incorrect": true, "invalid": true,
	"hidden": true, "masked": true, "redacted": true, "same": true, "below": true, "above": true,
	"unchanged": true, "updated": true, "set": true, "not": true, "your": true, "the": true,
	"sent": true, "attached": true, "empty": true, "blank": true, "unknown": true, "true": true,
	"false": true, "yes": true, "no": true, "on": true, "off": true, "change": true, "forgot": true,
	"forgotten": true, "too": true,
}

// labeled finds values written after a password-like label.
func labeled(d *doc) []Finding {
	var out []Finding
	d.linesWith(asciiNeedles, true, func(line string, off int) {
		for _, m := range asciiLabel.FindAllStringSubmatchIndex(line, -1) {
			label := strings.ToLower(line[m[2]:m[3]])
			sep := line[m[4]:m[5]]
			strong := strings.ContainsAny(sep, ":=：")
			if strings.TrimSpace(sep) == "" {
				// Only a space: "pw 1234", "password reset". Trusted for
				// password labels alone, and only for password-like values.
				if !bareLabel(label) || !bareValue(line[m[1]:]) {
					continue
				}
			} else if shortLabels[label] && !strong {
				continue
			}
			if f, ok := labelValue(line, m[1], strong); ok {
				out = append(out, Finding{off + f.Start, off + f.End, f.Kind})
			}
		}
	})
	d.linesWith(cjkNeedles, false, func(line string, off int) {
		for _, m := range cjkLabel.FindAllStringSubmatchIndex(line, -1) {
			strong := strings.ContainsAny(line[m[4]:m[5]], ":=：")
			if f, ok := labelValue(line, m[1], strong); ok {
				out = append(out, Finding{off + f.Start, off + f.End, f.Kind})
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

var (
	asciiNeedles = []string{"pass", "pwd", "pw", "pin", "secret", "key", "token", "otp", "credential", "code"}
	cjkNeedles   = []string{"비밀", "비번", "암호", "패스워드", "인증", "보안", "일회용", "パスワード", "暗証番号",
		"認証コード", "確認コード", "ワンタイム", "合言葉", "密码", "口令", "验证码", "토큰", "시크릿"}
)

// labelValue reads the value starting at i. A quoted value runs to its closing
// quote; otherwise it ends at whitespace or punctuation that closes a phrase.
func labelValue(s string, i int, strong bool) (Finding, bool) {
	if i >= len(s) || strings.HasPrefix(s[i:], Prefix) {
		return Finding{}, false
	}
	open, w := utf8.DecodeRuneInString(s[i:])
	closeQ := map[rune]rune{'"': '"', '\'': '\'', '“': '”', '‘': '’', '「': '」', '『': '』', '[': ']', '(': ')', '<': '>', '`': '`'}[open]
	start, end := i, i
	if closeQ != 0 {
		start = i + w
		j := strings.IndexRune(s[start:], closeQ)
		if j < 0 || j > 128 || strings.Contains(s[start:start+j], "\n") {
			return Finding{}, false
		}
		end = start + j
	} else {
		for end < len(s) {
			r, w := utf8.DecodeRuneInString(s[end:])
			if unicode.IsSpace(r) || strings.ContainsRune(`"'<>,;”’」』)]`, r) || end-start >= 128 {
				break
			}
			end += w
		}
		// "abc123입니다", "abc123です": a particle glued to an ASCII value.
		if k := firstCJK(s[start:end]); k > 0 && isASCIIish(s[start:start+k]) {
			end = start + k
		}
		// Sentence punctuation after the value is not part of it.
		for end > start && strings.ContainsRune(".!?:。", rune(s[end-1])) {
			end--
		}
	}
	v := s[start:end]
	if !plausibleValue(v, strong) {
		return Finding{}, false
	}
	return Finding{start, end, "password"}, true
}

func plausibleValue(v string, strong bool) bool {
	if len(v) < 3 || strings.HasPrefix(v, Prefix) || notValues[strings.ToLower(v)] {
		return false
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(v, "${") || strings.HasPrefix(v, "{{") || strings.HasPrefix(v, "%") ||
		strings.HasPrefix(v, "$") && len(v) > 1 && unicode.IsUpper(rune(v[1])) {
		return false // a link, or a template placeholder
	}
	if strings.Trim(v, "*•●·xX#.-_ ") == "" {
		return false // already hidden: ******** or xxxx
	}
	if strong {
		return true
	}
	// After "is" or a particle, a value must look like a password, not a word:
	// "your password is incorrect", "비밀번호는 다음과 같습니다".
	if len(v) < 4 || !isASCIIish(v) || dateLike.MatchString(v) {
		return false
	}
	var digit, other bool
	for _, r := range v {
		digit = digit || unicode.IsDigit(r)
		other = other || (!unicode.IsLetter(r) && !unicode.IsDigit(r))
	}
	return digit || other || mixedCase(v[1:])
}

// dateLike matches dates and times, which follow "비밀번호는" or "password
// was" as when something changed, not what it is.
var dateLike = regexp.MustCompile(`^\d{1,4}[-./:]\d{1,2}(?:[-./:]\d{1,4})?$`)

func firstCJK(s string) int {
	for i, r := range s {
		if unicode.In(r, unicode.Hangul, unicode.Hiragana, unicode.Katakana, unicode.Han) {
			return i
		}
	}
	return -1
}

func isASCIIish(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return s != ""
}

// --- Random-looking strings ----------------------------------------------------

// tokenByte is the alphabet of a token: base64, base64url and friends.
func tokenByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '+' || c == '/' || c == '_' || c == '=' || c == '~' || c == '-'
}

// entropyTokens finds long tokens that mix upper case, lower case and digits
// and are about as varied as random text of their length. Hex strings
// (commit ids, checksums), plain numbers (order and tracking numbers) and the
// local part of an address or message id (...@mail.gmail.com) are left alone.
func entropyTokens(s string) []Finding {
	var out []Finding
	for i := 0; i < len(s); {
		if !tokenByte(s[i]) {
			i++
			continue
		}
		j := i
		for j < len(s) && tokenByte(s[j]) {
			j++
		}
		m := [2]int{i, j}
		i = j
		if m[1]-m[0] < 24 {
			continue
		}
		// Split on '/' so a URL path's segments are judged one by one, while
		// a base64 blob, which rarely has two '/' close together, stays whole.
		for _, p := range splitPath(s, m[0], m[1]) {
			start, end := p.start, p.end
			for end > start && s[end-1] == '=' {
				end--
			}
			if end-start < 24 {
				continue
			}
			if end < len(s) && (s[end] == '@' || s[end] == '.' && end+1 < len(s) && s[end+1] == '@') ||
				start > 0 && s[start-1] == '@' {
				continue
			}
			if looksRandom(s[start:end]) {
				out = append(out, Finding{start, end, "random-token"})
			}
		}
	}
	return out
}

func splitPath(s string, start, end int) []span {
	tok := s[start:end]
	if strings.Count(tok, "/") < 2 {
		return []span{{start, end}}
	}
	var out []span
	for i := start; i < end; {
		j := strings.IndexByte(s[i:end], '/')
		if j < 0 {
			out = append(out, span{i, end})
			break
		}
		out = append(out, span{i, i + j})
		i += j + 1
	}
	return out
}

func looksRandom(t string) bool {
	var up, lo, dig int
	for i := 0; i < len(t); i++ {
		switch c := t[i]; {
		case c >= 'A' && c <= 'Z':
			up++
		case c >= 'a' && c <= 'z':
			lo++
		case c >= '0' && c <= '9':
			dig++
		}
	}
	if up == 0 || lo == 0 || dig < 2 {
		return false
	}
	// Random text switches between upper case, lower case and digits at
	// about every other character; CamelCaseIdentifiers2024 rarely does.
	switches := 0
	for i := 1; i < len(t); i++ {
		if charClass(t[i]) != charClass(t[i-1]) {
			switches++
		}
	}
	if float64(switches) < 0.34*float64(len(t)-1) {
		return false
	}
	n := len(t)
	threshold := 3.95
	switch {
	case n >= 40:
		threshold = 4.35
	case n >= 32:
		threshold = 4.2
	}
	return entropy(t) >= threshold
}

func charClass(c byte) int {
	switch {
	case c >= 'A' && c <= 'Z':
		return 0
	case c >= 'a' && c <= 'z':
		return 1
	case c >= '0' && c <= '9':
		return 2
	}
	return 3
}

// entropy is the Shannon entropy of t in bits per character.
func entropy(t string) float64 {
	var counts [256]int
	for i := 0; i < len(t); i++ {
		counts[t[i]]++
	}
	n := float64(len(t))
	h := 0.0
	for _, c := range counts {
		if c > 0 {
			p := float64(c) / n
			h -= p * math.Log2(p)
		}
	}
	return h
}

// --- Public material -------------------------------------------------------------

var publicRes = []*regexp.Regexp{
	// Signatures, public keys and certificates are meant to be shared, and
	// their base64 would otherwise read as random tokens.
	regexp.MustCompile(`(?s)-----BEGIN (?:PGP SIGNATURE|PGP PUBLIC KEY BLOCK|PGP MESSAGE|CERTIFICATE|PUBLIC KEY|RSA PUBLIC KEY|SSH2 PUBLIC KEY)-----.*?-----END [A-Z0-9 ]+-----`),
	regexp.MustCompile(`\b(?:ssh-(?:rsa|ed25519|dss)|ecdsa-sha2-nistp\d+|sk-ssh-ed25519@openssh\.com) AAAA[A-Za-z0-9+/=]+`),
}

func publicSpans(s string) []span {
	if !strings.Contains(s, "-----BEGIN") && !strings.Contains(s, "AAAA") {
		return nil
	}
	var out []span
	for _, re := range publicRes {
		for _, m := range re.FindAllStringIndex(s, -1) {
			out = append(out, span{m[0], m[1]})
		}
	}
	return out
}
