package store

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// seedAttachmentSearch stores:
//
//	a (2024-01-10, Test Kim, "Budget"):  budget.pdf 6 MB, table.xls 2 KB, table.xlsx 3 KB
//	b (2025-06-01, Bob, "Archive"):      drafts.zip 9 MB {final.pdf 1 KB, Résumé-draft.docx 4 KB},
//	                                     pdf-notes.txt 100 B
//	c (2025-07-01, flagged spam):        evil.pdf
func seedAttachmentSearch(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.Local) }
	for _, r := range []EmailRow{
		{
			Email: Email{SHA256: strings.Repeat("a", 64), Subject: "Budget", FromAddr: "Test Kim <test@example.com>",
				SentAt: at(2024, 1, 10), AttachmentCount: 3, HasAttachments: true},
			Attachments: []AttachmentMeta{
				{Index: 0, Filename: "budget.PDF", ContentType: "application/pdf", Size: 6 << 20},
				{Index: 1, Filename: "table.xls", ContentType: "application/vnd.ms-excel", Size: 2 << 10},
				{Index: 2, Filename: "table.xlsx", ContentType: "application/octet-stream", Size: 3 << 10},
			},
		},
		{
			Email: Email{SHA256: strings.Repeat("b", 64), Subject: "Archive", FromAddr: "bob@example.com",
				SentAt: at(2025, 6, 1), AttachmentCount: 2, HasAttachments: true},
			Attachments: []AttachmentMeta{
				{Index: 0, Filename: "drafts.zip", ContentType: "application/zip", Size: 9 << 20,
					Zip: &ZipMeta{Readable: true, Entries: []ZipEntry{
						{Name: "final.pdf", Size: 1 << 10}, {Name: "Résumé-draft.docx", Size: 4 << 10},
					}}},
				{Index: 1, Filename: "pdf-notes.txt", ContentType: "text/plain", Size: 100},
			},
		},
		{
			Email: Email{SHA256: strings.Repeat("c", 64), Subject: "Prize", FromAddr: "mallory@example.com",
				SentAt: at(2025, 7, 1), AttachmentCount: 1, HasAttachments: true},
			Attachments: []AttachmentMeta{{Index: 0, Filename: "evil.pdf", ContentType: "application/pdf", Size: 9 << 20}},
		},
	} {
		if _, err := st.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetEmailFlag(ctx, strings.Repeat("c", 64), FlagSpam); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMyAddresses(ctx, []string{"bob@example.com"}); err != nil {
		t.Fatal(err)
	}
}

