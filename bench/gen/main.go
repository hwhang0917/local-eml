// Command gen writes a mock mail archive for the benchmark suite (see
// bench/README.md): .eml files in English, Korean, Chinese and Japanese with
// realistic attachments (PDF, DOCX, XLSX, PPTX, HWP, images, zips including
// encrypted and Korean-named ones), packed into zip parts that fit under the
// server's 1 GiB upload limit.
//
// Every attachment is a structurally valid file of its type, so the zip
// listing and the MCP text extractor do real work on it. Sizes follow a
// per-type log-normal distribution. To keep generation fast, each type has a
// pool of pre-built files that emails draw from (forwarded files repeat in
// real mailboxes too); each email is still unique, so nothing deduplicates.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/text/encoding/korean"
)

var (
	enWords = strings.Fields(`invoice meeting quarterly planning deploy release budget schedule review
		security shipment order confirmation receipt project update weekly report server database
		migration contract renewal onboarding feedback survey vendor proposal audit forecast payroll
		roadmap minutes agenda draft final approval request summary analysis customer partner`)
	koWords = strings.Fields(`결제 청구서 회의 일정 배송 주문 확인 보고서 서버 점검 안내 이벤트 할인 계약 갱신
		견적서 발주서 회의록 기획안 예산 정산 감사 인사 평가 공문 협조 요청 결과 검토 승인 제안서`)
	firstNames = []string{"Alex", "Jordan", "Sam", "Taylor", "Morgan", "Casey", "Riley", "Jamie", "Robin", "Drew"}
	lastNames  = []string{"Kim", "Lee", "Park", "Choi", "Smith", "Brown", "Garcia", "Chen", "Ito", "Novak"}
	koNames    = []string{"김민준", "이서연", "박지호", "최수아", "정우진", "강하은", "조현우", "윤지민", "장예린", "임도윤"}
	// Chinese and Japanese mail is written without spaces, like real mail,
	// so word search has to find terms in the middle of a sentence.
	zhWords = strings.Fields(`会议 报价单 合同 发票 预算 项目 进度 报告 审批 付款 采购 客户 供应商 季度 计划
		通知 安排 确认 更新 资料 北京 上海 深圳 广州 出差 培训 评审 结算 交付 样品`)
	jaWords = strings.Fields(`会議 見積書 契約 請求書 予算 案件 進捗 報告 承認 支払 発注 顧客 取引先 四半期 予定
		お知らせ 日程 確認 更新 資料 東京 大阪 名古屋 出張 研修 打ち合わせ 納品 検収 ご連絡 よろしく`)
	zhNames = []string{"王伟", "李娜", "张敏", "刘洋", "陈静", "杨磊", "赵丽", "黄强"}
	jaNames = []string{"佐藤健", "鈴木花子", "高橋誠", "田中美咲", "渡辺翔", "伊藤彩", "山本大輔", "中村優"}
	domains = []string{"example.com", "example.org", "example.net", "corp.example", "partner.example", "vendor.example"}
)

// Probe strings the benchmark searches for. rareName is a filename on a
// handful of attachments; zipOnly appears only on files inside zips.
const (
	rareName = "zebra-ledger"
	zipOnly  = "감사증빙"
	// zhProbe and jaProbe sit mid-sentence in the subject of about one in
	// 200 Chinese or Japanese emails. Their readings (liangzi jisuan,
	// sapporo) are what by:sound searches look for.
	zhProbe = "量子计算"
	jaProbe = "札幌"
)

// Language of one email: en/ko mixed (the older benchmark's mail), zh, ja.
const (
	langMixed = iota
	langZH
	langJA
)

type att struct {
	name, ctype string
	data        []byte
}

type poolEntry struct {
	ext, ctype string
	data       []byte
	zip        bool
}

