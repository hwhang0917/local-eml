package textextract

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// A PDF has no lines or words, only strings drawn at positions. The library's
// own GetPlainText breaks the line at every text object, which many programs
// start anew for each word, and it decodes some fonts wrongly. So this file
// walks the page itself: it follows the text position like a renderer would
// and turns the gaps between strings back into spaces, lines and paragraphs.

const (
	// pdfTimeout bounds the whole file. A hostile PDF can declare billions
	// of pages or nest forms to repeat one stream millions of times.
	pdfTimeout = 20 * time.Second
	// pdfMaxText stops a file that draws text without end.
	pdfMaxText = 32 << 20
	// pdfMaxForms is how deep forms (reusable page fragments) may nest.
	pdfMaxForms = 6
	// pdfMaxMissing stops after this many pages in a row that don't exist:
	// the page count is only a number the file claims.
	pdfMaxMissing = 100
	// pdfMaxCmap caps the entries of one font's character map.
	pdfMaxCmap = 1 << 17
)

// errPDFStop unwinds the content interpreter when a limit is hit.
var errPDFStop = errors.New("pdf: limit reached")

// pdfSections reads each page as a section. A page without text (a scan) is
// kept, with empty text, so the page numbers still add up.
func pdfSections(data []byte) (sections []Section, truncated bool, err error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		if strings.Contains(err.Error(), "encrypt") {
			return nil, false, ErrProtected
		}
		return nil, false, fmt.Errorf("not a valid PDF: %w", err)
	}
	d := &pdfDoc{fonts: map[string]*pdfFont{}, deadline: time.Now().Add(pdfTimeout)}
	missing := 0
	for i := 1; i <= r.NumPage(); i++ {
		if d.over() {
			return sections, true, nil
		}
		text, ok := d.page(r, i)
		if !ok {
			if missing++; missing > pdfMaxMissing {
				break
			}
			continue
		}
		missing = 0
		sections = append(sections, Section{Kind: KindPage, Number: i, Text: tidy(text)})
	}
	return sections, d.over(), nil
}

type pdfDoc struct {
	fonts    map[string]*pdfFont // by the font dictionary's own text
	deadline time.Time
	written  int
	ops      int
	stopped  bool
}

func (d *pdfDoc) over() bool {
	if !d.stopped && (d.written > pdfMaxText || time.Now().After(d.deadline)) {
		d.stopped = true
	}
	return d.stopped
}

// page returns one page's text, and false when there is no such page. A page
// that breaks the parser keeps what was read before the break.
func (d *pdfDoc) page(r *pdf.Reader, num int) (text string, ok bool) {
	w := &pdfWriter{doc: d}
	defer func() {
		if e := recover(); e != nil {
			text, ok = w.b.String(), true
		}
	}()
	p := r.Page(num)
	if p.V.IsNull() {
		return "", false
	}
	w.run(p.V.Key("Contents"), p.Resources(), newPDFState(), 0)
	return w.b.String(), true
}

// --- positions ---

// pdfMatrix is a PDF transform [a b c d e f].
type pdfMatrix [6]float64

var pdfIdent = pdfMatrix{1, 0, 0, 1, 0, 0}

