package sanitize

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

type Options struct {
	CIDBaseURL string
	ShowRemote bool
	Lang       string
}

// Blocked remote images used to collapse to a 1x1 transparent GIF, which read
// as a broken message rather than a deliberate privacy choice. The replacement
// is a self-describing SVG: a crossed-out image glyph plus a short label, so
// the reason is legible without opening the network panel. Inline SVG keeps it
// a data: URI, which the viewer's CSP already permits under img-src.
const blockedPlaceholderTemplate = `<svg xmlns="http://www.w3.org/2000/svg" width="260" height="90">` +
	`<rect x="0.5" y="0.5" width="259" height="89" rx="6" fill="#f4f4f5" stroke="#d4d4d8" stroke-dasharray="4 3"/>` +
	`<g transform="translate(18,29)" fill="none" stroke="#a1a1aa" stroke-width="1.8" stroke-linecap="round">` +
	`<rect x="1" y="1" width="30" height="24" rx="3"/>` +
	`<circle cx="10" cy="9" r="3"/><path d="M3 22l9-8 7 6 5-4 7 6"/><path d="M2 2l28 22"/></g>` +
	`<text x="62" y="41" font-family="system-ui,-apple-system,Segoe UI,sans-serif" font-size="12" font-weight="600" fill="#3f3f46">%s</text>` +
	`<text x="62" y="59" font-family="system-ui,-apple-system,Segoe UI,sans-serif" font-size="11" fill="#71717a">%s</text>` +
	`</svg>`

var blockedLabels = map[string][2]string{
	"ko": {"외부 이미지 차단됨", "안전을 위해 차단했어요"},
	"en": {"Remote image blocked", "Hidden to protect your privacy"},
	"ja": {"外部画像をブロックしました", "プライバシー保護のため非表示"},
	"zh": {"已屏蔽远程图片", "为保护隐私已隐藏"},
}

// blockedPlaceholder takes the UI's locale ("ko", "zh-CN"); only the
// language part picks the label.
func blockedPlaceholder(lang string) string {
	lang, _, _ = strings.Cut(lang, "-")
	labels, ok := blockedLabels[lang]
	if !ok {
		labels = blockedLabels["en"]
	}
	svg := fmt.Sprintf(blockedPlaceholderTemplate, labels[0], labels[1])
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

// ErrBadMarkup wraps a parse failure. The one the parser actually reports is
// markup nested past its open-element limit, which is also what keeps the
// recursive render below off a runaway stack; the message is the sender's
// problem, not the server's.
var ErrBadMarkup = errors.New("html could not be parsed")

func Sanitize(htmlSrc string, opts Options) (string, error) {
	rewritten, err := rewriteImages(htmlSrc, opts)
	if err != nil {
		return "", err
	}
	return policy().Sanitize(rewritten), nil
}

func policy() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowRelativeURLs(true)
	p.AllowURLSchemes("http", "https", "mailto", "data")
	p.AllowAttrs("style").Globally()
	p.AllowAttrs("class").Globally()
	p.AllowAttrs("data-remote-blocked", "data-original-src").OnElements("img")
	return p
}

func rewriteImages(htmlSrc string, opts Options) (string, error) {
	doc, err := html.Parse(strings.NewReader(htmlSrc))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrBadMarkup, err)
	}
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "img" {
			return
		}
		for i, a := range n.Attr {
			if a.Key != "src" {
				continue
			}
			newSrc, blocked, original := rewriteSrc(a.Val, opts)
			n.Attr[i].Val = newSrc
			if blocked {
				n.Attr = append(n.Attr,
					html.Attribute{Key: "data-remote-blocked", Val: "1"},
					html.Attribute{Key: "data-original-src", Val: original},
				)
			}
			break
		}
	})
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func walk(n *html.Node, fn func(*html.Node)) {
	fn(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, fn)
	}
}

// rewriteSrc decides what an <img> may load. cid: parts are served by the
// API, data: images are inline, and http(s) images are the reader's choice.
// Anything else is blocked: a relative or scheme-less URL would resolve
// against the app itself, so an email could make the signed-in browser call
// the API (hold its event streams open, start exports) just by being read.
func rewriteSrc(src string, opts Options) (newSrc string, blocked bool, original string) {
	placeholderSrc := blockedPlaceholder(opts.Lang)
	trimmed := strings.TrimSpace(src)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "cid:") {
		cid := trimmed[len("cid:"):]
		return opts.CIDBaseURL + url.PathEscape(cid), false, ""
	}
	if strings.HasPrefix(lower, "data:image/") {
		return trimmed, false, ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return placeholderSrc, true, trimmed
	}
	if (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && opts.ShowRemote {
		return trimmed, false, ""
	}
	return placeholderSrc, true, trimmed
}