type manifest struct {
	Emails          int               `json:"emails"`
	Attachments     int               `json:"attachments"`
	AttachmentBytes int64             `json:"attachment_bytes"`
	EMLBytes        int64             `json:"eml_bytes"`
	ByKind          map[string]int    `json:"by_kind"`
	Zips            int               `json:"zips"`
	ZipsEncrypted   int               `json:"zips_encrypted"`
	ZipsLegacyNames int               `json:"zips_legacy_names"`
	ZipEntries      int               `json:"zip_entries"`
	RareNameHits    int               `json:"rare_name_hits"`
	ZipOnlyHits     int               `json:"zip_only_hits"`
	Parts           []string          `json:"parts"`
	LargestSHA      string            `json:"largest_sha"`
	LargestIdx      int               `json:"largest_idx"`
	LargestSize     int               `json:"largest_size"`
	BusiestSHA      string            `json:"busiest_sha"`
	BusiestCount    int               `json:"busiest_count"`
	ZipSHA          string            `json:"zip_sha"`
	ZipIdx          int               `json:"zip_idx"`
	ZipEntriesN     int               `json:"zip_entries_n"`
	ByLang          map[string]int    `json:"by_lang"`
	ZhProbeHits     int               `json:"zh_probe_hits"`
	JaProbeHits     int               `json:"ja_probe_hits"`
	Fixtures        map[string]string `json:"fixtures"`
}

type zipInfo struct {
	encrypted, legacy, zipOnly bool
	entries                    int
}

var zipInfos = map[*poolEntry]zipInfo{}

func main() {
	n := flag.Int("n", 1000, "number of emails")
	out := flag.String("out", "out", "output directory")
	seed := flag.Int64("seed", 1, "random seed")
	partMB := flag.Int("part-mb", 900, "max size of one zip part in MB")
	flag.Float64Var(&sizeScale, "size-scale", 1, "multiply attachment sizes (0.01 = metadata-scale run with tiny payloads)")
	flag.Parse()

	r := rand.New(rand.NewSource(*seed))
	if err := os.MkdirAll(*out, 0o755); err != nil {
		panic(err)
	}
	pools := buildPools(r, *out)
	m := &manifest{ByKind: map[string]int{}, ByLang: map[string]int{}, Fixtures: map[string]string{}}
	// Save one fixture per type for the text-extraction benchmark.
	fx := filepath.Join(*out, "fixtures")
	os.MkdirAll(fx, 0o755)
	for kind, p := range pools {
		// The median-ish entry of each pool.
		e := p[len(p)/2]
		path := filepath.Join(fx, kind+"."+e.ext)
		os.WriteFile(path, e.data, 0o644)
		m.Fixtures[kind] = path
	}

	var zw *zip.Writer
	var zf *os.File
	var partBytes int64
	newPart := func() {
		if zw != nil {
			zw.Close()
			zf.Close()
		}
		name := filepath.Join(*out, fmt.Sprintf("part-%03d.zip", len(m.Parts)+1))
		f, err := os.Create(name)
		if err != nil {
			panic(err)
		}
		zf, zw, partBytes = f, zip.NewWriter(f), 0
		m.Parts = append(m.Parts, name)
	}
	newPart()

	start := time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)
	span := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).Sub(start)
	var prevIDs []string
	for i := 0; i < *n; i++ {
		atts := pickAttachments(r, pools, m)
		date := start.Add(time.Duration(r.Int63n(int64(span))))
		msgID := fmt.Sprintf("<bench-%d-%d@%s>", *seed, i, domains[r.Intn(len(domains))])
		var reply string
		if len(prevIDs) > 0 && r.Intn(4) == 0 {
			reply = prevIDs[r.Intn(len(prevIDs))]
		}
		prevIDs = append(prevIDs, msgID)
		if len(prevIDs) > 50 {
			prevIDs = prevIDs[1:]
		}
		eml := buildEML(r, i, date, msgID, reply, atts, m)
		sum := sha256.Sum256(eml)
		sha := hex.EncodeToString(sum[:])
		for k, a := range atts {
			if len(a.data) > m.LargestSize {
				m.LargestSize, m.LargestSHA, m.LargestIdx = len(a.data), sha, k
			}
			if a.ctype == "application/zip" {
				if c := countZip(a.data); c > m.ZipEntriesN {
					m.ZipSHA, m.ZipIdx, m.ZipEntriesN = sha, k, c
				}
			}
		}
		if len(atts) > m.BusiestCount {
			m.BusiestCount, m.BusiestSHA = len(atts), sha
		}
		if partBytes+int64(len(eml)) > int64(*partMB)<<20 {
			newPart()
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("mail/%06d.eml", i), Method: zip.Store})
		if err != nil {
			panic(err)
		}
		w.Write(eml)
		partBytes += int64(len(eml))
		m.Emails++
		m.EMLBytes += int64(len(eml))
	}
	zw.Close()
	zf.Close()
	b, _ := json.MarshalIndent(m, "", "  ")
	os.WriteFile(filepath.Join(*out, "manifest.json"), b, 0o644)
	fmt.Println(string(b))
}

