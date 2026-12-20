package store

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

func TestFold(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Straße", "strasse"},
		{"GROSSE", "grosse"},
		{"Größe", "grosse"},
		{"Łódź", "lodz"},
		{"Ærø", "aero"},
		{"Œuvre", "oeuvre"},
		{"Ağrı", "agri"},
		{"İstanbul", "istanbul"},
		{"Καλημέρα", "καλημερα"},
		{"ΑΘΗΝΑΣ", "αθηνασ"},
		{"Αθήνας", "αθηνασ"}, // final sigma
		{"ёлка", "елка"},
		{"мой", "мой"}, // й is its own letter
		{"Їжак", "їжак"},
		{"café", "cafe"},
		{"한국", "한국"}, // Hangul must not decompose
		{"が", "が"},   // nor kana lose their dakuten
		{"Q3 2024", "q3 2024"},
	}
	for _, c := range cases {
		if got := fold(c.in); got != c.want {
			t.Errorf("fold(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFoldIndexText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"Plain English, café, Müller", ""}, // unicode61 already folds these
		{"Die Straße und die Straße", "strasse "},
		{"Привет, ёлка и мой", "елка "},
		{"Καλημέρα ΑΘΗΝΑ", "καλημερα "},
		{"Łódź, Ærø", "lodz aero "},
		{"한국어 東京", ""},
	}
	for _, c := range cases {
		if got := foldIndexText(c.in); got != c.want {
			t.Errorf("foldIndexText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSearchFold(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	rows := []EmailRow{
		{Email: Email{SHA256: "de", Subject: "Neue Adresse: Hauptstraße 5", FromAddr: "Jürgen Groß <jg@example.de>"},
			BodyText: "Die Größe passt. Grüße aus Köln"},
		{Email: Email{SHA256: "de2", Subject: "Strasse gesperrt", FromAddr: "Amt <amt@example.ch>"},
			BodyText: "Grosse Baustelle"},
		{Email: Email{SHA256: "ru", Subject: "Новогодняя ёлка", FromAddr: "Алёна <alena@example.ru>"},
			BodyText: "Мой ёжик ждёт в Москве"},
		{Email: Email{SHA256: "el", Subject: "Καλημέρα από την Αθήνα", FromAddr: "Νίκος <nikos@example.gr>"},
			BodyText: "Η συνάντηση είναι στις δέκα"},
		{Email: Email{SHA256: "pl", Subject: "Spotkanie w Łodzi", FromAddr: "Paweł <pawel@example.pl>",
			ToAddrs: []string{"Søren Ærø <soren@example.dk>"}},
			BodyText: "Œuvre complète, à bientôt"},
		{Email: Email{SHA256: "es", Subject: "Reunión mañana", FromAddr: "José <jose@example.es>"},
			BodyText: "Nos vemos en el café"},
		{Email: Email{SHA256: "en", Subject: "receipt", FromAddr: "Shop <shop@example.com>"},
			BodyText: "your receipt for the order"},
	}
	for _, r := range rows {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		q    string
		want []string
	}{
		{"strasse", []string{"de2"}}, // a prefix: Hauptstraße doesn't start with it
		{"hauptstrasse", []string{"de"}},
		{"Straße", []string{"de2"}},       // folded: finds Strasse; Hauptstraße isn't a prefix match
		{"grosse", []string{"de", "de2"}}, // Größe and Grosse
		{"größe", []string{"de", "de2"}},
		{"gross", []string{"de", "de2"}}, // prefix of Groß and Grosse
		{"grusse", []string{"de"}},       // Grüße
		{"елка", []string{"ru"}},
		{"ЁЛКА", []string{"ru"}},
		{"ежик", []string{"ru"}},
		{"алена", []string{"ru"}},
		{"мои", []string{}}, // й stays й
		{"мой", []string{"ru"}},
		{"καλημερα", []string{"el"}},
		{"ΚΑΛΗΜΕΡΑ", []string{"el"}},
		{"Καλημέρα", []string{"el"}},
		{"αθηνα", []string{"el"}},
		{"συναντηση", []string{"el"}},
		{"lodzi", []string{"pl"}},
		{"pawel", []string{"pl"}},
		{"soren", []string{"pl"}},
		{"aero", []string{"pl"}},
		{"oeuvre", []string{"pl"}},
		{"reunion", []string{"es"}},
		{"cafe", []string{"es"}},
		{"subject:elka", []string{}},
		{"subject:елка", []string{"ru"}},
		{"subject:ежик", []string{}}, // body only
		{"from:jurgen", []string{"de"}},
		{"from:gross", []string{"de"}},
		{"from:алена", []string{"ru"}},
		{"to:soren", []string{"pl"}},
		{"to:aero", []string{"pl"}},
		{"-strasse", []string{"de", "el", "en", "es", "pl", "ru"}},
		{`"Neue Adresse"`, []string{"de"}},
		{`"die grosse passt"`, []string{"de"}},
		{`"die grosse"`, []string{"de"}},
		{`"receipt order"`, []string{}}, // phrase without folding stays a phrase
		{`"your receipt"`, []string{"en"}},
		{"moskve", []string{}}, // not a transliteration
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
}

func TestSearchFoldFileNames(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	rows := []EmailRow{
		{Email: Email{SHA256: "a", Subject: "files", HasAttachments: true, AttachmentCount: 2},
			Attachments: []AttachmentMeta{
				{Index: 0, Filename: "Café menu.pdf", ContentType: "application/pdf"},
				{Index: 1, Filename: "MÜLLER Größe.xlsx", ContentType: "application/octet-stream"},
			}},
		{Email: Email{SHA256: "z", Subject: "zip", HasAttachments: true, AttachmentCount: 1},
			Attachments: []AttachmentMeta{
				{Index: 0, Filename: "archive.zip", ContentType: "application/zip",
					Zip: &ZipMeta{Readable: true, Entries: []ZipEntry{{Name: "Отчёт.docx"}}}},
			}},
	}
	for _, r := range rows {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		q    string
		want []string
	}{
		{"filename:cafe", []string{"a"}},
		{"filename:CAFÉ", []string{"a"}},
		{"filename:müller", []string{"a"}},
		{"filename:grosse", []string{"a"}},
		{"filename:отчет", []string{"z"}},
		{"cafe", []string{"a"}}, // a plain word looks in names too
		{"отчет", []string{"z"}},
		{"filename:menu", []string{"a"}},
	}
	for _, c := range cases {
		got, _, err := s.ListEmails(ctx, ListOptions{Query: c.q, Limit: 50})
		if err != nil {
			t.Fatalf("%q: %v", c.q, err)
		}
		shas := []string{}
		for _, e := range got {
			shas = append(shas, e.SHA256)
		}
		sort.Strings(shas)
		if !reflect.DeepEqual(shas, c.want) {
			t.Errorf("%q = %v, want %v", c.q, shas, c.want)
		}
	}

	// Rows from before name_fold existed get it from the backfill.
	if _, err := s.DB.ExecContext(ctx, `UPDATE attachments SET name_fold = NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE zip_entries SET name_fold = NULL`); err != nil {
		t.Fatal(err)
	}
	n, err := s.BackfillFileFolds(ctx)
	if err != nil || n != 4 {
		t.Fatalf("backfill = %d, %v", n, err)
	}
	var f string
	if err := s.DB.QueryRowContext(ctx, `SELECT name_fold FROM zip_entries`).Scan(&f); err != nil || f != "отчет.docx" {
		t.Errorf("zip entry name_fold = %q, %v", f, err)
	}
}

// Rows imported before emails_fts_fold existed are indexed by the repair,
// and indexing twice is a no-op.
func TestSetFoldIndex(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.InsertEmail(ctx, EmailRow{Email: Email{SHA256: "old", Subject: "Termin"}, BodyText: ""})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO emails_fts_fold(emails_fts_fold) VALUES('delete-all')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE emails SET fold_indexed = NULL`); err != nil {
		t.Fatal(err)
	}
	search := func(q string) int {
		_, total, err := s.ListEmails(ctx, ListOptions{Query: q, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	if n := search("strasse"); n != 0 {
		t.Fatalf("before repair: %d", n)
	}
	rows, err := s.ListEmailsMissingFold(ctx)
	if err != nil || len(rows) != 1 || rows[0].ID != id {
		t.Fatalf("missing = %v, %v", rows, err)
	}
	for range 2 {
		if err := s.SetFoldIndex(ctx, id, "Treffpunkt Bahnhofstraße"); err != nil {
			t.Fatal(err)
		}
	}
	if n := search("bahnhofstrasse"); n != 1 {
		t.Errorf("after repair: %d", n)
	}
	var docs int
	if err := s.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM emails_fts_fold WHERE emails_fts_fold MATCH '"bahnhofstrasse"'`).Scan(&docs); err != nil || docs != 1 {
		t.Errorf("indexed %d times, %v", docs, err)
	}
	if rows, _ := s.ListEmailsMissingFold(ctx); len(rows) != 0 {
		t.Errorf("still missing: %v", rows)
	}
}

// With secret masking on, a message with secrets is matched on its masked
// text only, so a folded word can't reach a masked secret.
func TestSearchFoldMasked(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	for _, r := range []EmailRow{
		{Email: Email{SHA256: "secret", Subject: "Zugang"}, BodyText: "password: Straße123geheim"},
		{Email: Email{SHA256: "plain", Subject: "Adresse"}, BodyText: "Hauptstraße 1"},
	} {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	for q, want := range map[string][]string{
		"strasse123":     {},
		"hauptstrasse":   {"plain"},
		"subject:zugang": {"secret"},
	} {
		got, _, err := s.ListEmails(ctx, ListOptions{Query: q, Limit: 50, MaskSecrets: true})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		shas := []string{}
		for _, e := range got {
			shas = append(shas, e.SHA256)
		}
		sort.Strings(shas)
		if !reflect.DeepEqual(shas, want) {
			t.Errorf("masked %q = %v, want %v", q, shas, want)
		}
	}
}
