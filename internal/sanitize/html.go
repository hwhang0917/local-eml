package sanitize

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

type Options struct {
	CIDBaseURL string
	// InlineBaseURL is where InlineImage's results are served. Large data:
	// images are rewritten to it; left empty, they stay in the document.
	InlineBaseURL string
	// CIDMediaType reports the media type of the part a cid: names, so a
	// format most browsers can't draw gets a fallback. May be nil.
	CIDMediaType func(cid string) string
	ShowRemote   bool
	Lang         string
}

// A data: image larger than this is served from InlineBaseURL instead of
// inside the document. A pasted screenshot can be tens of megabytes, and as
// part of the HTML it has to be sanitized, sent and parsed before any of the
// message shows.
const hoistDataImageBytes = 32 << 10

// Safari draws these; Chrome, Edge and Firefox draw nothing, and the reader
// would see a broken image with no reason given. Such an <img> becomes
//
//	<picture><source srcset="(the image)" type="image/tiff"><img src="(placeholder)"></picture>
//
// so a browser that knows the type loads the image and any other shows the
// placeholder. The frame runs no script, so the choice has to be the
// browser's own.
var undisplayableImageTypes = map[string]bool{
	"image/tiff":   true,
	"image/x-tiff": true,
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
const placeholderTemplate = `<svg xmlns="http://www.w3.org/2000/svg" width="100%%" height="100%%">` +
	`<defs><pattern id="h" width="10" height="10" patternUnits="userSpaceOnUse" patternTransform="rotate(-45)">` +
	`<rect width="10" height="10" fill="#efeff1"/><line x1="0" y1="0" x2="0" y2="10" stroke="#fff" stroke-width="1.5"/></pattern></defs>` +
	`<rect x="0.5" y="0.5" width="calc(100%% - 1px)" height="calc(100%% - 1px)" rx="10" fill="url(#h)" stroke="#d4d4d8" stroke-dasharray="4 3"/>` +
	`<foreignObject x="0" y="0" width="100%%" height="100%%">` +
	`<div xmlns="http://www.w3.org/1999/xhtml" style="container-type:size;box-sizing:border-box;width:100%%;height:100%%;display:flex;align-items:center;justify-content:center;gap:8px;padding:4px 10px;overflow:hidden;text-align:center;color:#52525b;font:14px/1.3 system-ui,-apple-system,'Segoe UI','Noto Sans CJK KR','Noto Sans CJK JP',sans-serif">` +
	`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="%s" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="flex:none">%s</svg>` +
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

var undisplayableLabels = map[string]string{
	"ko": "브라우저에서 TIFF 이미지를 표시할 수 없음",
	"en": "Browsers can't display TIFF images",
	"ja": "ブラウザでは<wbr/>TIFF画像を<wbr/>表示できません",
	"zh": "浏览器无法显示 TIFF 图片",
}

// Green shield for a privacy choice, grey struck-out picture for an image
// that cannot be drawn.
const (
	blockedIconColor       = "#22c55e"
	blockedIcon            = `<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/>`
	undisplayableIconColor = "#71717a"
	undisplayableIcon      = `<line x1="2" x2="22" y1="2" y2="22"/><path d="M10.41 10.41a2 2 0 1 1-2.83-2.83"/><line x1="13.5" x2="6" y1="13.5" y2="21"/><line x1="18" x2="21" y1="12" y2="15"/><path d="M3.59 3.59A1.99 1.99 0 0 0 3 5v14a2 2 0 0 0 2 2h14c.55 0 1.052-.22 1.41-.59"/><path d="M21 15V5a2 2 0 0 0-2-2H9"/>`
)

// blockedPlaceholder takes the UI's locale ("ko", "zh-CN"); only the
// language part picks the label.
func blockedPlaceholder(lang string) string {
	return placeholder(blockedIconColor, blockedIcon, blockedLabels, lang)
}

// undisplayablePlaceholder's <img> is left the size the message gave it, or
// the 300x150 of an image with no size of its own: size attributes would
// also squeeze the real image in a browser that picks it.
func undisplayablePlaceholder(lang string) string {
	return placeholder(undisplayableIconColor, undisplayableIcon, undisplayableLabels, lang)
}

func placeholder(iconColor, icon string, labels map[string]string, lang string) string {
	lang, _, _ = strings.Cut(lang, "-")
	label, ok := labels[lang]
	if !ok {
		label = labels["en"]
	}
	svg := fmt.Sprintf(placeholderTemplate, iconColor, icon, label)
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

var undisplayableSourceType = regexp.MustCompile(`^image/tiff$`)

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
	return policy(opts).Sanitize(rewritten), nil
}

func policy(opts Options) *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowRelativeURLs(true)
	p.AllowURLSchemes("http", "https", "mailto", "data")
	p.AllowAttrs("style").Globally()
	p.AllowAttrs("class").Globally()
	p.AllowAttrs("data-remote-blocked", "data-original-src").OnElements("img")
	// <source> is for the undisplayable-image fallback only. The library does
	// not check srcset as a URL, so it is held to one image of this message:
	// a single path segment under a base, with no comma to start a second
	// candidate. Anything else would get around remote-image blocking.
	var bases []string
	for _, base := range []string{opts.CIDBaseURL, opts.InlineBaseURL} {
		if base != "" {
			bases = append(bases, regexp.QuoteMeta(base))
		}
	}
	if len(bases) > 0 {
		ownImage := regexp.MustCompile(`^(?:` + strings.Join(bases, "|") + `)[^\s,/]+$`)
		p.AllowElements("picture")
		p.AllowAttrs("srcset").Matching(ownImage).OnElements("source")
		p.AllowAttrs("type").Matching(undisplayableSourceType).OnElements("source")
	}
	return p
}

