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
	// Blocked says the message was left out: it was deleted earlier with
	// "don't bring back" (store.EmailBlocked).
	Blocked bool  `json:"blocked,omitempty"`
	EmailID int64 `json:"email_id,omitempty"`
}

func (im *Importer) ImportReader(ctx context.Context, r io.Reader, originalName string) (*Result, error) {
	sp, err := im.spool(r)
	if err != nil {
		return nil, err
	}
	pr, err := im.prepare(ctx, sp, originalName)
	if err != nil {
		return nil, err
	}
	return im.commit(ctx, pr)
}

// An import goes through three steps, which Job.RunSource runs as a
// pipeline: spool reads the item (in item order, since a source such as an
// IMAP connection or an mbox file can only be read one item at a time),
// prepare parses it (the expensive part, about two thirds of import time, so
// it runs on several cores), and commit moves the blob into place and writes
// the row (one writer, in item order).

// spooled is one message copied into the blob folder under a temporary
// name, with its hash. Exactly one of prepare or discard must follow.
type spooled struct {
	path string
	sha  string
	size int64
}

// spool copies r into a temporary file next to the blobs, hashing it on the
// way, so the message is read once and can later be renamed into place
// rather than copied again. The name doesn't end in .eml, so a library
// resync never mistakes a leftover for a message.
func (im *Importer) spool(r io.Reader) (spooled, error) {
	tmp, err := os.CreateTemp(im.Paths.EML, ".spool-*")
	if err != nil {
		return spooled{}, fmt.Errorf("tempfile: %w", err)
	}
	h := sha256.New()
	// One byte past the cap tells an oversized item apart from an exact fit.
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(r, MaxMessageBytes+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > MaxMessageBytes {
		err = ErrMessageTooLarge
	} else if err != nil {
		err = fmt.Errorf("buffer: %w", err)
	}
	if err != nil {
		os.Remove(tmp.Name())
		return spooled{}, err
	}
	return spooled{path: tmp.Name(), sha: hex.EncodeToString(h.Sum(nil)), size: n}, nil
}

// discard drops a spooled message that won't be prepared.
func (sp spooled) discard() {
	if sp.path != "" {
		_ = os.Remove(sp.path)
	}
}

// known reports whether a message needs no import: it is already in the
// library, or blocked from it.
func (im *Importer) known(ctx context.Context, sha string) (duplicate, blocked bool, err error) {
	if duplicate, err = im.Store.EmailExists(ctx, sha); err != nil || duplicate {
		return duplicate, false, err
	}
	blocked, err = im.Store.EmailBlocked(ctx, sha)
	return false, blocked, err
}

// prepared is a parsed message ready for commit. A duplicate or blocked one
// carries only its hash.
type prepared struct {
	sha       string
	duplicate bool
	blocked   bool
	row       store.EmailRow
	// spool is a flushed copy of the message that commit moves to the blob
	// path; empty when the caller has already put the blob in place.
	spool string
	// created says this import put the blob in place, so a failed insert
	// removes it; a blob that was already there belongs to another row.
	created bool
}

// discard drops what a prepared message holds without committing it.
func (pr prepared) discard() {
	if pr.spool != "" {
		_ = os.Remove(pr.spool)
	}
}

// prepare parses a spooled message and flushes it to disk. It is safe to run
// on several messages at once: the blob is placed later, by commit, which
// runs one message at a time, so two copies of one message in a batch can't
// race for the same blob path.
func (im *Importer) prepare(ctx context.Context, sp spooled, originalName string) (pr prepared, err error) {
	defer func() {
		if err != nil || pr.duplicate || pr.blocked {
			sp.discard()
		}
	}()
	duplicate, blocked, err := im.known(ctx, sp.sha)
	if err != nil {
		return prepared{}, fmt.Errorf("dup check: %w", err)
	}
	if duplicate || blocked {
		return prepared{sha: sp.sha, duplicate: duplicate, blocked: blocked}, nil
	}
	f, err := os.Open(sp.path)
	if err != nil {
		return prepared{}, err
	}
	parsed, err := parser.Parse(f)
	f.Close()
	if err != nil {
		return prepared{}, fmt.Errorf("parse: %w", err)
	}
	// Flushed here, in parallel, so a power cut can't leave an empty blob
	// under a real message's name once commit renames it.
	if err := syncFile(sp.path); err != nil {
		return prepared{}, fmt.Errorf("blob write: %w", err)
	}
	return prepared{sha: sp.sha, row: emailRow(sp.sha, originalName, sp.size, parsed), spool: sp.path}, nil
}

// commit puts a prepared message's blob in place and inserts its row. It
// always consumes pr. Not safe to run concurrently.
func (im *Importer) commit(ctx context.Context, pr prepared) (*Result, error) {
	defer pr.discard() // a no-op once renamed
	if pr.duplicate || pr.blocked {
		return &Result{SHA256: pr.sha, Duplicate: pr.duplicate, Blocked: pr.blocked}, nil
	}
	if pr.spool != "" {
		blobPath := im.Paths.BlobFor(pr.sha)
		if _, err := os.Stat(blobPath); err != nil {
			if err := os.Rename(pr.spool, blobPath); err != nil {
				return nil, fmt.Errorf("blob write: %w", err)
			}
			pr.created = true
		}
	}
	id, err := im.Store.InsertEmail(ctx, pr.row)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return &Result{SHA256: pr.sha, Duplicate: true}, nil
		}
		if pr.created {
			_ = os.Remove(im.Paths.BlobFor(pr.sha))
		}
		return nil, fmt.Errorf("insert: %w", err)
	}
	return &Result{SHA256: pr.sha, EmailID: id}, nil
}

// syncFile flushes a file to disk before it is renamed into place, so a
// power cut can't leave an empty blob under a real message's name.
func syncFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// ImportFile imports a message that is already a file, such as a blob the
// database lost track of. The file is copied, never moved.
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

	duplicate, blocked, err := im.known(ctx, sum)
	if err != nil {
		return nil, fmt.Errorf("dup check: %w", err)
	}
	if duplicate || blocked {
		return &Result{SHA256: sum, Duplicate: duplicate, Blocked: blocked}, nil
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
	_, statErr := os.Stat(blobPath)
	if err := atomicCopy(srcPath, blobPath); err != nil {
		return nil, fmt.Errorf("blob write: %w", err)
	}
	return im.commit(ctx, prepared{sha: sum, row: emailRow(sum, originalName, info.Size(), parsed),
		created: statErr != nil})
}

// emailRow builds the database row for a parsed message.
func emailRow(sha, originalName string, size int64, parsed *parser.Parsed) store.EmailRow {
	return store.EmailRow{
		Email: store.Email{
			SHA256:          sha,
			Filename:        originalName,
			Subject:         parsed.Subject,
			FromAddr:        parsed.From,
			ToAddrs:         parsed.To,
			CcAddrs:         parsed.Cc,
			MessageID:       parsed.MessageID,
			ThreadID:        parsed.ThreadID,
			SentAt:          parsed.Date,
			ReceivedAt:      time.Now(),
			SizeBytes:       size,
			HasAttachments:  parsed.AttachmentCount > 0,
			AttachmentCount: parsed.AttachmentCount,
			Risk:            parsed.Risk,
			Signature:       parsed.Signature,
		},
		BodyText:    parsed.BodyText,
		Attachments: attachmentMeta(parsed),
	}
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
