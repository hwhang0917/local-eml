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
// is a self-describing SVG: a dashed, hatched box with a green shield and a
// short label, so the reason is legible without opening the network panel.
// Inline SVG keeps it a data: URI, which the viewer's CSP already permits
// under img-src.
//
// The SVG is sized 100% with no viewBox, so it takes the <img>'s own box
// without scaling: a 560x200 hero image and a 160x48 logo both show the label
// at the same 14px. Centring an icon next to text of unknown width needs
// layout, so the label sits in a foreignObject flex box. Container queries
// drop the label, then the icon, when the box is too small to hold them
// (tracking pixels stay invisible). The box is always light: the message
// frame has a white background in both themes.
const blockedPlaceholderTemplate = `<svg xmlns="http://www.w3.org/2000/svg" width="100%%" height="100%%">` +
	`<defs><pattern id="h" width="10" height="10" patternUnits="userSpaceOnUse" patternTransform="rotate(-45)">` +
	`<rect width="10" height="10" fill="#efeff1"/><line x1="0" y1="0" x2="0" y2="10" stroke="#fff" stroke-width="1.5"/></pattern></defs>` +
	`<rect x="0.5" y="0.5" width="calc(100%% - 1px)" height="calc(100%% - 1px)" rx="10" fill="url(#h)" stroke="#d4d4d8" stroke-dasharray="4 3"/>` +
	`<foreignObject x="0" y="0" width="100%%" height="100%%">` +
	`<div xmlns="http://www.w3.org/1999/xhtml" style="container-type:size;box-sizing:border-box;width:100%%;height:100%%;display:flex;align-items:center;justify-content:center;gap:8px;padding:4px 10px;overflow:hidden;text-align:center;color:#52525b;font:14px/1.3 system-ui,-apple-system,'Segoe UI','Noto Sans CJK KR','Noto Sans CJK JP',sans-serif">` +
	`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#22c55e" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="flex:none">` +
	`<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/></svg>` +
	`<span style="min-width:0;word-break:keep-all;overflow-wrap:anywhere">%s</span>` +
	`<style>@container (max-width:110px) or (max-height:30px){span{display:none}}@container (max-height:22px){svg{display:none}}</style>` +
	`</div></foreignObject></svg>`

// A blocked <img> with no size of its own would fall back to 300x150 (the
// SVG has no intrinsic size), so it gets the placeholder's natural size.
const (
	blockedWidth  = "340"
	blockedHeight = "84"
)

// Labels are XHTML inside the SVG. Korean and Japanese keep words whole
// (keep-all); <wbr/> marks where the Japanese label may wrap in a narrow box.
var blockedLabels = map[string]string{
	"ko": "외부 이미지 차단됨",
	"en": "Remote images blocked",
	"ja": "外部画像を<wbr/>ブロック",
	"zh": "已屏蔽远程图片",
}

// blockedPlaceholder takes the UI's locale ("ko", "zh-CN"); only the
// language part picks the label.
func blockedPlaceholder(lang string) string {
	lang, _, _ = strings.Cut(lang, "-")
	label, ok := blockedLabels[lang]
	if !ok {
		label = blockedLabels["en"]
	}
	svg := fmt.Sprintf(blockedPlaceholderTemplate, label)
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
				setDefaultSize(n)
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

// setDefaultSize gives a blocked <img> the placeholder's size for whichever
// of width and height the message left out.
func setDefaultSize(n *html.Node) {
	hasW, hasH := false, false
	for _, a := range n.Attr {
		switch strings.ToLower(a.Key) {
		case "width":
			hasW = true
		case "height":
			hasH = true
		}
	}
	if !hasW {
		n.Attr = append(n.Attr, html.Attribute{Key: "width", Val: blockedWidth})
	}
	if !hasH {
		n.Attr = append(n.Attr, html.Attribute{Key: "height", Val: blockedHeight})
	}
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
