package pinyin

import (
	"strings"
	"testing"
)

// matches is how the store searches the folded text: a substring of it.
func matches(text, query string) bool {
	return strings.Contains(Fold(text), strings.ToLower(query))
}

func TestFold(t *testing.T) {
	cases := []struct {
		text, query string
		want        bool
	}{
		// everyday words
		{"关于北京出差的安排", "bj", true},
		{"关于北京出差的安排", "beijing", true},
		{"关于北京出差的安排", "BJ", true},
		{"支付宝账单提醒", "zfb", true},
		{"阿里巴巴合作方案", "albb", true},
		{"上海分公司年会", "shanghai", true},
		// polyphones, read by the word they are in
		{"重庆分公司会议纪要", "cq", true},
		{"重庆分公司会议纪要", "chongqing", true},
		{"重庆分公司会议纪要", "zq", false},
		{"重要通知：系统维护", "zytz", true},
		{"中国银行对账单", "zgyh", true},
		{"中国银行对账单", "zgyx", false},
		{"长城汽车报价单", "cc", true},
		{"校长办公室通知", "xz", true},
		{"厦门航空行程单", "xm", true},
		{"厦门航空行程单", "xcd", true},
		{"音乐节门票", "yyj", true},
		{"会计报表审核", "kjbb", true},
		{"明天开会", "kh", true},
		// surnames read differently from the everyday character
		{"单先生的来信", "sxs", true},
		{"解小明报销单", "xxm", true},
		{"仇先生预约", "qxs", true},
		{"覃女士的合同", "qns", true},
		// traditional characters
		{"中國銀行對帳單", "yh", true},
		{"重慶分公司", "cq", true},
		{"臺灣辦事處", "tw", true},
		// ü is typed as v
		{"绿色环保", "lvse", true},
		// runs don't join across other text, and Latin text isn't included
		{"北京 report 上海", "jings", false},
		{"北京 report 上海", "report", false},
	}
	for _, c := range cases {
		if got := matches(c.text, c.query); got != c.want {
			t.Errorf("%s / %q = %v, want %v (folded %q)", c.text, c.query, got, c.want, Fold(c.text))
		}
	}
}

func TestFoldNoHan(t *testing.T) {
	for _, s := range []string{"", "Q3 report", "한국 소식", "ミーティング"} {
		if got := Fold(s); got != "" {
			t.Errorf("Fold(%q) = %q, want empty", s, got)
		}
	}
}

func TestIsQuery(t *testing.T) {
	for q, want := range map[string]bool{
		"bj": true, "Beijing": true, "b": false, "b2": false, "bj-sh": false, "银行": false, "": false, "ㅂㅈ": false,
	} {
		if got := IsQuery(q); got != want {
			t.Errorf("IsQuery(%q) = %v", q, got)
		}
	}
}

func BenchmarkFold(b *testing.B) {
	Fold("预热")
	for b.Loop() {
		Fold("关于重庆分公司会议纪要的通知 王芳 <wf@example.cn>")
	}
}
