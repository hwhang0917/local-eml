package ziplist

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
	"time"

	"golang.org/x/text/encoding/korean"
)

type file struct {
	name    string
	body    string
	flags   uint16
	nonUTF8 bool
	extra   []byte
}

func build(t *testing.T, files []file) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Store, Flags: f.flags, NonUTF8: f.nonUTF8, Extra: f.extra}
		h.Modified = time.Date(2024, 3, 5, 14, 30, 0, 0, time.UTC)
		fw, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestListBasics(t *testing.T) {
	data := build(t, []file{
		{name: "docs/"},
		{name: "docs/report.pdf", body: "12345"},
		{name: "readme.txt", body: "hi"},
	})
	l, err := List(data)
	if err != nil {
		t.Fatal(err)
	}
	if l.Files != 2 || l.Dirs != 1 || l.TotalSize != 7 || l.Encrypted != 0 || l.Truncated {
		t.Fatalf("totals = %+v", l)
	}
	if len(l.Entries) != 3 || !l.Entries[0].Dir || l.Entries[1].Name != "docs/report.pdf" || l.Entries[1].Size != 5 {
		t.Fatalf("entries = %+v", l.Entries)
	}
	if got := l.Entries[1].Modified; got != "2024-03-05T14:30:00" {
		t.Errorf("modified = %q", got)
	}
}

func TestListEncryptedFlag(t *testing.T) {
	data := build(t, []file{{name: "secret.xlsx", body: "x", flags: 0x1}, {name: "open.txt", body: "y"}})
	l, err := List(data)
	if err != nil {
		t.Fatal(err)
	}
	if l.Encrypted != 1 || !l.Entries[0].Encrypted || l.Entries[1].Encrypted {
		t.Fatalf("encrypted = %d, entries %+v", l.Encrypted, l.Entries)
	}
}

func TestListKoreanLegacyNames(t *testing.T) {
	raw, err := korean.EUCKR.NewEncoder().String("견적서/2024 견적서.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	l, err := List(build(t, []file{{name: raw, body: "x", nonUTF8: true}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Entries[0].Name; got != "견적서/2024 견적서.xlsx" {
		t.Errorf("name = %q", got)
	}
}

func TestListJapaneseLegacyNames(t *testing.T) {
	// ｱ in Shift-JIS is a single byte 0xB1, which isn't valid CP949 on its
	// own; a lone byte at the end makes CP949 decoding fail.
	raw := "\x8c\xa9\x90\xcf\x8f\x91.pdf" // 見積書.pdf
	l, err := List(build(t, []file{{name: raw, body: "x", nonUTF8: true}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Entries[0].Name; got == "" || got == raw {
		t.Errorf("name = %q, want a decoded name", got)
	}
}

func TestListUnicodePathExtra(t *testing.T) {
	plain := "????.txt"
	utf := "보고서.txt"
	field := []byte{1}
	field = binary.LittleEndian.AppendUint32(field, crc32.ChecksumIEEE([]byte(plain)))
	field = append(field, utf...)
	extra := binary.LittleEndian.AppendUint16(nil, 0x7075)
	extra = binary.LittleEndian.AppendUint16(extra, uint16(len(field)))
	extra = append(extra, field...)
	l, err := List(build(t, []file{{name: plain, body: "x", extra: extra}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Entries[0].Name; got != utf {
		t.Errorf("name = %q, want %q", got, utf)
	}
}

func TestListNotZip(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("PK\x03\x04 truncated"), []byte("%PDF-1.4")} {
		if _, err := List(data); err != ErrNotZip {
			t.Errorf("List(%q) err = %v, want ErrNotZip", data, err)
		}
	}
}

func TestIsZip(t *testing.T) {
	cases := []struct {
		name, ct string
		want     bool
	}{
		{"a.zip", "application/octet-stream", true},
		{"A.ZIP", "", true},
		{"report.docx", "application/zip", false},
		{"noext", "application/x-zip-compressed", true},
		{"noext", "application/zip; name=x", true},
		{"photo.png", "image/png", false},
	}
	for _, c := range cases {
		if got := IsZip(c.name, c.ct); got != c.want {
			t.Errorf("IsZip(%q, %q) = %v", c.name, c.ct, got)
		}
	}
}
