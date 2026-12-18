package mailauth

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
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
	q := r.URL.Query()
	if q.Get("state") != b.state {
		http.Error(w, "This sign-in link is not the one Local Eml is waiting for.", http.StatusBadRequest)
		return
	}
	lang := pageLang(r.Header.Get("Accept-Language"))
	if code := q.Get("error"); code != "" {
		b.finish(nil, &Error{Provider: b.prov.Name, Code: code, Description: q.Get("error_description")})
		writePage(w, lang, false, q.Get("error_description"))
		return
	}
	code := q.Get("code")
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	t, err := b.prov.ExchangeCode(ctx, code, b.redirectURI, b.pkce)
	b.finish(t, err)
	if err != nil {
		writePage(w, lang, false, err.Error())
		return
	}
	writePage(w, lang, true, "")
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

var pageText = map[string][3]string{
	// title, success line, failure line
	"en": {"Local Eml", "You're signed in. You can close this tab and go back to Local Eml.", "Sign-in didn't finish. Go back to Local Eml and try again."},
	"ko": {"Local Eml", "로그인했습니다. 이 탭을 닫고 Local Eml로 돌아가세요.", "로그인을 마치지 못했습니다. Local Eml로 돌아가 다시 시도하세요."},
	"ja": {"Local Eml", "サインインしました。このタブを閉じて Local Eml に戻ってください。", "サインインを完了できませんでした。Local Eml に戻ってもう一度お試しください。"},
	"zh": {"Local Eml", "已登录。可以关闭此标签页，返回 Local Eml。", "登录未完成。请返回 Local Eml 重试。"},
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

func writePage(w http.ResponseWriter, lang string, ok bool, detail string) {
	txt := pageText[lang]
	line, mark, color := txt[2], "✕", "#b91c1c"
	if ok {
		line, mark, color = txt[1], "✓", "#047857"
	}
	extra := ""
	if !ok && detail != "" {
		extra = `<p style="color:#6b7280;font-size:13px">` + html.EscapeString(detail) + `</p>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
	}
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="%s"><meta charset="utf-8"><title>%s</title>`+
		`<body style="font-family:system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1rem;text-align:center">`+
		`<div style="font-size:40px;color:%s">%s</div><p style="font-size:17px">%s</p>%s</body></html>`,
		lang, txt[0], color, mark, html.EscapeString(line), extra)
}
