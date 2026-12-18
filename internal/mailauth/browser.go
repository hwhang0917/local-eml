package mailauth

import (
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BrowserLogin is one sign-in in the browser. It listens on a free port on
// this computer for the provider's redirect, which carries the one-time
// code.
type BrowserLogin struct {
	// URL is the provider's sign-in page to open.
	URL string

	prov        *Provider
	redirectURI string
	state       string
	pkce        PKCE
	servers     []*http.Server
	done        chan struct{}
	once        sync.Once
	exchange    sync.Mutex
	token       *Token
	err         error
}

// StartBrowser opens the redirect listener and returns the sign-in page.
// Call Wait for the result and Close when done.
//
// The redirect goes to http://<loopback>:<port>, which both providers allow
// on any port for installed apps (RFC 8252 section 7.3). Microsoft's
// "localhost" may resolve to 127.0.0.1 or ::1 depending on the browser, so
// the port is opened on both where the system has IPv6.
func (p *Provider) StartBrowser(loginHint string) (*BrowserLogin, error) {
	if !p.Configured() {
		return nil, p.notConfigured()
	}
	ln4, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("%s: open a local port: %w", p.label(), err)
	}
	port := ln4.Addr().(*net.TCPAddr).Port
	listeners := []net.Listener{ln4}
	if p.redirectHost == "localhost" {
		if ln6, err := net.Listen("tcp", net.JoinHostPort("::1", strconv.Itoa(port))); err == nil {
			listeners = append(listeners, ln6)
		}
	}

	b := &BrowserLogin{
		prov:        p,
		redirectURI: "http://" + p.redirectHost + ":" + strconv.Itoa(port),
		state:       RandomString(24),
		pkce:        NewPKCE(),
		done:        make(chan struct{}),
	}
	b.URL = p.AuthCodeURL(b.redirectURI, b.state, b.pkce, loginHint)
	for _, ln := range listeners {
		srv := &http.Server{Handler: http.HandlerFunc(b.callback), ReadHeaderTimeout: 10 * time.Second}
		b.servers = append(b.servers, srv)
		go func() { _ = srv.Serve(ln) }()
	}
	return b, nil
}

// callback receives the provider's redirect. Anything that doesn't carry this
// sign-in's state is ignored, so another page can't finish it.
func (b *BrowserLogin) callback(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	lang := pageLang(r.Header.Get("Accept-Language"))
	err := b.redirect(r.Context(), r.URL.Query())
	switch {
	case errors.Is(err, ErrWrongState), errors.Is(err, ErrNoCode):
		http.Error(w, "This sign-in link is not the one Local Eml is waiting for.", http.StatusBadRequest)
	case err != nil:
		var pe *Error
		detail := err.Error()
		if errors.As(err, &pe) && pe.Description != "" {
			detail = pe.Description
		}
		writePage(w, lang, false, detail)
	default:
		writePage(w, lang, true, "")
	}
}

// ErrWrongState and ErrNoCode reject an address that isn't this sign-in's
// redirect.
var (
	ErrWrongState = errors.New("this address belongs to a different sign-in")
	ErrNoCode     = errors.New("this address has no sign-in code")
)

// Complete finishes the sign-in from the redirect address pasted by hand:
// when Local Eml runs on another computer (a server), the browser can't
// reach this computer's loopback port, so the page fails to load, but its
// address still carries the one-time code. Only the query matters, and it
// must carry this sign-in's state.
func (b *BrowserLogin) Complete(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	q, err := redirectQuery(address)
	if err != nil {
		return err
	}
	return b.redirect(ctx, q)
}

func redirectQuery(address string) (url.Values, error) {
	if i := strings.IndexByte(address, '?'); i >= 0 {
		address = address[i+1:]
	}
	if i := strings.IndexByte(address, '#'); i >= 0 {
		address = address[:i]
	}
	q, err := url.ParseQuery(address)
	if err != nil {
		return nil, ErrNoCode
	}
	return q, nil
}

// redirect handles the provider's answer once: an error from the provider,
// or a code to exchange for tokens.
func (b *BrowserLogin) redirect(ctx context.Context, q url.Values) error {
	if q.Get("state") != b.state {
		return ErrWrongState
	}
	if code := q.Get("error"); code != "" {
		err := &Error{Provider: b.prov.Name, Code: code, Description: q.Get("error_description")}
		b.finish(nil, err)
		return err
	}
	code := q.Get("code")
	if code == "" {
		return ErrNoCode
	}
	b.exchange.Lock()
	defer b.exchange.Unlock()
	select {
	case <-b.done:
		// Already finished (the page and a paste both arrived).
		return b.err
	default:
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	t, err := b.prov.ExchangeCode(ctx, code, b.redirectURI, b.pkce)
	b.finish(t, err)
	return err
}

func (b *BrowserLogin) finish(t *Token, err error) {
	b.once.Do(func() {
		b.token, b.err = t, err
		close(b.done)
	})
}

// Wait returns the tokens once the browser comes back, or ctx's error.
func (b *BrowserLogin) Wait(ctx context.Context) (*Token, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-b.done:
		return b.token, b.err
	}
}