func (m pdfMatrix) mul(n pdfMatrix) pdfMatrix {
	return pdfMatrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

type pdfState struct {
	ctm, tm, tlm       pdfMatrix
	font               *pdfFont
	size               float64
	charSpace, wordSpc float64
	scale, leading     float64
}

func newPDFState() pdfState {
	return pdfState{ctm: pdfIdent, tm: pdfIdent, tlm: pdfIdent, scale: 1}
}

func (g *pdfState) nextLine(tx, ty float64) {
	g.tlm = pdfMatrix{1, 0, 0, 1, tx, ty}.mul(g.tlm)
	g.tm = g.tlm
}

// pdfWriter collects a page's text, comparing where each string starts with
// where the one before it ended.
type pdfWriter struct {
	doc  *pdfDoc
	b    strings.Builder
	any  bool
	last rune
	x, y float64 // end of the previous string
}

func (w *pdfWriter) put(s string) {
	w.b.WriteString(s)
	w.last, _ = utf8.DecodeLastRuneInString(s)
	w.doc.written += len(s)
}

// show draws one string: it writes the text and moves the text position on.
func (w *pdfWriter) show(g *pdfState, raw string) {
	if g.font == nil {
		return
	}
	text, adv := g.font.decode(raw, g)
	trm := g.tm.mul(g.ctm)
	g.tm = pdfMatrix{1, 0, 0, 1, adv, 0}.mul(g.tm)
	if text == "" {
		return
	}
	end := g.tm.mul(g.ctm)
	size := math.Abs(g.size) * math.Hypot(trm[2], trm[3])
	if norm := math.Hypot(trm[0], trm[1]); w.any && norm > 0 && size > 0 {
		// The move since the last string, along the writing direction and
		// across it, in units of the font size.
		ux, uy := trm[0]/norm, trm[1]/norm
		dx, dy := trm[4]-w.x, trm[5]-w.y
		along, across := (dx*ux+dy*uy)/size, math.Abs(dx*uy-dy*ux)/size
		switch {
		case across > 1.9:
			w.put("\n\n")
		case across > 0.6:
			w.put("\n")
		case along > 2.5:
			if w.last != '\t' && w.last != '\n' {
				w.put("\t") // the next cell of a table
			}
		case along > 0.2 || along < -1:
			if w.last != ' ' && w.last != '\t' && w.last != '\n' && text[0] != ' ' {
				w.put(" ")
			}
		}
	}
	w.put(text)
	w.any, w.x, w.y = true, end[4], end[5]
}

// run interprets one content stream: a page, or a form drawn on it.
func (w *pdfWriter) run(strm, res pdf.Value, g pdfState, depth int) {
	var saved []pdfState
	pdf.Interpret(strm, func(stk *pdf.Stack, op string) {
		if w.doc.ops++; w.doc.ops%256 == 0 && w.doc.over() {
			panic(errPDFStop)
		}
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		num := func(i int) float64 {
			if i >= len(args) {
				return 0
			}
			return args[i].Float64()
		}
		switch op {
		case "q":
			if len(saved) < 1024 {
				saved = append(saved, g)
			}
		case "Q":
			if n := len(saved); n > 0 {
				g, saved = saved[n-1], saved[:n-1]
			}
		case "cm":
			g.ctm = pdfMatrix{num(0), num(1), num(2), num(3), num(4), num(5)}.mul(g.ctm)
		case "BT":
			g.tm, g.tlm = pdfIdent, pdfIdent
		case "Tm":
			g.tlm = pdfMatrix{num(0), num(1), num(2), num(3), num(4), num(5)}
			g.tm = g.tlm
		case "Td":
			g.nextLine(num(0), num(1))
		case "TD":
			g.leading = -num(1)
			g.nextLine(num(0), num(1))
		case "T*":
			g.nextLine(0, -g.leading)
		case "TL":
			g.leading = num(0)
		case "Tc":
			g.charSpace = num(0)
		case "Tw":
			g.wordSpc = num(0)
		case "Tz":
			g.scale = num(0) / 100
		case "Tf":
			if len(args) == 2 {
				g.font, g.size = w.doc.font(res.Key("Font").Key(args[0].Name())), num(1)
			}
		case "Tj":
			if len(args) > 0 {
				w.show(&g, args[0].RawString())
			}
		case "'":
			g.nextLine(0, -g.leading)
			if len(args) > 0 {
				w.show(&g, args[0].RawString())
			}
		case "\"":
			if len(args) == 3 {
				g.wordSpc, g.charSpace = num(0), num(1)
				g.nextLine(0, -g.leading)
				w.show(&g, args[2].RawString())
			}
		case "TJ":
			if len(args) == 0 {
				return
			}
			for i := 0; i < args[0].Len(); i++ {
				x := args[0].Index(i)
				if x.Kind() == pdf.String {
					w.show(&g, x.RawString())
				} else {
					tx := -x.Float64() / 1000 * g.size * g.scale
					g.tm = pdfMatrix{1, 0, 0, 1, tx, 0}.mul(g.tm)
				}
			}
		case "Do":
			if len(args) == 0 || depth >= pdfMaxForms {
				return
			}
			form := res.Key("XObject").Key(args[0].Name())
			if form.Key("Subtype").Name() == "Form" {
				w.form(form, res, g, depth+1)
			}
		}
	})
}

// form draws a form. One that can't be read is skipped, not the page with it.
func (w *pdfWriter) form(form, res pdf.Value, g pdfState, depth int) {
	defer func() {
		if e := recover(); e != nil && e == any(errPDFStop) {
			panic(e)
		}
	}()
	if m := form.Key("Matrix"); m.Len() == 6 {
		var fm pdfMatrix
		for i := range fm {
			fm[i] = m.Index(i).Float64()
		}
		g.ctm = fm.mul(g.ctm)
	}
	if own := form.Key("Resources"); !own.IsNull() {
		res = own
	}
	w.run(form, res, g, depth)
}

// --- fonts ---

// pdfFont turns the codes in a string into text and widths.
type pdfFont struct {
	wide      bool              // codes take two bytes (composite font)
	legacy    encoding.Encoding // a national encoding such as CP949, one or two bytes
	utf16     bool              // codes are UTF-16
	toUnicode map[uint32]string // the font's own code-to-text map
	table     [256]string       // text of one-byte codes missing from toUnicode
	widths    map[uint32]float64
	missing   float64 // width of codes not in widths
}

func (d *pdfDoc) font(v pdf.Value) *pdfFont {
	if v.IsNull() {
		return nil
	}
	// Pages usually share fonts under one name, but one name may also mean
	// different fonts on different pages, so the key is the font itself.
	key := v.String()
	f, ok := d.fonts[key]
	if !ok {
		f = loadPDFFont(v)
		d.fonts[key] = f
	}
	return f
}

func loadPDFFont(v pdf.Value) *pdfFont {
	f := &pdfFont{widths: map[uint32]float64{}, toUnicode: readToUnicode(v)}
	if v.Key("Subtype").Name() == "Type0" {
		f.loadComposite(v)
		return f
	}

	enc := (&pdf.Font{V: v}).Encoder()
	for i := range f.table {
		raw := string([]byte{byte(i)})
		s := enc.Decode(raw)
		if f.toUnicode != nil || (i >= 0x80 && (s == raw || s == string(rune(i)))) {
			// Not named by the font: the usual Western encoding. A code the
			// font's own map leaves out is read the same way.
			s = string(charmap.Windows1252.DecodeByte(byte(i)))
		}
		f.table[i] = s
	}

	// Type 3 fonts measure in their own units; the rest in 1/1000 em.
	unit := 0.001
	if m := v.Key("FontMatrix"); v.Key("Subtype").Name() == "Type3" && m.Len() == 6 {
		unit = math.Abs(m.Index(0).Float64())
	}
	widths, first := v.Key("Widths"), v.Key("FirstChar").Int64()
	for i := 0; i < min(widths.Len(), 256); i++ {
		f.widths[uint32(first)+uint32(i)] = widths.Index(i).Float64() * unit
	}
	f.missing = v.Key("FontDescriptor").Key("MissingWidth").Float64() * unit
	if len(f.widths) == 0 {
		f.standardWidths(v.Key("BaseFont").Name())
	}
	return f
}

// standardWidths fills in the fonts every PDF reader knows, which files may
// use without saying how wide their letters are.
func (f *pdfFont) standardWidths(name string) {
	f.missing = 0.55
	table := helveticaWidths
	switch {
	case strings.Contains(name, "Courier"):
		f.missing = 0.6
		return
	case strings.Contains(name, "Times"):
		table = timesWidths
	}
	for i, w := range table {
		f.widths[uint32(32+i)] = float64(w) / 1000
	}
}

func (f *pdfFont) loadComposite(v pdf.Value) {
	f.wide = true
	switch enc := v.Key("Encoding").Name(); {
	case strings.HasPrefix(enc, "KSC"):
		f.legacy = korean.EUCKR
	case strings.HasPrefix(enc, "90") || strings.HasPrefix(enc, "83pv"):
		f.legacy = japanese.ShiftJIS
	case strings.HasPrefix(enc, "EUC-"):
		f.legacy = japanese.EUCJP
	case strings.HasPrefix(enc, "GB"):
		f.legacy = simplifiedchinese.GBK
	case strings.HasPrefix(enc, "B5") || strings.HasPrefix(enc, "ETen"):
		f.legacy = traditionalchinese.Big5
	case strings.Contains(enc, "UCS2") || strings.Contains(enc, "UTF16"):
		f.utf16 = true
	}

	desc := v.Key("DescendantFonts").Index(0)
	f.missing = 1
	if dw := desc.Key("DW"); !dw.IsNull() {
		f.missing = dw.Float64() / 1000
	}
	if f.legacy != nil || f.utf16 {
		return // widths go by glyph number, which these codes aren't
	}
	// W is a list of "first [w w w]" and "first last w" entries.
	w := desc.Key("W")
	for i := 0; i+1 < w.Len(); {
		first := uint32(w.Index(i).Int64())
		if list := w.Index(i + 1); list.Kind() == pdf.Array {
			for j := 0; j < list.Len(); j++ {
				f.widths[first+uint32(j)] = list.Index(j).Float64() / 1000
			}
			i += 2
			continue
		}
		last, width := uint32(w.Index(i+1).Int64()), w.Index(i+2).Float64()/1000
		for c := first; c <= last && c <= 0xffff && c >= first; c++ {
			f.widths[c] = width
		}
		i += 3
	}
}

// codeLen is how many bytes the next code of raw takes.
func (f *pdfFont) codeLen(raw string) int {
	if !f.wide || len(raw) < 2 {
		return 1
	}
	if f.legacy != nil {
		c := raw[0]
		if c < 0x81 || (f.legacy == japanese.ShiftJIS && c >= 0xa0 && c < 0xe0) {
			return 1
		}
	}
	return 2
}

// decode returns a string's text and how far it moves the text position.
func (f *pdfFont) decode(raw string, g *pdfState) (string, float64) {
	var b strings.Builder
	adv := 0.0
	if f.utf16 && f.toUnicode == nil {
		b.WriteString(utf16BE(raw))
	}
	for len(raw) > 0 {
		n := f.codeLen(raw)
		code := uint32(raw[0])
		if n == 2 {
			code = code<<8 | uint32(raw[1])
		}
		s, ok := f.toUnicode[code]
		switch {
		case ok:
		case !f.wide:
			s = f.table[code]
		case f.legacy != nil:
			s, _ = f.legacy.NewDecoder().String(raw[:n])
		}
		for _, r := range s {
			// Fonts without a usable map yield control characters and
			// replacement marks. Leaving them out beats reading them out.
			if r == '\t' || r == '\n' || r == '\r' || r == 0xa0 {
				r = ' '
			}
			if r >= ' ' && r != 0x7f && r != utf8.RuneError && r != 0xad {
				b.WriteRune(r)
			}
		}
		w, ok := f.widths[code]
		if !ok {
			w = f.missing
			if f.legacy != nil && n == 1 {
				w = f.missing / 2
			}
		}
		adv += w*g.size + g.charSpace
		if n == 1 && code == ' ' {
			adv += g.wordSpc
		}
		raw = raw[n:]
	}
	return b.String(), adv * g.scale
}

func utf16BE(s string) string {
	u := make([]uint16, 0, len(s)/2)
	for i := 0; i+1 < len(s); i += 2 {
		u = append(u, uint16(s[i])<<8|uint16(s[i+1]))
	}
	return string(utf16.Decode(u))
}

// readToUnicode parses a font's ToUnicode map. It returns nil for a font
// without one, or with one that can't be read.
func readToUnicode(font pdf.Value) (m map[uint32]string) {
	v := font.Key("ToUnicode")
	if v.Kind() != pdf.Stream {
		return nil
	}
	defer func() {
		if e := recover(); e != nil && len(m) == 0 {
			m = nil
		}
	}()
	m = map[uint32]string{}
	code := func(s string) uint32 {
		n := uint32(0)
		for i := 0; i < len(s) && i < 4; i++ {
			n = n<<8 | uint32(s[i])
		}
		return n
	}
	set := func(c uint32, s string) {
		if len(m) >= pdfMaxCmap {
			panic(errPDFStop)
		}
		m[c] = s
	}
	pdf.Interpret(v, func(stk *pdf.Stack, op string) {
		switch op {
		case "findresource", "defineresource", "usecmap", "begincmap", "endcmap",
			"begincodespacerange", "endcodespacerange", "beginbfchar", "beginbfrange":
			for stk.Len() > 0 {
				stk.Pop()
			}
			if op == "findresource" {
				// "/CIDInit /ProcSet findresource begin" opens a dictionary to
				// define names in. Any will do; the font's is at hand.
				stk.Push(font)
			}
		case "endbfchar":
			for stk.Len() >= 2 {
				dst, src := stk.Pop().RawString(), stk.Pop().RawString()
				set(code(src), utf16BE(dst))
			}
		case "endbfrange":
			for stk.Len() >= 3 {
				dst, hi, lo := stk.Pop(), code(stk.Pop().RawString()), code(stk.Pop().RawString())
				if dst.Kind() == pdf.Array {
					for i := 0; i < dst.Len() && lo+uint32(i) <= hi; i++ {
						set(lo+uint32(i), utf16BE(dst.Index(i).RawString()))
					}
					continue
				}
				// Each next code is the next character: the last one counts up.
				runes := []rune(utf16BE(dst.RawString()))
				if len(runes) == 0 {
					continue
				}
				for c := lo; c <= hi && c >= lo; c++ {
					set(c, string(runes))
					runes[len(runes)-1]++
				}
			}
		}
	})
	if len(m) == 0 {
		return nil
	}
	return m
}

// Widths of the characters 32 to 126, in 1/1000 em, from Adobe's metrics.
var helveticaWidths = [95]uint16{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278,
	278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584,
	584, 556, 1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556,
	833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278,
	278, 278, 469, 556, 333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222,
	500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500,
	500, 334, 260, 334, 584,
}

var timesWidths = [95]uint16{
	250, 333, 408, 500, 500, 833, 778, 180, 333, 333, 500, 564, 250, 333, 250,
	278, 500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 278, 278, 564, 564,
	564, 444, 921, 722, 667, 667, 722, 611, 556, 722, 722, 333, 389, 722, 611,
	889, 722, 722, 556, 722, 667, 556, 611, 722, 722, 944, 722, 722, 611, 333,
	278, 333, 469, 500, 333, 444, 500, 444, 500, 444, 333, 500, 500, 278, 278,
	500, 278, 778, 500, 500, 500, 500, 333, 389, 278, 500, 500, 722, 500, 500,
	444, 480, 200, 480, 541,
}
