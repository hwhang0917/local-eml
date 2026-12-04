package importer

import (
	"context"
	"os"

	"github.com/jhillyerd/enmime"

	"github.com/hwhang0917/local-eml/internal/parser"
)

// One-time data repairs that need the blobs re-parsed, each gated on PRAGMA
// user_version so it runs once per database. All are safe to interrupt: an
// unfinished run simply repeats on the next start.
const (
	// attachmentCountVersion marks the re-count of attachment_count after
	// inline cid: images stopped counting as attachments.
	attachmentCountVersion = 1
	// threadIDVersion marks the derivation of thread_id for rows imported
	// before conversations existed.
	threadIDVersion = 2
	// riskVersion marks the phishing assessment of rows imported before the
	// heuristics existed.
	riskVersion = 3
)

// BackfillAttachmentCounts re-parses every stored blob whose recorded
// attachment count predates the inline/attachment split and rewrites the two
// derived columns.
func (im *Importer) BackfillAttachmentCounts(ctx context.Context) (int, error) {
	if due, err := im.due(ctx, attachmentCountVersion); !due {
		return 0, err
	}
	rows, err := im.Store.ListEmailAttachmentCounts(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return updated, err
		}
		parsed, ok := im.parseBlob(r.SHA256)
		if !ok || parsed.AttachmentCount == r.AttachmentCount {
			continue
		}
		if err := im.Store.SetEmailAttachmentCount(ctx, r.ID, parsed.AttachmentCount); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, im.Store.SetUserVersion(ctx, attachmentCountVersion)
}

// BackfillThreadIDs re-parses blobs for rows that have no thread_id yet and
// writes the derived key.
func (im *Importer) BackfillThreadIDs(ctx context.Context) (int, error) {
	if due, err := im.due(ctx, threadIDVersion); !due {
		return 0, err
	}
	rows, err := im.Store.ListEmailsMissingThreadID(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return updated, err
		}
		parsed, ok := im.parseBlob(r.SHA256)
		if !ok || parsed.ThreadID == "" {
			continue // nothing to derive a thread from
		}
		if err := im.Store.SetEmailThreadID(ctx, r.ID, parsed.ThreadID); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, im.Store.SetUserVersion(ctx, threadIDVersion)
}

// BackfillRisk runs the phishing heuristics over every row that has never
// been assessed (risk IS NULL).
func (im *Importer) BackfillRisk(ctx context.Context) (int, error) {
	if due, err := im.due(ctx, riskVersion); !due {
		return 0, err
	}
	rows, err := im.Store.ListEmailsMissingRisk(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return updated, err
		}
		parsed, ok := im.parseBlob(r.SHA256)
		if !ok {
			continue
		}
		if err := im.Store.SetEmailRisk(ctx, r.ID, parsed.Risk); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, im.Store.SetUserVersion(ctx, riskVersion)
}

// BackfillAttachments records the attachments of rows imported before the
// attachments table existed. It is not gated on user_version: the query only
// finds rows still missing theirs, so once done it costs one cheap query per
// start, and a row whose blob was unreadable gets another chance next time.
func (im *Importer) BackfillAttachments(ctx context.Context) (int, error) {
	rows, err := im.Store.ListEmailsMissingAttachments(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return updated, err
		}
		parsed, ok := im.parseBlob(r.SHA256)
		if !ok || len(parsed.Attachments) == 0 {
			continue
		}
		if err := im.Store.SetEmailAttachments(ctx, r.ID, attachmentMeta(parsed)); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

// BackfillZipEntries indexes the files inside zip attachments recorded
// before zip contents were indexed. Like BackfillAttachments it is
// query-driven: each zip is marked when read (unreadable ones too), so a
// finished run leaves nothing for the next start.
func (im *Importer) BackfillZipEntries(ctx context.Context) (int, error) {
	rows, err := im.Store.ListUnscannedZips(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for i := 0; i < len(rows); {
		if err := ctx.Err(); err != nil {
			return updated, err
		}
		// One parse per message, however many zips it carries.
		j := i
		for j < len(rows) && rows[j].EmailID == rows[i].EmailID {
			j++
		}
		env, ok := im.openBlob(rows[i].SHA256)
		for _, r := range rows[i:j] {
			z := &parser.Zip{}
			if ok && r.Index < len(env.Attachments) {
				a := env.Attachments[r.Index]
				if got := parser.ZipOf(a.FileName, a.ContentType, a.Content); got != nil {
					z = got
				}
			} else if !ok {
				continue // missing blob: leave it for drift repair
			}
			if err := im.Store.SetZipEntries(ctx, r.EmailID, r.Index, zipMeta(z)); err != nil {
				return updated, err
			}
			updated++
		}
		i = j
	}
	return updated, nil
}

// BackfillSecretScan scans for secrets every row imported before secret
// masking existed, or scanned by an older rule set (see store/secrets.go).
// Query-driven like BackfillAttachments: a finished run leaves nothing for
// the next start. An unreadable blob is skipped, and stays unsearchable by
// text for AI agents until it can be read.
func (im *Importer) BackfillSecretScan(ctx context.Context) (int, error) {
	rows, err := im.Store.ListEmailsNeedingSecretScan(ctx)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return updated, err
		}
		parsed, ok := im.parseBlob(r.SHA256)
		if !ok {
			continue
		}
		if err := im.Store.SetSecretScan(ctx, r.ID, parsed.BodyText); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

// openBlob re-reads a stored message as an envelope, for repairs that need
// attachment bytes.
func (im *Importer) openBlob(sha string) (*enmime.Envelope, bool) {
	f, err := os.Open(im.Paths.BlobFor(sha))
	if err != nil {
		return nil, false
	}
	defer f.Close()
	env, err := parser.Open(f)
	if err != nil {
		return nil, false
	}
	return env, true
}

// due reports whether the repair tagged version has not run on this database.
func (im *Importer) due(ctx context.Context, version int) (bool, error) {
	v, err := im.Store.UserVersion(ctx)
	if err != nil {
		return false, err
	}
	return v < version, nil
}

// parseBlob re-reads a stored message. A missing blob is the drift-repair
// flow's case and an unparseable one keeps whatever it has, so both report
// false rather than an error.
func (im *Importer) parseBlob(sha string) (*parser.Parsed, bool) {
	f, err := os.Open(im.Paths.BlobFor(sha))
	if err != nil {
		return nil, false
	}
	defer f.Close()
	parsed, err := parser.Parse(f)
	if err != nil {
		return nil, false
	}
	return parsed, true
}