func countZip(b []byte) int {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return 0
	}
	return len(zr.File)
}

// --- picking -------------------------------------------------------------

var typeWeights = []struct {
	kind string
	w    int
}{
	{"pdf", 22}, {"jpg", 14}, {"png", 10}, {"docx", 11}, {"xlsx", 12},
	{"hwp", 9}, {"zip", 10}, {"pptx", 3}, {"txt", 4}, {"csv", 3}, {"bin", 2},
}

func pickKind(r *rand.Rand) string {
	total := 0
	for _, t := range typeWeights {
		total += t.w
	}
	x := r.Intn(total)
	for _, t := range typeWeights {
		if x < t.w {
			return t.kind
		}
		x -= t.w
	}
	return "pdf"
}

func pickAttachments(r *rand.Rand, pools map[string][]*poolEntry, m *manifest) []att {
	var count int
	switch x := r.Intn(100); {
	case x < 35:
		count = 0
	case x < 70:
		count = 1
	case x < 88:
		count = 2
	case x < 96:
		count = 3
	default:
		count = 4 + r.Intn(5)
	}
	out := make([]att, 0, count)
	for k := 0; k < count; k++ {
		kind := pickKind(r)
		p := pools[kind][r.Intn(len(pools[kind]))]
		name := fileStem(r) + "." + p.ext
		if r.Intn(150) == 0 {
			name = rareName + fmt.Sprintf("-%d.", r.Intn(100)) + p.ext
			m.RareNameHits++
		}
		out = append(out, att{name: name, ctype: p.ctype, data: p.data})
		m.Attachments++
		m.AttachmentBytes += int64(len(p.data))
		m.ByKind[kind]++
		if p.zip {
			zi := zipInfos[p]
			m.Zips++
			m.ZipEntries += zi.entries
			if zi.encrypted {
				m.ZipsEncrypted++
			}
			if zi.legacy {
				m.ZipsLegacyNames++
			}
			if zi.zipOnly {
				m.ZipOnlyHits++
			}
		}
	}
	return out
}

func fileStem(r *rand.Rand) string {
	if r.Intn(2) == 0 {
		return fmt.Sprintf("%s_%s_%d", koWords[r.Intn(len(koWords))], koWords[r.Intn(len(koWords))], 2019+r.Intn(8))
	}
	return fmt.Sprintf("%s-%s-%d", enWords[r.Intn(len(enWords))], enWords[r.Intn(len(enWords))], r.Intn(1000))
}

func words(r *rand.Rand, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(' ')
		}
		if r.Intn(3) == 0 {
			b.WriteString(koWords[r.Intn(len(koWords))])
		} else {
			b.WriteString(enWords[r.Intn(len(enWords))])
		}
		if r.Intn(14) == 0 {
			b.WriteString(".\n")
		}
	}
	return b.String()
}

// cjkText joins n words with no spaces, sometimes putting sep between two
// words and ending a sentence with end.
func cjkText(r *rand.Rand, vocab []string, n int, sep, end string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(vocab[r.Intn(len(vocab))])
		switch x := r.Intn(12); {
		case x == 0 && end != "":
			b.WriteString(end)
		case x < 3:
			b.WriteString(sep)
		}
	}
	return b.String()
}

// --- email ---------------------------------------------------------------

func cjkPerson(r *rand.Rand, names []string) string {
	i := r.Intn(len(names))
	return fmt.Sprintf("%s <user%d.%d@%s>", mime.BEncoding.Encode("UTF-8", names[i]), i, r.Intn(30), domains[r.Intn(len(domains))])
}

