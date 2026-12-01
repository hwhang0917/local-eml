package importer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/hwhang0917/local-eml/internal/parser"
	"github.com/hwhang0917/local-eml/internal/paths"
	"github.com/hwhang0917/local-eml/internal/store"
)

type Importer struct {
	Store *store.Store
	Paths paths.Paths
}

// MaxMessageBytes caps a single message. Every part of a message is held in
// memory while it is parsed, and an archive entry or a hostile server can
// claim to be any size, so the cap is what keeps one item from taking the
// process down. Mail servers reject messages well below this.
const MaxMessageBytes = 64 << 20

// ErrMessageTooLarge is reported for an item over MaxMessageBytes.
var ErrMessageTooLarge = fmt.Errorf("message exceeds %d MiB", MaxMessageBytes>>20)

type Result struct {
	SHA256    string `json:"sha256"`
	Duplicate bool   `json:"duplicate"`
	EmailID   int64  `json:"email_id,omitempty"`
}

func (im *Importer) ImportReader(ctx context.Context, r io.Reader, originalName string) (*Result, error) {
	tmp, err := os.CreateTemp("", "import-*.eml")
	if err != nil {
		return nil, fmt.Errorf("tempfile: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	// One byte past the cap tells an oversized item apart from an exact fit.
	n, err := io.Copy(tmp, io.LimitReader(r, MaxMessageBytes+1))
	if err != nil {
		tmp.Close()
		return nil, fmt.Errorf("buffer: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if n > MaxMessageBytes {
		return nil, ErrMessageTooLarge
	}
	return im.ImportFile(ctx, tmpName, originalName)
}

func (im *Importer) ImportFile(ctx context.Context, srcPath, originalName string) (*Result, error) {
	f, err := os.Open(srcPath)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	defer f.Close()

	sum, err := hashReader(f)
	if err != nil {
		return nil, fmt.Errorf("hash: %w", err)
	}

	exists, err := im.Store.EmailExists(ctx, sum)
	if err != nil {
		return nil, fmt.Errorf("dup check: %w", err)
	}
	if exists {
		return &Result{SHA256: sum, Duplicate: true}, nil
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	parsed, err := parser.Parse(f)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}

	blobPath := im.Paths.BlobFor(sum)
	if err := atomicCopy(srcPath, blobPath); err != nil {
		return nil, fmt.Errorf("blob write: %w", err)
	}

	row := store.EmailRow{
		Email: store.Email{
			SHA256:          sum,
			Filename:        originalName,
			Subject:         parsed.Subject,
			FromAddr:        parsed.From,
			ToAddrs:         parsed.To,
			CcAddrs:         parsed.Cc,
			MessageID:       parsed.MessageID,
			ThreadID:        parsed.ThreadID,
			SentAt:          parsed.Date,
			ReceivedAt:      time.Now(),
			SizeBytes:       info.Size(),
			HasAttachments:  parsed.AttachmentCount > 0,
			AttachmentCount: parsed.AttachmentCount,
			Risk:            parsed.Risk,
		},
		BodyText:    parsed.BodyText,
		Attachments: attachmentMeta(parsed),
	}
	id, err := im.Store.InsertEmail(ctx, row)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return &Result{SHA256: sum, Duplicate: true}, nil
		}
		_ = os.Remove(blobPath)
		return nil, fmt.Errorf("insert: %w", err)
	}
	return &Result{SHA256: sum, EmailID: id}, nil
}

// HashFile returns the hex SHA-256 of the file at path: the name its blob is
// stored under.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return hashReader(f)
}

func hashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// attachmentMeta converts the parser's view of the attachments into rows for
// the attachments table.
func attachmentMeta(p *parser.Parsed) []store.AttachmentMeta {
	out := make([]store.AttachmentMeta, 0, len(p.Attachments))
	for i, a := range p.Attachments {
		out = append(out, store.AttachmentMeta{
			Index: i, Filename: a.Filename, ContentType: a.ContentType, Size: a.Size,
			Zip: zipMeta(a.Zip),
		})
	}
	return out
}

func zipMeta(z *parser.Zip) *store.ZipMeta {
	if z == nil {
		return nil
	}
	m := &store.ZipMeta{Readable: z.Readable}
	for _, f := range z.Files {
		m.Entries = append(m.Entries, store.ZipEntry{Name: f.Name, Size: int64(f.Size), Encrypted: f.Encrypted})
	}
	return m
}

func atomicCopy(src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*.eml")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()

	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, dst)
}
