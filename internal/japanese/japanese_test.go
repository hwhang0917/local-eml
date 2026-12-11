package japanese

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/ikawaha/kagome-dict/ipa"

	"github.com/hwhang0917/local-eml/internal/netguard"
)

// The IPA module embeds the same dictionary the pack downloads, so tests read
// kanji without the network. Only the test binary links it.
var testReader = sync.OnceValue(func() *Reader {
	r, err := FromDict(ipa.Dict())
	if err != nil {
		panic(err)
	}
	return r
})

func TestFold(t *testing.T) {
	rd := testReader()
	for _, c := range []struct{ in, want string }{
		{"東京", "tokyo"},
		{"大阪の会議", "osakanokaigi"},
		{"Re: 東京出張 (田中)", "tokyoshucho tanaka"},
		{"カタログ", "katarogu"},
		{"ﾈｯﾄｼｮｯﾌﾟ ﾐﾄﾞﾘ", "netoshopu midori"}, // half-width
		{"no japanese here", ""},
	} {
		if got := rd.Fold(c.in); got != c.want {
			t.Errorf("Fold(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// Without the dictionary kana still read; kanji stay as they are.
	var none *Reader
	if got := none.Fold("カタログ 東京"); got != "katarogu 東京" {
		t.Errorf("nil Fold = %q", got)
	}
}

func TestQuery(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"tokyo", "tokyo", true},
		{"toukyou", "tokyo", true},
		{"TOKYO", "tokyo", true},
		{"とうきょう", "tokyo", true},
		{"トーキョー", "tokyo", true},
		{"ﾄｳｷｮｳ", "tokyo", true},
		{"shucchou", "shucho", true},
		{"syuttyou", "shucho", true},
		{"tanaka", "tanaka", true},
		{"beijing", "", false}, // trailing g spells no kana
		{"a", "", false},
		{"東京", "", false}, // kanji go through ordinary search
		{"tok yo", "", false},
	} {
		got, ok := Query(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("Query(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	// Whatever the query folds to must be found in the folded text.
	rd := testReader()
	for _, c := range []struct{ q, text string }{
		{"tokyo", "東京支社"},
		{"oosaka", "大阪"},
		{"kaigi", "定例会議のお知らせ"},
		{"しゅっちょう", "出張報告"},
	} {
		q, _ := Query(c.q)
		if !strings.Contains(rd.Fold(c.text), q) {
			t.Errorf("%q (%q) not in Fold(%q) = %q", c.q, q, c.text, rd.Fold(c.text))
		}
	}
}

func TestDownload(t *testing.T) {
	body := []byte("pretend dictionary")
	sum := sha256.Sum256(body)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	dir := t.TempDir()
	ctx := context.Background()

	// A wrong hash leaves nothing installed.
	if err := download(ctx, srv.URL, strings.Repeat("0", 64), int64(len(body)), dir, nil); err == nil {
		t.Fatal("bad hash accepted")
	}
	// So does a wrong size.
	if err := download(ctx, srv.URL, hex.EncodeToString(sum[:]), int64(len(body))-1, dir, nil); err == nil {
		t.Fatal("bad size accepted")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}

	var last int64
	if err := download(ctx, srv.URL, hex.EncodeToString(sum[:]), int64(len(body)), dir, func(n int64) { last = n }); err != nil {
		t.Fatal(err)
	}
	if last != int64(len(body)) {
		t.Errorf("progress ended at %d", last)
	}
	if got, err := os.ReadFile(Path(dir)); err != nil || string(got) != string(body) {
		t.Fatalf("pack = %q, %v", got, err)
	}
	if err := Remove(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(dir)); !os.IsNotExist(err) {
		t.Fatal("pack still there")
	}

	// Offline mode refuses before any request.
	netguard.SetOffline(true)
	defer netguard.SetOffline(false)
	if err := Download(ctx, dir, nil); err == nil {
		t.Fatal("download allowed offline")
	}
}
