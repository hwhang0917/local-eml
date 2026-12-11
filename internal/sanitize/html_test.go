package sanitize

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestStripsScriptTag(t *testing.T) {
	out, err := Sanitize(`<p>hi <script>alert(1)</script></p>`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(out), "<script") {
		t.Errorf("script not stripped: %s", out)
	}
	if !strings.Contains(out, "hi") {
		t.Errorf("safe content removed: %s", out)
	}
}

func TestStripsEventHandlers(t *testing.T) {
	out, err := Sanitize(`<img src="cid:foo" onload="alert(1)">`, Options{CIDBaseURL: "/cid/"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(out), "onload") {
		t.Errorf("onload not stripped: %s", out)
	}
}

func TestStripsJavascriptURL(t *testing.T) {
	out, err := Sanitize(`<a href="javascript:alert(1)">click</a>`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(out), "javascript:") {
		t.Errorf("javascript: URL not stripped: %s", out)
	}
}

func TestRewritesCIDToBaseURL(t *testing.T) {
	out, err := Sanitize(`<img src="cid:image001.png">`,
		Options{CIDBaseURL: "/api/emails/abc/cid/"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/api/emails/abc/cid/image001.png") {
		t.Errorf("cid not rewritten: %s", out)
	}
}

func TestRewritesCIDCaseInsensitive(t *testing.T) {
	out, err := Sanitize(`<img src="CID:Image.PNG">`,
		Options{CIDBaseURL: "/api/emails/x/cid/"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/api/emails/x/cid/Image.PNG") {
		t.Errorf("uppercase CID not rewritten: %s", out)
	}
}

func TestBlocksRemoteImagesByDefault(t *testing.T) {
	out, err := Sanitize(`<img src="https://tracker.example.com/p.gif" alt="x">`, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Anchor with a leading space so we don't match the substring inside
	// `data-original-src="..."`.
	if strings.Contains(out, ` src="https://tracker.example.com/p.gif"`) {
		t.Errorf("remote URL stayed in src attribute: %s", out)
	}
	if !strings.Contains(out, ` src="data:image/svg+xml;base64,`) {
		t.Errorf("src should be replaced with placeholder data URL: %s", out)
	}
	if !strings.Contains(out, `data-remote-blocked="1"`) {
		t.Errorf("missing remote-blocked marker: %s", out)
	}
	if !strings.Contains(out, `data-original-src="https://tracker.example.com/p.gif"`) {
		t.Errorf("missing original-src (needed for 'Load remote images' toggle): %s", out)
	}
}

func TestAllowsRemoteImagesWhenOptedIn(t *testing.T) {
	out, err := Sanitize(`<img src="https://example.com/x.png">`,
		Options{ShowRemote: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "example.com/x.png") {
		t.Errorf("opt-in image dropped: %s", out)
	}
	if strings.Contains(out, "data-remote-blocked") {
		t.Errorf("opt-in image should not be marked blocked: %s", out)
	}
}

func TestPreservesSafeStructure(t *testing.T) {
	in := `<table><tr><td style="color:red">cell</td></tr></table>`
	out, err := Sanitize(in, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<table") || !strings.Contains(out, "<td") {
		t.Errorf("table structure dropped: %s", out)
	}
	if !strings.Contains(out, "color:red") {
		t.Errorf("inline style dropped: %s", out)
	}
}

func TestBlockedPlaceholderIsLocalizedAndSelfDescribing(t *testing.T) {
	src := `<img src="https://tracker.example.com/pixel.gif">`

	for _, tc := range []struct {
		lang string
		want string
	}{
		{"ko", "외부 이미지 차단됨"},
		{"en", "Remote images blocked"},
		{"ja", "外部画像を<wbr/>ブロック"},
		{"zh-CN", "已屏蔽远程图片"},
		{"de", "Remote images blocked"}, // unknown locale falls back to English
	} {
		out, err := Sanitize(src, Options{Lang: tc.lang})
		if err != nil {
			t.Fatalf("sanitize(%s): %v", tc.lang, err)
		}
		if !strings.Contains(out, "data:image/svg+xml;base64,") {
			t.Fatalf("lang %s: placeholder is not an inline SVG: %s", tc.lang, out)
		}
		start := strings.Index(out, "base64,") + len("base64,")
		rest := out[start:]
		end := strings.IndexAny(rest, `"' `)
		decoded, err := base64.StdEncoding.DecodeString(rest[:end])
		if err != nil {
			t.Fatalf("lang %s: placeholder is not valid base64: %v", tc.lang, err)
		}
		if !strings.Contains(string(decoded), tc.want) {
			t.Errorf("lang %s: placeholder does not say %q: %s", tc.lang, tc.want, decoded)
		}
	}
}

// An image address that resolves against the app would let an email call the
// API as the signed-in reader, so only cid:, data: and (by choice) remote
// images get through.
func TestBlocksImagesThatPointAtTheApp(t *testing.T) {
	for _, src := range []string{"/api/events", "api/exports/zip", "../api/events", "//127.0.0.1:7878/api/events", "javascript:alert(1)", "data:text/html,x"} {
		for _, remote := range []bool{false, true} {
			out, err := Sanitize(`<img src="`+src+`">`, Options{ShowRemote: remote})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, `<img src="data:image/svg+xml`) {
				t.Errorf("src %q (remote=%v) not blocked", src, remote)
			}
		}
	}
	out, _ := Sanitize(`<img src="data:image/png;base64,AAAA">`, Options{})
	if !strings.Contains(out, "data:image/png;base64,AAAA") {
		t.Errorf("inline data image dropped: %s", out)
	}
}

// The placeholder SVG has no size of its own, so a blocked image the message
// gave no size gets the placeholder's; a size the message set is kept.
func TestBlockedImageKeepsOrGetsASize(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want []string
	}{
		{`<img src="https://x.example/a.png">`, []string{`width="340"`, `height="84"`}},
		{`<img src="https://x.example/a.png" width="560" height="200">`, []string{`width="560"`, `height="200"`}},
		{`<img src="https://x.example/a.png" width="1" height="1">`, []string{`width="1"`, `height="1"`}},
		{`<img src="https://x.example/a.png" width="600">`, []string{`width="600"`, `height="84"`}},
	} {
		out, err := Sanitize(tc.src, Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: want %s in %s", tc.src, w, out)
			}
		}
		if strings.Count(out, "width=") != 1 || strings.Count(out, "height=") != 1 {
			t.Errorf("%s: size attributes duplicated: %s", tc.src, out)
		}
	}
	// An image that loads keeps whatever size it had, or none.
	out, _ := Sanitize(`<img src="cid:logo">`, Options{CIDBaseURL: "/c/"})
	if strings.Contains(out, "width=") {
		t.Errorf("loaded image got a size: %s", out)
	}
}