// Close stops listening. It waits briefly so the page that finished the
// sign-in is still sent in full.
func (b *BrowserLogin) Close() {
	b.finish(nil, errors.New(b.prov.label()+" cancelled"))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, s := range b.servers {
		_ = s.Shutdown(ctx)
	}
}

// RedirectURI is where the provider sends the browser back to.
func (b *BrowserLogin) RedirectURI() string { return b.redirectURI }

// pageText is the redirect page's wording: heading and body line for a
// finished sign-in, then for a failed one.
var pageText = map[string][4]string{
	"en": {"You're signed in", "You can close this tab and go back to Local Eml.", "Sign-in didn't finish", "Go back to Local Eml and try again."},
	"ko": {"로그인했습니다", "이 탭을 닫고 Local Eml로 돌아가세요.", "로그인을 마치지 못했습니다", "Local Eml로 돌아가 다시 시도하세요."},
	"ja": {"サインインしました", "このタブを閉じて Local Eml に戻ってください。", "サインインを完了できませんでした", "Local Eml に戻ってもう一度お試しください。"},
	"zh": {"已登录", "可以关闭此标签页，返回 Local Eml。", "登录未完成", "请返回 Local Eml 重试。"},
}

// pageLang picks the page's language from the browser's first preference
// that the app speaks.
func pageLang(accept string) string {
	for _, part := range strings.Split(accept, ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		base := strings.SplitN(tag, "-", 2)[0]
		if _, ok := pageText[base]; ok {
			return base
		}
	}
	return "en"
}

// faviconPNG is the app's 32×32 tab icon (a copy of web/public/favicon.png).
// It goes inline as a data: address, so the tab shows the app icon without
// a second request to this short-lived server.
//
//go:embed favicon.png
var faviconPNG []byte

var faviconLink = `<link rel="icon" type="image/png" sizes="32x32" href="data:image/png;base64,` +
	base64.StdEncoding.EncodeToString(faviconPNG) + `">`

// pageStyle styles the redirect page. It is self-contained:
// the CSP allows inline styles and the inline favicon only, so no fonts,
// remote images or scripts load.
const pageStyle = `<style>
:root{color-scheme:light dark;--bg:#f6f7f9;--card:#fff;--fg:#111827;--muted:#6b7280;--line:#e5e7eb}
@media (prefers-color-scheme:dark){:root{--bg:#0b0d10;--card:#16191e;--fg:#f3f4f6;--muted:#9ca3af;--line:#262a31}}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);
font:15px/1.55 system-ui,-apple-system,"Segoe UI","Apple SD Gothic Neo","Malgun Gothic","Noto Sans KR",sans-serif;padding:24px}
main{width:100%;max-width:400px;background:var(--card);border:1px solid var(--line);border-radius:16px;
padding:36px 32px 28px;text-align:center;box-shadow:0 1px 2px rgba(0,0,0,.04),0 8px 24px rgba(0,0,0,.06)}
.mark{width:56px;height:56px;margin:0 auto 18px;border-radius:50%;display:grid;place-items:center}
.ok .mark{background:#d1fae5;color:#047857}.err .mark{background:#fee2e2;color:#b91c1c}
@media (prefers-color-scheme:dark){.ok .mark{background:#064e3b;color:#6ee7b7}.err .mark{background:#7f1d1d;color:#fca5a5}}
.mark svg{width:28px;height:28px}
h1{font-size:20px;line-height:1.3;margin:0 0 6px;font-weight:650}
p{margin:0;color:var(--muted)}
.detail{margin-top:14px;padding:10px 12px;border-radius:8px;background:var(--bg);font-size:13px;text-align:left;overflow-wrap:anywhere}
footer{margin-top:24px;padding-top:16px;border-top:1px solid var(--line);font-size:13px;color:var(--muted);font-weight:600;letter-spacing:.01em}
</style>`

const (
	checkIcon = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>`
	crossIcon = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" aria-hidden="true"><path d="M7 7l10 10M17 7L7 17"/></svg>`
)

func writePage(w http.ResponseWriter, lang string, ok bool, detail string) {
	txt := pageText[lang]
	class, icon, heading, line := "err", crossIcon, txt[2], txt[3]
	if ok {
		class, icon, heading, line = "ok", checkIcon, txt[0], txt[1]
	}
	extra := ""
	if !ok && detail != "" {
		extra = `<p class="detail">` + html.EscapeString(detail) + `</p>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
	}
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="%s"><head><meta charset="utf-8">`+
		`<meta name="viewport" content="width=device-width,initial-scale=1"><title>%s · Local Eml</title>%s%s</head>`+
		`<body><main class="%s"><div class="mark">%s</div><h1>%s</h1><p>%s</p>%s<footer>Local Eml</footer></main></body></html>`,
		lang, html.EscapeString(heading), faviconLink, pageStyle, class, icon, html.EscapeString(heading), html.EscapeString(line), extra)
}
