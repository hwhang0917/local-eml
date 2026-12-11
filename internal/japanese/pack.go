package japanese

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/hwhang0917/local-eml/internal/netguard"
)

// The pack is the IPA dictionary as kagome-dict publishes it, fetched from
// that project's tagged source on GitHub and checked against the SHA-256 of
// the same file in the Go module (github.com/ikawaha/kagome-dict/ipa
// v1.2.7). The URL names a tag, so the bytes never change; a new dictionary
// is a new file name, URL and hash.
const (
	PackVersion = "ipa-1.2.7"
	PackURL     = "https://raw.githubusercontent.com/ikawaha/kagome-dict/ipa/v1.2.7/ipa/ipa.dict"
	PackSHA256  = "19bacdfe1a33ba50054d77192f062f1696089a48a9d8e20863b716ff4af6adf3"
	PackSize    = 11691526
)

// packFile is the pack's name inside the packs folder.
const packFile = "japanese-" + PackVersion + ".dict"

// downloadTimeout bounds the whole download, slow connections included.
const downloadTimeout = 15 * time.Minute

// Path is where the pack lives inside dir.
func Path(dir string) string { return filepath.Join(dir, packFile) }

// Installed reports whether dir holds the pack. The hash was checked before
// the file got its name, so the size is enough here.
func Installed(dir string) bool {
	fi, err := os.Stat(Path(dir))
	return err == nil && fi.Mode().IsRegular() && fi.Size() == PackSize
}

// Download fetches the pack into dir, calling progress with the bytes
// received so far. The file only takes its final name once its size and
// SHA-256 match, so an interrupted or tampered download never looks
// installed. Offline mode refuses it, like every other outbound request.
func Download(ctx context.Context, dir string, progress func(got int64)) error {
	return download(ctx, PackURL, PackSHA256, PackSize, dir, progress)
}

func download(ctx context.Context, url, sum string, size int64, dir string, progress func(int64)) error {
	if err := netguard.Check(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "local-eml-packs")
	res, err := netguard.Client(downloadTimeout).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, res.Status)
	}
	f, err := os.CreateTemp(dir, ".pack-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // a no-op once renamed
	h := sha256.New()
	w := io.MultiWriter(f, h, &progressWriter{fn: progress})
	n, err := io.Copy(w, io.LimitReader(res.Body, size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("download is %d bytes, want %d", n, size)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		return fmt.Errorf("checksum mismatch: got %s, want %s", got, sum)
	}
	return os.Rename(tmp, Path(dir))
}

type progressWriter struct {
	n  int64
	fn func(int64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if p.fn != nil {
		p.fn(p.n)
	}
	return len(b), nil
}

// Remove deletes the pack and any half-finished download from dir.
func Remove(dir string) error {
	err := os.Remove(Path(dir))
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if tmps, _ := filepath.Glob(filepath.Join(dir, ".pack-*")); tmps != nil {
		for _, t := range tmps {
			_ = os.Remove(t)
		}
	}
	return err
}
