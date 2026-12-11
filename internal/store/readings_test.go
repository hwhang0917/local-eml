package store

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

func TestSearchBySound(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	if ok, _ := s.HasReadings(ctx); ok {
		t.Fatal("empty library has readings")
	}
	s.readings.reset()
	for _, r := range []EmailRow{
		{Email: Email{SHA256: "bj", Subject: "关于北京出差的安排", FromAddr: "王芳 <wf@example.cn>"}},
		{Email: Email{SHA256: "cq", Subject: "重庆分公司会议纪要", FromAddr: "Li <li@example.cn>"}},
		{Email: Email{SHA256: "tw", Subject: "臺灣辦事處", FromAddr: "单先生 <shan@example.tw>"}},
		{Email: Email{SHA256: "en", Subject: "BJ office notes", FromAddr: "Alice <alice@example.com>"},
			BodyText: "notes from beijing"},
	} {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if ok, _ := s.HasReadings(ctx); !ok {
		t.Fatal("HasReadings = false after Chinese mail")
	}
	cases := []struct {
		q    string
		want []string
	}{
		{"bj", []string{"en"}}, // without by:sound, only the text
		{"bj by:sound", []string{"bj", "en"}},
		{"BY:Sound beijing", []string{"bj", "en"}},
		{"cq by:sound", []string{"cq"}},
		{"chongqing by:sound", []string{"cq"}},
		{"zq by:sound", []string{}},
		{"tw by:sound", []string{"tw"}},
		{"sxs by:sound", []string{"tw"}}, // 单 as a surname
		{"wf by:sound", []string{"bj"}},  // sender
		{"bj cc by:sound", []string{"bj"}},
		{"-bj by:sound", []string{"bj", "cq", "tw"}}, // a negated word stays literal text
		{"by:sound", []string{"bj", "cq", "en", "tw"}},
		{"-by:sound bj", []string{"en"}},
	}
	for _, c := range cases {
		got, total, err := s.ListEmails(ctx, ListOptions{Query: c.q, Limit: 50})
		if err != nil {
			t.Fatalf("%q: %v", c.q, err)
		}
		shas := []string{}
		for _, e := range got {
			shas = append(shas, e.SHA256)
		}
		sort.Strings(shas)
		if !reflect.DeepEqual(shas, c.want) || total != len(c.want) {
			t.Errorf("%q = %v (total %d), want %v", c.q, shas, total, c.want)
		}
	}

	extra := func(q string) int {
		opts := ListOptions{Query: q, Limit: 50}
		_, total, err := s.ListEmails(ctx, opts)
		if err != nil {
			t.Fatal(err)
		}
		n, err := s.ExtraBySound(ctx, opts, total)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for q, want := range map[string]int{
		"bj": 1, "beijing": 1, "cq": 1, "bj by:sound": 0, "北京": 0, "b": 0, "report": 0, "zz": 0,
	} {
		if got := extra(q); got != want {
			t.Errorf("ExtraBySound(%q) = %d, want %d", q, got, want)
		}
	}
	// AI agents' masked search never matches readings.
	got, _, err := s.ListEmails(ctx, ListOptions{Query: "cq by:sound", Limit: 50, MaskSecrets: true})
	if err != nil || len(got) != 0 {
		t.Errorf("masked by:sound = %d rows, %v", len(got), err)
	}
}

func TestBackfillReadings(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	for i, subj := range []string{"中国银行对账单", "Q3 report", "重慶分公司"} {
		if _, err := s.InsertEmail(ctx, EmailRow{Email: Email{SHA256: string(rune('a' + i)), Subject: subj}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE emails SET reading_text = NULL`); err != nil {
		t.Fatal(err)
	}
	s.readings.reset()
	if ok, _ := s.HasReadings(ctx); ok {
		t.Fatal("readings before backfill")
	}
	s.readings.reset()
	n, err := s.BackfillReadings(ctx)
	if err != nil || n != 3 {
		t.Fatalf("backfill = %d, %v", n, err)
	}
	if n, _ := s.BackfillReadings(ctx); n != 0 {
		t.Errorf("second backfill wrote %d", n)
	}
	_, total, err := s.ListEmails(ctx, ListOptions{Query: "yh by:sound", Limit: 10})
	if err != nil || total != 1 {
		t.Errorf("yh by:sound = %d, %v", total, err)
	}
	_, total, _ = s.ListEmails(ctx, ListOptions{Query: "cq by:sound", Limit: 10})
	if total != 1 {
		t.Errorf("cq by:sound = %d", total)
	}
}
