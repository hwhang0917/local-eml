package ziplist

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"path"
	"strings"
)

// MaxFileSize is the largest file Open unpacks. A few KB of zip can expand to
// gigabytes, and these archives come from strangers.
const MaxFileSize = 50 << 20

const flagEncrypted = 0x1

var (
	ErrNoFile      = errors.New("ziplist: no such file in the archive")
	ErrEncrypted   = errors.New("ziplist: the file is password-protected")
	ErrTooLarge    = errors.New("ziplist: the file is too large to unpack")
	ErrUnsupported = errors.New("ziplist: the file uses an unsupported compression method")
)

// File is one file inside an archive, being decompressed as it is read.
type File struct {
	io.ReadCloser
	// Name is the base name, without the folders.
	Name        string
	ContentType string
}

// Open starts reading the file at pos (see Entry.Pos). Nothing is written to
// disk. A read fails with ErrTooLarge past MaxFileSize whatever size the
// archive claims, and with another error when the data is damaged, so the
// file is only good once a read has returned io.EOF.
func Open(data []byte, pos int) (*File, error) {
	zr, err := newReader(data)
	if err != nil {
		return nil, err
	}
	f := fileAt(zr.File, pos)
	if f == nil {
		return nil, ErrNoFile
	}
	if err := openErr(f); err != nil {
		return nil, err
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	name := entryName(f, legacyDecoder(zr.File))
	return &File{
		ReadCloser:  &limitedReader{rc: rc, left: MaxFileSize},
		Name:        path.Base(strings.ReplaceAll(name, `\`, "/")),
		ContentType: TypeByName(name),
	}, nil
}

func newReader(data []byte) (*zip.Reader, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	// Names like "../x" are fine: nothing is written to disk.
	if zr == nil || (err != nil && !errors.Is(err, zip.ErrInsecurePath)) {
		return nil, ErrNotZip
	}
	return zr, nil
}

func fileAt(files []*zip.File, pos int) *zip.File {
	if pos < 0 {
		return nil
	}
	for _, f := range files {
		if isDir(f) {
			continue
		}
		if pos == 0 {
			return f
		}
		pos--
	}
	return nil
}

func isDir(f *zip.File) bool {
	return strings.HasSuffix(f.Name, "/") || f.FileInfo().IsDir()
}

// openErr is why the archive's table of contents already rules a file out.
func openErr(f *zip.File) error {
	switch {
	case f.Flags&flagEncrypted != 0:
		return ErrEncrypted
	case f.UncompressedSize64 > MaxFileSize:
		return ErrTooLarge
	case f.Method != zip.Store && f.Method != zip.Deflate:
		return ErrUnsupported
	}
	return nil
}

// limitedReader fails, rather than ending quietly, past its limit: a file cut
// short must not look complete.
type limitedReader struct {
	rc   io.ReadCloser
	left int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if int64(len(p)) > l.left+1 {
		p = p[:l.left+1]
	}
	n, err := l.rc.Read(p)
	if int64(n) > l.left {
		n = int(l.left)
		l.left = 0
		return n, ErrTooLarge
	}
	l.left -= int64(n)
	return n, err
}

func (l *limitedReader) Close() error { return l.rc.Close() }

// types are the ones the app previews by type rather than by name. The
// system's own table (mime.TypeByExtension) differs between machines, so it
// is not used.
var types = map[string]string{
	"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "jfif": "image/jpeg",
	"gif": "image/gif", "webp": "image/webp", "bmp": "image/bmp", "avif": "image/avif",
	"ico": "image/x-icon", "svg": "image/svg+xml", "heic": "image/heic", "heif": "image/heif",
	"tif": "image/tiff", "tiff": "image/tiff",
	"pdf": "application/pdf",
	"txt": "text/plain", "log": "text/plain",
	"mp3": "audio/mpeg", "m4a": "audio/mp4", "wav": "audio/wav", "ogg": "audio/ogg",
	"oga": "audio/ogg", "opus": "audio/ogg", "flac": "audio/flac", "aac": "audio/aac",
	"mp4": "video/mp4", "m4v": "video/mp4", "mov": "video/quicktime", "webm": "video/webm",
}

// TypeByName guesses a content type from a file name's extension.
func TypeByName(name string) string {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	if t, ok := types[ext]; ok {
		return t
	}
	return "application/octet-stream"
}
