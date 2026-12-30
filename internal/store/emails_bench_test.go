package store

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Catalog size for BenchmarkListEmails. Defaults to 10k so a casual
// `go test -bench` stays fast; export LOCAL_EML_BENCH_N=100000 to reproduce
// the large-catalog numbers quoted in the README.
const benchSizeEnv = "LOCAL_EML_BENCH_N"

var benchVocab = []string{
	"invoice", "meeting", "quarterly", "planning", "deploy", "release", "budget",
	"schedule", "review", "newsletter", "security", "alert", "shipment", "order",
	"confirmation", "receipt", "project", "update", "weekly", "report", "server",
	"database", "migration", "holiday", "party", "contract", "renewal", "password",
	"reset", "welcome", "onboarding", "feedback", "survey", "결제", "청구서", "회의",
	"일정", "배송", "주문", "확인", "보고서", "서버", "점검", "안내", "이벤트", "할인",
}

var benchExts = []string{"pdf", "xlsx", "docx", "png", "jpg", "zip"}

func benchWords(r *rand.Rand, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		if i > 0 {
			out += " "
		}
		out += benchVocab[r.Intn(len(benchVocab))]
	}
	return out
}

func benchCatalog(b *testing.B, n int) *Store {
	b.Helper()
	ctx := context.Background()
	st, err := Open(ctx, b.TempDir()+"/bench.db")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { st.Close() })
	// Fixture-only: durability is irrelevant for a throwaway DB and fsyncs
	// dominate 100k inserts.
	st.DB.Exec("PRAGMA synchronous=OFF")

	r := rand.New(rand.NewSource(42))
	for i := 0; i < n; i++ {
		row := EmailRow{
			Email: Email{
				SHA256:    fmt.Sprintf("%064x", i),
				Filename:  fmt.Sprintf("msg%06d.eml", i),
				Subject:   benchWords(r, 5),
				FromAddr:  fmt.Sprintf("sender%d@example%d.com", r.Intn(500), r.Intn(50)),
				ToAddrs:   []string{"me@example.com"},
				SentAt:    time.Unix(1500000000+int64(r.Intn(300000000)), 0),
				SizeBytes: int64(2000 + r.Intn(50000)),
			},
			BodyText: benchWords(r, 300),
		}
		// ~30% of mail belongs to a conversation of ~3 messages.
		if r.Intn(10) < 3 {
			row.ThreadID = fmt.Sprintf("thr-%d@example.com", i/3)
		}
		// ~30% of mail carries one or two attachments, so filename search
		// scans a realistically sized attachments table.
		if r.Intn(10) < 3 {
			row.HasAttachments, row.AttachmentCount = true, 1+r.Intn(2)
		}
		id, err := st.InsertEmail(ctx, row)
		if err != nil {
			b.Fatal(err)
		}
		for k := 0; k < row.AttachmentCount; k++ {
			name := fmt.Sprintf("%s_%d.%s", benchVocab[r.Intn(len(benchVocab))], i, benchExts[r.Intn(len(benchExts))])
			if _, err := st.DB.Exec(`INSERT INTO attachments (email_id, idx, filename, size_bytes, kind) VALUES (?,?,?,?,?)`,
				id, k, name, 1000+r.Intn(5_000_000), AttachmentKind("", name)); err != nil {
				b.Fatal(err)
			}
		}
	}
	// A rare term with ~50 hits, so there is a selective query to measure —
	// every word in benchVocab matches nearly the whole catalog.
	for i := 0; i < 50; i++ {
		if _, err := st.InsertEmail(ctx, EmailRow{
			Email: Email{
				SHA256:   fmt.Sprintf("%056xzebra%03d", i, i),
				Filename: fmt.Sprintf("zebra%03d.eml", i),
				Subject:  "zebra sighting " + benchWords(r, 3),
				FromAddr: "zoo@example.com",
				ToAddrs:  []string{"me@example.com"},
				SentAt:   time.Unix(1600000000+int64(i), 0),
			},
			BodyText: "zebra " + benchWords(r, 200),
		}); err != nil {
			b.Fatal(err)
		}
	}
	// Chinese and Japanese mail, written without spaces like the real thing,
	// so CJK search has to find words in the middle of a sentence and
	// by:sound has readings to match. 1% of the catalog each.
	cjk := []struct{ tag, subject, body string }{
		{"zh", "关于北京季度预算的会议安排", "各位同事，请确认北京项目的季度预算和合同进度。"},
		{"ja", "東京出張の見積書についてのご連絡", "お疲れ様です。東京の案件の見積書と日程をご確認ください。"},
	}
	for _, c := range cjk {
		for i := 0; i < max(n/100, 10); i++ {
			if _, err := st.InsertEmail(ctx, EmailRow{
				Email: Email{
					SHA256:   fmt.Sprintf("%056x%s%06d", i, c.tag, i),
					Filename: fmt.Sprintf("%s%06d.eml", c.tag, i),
					Subject:  c.subject,
					FromAddr: c.tag + "@example.com",
					ToAddrs:  []string{"me@example.com"},
					SentAt:   time.Unix(1500000000+int64(r.Intn(300000000)), 0),
				},
				BodyText: c.body + " " + benchWords(r, 100),
			}); err != nil {
				b.Fatal(err)
			}
		}
	}
	return st
}