func person(r *rand.Rand) string {
	d := domains[r.Intn(len(domains))]
	if r.Intn(2) == 0 {
		i := r.Intn(len(koNames))
		return fmt.Sprintf("%s <user%d.%d@%s>", mime.BEncoding.Encode("UTF-8", koNames[i]), i, r.Intn(30), d)
	}
	f, l := firstNames[r.Intn(len(firstNames))], lastNames[r.Intn(len(lastNames))]
	return fmt.Sprintf("%s %s <%s.%s@%s>", f, l, strings.ToLower(f), strings.ToLower(l), d)
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76])
		b.WriteString("\r\n")
		s = s[76:]
	}
	b.WriteString(s)
	b.WriteString("\r\n")
	return b.String()
}

func buildEML(r *rand.Rand, i int, date time.Time, msgID, reply string, atts []att, m *manifest) []byte {
	var b bytes.Buffer
	// 70% mixed English/Korean, 15% Chinese, 15% Japanese.
	lang := langMixed
	switch x := r.Intn(100); {
	case x >= 85:
		lang = langJA
	case x >= 70:
		lang = langZH
	}
	var subj, body, from string
	switch lang {
	case langZH:
		m.ByLang["zh"]++
		subj, body, from = cjkText(r, zhWords, 3+r.Intn(4), "，", "。"), cjkText(r, zhWords, 30+r.Intn(250), "，", "。\n"), cjkPerson(r, zhNames)
		if r.Intn(200) == 0 {
			subj = cjkText(r, zhWords, 1, "", "") + "关于" + zhProbe + cjkText(r, zhWords, 2, "", "")
			m.ZhProbeHits++
		}
	case langJA:
		m.ByLang["ja"]++
		subj, body, from = cjkText(r, jaWords, 3+r.Intn(4), "の", "。"), cjkText(r, jaWords, 30+r.Intn(250), "、", "。\n"), cjkPerson(r, jaNames)
		if r.Intn(200) == 0 {
			subj = cjkText(r, jaWords, 1, "", "") + "の" + jaProbe + "出張" + cjkText(r, jaWords, 1, "", "")
			m.JaProbeHits++
		}
	default:
		m.ByLang["mixed"]++
		subj = strings.ReplaceAll(words(r, 3+r.Intn(6)), ".\n", "")
		body, from = words(r, 40+r.Intn(360)), person(r)
	}
	if reply != "" {
		subj = "Re: " + subj
	}
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\n", from, person(r))
	if r.Intn(3) == 0 {
		fmt.Fprintf(&b, "Cc: %s\r\n", person(r))
	}
	fmt.Fprintf(&b, "Subject: %s\r\nDate: %s\r\nMessage-ID: %s\r\nMIME-Version: 1.0\r\n",
		mime.BEncoding.Encode("UTF-8", subj), date.Format(time.RFC1123Z), msgID)
	if reply != "" {
		fmt.Fprintf(&b, "In-Reply-To: %s\r\nReferences: %s\r\n", reply, reply)
	}
	boundary := fmt.Sprintf("=_mix_%d_%d", i, r.Int63())
	alt := fmt.Sprintf("=_alt_%d_%d", i, r.Int63())
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=\"%s\"\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", boundary, alt)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", alt)
	b.WriteString(wrap76(base64.StdEncoding.EncodeToString([]byte(body))))
	html := "<html><body><p>" + strings.ReplaceAll(body, "\n", "</p><p>") + "</p></body></html>"
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", alt)
	b.WriteString(wrap76(base64.StdEncoding.EncodeToString([]byte(html))))
	fmt.Fprintf(&b, "--%s--\r\n", alt)
	for k, a := range atts {
		// Mix the two ways clients encode non-ASCII names.
		var disp string
		if k%2 == 0 {
			disp = fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(a.name))
		} else {
			disp = fmt.Sprintf("attachment; filename=\"%s\"", mime.BEncoding.Encode("UTF-8", a.name))
		}
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=\"%s\"\r\nContent-Disposition: %s\r\nContent-Transfer-Encoding: base64\r\n\r\n",
			boundary, a.ctype, mime.BEncoding.Encode("UTF-8", a.name), disp)
		b.WriteString(wrap76(base64.StdEncoding.EncodeToString(a.data)))
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

