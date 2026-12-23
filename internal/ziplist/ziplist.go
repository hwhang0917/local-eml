// Package ziplist reads the table of contents of a zip archive: entry names,
// sizes, dates and whether each entry is password-protected. Listing extracts
// nothing; only the central directory at the end of the file is parsed. Open
// decompresses a single file, in memory and up to a limit.
package ziplist

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// MaxEntries caps how many entries a listing returns. Totals still count
// every entry, so the UI can say how many were left out.
const MaxEntries = 5000

// ErrNotZip means the bytes have no readable zip central directory: not a
// zip, truncated, or damaged.
var ErrNotZip = errors.New("ziplist: not a readable zip archive")

type Entry struct {
	Name string `json:"name"`
	// Pos is the file's position among the archive's files, not counting
	// folders: what Open takes, since names can repeat. 0 for folders.
	Pos            int    `json:"pos"`
	Dir            bool   `json:"dir"`
	Size           uint64 `json:"size"`
	CompressedSize uint64 `json:"compressed_size"`
	// Modified is the wall-clock time stored in the archive, without a zone
	// ("2006-01-02T15:04:05"): zip's DOS timestamps carry none, so it is
	// shown as the sender's machine recorded it. Empty when unset.
	Modified  string `json:"modified,omitempty"`
	Encrypted bool   `json:"encrypted"`
	// ContentType is guessed from the name, as a zip records none.
	ContentType string `json:"content_type,omitempty"`
	// Openable says Open can be expected to read this file.
	Openable bool `json:"openable"`
}

type Listing struct {
	Entries []Entry `json:"entries"`
	// Files and Dirs count every entry, including any past MaxEntries.
	Files     int    `json:"files"`
	Dirs      int    `json:"dirs"`
	TotalSize uint64 `json:"total_size"`
	// Encrypted counts password-protected files.
	Encrypted int  `json:"encrypted"`
	Truncated bool `json:"truncated"`
}

// List parses the archive's central directory.
func List(data []byte) (*Listing, error) {
	zr, err := newReader(data)
	if err != nil {
		return nil, err
	}
	dec := legacyDecoder(zr.File)
	out := &Listing{Entries: []Entry{}}
	for _, f := range zr.File {
		name := entryName(f, dec)
		dir := isDir(f)
		enc := f.Flags&flagEncrypted != 0
		pos := out.Files
		if dir {
			out.Dirs++
		} else {
			out.Files++
			out.TotalSize += f.UncompressedSize64
			if enc {
				out.Encrypted++
			}
		}
		if len(out.Entries) >= MaxEntries {
			out.Truncated = true
			continue
		}
		e := Entry{
			Name:           name,
			Dir:            dir,
			Size:           f.UncompressedSize64,
			CompressedSize: f.CompressedSize64,
			Encrypted:      enc && !dir,
		}
		if !dir {
			e.Pos = pos
			e.ContentType = TypeByName(name)
			e.Openable = openErr(f) == nil
		}
		// 1980-01-01 is DOS time zero: what archivers write when they have
		// no date at all.
		if !f.Modified.IsZero() && f.Modified.After(time.Date(1980, 1, 1, 0, 0, 1, 0, time.UTC)) {
			e.Modified = f.Modified.Format("2006-01-02T15:04:05")
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}

// Names returns every entry's name as UTF-8, in archive order, decoding
// legacy code-page names the same way List does.
func Names(files []*zip.File) []string {
	dec := legacyDecoder(files)
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = entryName(f, dec)
	}
	return out
}

// entryName is the entry's name as UTF-8. Archives made on Korean or
// Japanese Windows (Explorer, older ALZip/Bandizip) store names in the
// system code page without the UTF-8 flag; 7-Zip and WinRAR add an
// Info-ZIP Unicode Path field holding the UTF-8 name, which wins.
func entryName(f *zip.File, dec *encoding.Decoder) string {
	if u, ok := unicodePath(f); ok {
		return u
	}
	if utf8.ValidString(f.Name) {
		return f.Name
	}
	if dec != nil {
		if s, err := dec.String(f.Name); err == nil && utf8.ValidString(s) {
			return s
		}
	}
	return strings.ToValidUTF8(f.Name, "�")
}

// unicodePath reads the Info-ZIP Unicode Path extra field (0x7075). It is
// only trusted when its CRC matches the plain name, as the spec says: a
// mismatch means some tool renamed the entry without updating the field.
func unicodePath(f *zip.File) (string, bool) {
	extra := f.Extra
	for len(extra) >= 4 {
		tag := binary.LittleEndian.Uint16(extra[0:2])
		size := int(binary.LittleEndian.Uint16(extra[2:4]))
		extra = extra[4:]
		if size > len(extra) {
			return "", false
		}
		field := extra[:size]
		extra = extra[size:]
		if tag != 0x7075 || len(field) < 5 || field[0] != 1 {
			continue
		}
		if binary.LittleEndian.Uint32(field[1:5]) != crc32.ChecksumIEEE([]byte(f.Name)) {
			continue
		}
		name := string(field[5:])
		if name != "" && utf8.ValidString(name) {
			return name, true
		}
	}
	return "", false
}

// legacyDecoder picks the code page that decodes every non-UTF-8 name in the
// archive cleanly, trying Korean first (this app's main audience), then
// Japanese and Simplified Chinese. It returns nil when no name needs one.
func legacyDecoder(files []*zip.File) *encoding.Decoder {
	var legacy []string
	for _, f := range files {
		if !utf8.ValidString(f.Name) {
			legacy = append(legacy, f.Name)
		}
	}
	if len(legacy) == 0 {
		return nil
	}
	for _, enc := range []encoding.Encoding{korean.EUCKR, japanese.ShiftJIS, simplifiedchinese.GBK} {
		if decodesAll(enc, legacy) {
			return enc.NewDecoder()
		}
	}
	return nil
}

func decodesAll(enc encoding.Encoding, names []string) bool {
	for _, n := range names {
		s, err := enc.NewDecoder().String(n)
		if err != nil || strings.ContainsRune(s, utf8.RuneError) {
			return false
		}
	}
	return true
}

// IsZip reports whether an attachment should be read as a zip archive. The
// extension wins over the declared type, as elsewhere: mailers label zips
// application/octet-stream all the time. Office files and HWPX are zips too,
// but their "entries" are internal XML parts nobody wants listed.
func IsZip(filename, contentType string) bool {
	name := strings.ToLower(filename)
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[i+1:] == "zip"
	}
	ct := strings.ToLower(contentType)
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	ct = strings.TrimSpace(ct)
	return ct == "application/zip" || ct == "application/x-zip-compressed" || ct == "application/x-zip"
}