func rewriteImages(htmlSrc string, opts Options) (string, error) {
	doc, err := html.Parse(strings.NewReader(htmlSrc))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrBadMarkup, err)
	}
	dataImages := 0
	// Wrapped after the walk: moving a node mid-walk loses its siblings.
	type fallback struct {
		img    *html.Node
		srcset string
	}
	var fallbacks []fallback
	eachImgSrc(doc, func(n *html.Node, i int) {
		src := n.Attr[i].Val
		if mt, payload, ok := parseDataImage(src); ok {
			// Counted whether or not it is hoisted: the index is the
			// image's address, and InlineImage counts the same way.
			idx := dataImages
			dataImages++
			switch {
			case opts.InlineBaseURL == "":
			case undisplayableImageTypes[mt]:
				n.Attr[i].Val = undisplayablePlaceholder(opts.Lang)
				fallbacks = append(fallbacks, fallback{n, opts.InlineBaseURL + strconv.Itoa(idx)})
			case len(payload) > hoistDataImageBytes:
				n.Attr[i].Val = opts.InlineBaseURL + strconv.Itoa(idx)
			}
			return
		}
		if cid, ok := cutPrefixFold(strings.TrimSpace(src), "cid:"); ok && opts.CIDMediaType != nil && undisplayableImageTypes[opts.CIDMediaType(cid)] {
			n.Attr[i].Val = undisplayablePlaceholder(opts.Lang)
			fallbacks = append(fallbacks, fallback{n, opts.CIDBaseURL + url.PathEscape(cid)})
			return
		}
		newSrc, blocked, original := rewriteSrc(src, opts)
		n.Attr[i].Val = newSrc
		if blocked {
			n.Attr = append(n.Attr,
				html.Attribute{Key: "data-remote-blocked", Val: "1"},
				html.Attribute{Key: "data-original-src", Val: original},
			)
			setDefaultSize(n)
		}
	})
	for _, f := range fallbacks {
		picture := &html.Node{Type: html.ElementNode, Data: "picture"}
		f.img.Parent.InsertBefore(picture, f.img)
		f.img.Parent.RemoveChild(f.img)
		picture.AppendChild(&html.Node{Type: html.ElementNode, Data: "source", Attr: []html.Attribute{
			{Key: "srcset", Val: f.srcset},
			{Key: "type", Val: "image/tiff"},
		}})
		picture.AppendChild(f.img)
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// InlineImage returns the n-th base64 data: image of a message's HTML, in
// document order: the image Sanitize pointed at InlineBaseURL + n.
//
// ponytail: parses the whole document again for each image; cache the decoded
// images per message if a mail with many large ones turns out slow.
func InlineImage(htmlSrc string, n int) (mediaType string, content []byte, ok bool) {
	doc, err := html.Parse(strings.NewReader(htmlSrc))
	if err != nil {
		return "", nil, false
	}
	seen := 0
	eachImgSrc(doc, func(node *html.Node, i int) {
		mt, payload, isData := parseDataImage(node.Attr[i].Val)
		if !isData {
			return
		}
		if seen == n {
			// Senders wrap long base64 and drop its padding.
			payload = strings.TrimRight(strings.Join(strings.Fields(payload), ""), "=")
			if b, err := base64.RawStdEncoding.DecodeString(payload); err == nil {
				mediaType, content, ok = mt, b, true
			}
		}
		seen++
	})
	return mediaType, content, ok
}

// eachImgSrc calls fn for every <img> that has a src, with the index of its
// first src attribute (the one a browser uses).
func eachImgSrc(doc *html.Node, fn func(n *html.Node, i int)) {
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data != "img" {
			return
		}
		for i, a := range n.Attr {
			if a.Key == "src" {
				fn(n, i)
				return
			}
		}
	})
}

// parseDataImage splits a base64 data:image/ URI into its lower-cased media
// type and its still-encoded payload. Other data: URIs are not ok.
func parseDataImage(src string) (mediaType, payload string, ok bool) {
	rest, ok := cutPrefixFold(strings.TrimSpace(src), "data:")
	if !ok {
		return "", "", false
	}
	meta, payload, ok := strings.Cut(rest, ",")
	if !ok {
		return "", "", false
	}
	params := strings.Split(strings.ToLower(meta), ";")
	if !strings.HasPrefix(params[0], "image/") || strings.TrimSpace(params[len(params)-1]) != "base64" {
		return "", "", false
	}
	return strings.TrimSpace(params[0]), payload, true
}

// cutPrefixFold is strings.CutPrefix ignoring case, without lower-casing a
// value that may be megabytes long.
func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}
	return s[len(prefix):], true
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