// --- pools ---------------------------------------------------------------

// medians in KB, per kind.
var medianKB = map[string]float64{
	"pdf": 250, "jpg": 300, "png": 80, "docx": 60, "xlsx": 40, "hwp": 30,
	"zip": 400, "pptx": 1200, "txt": 8, "csv": 20, "bin": 150,
}

var sizeScale = 1.0

func drawSize(r *rand.Rand, kind string) int {
	s := sizeScale * medianKB[kind] * 1024 * math.Exp(r.NormFloat64()*0.9)
	if s > 12<<20 {
		s = 12 << 20
	}
	if s < 1024 {
		s = 1024
	}
	return int(s)
}

func buildPools(r *rand.Rand, out string) map[string][]*poolEntry {
	p := map[string][]*poolEntry{}
	for i := 0; i < 16; i++ {
		p["pdf"] = append(p["pdf"], &poolEntry{ext: "pdf", ctype: "application/pdf", data: makePDF(r, drawSize(r, "pdf"))})
		p["jpg"] = append(p["jpg"], &poolEntry{ext: "jpg", ctype: "image/jpeg", data: makeJPEG(r, drawSize(r, "jpg"))})
		p["png"] = append(p["png"], &poolEntry{ext: "png", ctype: "image/png", data: makePNG(r, drawSize(r, "png"))})
		p["docx"] = append(p["docx"], &poolEntry{ext: "docx", ctype: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", data: makeDOCX(r, drawSize(r, "docx"))})
		p["xlsx"] = append(p["xlsx"], &poolEntry{ext: "xlsx", ctype: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", data: makeXLSX(r, drawSize(r, "xlsx"))})
		p["pptx"] = append(p["pptx"], &poolEntry{ext: "pptx", ctype: "application/vnd.openxmlformats-officedocument.presentationml.presentation", data: makePPTX(r, drawSize(r, "pptx"))})
		p["hwp"] = append(p["hwp"], &poolEntry{ext: "hwp", ctype: "application/x-hwp", data: makeHWP(r)})
		p["txt"] = append(p["txt"], &poolEntry{ext: "txt", ctype: "text/plain", data: []byte(words(r, drawSize(r, "txt")/7))})
		p["csv"] = append(p["csv"], &poolEntry{ext: "csv", ctype: "text/csv", data: makeCSV(r, drawSize(r, "csv"))})
		p["bin"] = append(p["bin"], &poolEntry{ext: "dat", ctype: "application/octet-stream", data: randBytes(r, drawSize(r, "bin"))})
	}
	for i := 0; i < 64; i++ {
		e := &poolEntry{ext: "zip", ctype: "application/zip", zip: true}
		zi := zipInfo{encrypted: i%5 == 0, legacy: i%3 == 0, zipOnly: i%16 == 7}
		e.data, zi.entries = makeZip(r, drawSize(r, "zip"), zi)
		zipInfos[e] = zi
		p["zip"] = append(p["zip"], e)
	}
	return p
}

func randBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	r.Read(b)
	return b
}

func makeCSV(r *rand.Rand, size int) []byte {
	var b bytes.Buffer
	b.WriteString("date,item,amount,note\n")
	for b.Len() < size {
		fmt.Fprintf(&b, "2026-%02d-%02d,%s,%d,%s\n", 1+r.Intn(12), 1+r.Intn(28), koWords[r.Intn(len(koWords))], r.Intn(1e7), enWords[r.Intn(len(enWords))])
	}
	return b.Bytes()
}

// noise fills an image with blocky noise so encoders can't shrink it much.
func noise(r *rand.Rand, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := uint8(r.Intn(256))
			img.Set(x, y, color.RGBA{v, uint8(int(v) * x / (w + 1)), uint8(r.Intn(256)), 255})
		}
	}
	return img
}

func makeJPEG(r *rand.Rand, size int) []byte {
	// Noise JPEG at q85 is ~2.2 bytes/pixel.
	px := float64(size) / 2.2
	w := int(math.Sqrt(px * 4 / 3))
	h := int(float64(w) * 3 / 4)
	var b bytes.Buffer
	jpeg.Encode(&b, noise(r, max(w, 16), max(h, 16)), &jpeg.Options{Quality: 85})
	return b.Bytes()
}

func makePNG(r *rand.Rand, size int) []byte {
	// A screenshot-like image: flat areas plus a noisy band sized to hit the target.
	px := float64(size) / 2.0
	w := int(math.Sqrt(px * 16 / 9))
	h := int(float64(w) * 9 / 16)
	var b bytes.Buffer
	png.Encode(&b, noise(r, max(w, 16), max(h, 16)))
	return b.Bytes()
}

func pdfEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "(", `\(`)
	return strings.ReplaceAll(s, ")", `\)`)
}