func TestAttachmentSearch(t *testing.T) {
	st := openTestStore(t)
	seedAttachmentSearch(t, st)
	const all = "budget.PDF drafts.zip pdf-notes.txt table.xls table.xlsx"
	for _, c := range []struct{ q, want string }{
		{"", all},
		// Extensions are exact, a comma means "or", dots and case don't matter.
		{"ext:xls", "table.xls"},
		{"ext:xls,xlsx", "table.xls table.xlsx"},
		{"extension:.XLS", "table.xls"},
		{`ext:"txt, xls"`, "pdf-notes.txt table.xls"},
		{"ext:pdf", "budget.PDF drafts.zip"}, // final.pdf is inside the zip
		{"ext:pdf -ext:zip", "budget.PDF"},
		{"-ext:pdf", "drafts.zip pdf-notes.txt table.xls table.xlsx"},
		{"ext:%", ""},
		// Unfinished or unreadable filters are ignored.
		{"ext:", all},
		{"ext:,", all},
		{"larger:abc", all},
		{"type:im", all},
		{"after:20", all},
		// Sizes are the file's own.
		{"larger:5M", "budget.PDF drafts.zip"},
		{"smaller:1K", "pdf-notes.txt"},
		{"-larger:1K", "pdf-notes.txt"},
		// Inside a zip, one file has to meet every file condition.
		{"ext:pdf larger:5M", "budget.PDF"},
		{"ext:pdf smaller:2K", "drafts.zip"},
		{"ext:docx final", ""},
		// Words look at names only, accents folded.
		{"budget", "budget.PDF"},
		{"resume", "drafts.zip"},
		{"filename:table", "table.xls table.xlsx"},
		{"pdf -notes", "budget.PDF drafts.zip"},
		{"-draft", "budget.PDF pdf-notes.txt table.xls table.xlsx"},
		// Types, and how they combine.
		{"type:pdf", "budget.PDF"},
		{"type:pdf,archive", "budget.PDF drafts.zip"},
		{"-type:spreadsheet", "budget.PDF drafts.zip pdf-notes.txt"},
		{"type:pdf type:archive", ""},
		// Everything else is about the message.
		{"from:test", "budget.PDF table.xls table.xlsx"},
		{"from:test ext:pdf,xls larger:5M", "budget.PDF"},
		{"-from:test", "drafts.zip pdf-notes.txt"},
		{"from:me", "drafts.zip pdf-notes.txt"},
		{"subject:budget ext:xls", "table.xls"},
		{"after:2025", "drafts.zip pdf-notes.txt"},
		{"until:2024-01-10", "budget.PDF table.xls table.xlsx"},
		{"is:starred", ""},
	} {
		l, err := st.ListAttachments(context.Background(), AttachmentListOptions{Query: c.q})
		if err != nil {
			t.Fatalf("%q: %v", c.q, err)
		}
		got := names(l)
		slices.Sort(got)
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%q = %q, want %q", c.q, g, c.want)
		}
		if l.Total != len(l.Items) {
			t.Errorf("%q: total %d, items %d", c.q, l.Total, len(l.Items))
		}
	}
}

func TestAttachmentSearchZipMatches(t *testing.T) {
	st := openTestStore(t)
	seedAttachmentSearch(t, st)
	list := func(o AttachmentListOptions) *AttachmentList {
		t.Helper()
		l, err := st.ListAttachments(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := list(AttachmentListOptions{Query: "ext:pdf from:bob"})
	if len(l.Items) != 1 || l.Items[0].EntryMatchCount != 1 || l.Items[0].EntryMatches[0].Name != "final.pdf" {
		t.Errorf("zip matches = %+v", l.Items)
	}
	// Nothing to look for inside, so no files are singled out.
	if l := list(AttachmentListOptions{Query: "larger:7M"}); len(l.Items) != 1 || l.Items[0].EntryMatches != nil {
		t.Errorf("size only = %+v", l.Items)
	}
	// The separate filters narrow the query, and the type counts ignore both
	// ways of choosing a type.
	l = list(AttachmentListOptions{Query: "from:test type:pdf,spreadsheet", Kind: KindSpreadsheet, Name: "table"})
	if l.Total != 2 {
		t.Errorf("combined total = %d, want 2", l.Total)
	}
	l = list(AttachmentListOptions{Query: "from:test type:pdf"})
	if l.Total != 1 || l.Kinds[KindSpreadsheet] != 2 {
		t.Errorf("total %d, kinds %v", l.Total, l.Kinds)
	}
}

func TestLibraryExtSearch(t *testing.T) {
	st := openTestStore(t)
	seedAttachmentSearch(t, st)
	for _, c := range []struct{ q, want string }{
		{"ext:pdf", "Archive Budget"},
		{"ext:xls,txt", "Archive Budget"},
		{"extension:docx", "Archive"},
		{"ext:xls", "Budget"},
		{"-ext:xls", "Archive"},
		{"ext:xl", ""},
		{"ext:", "Archive Budget"},
		// type: belongs to the attachment browser; here it's a word.
		{"type:pdf", ""},
	} {
		emails, _, err := st.ListEmails(context.Background(), ListOptions{Query: c.q})
		if err != nil {
			t.Fatalf("%q: %v", c.q, err)
		}
		var got []string
		for _, e := range emails {
			got = append(got, e.Subject)
		}
		slices.Sort(got)
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%q = %q, want %q", c.q, g, c.want)
		}
	}
}
