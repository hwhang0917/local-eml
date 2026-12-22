package ziplist

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func write(t *testing.T, build func(w *zip.Writer)) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	build(w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func add(t *testing.T, w *zip.Writer, name, body string) {
	t.Helper()
	f, err := w.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, body); err != nil {
		t.Fatal(err)
	}
}

func TestOpenByPosition(t *testing.T) {
	data := write(t, func(w *zip.Writer) {
		add(t, w, "docs/", "")
		add(t, w, "docs/a.txt", "first")
		add(t, w, "other/", "")
		add(t, w, "docs/a.txt", "second") // names can repeat
		add(t, w, "../../evil.PDF", "third")
	})
	l, err := List(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ body, name, ct string }{
		{"first", "a.txt", "text/plain"}, {"second", "a.txt", "text/plain"}, {"third", "evil.PDF", "application/pdf"},
	}
	n := 0
	for _, e := range l.Entries {
		if e.Dir {
			if e.Openable {
				t.Errorf("folder %q is openable", e.Name)
			}
			continue
		}
		if e.Pos != n || !e.Openable || e.ContentType != want[n].ct {
			t.Errorf("entry = %+v", e)
		}
		f, err := Open(data, e.Pos)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(f)
		f.Close()
		if err != nil || string(body) != want[n].body || f.Name != want[n].name || f.ContentType != want[n].ct {
			t.Errorf("file %d = %q %q %q, %v", n, body, f.Name, f.ContentType, err)
		}
		n++
	}
	for _, pos := range []int{-1, 3, 1 << 30} {
		if _, err := Open(data, pos); !errors.Is(err, ErrNoFile) {
			t.Errorf("Open(%d) = %v, want ErrNoFile", pos, err)
		}
	}
	if _, err := Open([]byte("nope"), 0); !errors.Is(err, ErrNotZip) {
		t.Errorf("not a zip: %v", err)
	}
}

func TestOpenRefuses(t *testing.T) {
	data := write(t, func(w *zip.Writer) {
		f, _ := w.CreateHeader(&zip.FileHeader{Name: "locked.txt", Flags: flagEncrypted})
		_, _ = io.WriteString(f, "x")
		_, _ = w.CreateRaw(&zip.FileHeader{Name: "lzma.txt", Method: 14})
		_, _ = w.CreateRaw(&zip.FileHeader{Name: "big.txt", Method: zip.Deflate, UncompressedSize64: MaxFileSize + 1})
	})
	for pos, want := range []error{ErrEncrypted, ErrUnsupported, ErrTooLarge} {
		if _, err := Open(data, pos); !errors.Is(err, want) {
			t.Errorf("Open(%d) = %v, want %v", pos, err, want)
		}
	}
	l, err := List(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range l.Entries {
		if e.Openable {
			t.Errorf("%q is openable", e.Name)
		}
	}
}

// A bomb that claims to be small is stopped by what it really expands to.
func TestOpenStopsLyingBomb(t *testing.T) {
	zeros := make([]byte, 1<<20)
	data := write(t, func(w *zip.Writer) {
		f, _ := w.Create("bomb.txt")
		for range MaxFileSize>>20 + 5 {
			_, _ = f.Write(zeros)
		}
	})
	// The uncompressed size sits 24 bytes into the central directory record.
	at := bytes.LastIndex(data, []byte("PK\x01\x02"))
	binary.LittleEndian.PutUint32(data[at+24:], 10)

	f, err := Open(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n, err := io.Copy(io.Discard, f)
	if err == nil {
		t.Fatal("a file larger than it claims read without an error")
	}
	if n > MaxFileSize {
		t.Errorf("read %d bytes, past the limit", n)
	}
}

func TestLimitedReader(t *testing.T) {
	read := func(size int, limit int64) (int, error) {
		r := &limitedReader{rc: io.NopCloser(bytes.NewReader(make([]byte, size))), left: limit}
		b, err := io.ReadAll(r)
		return len(b), err
	}
	if n, err := read(100, 100); n != 100 || err != nil {
		t.Errorf("at the limit: %d, %v", n, err)
	}
	if n, err := read(101, 100); n != 100 || !errors.Is(err, ErrTooLarge) {
		t.Errorf("past the limit: %d, %v", n, err)
	}
}

func TestOpenDamagedData(t *testing.T) {
	data := write(t, func(w *zip.Writer) {
		f, _ := w.CreateHeader(&zip.FileHeader{Name: "a.txt", Method: zip.Store})
		_, _ = io.WriteString(f, "hello world")
	})
	data[bytes.Index(data, []byte("hello"))] = 'j'
	f, err := Open(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := io.ReadAll(f); !errors.Is(err, zip.ErrChecksum) {
		t.Errorf("err = %v, want a checksum error", err)
	}
}