// makePDF writes a text PDF (one page per ~40 lines, 1-12 pages) and pads it
// to size with an embedded image stream, which is where a real PDF's bulk is.
func makePDF(r *rand.Rand, size int) []byte {
	pages := 1 + r.Intn(12)
	var objs []string
	// 1 catalog, 2 pages, 3 font, then per page: page obj + content obj, then image.
	kids := []string{}
	pageObjs := []string{}
	for p := 0; p < pages; p++ {
		pageID := 4 + p*2
		contID := pageID + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", pageID))
		var c strings.Builder
		c.WriteString("BT /F1 10 Tf 50 780 Td 14 TL\n")
		for l := 0; l < 40; l++ {
			line := []string{}
			for w := 0; w < 10; w++ {
				line = append(line, enWords[r.Intn(len(enWords))])
			}
			fmt.Fprintf(&c, "(%s) Tj T*\n", pdfEscape(strings.Join(line, " ")))
		}
		c.WriteString("ET\n")
		imgID := 4 + pages*2
		pageObjs = append(pageObjs,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> /XObject << /Im1 %d 0 R >> >> /Contents %d 0 R >>", imgID, contID),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", c.Len(), c.String()))
	}
	objs = append(objs,
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	objs = append(objs, pageObjs...)
	var head bytes.Buffer
	for _, o := range objs {
		head.WriteString(o)
	}
	pad := size - head.Len() - 400
	if pad < 64 {
		pad = 64
	}
	img := randBytes(r, pad)
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offs := []int{}
	for i, o := range objs {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	offs = append(offs, b.Len())
	fmt.Fprintf(&b, "%d 0 obj\n<< /Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8 /Length %d >>\nstream\n", len(objs)+1, len(img))
	b.Write(img)
	b.WriteString("\nendstream\nendobj\n")
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	return b.Bytes()
}

func xmlEsc(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, ">", "&gt;")
}

// ooxml writes an OOXML package: the given XML parts plus a stored random
// media file to reach size (embedded pictures are most of a real file).
func ooxml(r *rand.Rand, size int, parts [][2]string, media string) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, p := range parts {
		w, _ := zw.Create(p[0])
		w.Write([]byte(p[1]))
	}
	zw.Flush()
	if pad := size - b.Len() - 200; pad > 0 {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: media, Method: zip.Store})
		w.Write(randBytes(r, pad))
	}
	zw.Close()
	return b.Bytes()
}

const relsRoot = `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="%s"/></Relationships>`

