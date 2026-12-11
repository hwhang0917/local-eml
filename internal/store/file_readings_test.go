package store

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/ikawaha/kagome-dict/ipa"

	"github.com/hwhang0917/local-eml/internal/japanese"
)

// Attachment and zip entry names are found by 초성, pinyin and Japanese
// reading like subjects are, including in mail stored before they were.
func TestSearchFileNamesBySound(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	att := func(name string) []AttachmentMeta {
		return []AttachmentMeta{{Index: 1, Filename: name, ContentType: "application/octet-stream"}}
	}
	for _, r := range []EmailRow{
		{Email: Email{SHA256: "ko", Subject: "자료 보내드립니다"}, Attachments: att("견적서.pdf")},
		{Email: Email{SHA256: "zh", Subject: "meeting"}, Attachments: att("北京会议日程.txt")},
		{Email: Email{SHA256: "ja", Subject: "schedule"}, Attachments: att("東京出張_日程表.txt")},
		{Email: Email{SHA256: "zip", Subject: "archive"}, Attachments: []AttachmentMeta{{
			Index: 1, Filename: "files.zip", ContentType: "application/zip",
			Zip: &ZipMeta{Readable: true, Entries: []ZipEntry{{Name: "docs/계약서.docx"}, {Name: "上海/报价单.xlsx"}}},
		}}},
		{Email: Email{SHA256: "en", Subject: "BJ notes"}, Attachments: att("notes.txt")},
	} {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	search := func(q string) []string {
		t.Helper()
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
	check := func(when string, cases map[string][]string) {
		t.Helper()
		for q, want := range cases {
			if got := search(q); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %q = %v, want %v", when, q, got, want)
			}
		}
	}
	builtIn := map[string][]string{
		"ㄱㅈㅅ":           {"ko"},
		"filename:ㄱㅈㅅ":  {"ko"},
		"subject:ㄱㅈㅅ":   {},      // the name isn't the subject
		"ㄱㅇㅅ":           {"zip"}, // 계약서 inside the zip
		"-ㄱㅈㅅ":          {"en", "ja", "zh", "zip"},
		"bj":            {"en"},              // without by:sound, only the text
		"bj by:sound":   {"en", "zh", "zip"}, // 报价单 is bjd
		"bjhy by:sound": {"zh"},
		"bjd by:sound":  {"zip"}, // 报价单 inside the zip
		"sh by:sound":   {"zip"},
	}
	check("at import", builtIn)
	_, total, _ := s.ListEmails(ctx, ListOptions{Query: "bj", Limit: 1})
	if extra, err := s.ExtraBySound(ctx, ListOptions{Query: "bj"}, total); err != nil || extra != 2 {
		t.Errorf("ExtraBySound(bj) = %d, %v", extra, err)
	}

	// Rows from before the columns existed have NULLs; the backfill fills them.
	for _, tb := range []string{"attachments", "zip_entries"} {
		if _, err := s.DB.ExecContext(ctx, `UPDATE `+tb+` SET chosung = NULL, reading = NULL`); err != nil {
			t.Fatal(err)
		}
	}
	if got := search("ㄱㅈㅅ"); len(got) != 0 {
		t.Fatalf("before backfill: %v", got)
	}
	n, err := s.BackfillFileReadings(ctx)
	if err != nil || n != 7 { // 5 attachments and 2 zip entries
		t.Fatalf("backfill = %d, %v", n, err)
	}
	if n2, _ := s.BackfillFileReadings(ctx); n2 != 0 {
		t.Fatalf("second backfill wrote %d", n2)
	}
	check("after backfill", builtIn)

	// Japanese readings come with the pack.
	if got := search("tokyo by:sound"); len(got) != 0 {
		t.Fatalf("tokyo before the pack: %v", got)
	}
	rd, err := japanese.FromDict(ipa.Dict())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BackfillJapanese(ctx, rd, nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.JapanesePending(ctx); n != 0 {
		t.Fatalf("pending after backfill = %d", n)
	}
	check("with the pack", map[string][]string{
		"tokyo by:sound":   {"ja"},
		"nittei by:sound":  {"ja", "zh"}, // 日程 is in both names
		"keiyaku by:sound": {},           // Hangul has no Japanese reading
	})
	if err := s.ClearJapanese(ctx); err != nil {
		t.Fatal(err)
	}
	if got := search("tokyo by:sound"); len(got) != 0 {
		t.Fatalf("tokyo after removing the pack: %v", got)
	}
}
