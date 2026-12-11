package store

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/ikawaha/kagome-dict/ipa"

	"github.com/hwhang0917/local-eml/internal/japanese"
)

func TestSearchByJapaneseReading(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	for _, r := range []EmailRow{
		{Email: Email{SHA256: "tk", Subject: "東京出張のご案内", FromAddr: "田中 <tanaka@example.jp>"}},
		{Email: Email{SHA256: "os", Subject: "大阪支社 定例会議", FromAddr: "Sato <sato@example.jp>"}},
		{Email: Email{SHA256: "bj", Subject: "关于北京出差的安排", FromAddr: "王芳 <wf@example.cn>"}},
		{Email: Email{SHA256: "en", Subject: "Tokyo trip", FromAddr: "Alice <alice@example.com>"}},
	} {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	search := func(q string) []string {
		got, total, err := s.ListEmails(ctx, ListOptions{Query: q, Limit: 50})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		shas := []string{}
		for _, e := range got {
			shas = append(shas, e.SHA256)
		}
		sort.Strings(shas)
		if total != len(shas) {
			t.Fatalf("%q: total %d for %v", q, total, shas)
		}
		return shas
	}

	// Before the pack, a Japanese reading finds only the literal text.
	if got := search("tokyo by:sound"); !reflect.DeepEqual(got, []string{"en"}) {
		t.Fatalf("before backfill: %v", got)
	}
	if n, _ := s.JapanesePending(ctx); n != 4 {
		t.Fatalf("pending = %d", n)
	}

	rd, err := japanese.FromDict(ipa.Dict())
	if err != nil {
		t.Fatal(err)
	}
	var seen int
	n, err := s.BackfillJapanese(ctx, rd, func(done int) { seen = done })
	if err != nil || n != 4 || seen != 4 {
		t.Fatalf("backfill = %d (%d), %v", n, seen, err)
	}
	if n, _ := s.JapanesePending(ctx); n != 0 {
		t.Fatalf("pending after = %d", n)
	}
	// 关于北京出差的安排 has kanji too, so it gets a (Japanese) reading.
	if n, _ := s.JapaneseRead(ctx); n != 3 {
		t.Fatalf("read = %d", n)
	}

	for _, c := range []struct {
		q    string
		want []string
	}{
		{"tokyo", []string{"en"}}, // without by:sound, only the text
		{"tokyo by:sound", []string{"en", "tk"}},
		{"toukyou by:sound", []string{"tk"}},
		{"とうきょう by:sound", []string{"tk"}},
		{"oosaka by:sound", []string{"os"}},
		{"kaigi by:sound", []string{"os"}},
		{"tanaka by:sound", []string{"tk"}}, // sender
		{"shucchou by:sound", []string{"tk"}},
		{"beijing by:sound", []string{"bj"}}, // pinyin still works alongside
	} {
		if got := search(c.q); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q = %v, want %v", c.q, got, c.want)
		}
	}

	// The library offers what by:sound would add, for kana words too.
	for q, want := range map[string]int{"oosaka": 1, "とうきょう": 1, "tokyo": 1} {
		_, total, _ := s.ListEmails(ctx, ListOptions{Query: q, Limit: 1})
		extra, err := s.ExtraBySound(ctx, ListOptions{Query: q}, total)
		if err != nil || extra != want {
			t.Errorf("ExtraBySound(%q) = %d, %v; want %d", q, extra, err, want)
		}
	}

	// Removing the pack forgets the readings.
	if err := s.ClearJapanese(ctx); err != nil {
		t.Fatal(err)
	}
	if got := search("oosaka by:sound"); len(got) != 0 {
		t.Fatalf("after clear: %v", got)
	}
	if n, _ := s.JapanesePending(ctx); n != 4 {
		t.Fatalf("pending after clear = %d", n)
	}
}