func makeDOCX(r *rand.Rand, size int) []byte {
	var body strings.Builder
	for p := 0; p < 20+r.Intn(80); p++ {
		fmt.Fprintf(&body, "<w:p><w:r><w:t>%s</w:t></w:r></w:p>", xmlEsc(words(r, 10+r.Intn(40))))
	}
	return ooxml(r, size, [][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", fmt.Sprintf(relsRoot, "word/document.xml")},
		{"word/document.xml", `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `</w:body></w:document>`},
	}, "word/media/image1.png")
}

func makeXLSX(r *rand.Rand, size int) []byte {
	var shared []string
	var rows strings.Builder
	nrows := 50 + r.Intn(400)
	for i := 1; i <= nrows; i++ {
		fmt.Fprintf(&rows, `<row r="%d">`, i)
		fmt.Fprintf(&rows, `<c r="A%d" t="s"><v>%d</v></c>`, i, len(shared))
		shared = append(shared, koWords[r.Intn(len(koWords))]+" "+enWords[r.Intn(len(enWords))])
		fmt.Fprintf(&rows, `<c r="B%d"><v>%d</v></c><c r="C%d"><v>%.2f</v></c></row>`, i, r.Intn(1e6), i, r.Float64()*1e4)
	}
	var ss strings.Builder
	fmt.Fprintf(&ss, `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, len(shared), len(shared))
	for _, s := range shared {
		fmt.Fprintf(&ss, "<si><t>%s</t></si>", xmlEsc(s))
	}
	ss.WriteString("</sst>")
	ns := `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	return ooxml(r, size, [][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/></Types>`},
		{"_rels/.rels", fmt.Sprintf(relsRoot, "xl/workbook.xml")},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook ` + ns + `><sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?><worksheet ` + ns + `><sheetData>` + rows.String() + `</sheetData></worksheet>`},
		{"xl/sharedStrings.xml", ss.String()},
	}, "xl/media/image1.png")
}

func makePPTX(r *rand.Rand, size int) []byte {
	parts := [][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/></Types>`},
		{"_rels/.rels", fmt.Sprintf(relsRoot, "ppt/presentation.xml")},
		{"ppt/presentation.xml", `<?xml version="1.0" encoding="UTF-8"?><p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`},
	}
	for s := 1; s <= 5+r.Intn(20); s++ {
		parts = append(parts, [2]string{fmt.Sprintf("ppt/slides/slide%d.xml", s),
			`<?xml version="1.0" encoding="UTF-8"?><p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>` +
				xmlEsc(words(r, 20)) + `</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`})
	}
	return ooxml(r, size, parts, "ppt/media/image1.jpeg")
}

// makeZip builds an archive of 3-80 files. legacy names are CP949 without
// the UTF-8 flag (what Windows Explorer writes in Korea); encrypted archives
// set the encryption bit on every entry, like a ZipCrypto archive.
func makeZip(r *rand.Rand, size int, zi zipInfo) ([]byte, int) {
	n := 3 + int(math.Exp(r.Float64()*math.Log(78)))
	per := size / n
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i < n; i++ {
		dir := ""
		if r.Intn(3) == 0 {
			dir = koWords[r.Intn(len(koWords))] + "/"
		}
		name := dir + fileStem(r) + []string{".pdf", ".xlsx", ".hwp", ".jpg", ".docx", ".txt"}[r.Intn(6)]
		if zi.zipOnly && i == 0 {
			name = dir + zipOnly + "_" + fileStem(r) + ".pdf"
		}
		data := randBytes(r, max(per+r.Intn(per+1)-per/2, 16))
		fh := &zip.FileHeader{Name: name, Method: zip.Store, CRC32: crc32.ChecksumIEEE(data),
			CompressedSize64: uint64(len(data)), UncompressedSize64: uint64(len(data))}
		if zi.legacy {
			enc, err := korean.EUCKR.NewEncoder().String(name)
			if err == nil {
				fh.Name = enc
				fh.NonUTF8 = true
			}
		}
		if zi.encrypted {
			fh.Flags |= 1
		}
		w, err := zw.CreateRaw(fh)
		if err != nil {
			panic(err)
		}
		w.Write(data)
	}
	zw.Close()
	return b.Bytes(), n
}

// --- HWP 5.0 (minimal compound file, same layout as textextract tests) ----

func utf16s(s string) []uint16 { return utf16.Encode([]rune(s)) }

func hwpRecord(tag uint32, data []byte) []byte {
	var b []byte
	if len(data) >= 0xfff {
		b = binary.LittleEndian.AppendUint32(b, tag|0xfff<<20)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	} else {
		b = binary.LittleEndian.AppendUint32(b, tag|uint32(len(data))<<20)
	}
	return append(b, data...)
}

func makeHWP(r *rand.Rand) []byte {
	var sec []byte
	for p := 0; p < 10+r.Intn(30); p++ {
		u := append(utf16s(words(r, 8+r.Intn(20))), 13)
		var pt []byte
		for _, c := range u {
			pt = binary.LittleEndian.AppendUint16(pt, c)
		}
		sec = append(sec, hwpRecord(0x10+50, []byte{0, 0, 0, 0})...)
		sec = append(sec, hwpRecord(0x10+51, pt)...)
	}
	// Binary records (shapes, pictures) make up the rest; the one-sector FAT
	// below caps the file at ~60 KB.
	sec = append(sec, hwpRecord(0x10+60, randBytes(r, int(sizeScale*float64(4000+r.Intn(30000)))))...)
	h := make([]byte, 256)
	copy(h, "HWP Document File")
	binary.LittleEndian.PutUint32(h[32:], 0x05000300)
	return cfb(h, sec)
}