func BenchmarkListEmails(b *testing.B) {
	n := 10_000
	if v := os.Getenv(benchSizeEnv); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed <= 0 {
			b.Fatalf("bad %s: %q", benchSizeEnv, v)
		}
		n = parsed
	}
	st := benchCatalog(b, n)
	ctx := context.Background()

	cases := []struct {
		name string
		opts ListOptions
	}{
		{"flat", ListOptions{}},
		{"fts_selective", ListOptions{Query: "zebra"}},
		{"fts_common_word", ListOptions{Query: "invoice"}},
		{"fts_korean", ListOptions{Query: "청구서"}},
		{"fts_folded", ListOptions{Query: "strasse"}},
		{"fts_folded_cyrillic", ListOptions{Query: "елка"}},
		{"chosung_like", ListOptions{Query: "ㅊㄱㅅ"}},
		{"cjk_chinese_mid", ListOptions{Query: "预算"}},
		{"cjk_japanese_mid", ListOptions{Query: "見積"}},
		{"pinyin_bysound", ListOptions{Query: "beijing by:sound"}},
		{"pinyin_initials_bysound", ListOptions{Query: "bj by:sound"}},
		{"filename", ListOptions{Query: "filename:pdf"}},
		{"operators", ListOptions{Query: "from:sender42 has:attachment after:2018"}},
		{"words_and_operators", ListOptions{Query: "invoice subject:budget before:2020-06"}},
		{"grouped", ListOptions{GroupThreads: true}},
		{"grouped_fts_common", ListOptions{Query: "invoice", GroupThreads: true}},
	}
	// The search cache would turn every repeat of a word search into a
	// memory read, so the cases measure the first search; the _cached ones
	// measure paging through or coming back to it.
	searchCacheOn = false
	defer func() { searchCacheOn = true }()
	cases = append(cases,
		struct {
			name string
			opts ListOptions
		}{"fts_common_word_cached", ListOptions{Query: "invoice"}},
		struct {
			name string
			opts ListOptions
		}{"grouped_fts_common_cached", ListOptions{Query: "invoice", GroupThreads: true}},
	)
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			searchCacheOn = strings.HasSuffix(c.name, "_cached")
			c.opts.Limit = 50
			for i := 0; i < b.N; i++ {
				if _, _, err := st.ListEmails(ctx, c.opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkListAttachments times one page of the attachment browser, which
// also counts every match per kind for the type picker.
func BenchmarkListAttachments(b *testing.B) {
	n := 10_000
	if v := os.Getenv(benchSizeEnv); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed <= 0 {
			b.Fatalf("bad %s: %q", benchSizeEnv, v)
		}
		n = parsed
	}
	st := benchCatalog(b, n)
	ctx := context.Background()
	cases := []struct {
		name string
		opts AttachmentListOptions
	}{
		{"first_page", AttachmentListOptions{}},
		{"sort_size", AttachmentListOptions{Sort: "size", Order: "desc"}},
		{"kind_pdf", AttachmentListOptions{Kind: KindPDF}},
		{"name", AttachmentListOptions{Name: "invoice"}},
		{"deep_page", AttachmentListOptions{Offset: n / 4}},
		{"query_ext", AttachmentListOptions{Query: "ext:pdf"}},
		{"query_from", AttachmentListOptions{Query: "from:alice ext:pdf,xls larger:1K"}},
		{"query_after", AttachmentListOptions{Query: "after:2000"}},
		{"query_subject", AttachmentListOptions{Query: "subject:invoice"}},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, err := st.ListAttachments(ctx, c.opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
