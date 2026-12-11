package store

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

func TestCJKIndexText(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"Q3 report", ""},
		{"한국 소식", ""}, // Hangul has spaces; the main index handles it
		{"中国银行", "中国 国银 银行 行 "},
		{"株", "株 "},
		{"Re: 北京出差 / 東京", "北京 京出 出差 差 東京 京 "},
		{"ミーティングのお知らせ", "ミー ーテ ティ ィン ング グの のお お知 知ら らせ せ "},
	}
	for _, c := range cases {
		if got := cjkIndexText(c.in); got != c.want {
			t.Errorf("cjkIndexText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCJKQuery(t *testing.T) {
	cases := []struct{ in, want, rest string }{
		{"report", "", "report"},
		{"银行", `"银行"`, ""},
		{"北京出差", `"北京" AND "京出" AND "出差"`, ""},
		{"株", `"株"*`, ""},
		{"Q3销售报告", `"销售" AND "售报" AND "报告"`, "Q3"},
		{"东京 出差", `"东京" AND "出差"`, ""},
	}
	for _, c := range cases {
		if got := cjkQuery(c.in); got != c.want {
			t.Errorf("cjkQuery(%q) = %q, want %q", c.in, got, c.want)
		}
		if got := cjkLatinRest(c.in); got != c.rest {
			t.Errorf("cjkLatinRest(%q) = %q, want %q", c.in, got, c.rest)
		}
	}
}

// Words in the middle of a Chinese or Japanese run used to be unfindable:
// the main index keeps the whole run as one token.
func TestSearchCJKWords(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	rows := []EmailRow{
		{Email: Email{SHA256: "bank", Subject: "中国银行对账单", FromAddr: "王芳 <wf@example.cn>",
			ToAddrs: []string{"张伟 <zw@example.cn>"}}, BodyText: "请查收本月对账单。"},
		{Email: Email{SHA256: "trip", Subject: "关于北京出差的安排", FromAddr: "Li <li@example.cn>"},
			BodyText: "会议在重庆分公司举行"},
		{Email: Email{SHA256: "ja", Subject: "年賀状について", FromAddr: "佐藤健一 <sato@example.jp>"},
			BodyText: "東京出張の件、議事録を共有します。株式会社"},
		{Email: Email{SHA256: "sales", Subject: "Q3销售报告", FromAddr: "Bob <bob@example.com>"},
			BodyText: "numbers inside"},
		{Email: Email{SHA256: "en", Subject: "Q3 report", FromAddr: "Alice <alice@example.com>"},
			BodyText: "plain English, 한국어 인사"},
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
		{"银行", []string{"bank"}},
		{"对账单", []string{"bank"}},
		{"出差", []string{"trip"}},
		{"北京出差", []string{"trip"}},
		{"京北", []string{}},   // 北京 is not 京北
		{"出差北京", []string{}}, // nor the same pieces as another word
		{"重庆", []string{"trip"}},
		{"年賀状", []string{"ja"}},
		{"議事録", []string{"ja"}},
		{"株", []string{"ja"}},  // one character, mid-run
		{"社", []string{"ja"}},  // one character, end of run
		{"健一", []string{"ja"}}, // sender
		{"subject:银行", []string{"bank"}},
		{"subject:对账单", []string{"bank"}},
		{"subject:请查收", []string{}}, // body only
		{"subject:議事録", []string{}}, // body only
		{"from:王芳", []string{"bank"}},
		{"from:银行", []string{}},
		{"to:张伟", []string{"bank"}},
		{"-银行", []string{"en", "ja", "sales", "trip"}},
		{"Q3销售", []string{"sales"}},
		{"Q4销售", []string{}},
		{"销售 Q3", []string{"sales"}},
		{"中国银行对账单", []string{"bank"}}, // whole-run prefix still works
		{"report", []string{"en"}},
		{"한국어", []string{"en"}},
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

// With secret masking on, a message with secrets is matched on its masked
// text, CJK words included, and the secret itself stays unsearchable.
func TestSearchCJKMasked(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	for _, r := range []EmailRow{
		{Email: Email{SHA256: "secret", Subject: "服务器密码"}, BodyText: "password: 银行hunter2 请保管"},
		{Email: Email{SHA256: "plain", Subject: "银行通知"}, BodyText: "没有秘密"},
	} {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		q    string
		want []string
	}{
		{"银行", []string{"plain"}}, // the secret's 银行 is masked away
		{"保管", []string{"secret"}},
		{"密码", []string{"secret"}},
		{"subject:密码", []string{"secret"}},
		{"秘密", []string{"plain"}},
	}
	for _, c := range cases {
		got, _, err := s.ListEmails(ctx, ListOptions{Query: c.q, Limit: 50, MaskSecrets: true})
		if err != nil {
			t.Fatalf("%q: %v", c.q, err)
		}
		shas := []string{}
		for _, e := range got {
			shas = append(shas, e.SHA256)
		}
		sort.Strings(shas)
		if !reflect.DeepEqual(shas, c.want) {
			t.Errorf("masked %q = %v, want %v", c.q, shas, c.want)
		}
	}
}

// Rows from before the CJK index are listed for the repair, and indexing one
// twice is a no-op.
func TestSetCJKIndex(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.InsertEmail(ctx, EmailRow{Email: Email{SHA256: "old", Subject: "旧邮件"}, BodyText: ""})
	if err != nil {
		t.Fatal(err)
	}
	// As if imported before emails_fts_cjk existed.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO emails_fts_cjk(emails_fts_cjk) VALUES('delete-all')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE emails SET cjk_indexed = NULL`); err != nil {
		t.Fatal(err)
	}
	search := func(q string) int {
		_, total, err := s.ListEmails(ctx, ListOptions{Query: q, Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		return total
	}
	if n := search("会议"); n != 0 {
		t.Fatalf("before repair: %d", n)
	}
	rows, err := s.ListEmailsMissingCJK(ctx)
	if err != nil || len(rows) != 1 || rows[0].ID != id {
		t.Fatalf("missing = %v, %v", rows, err)
	}
	for range 2 {
		if err := s.SetCJKIndex(ctx, id, "明天的会议取消了"); err != nil {
			t.Fatal(err)
		}
	}
	if n := search("会议"); n != 1 {
		t.Errorf("after repair: %d", n)
	}
	var docs int
	if err := s.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM emails_fts_cjk WHERE emails_fts_cjk MATCH '"会议"'`).Scan(&docs); err != nil || docs != 1 {
		t.Errorf("indexed %d times, %v", docs, err)
	}
	if rows, _ := s.ListEmailsMissingCJK(ctx); len(rows) != 0 {
		t.Errorf("still missing: %v", rows)
	}
}