func cfb(fileHeader, section []byte) []byte {
	pad := func(b []byte) []byte {
		if len(b) < 4096 {
			b = append(b, make([]byte, 4096-len(b))...)
		}
		return b
	}
	fileHeader, section = pad(fileHeader), pad(section)
	const (
		sec       = 512
		endChain  = 0xFFFFFFFE
		freeSect  = 0xFFFFFFFF
		fatSect   = 0xFFFFFFFD
		noStream  = 0xFFFFFFFF
		dirSector = 1
	)
	sectors := func(n int) int { return (n + sec - 1) / sec }
	fhStart := 2
	secStart := fhStart + sectors(len(fileHeader))
	total := secStart + sectors(len(section))
	if total > sec/4 {
		panic("hwp too big")
	}
	fat := make([]uint32, sec/4)
	for i := range fat {
		fat[i] = freeSect
	}
	fat[0] = fatSect
	fat[dirSector] = endChain
	chain := func(start, n int) {
		for i := 0; i < n; i++ {
			if i == n-1 {
				fat[start+i] = endChain
			} else {
				fat[start+i] = uint32(start + i + 1)
			}
		}
	}
	chain(fhStart, sectors(len(fileHeader)))
	chain(secStart, sectors(len(section)))
	hdr := make([]byte, sec)
	copy(hdr, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	le := binary.LittleEndian
	le.PutUint16(hdr[0x18:], 0x3E)
	le.PutUint16(hdr[0x1A:], 3)
	le.PutUint16(hdr[0x1C:], 0xFFFE)
	le.PutUint16(hdr[0x1E:], 9)
	le.PutUint16(hdr[0x20:], 6)
	le.PutUint32(hdr[0x2C:], 1)
	le.PutUint32(hdr[0x30:], dirSector)
	le.PutUint32(hdr[0x38:], 4096)
	le.PutUint32(hdr[0x3C:], endChain)
	le.PutUint32(hdr[0x44:], endChain)
	for i := 0; i < 109; i++ {
		le.PutUint32(hdr[0x4C+4*i:], freeSect)
	}
	le.PutUint32(hdr[0x4C:], 0)
	dir := make([]byte, sec)
	entry := func(i int, name string, typ byte, left, right, child uint32, start, size int) {
		e := dir[i*128 : (i+1)*128]
		u := utf16.Encode([]rune(name))
		for j, c := range u {
			le.PutUint16(e[2*j:], c)
		}
		le.PutUint16(e[0x40:], uint16(2*len(u)+2))
		e[0x42] = typ
		e[0x43] = 1
		le.PutUint32(e[0x44:], left)
		le.PutUint32(e[0x48:], right)
		le.PutUint32(e[0x4C:], child)
		le.PutUint32(e[0x74:], uint32(start))
		le.PutUint64(e[0x78:], uint64(size))
	}
	entry(0, "Root Entry", 5, noStream, noStream, 1, endChain, 0)
	entry(1, "FileHeader", 2, 2, noStream, noStream, fhStart, len(fileHeader))
	entry(2, "BodyText", 1, noStream, noStream, 3, 0, 0)
	entry(3, "Section0", 2, noStream, noStream, noStream, secStart, len(section))
	out := append([]byte{}, hdr...)
	fatBytes := make([]byte, sec)
	for i, v := range fat {
		le.PutUint32(fatBytes[4*i:], v)
	}
	out = append(out, fatBytes...)
	out = append(out, dir...)
	for _, s := range [][]byte{fileHeader, section} {
		b := append([]byte{}, s...)
		if r := len(b) % sec; r != 0 {
			b = append(b, make([]byte, sec-r)...)
		}
		out = append(out, b...)
	}
	return out
}
