package importer

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"

	"github.com/hwhang0917/local-eml/internal/parser"
	"github.com/hwhang0917/local-eml/internal/store"
)

// Data repairs for rows stored before some derived field existed. Every one
// needs the blob re-parsed, so Repair finds what each row is missing first
// and then parses each blob once, on several cores, however many repairs
// that row needs. All are safe to interrupt: an unfinished run simply
// repeats on the next start.
//
// The first three are one-time repairs gated on PRAGMA user_version, so they
// run once per database. The rest are query-driven: their queries only find
// rows still missing the data, so once done they cost one cheap query per
// start, and a row whose blob was unreadable gets another chance next time.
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

// repairKind is one repair, as a bit so a row can need several.
type repairKind uint16

const (
	repairAttachmentCount repairKind = 1 << iota
	repairThreadID
	repairRisk
	repairAttachmentList
	repairZips
	repairSecretScan
	repairCJK
	repairFold
	repairSignature

	repairAll = repairAttachmentCount | repairThreadID | repairRisk |
		repairAttachmentList | repairZips | repairSecretScan | repairCJK | repairFold |
		repairSignature
)

// RepairCounts says how many rows (zips, for Zips) each repair changed.
type RepairCounts struct {
	AttachmentCounts int // attachment_count corrected
	ThreadIDs        int // thread_id derived
	Risk             int // phishing heuristics run
	AttachmentLists  int // attachments recorded
	Zips             int // zip file lists read
	SecretScans      int // scanned for secrets
	CJK              int // Chinese/Japanese text indexed
	Fold             int // accent-folded words indexed
	Signatures       int // looked at for a PGP or S/MIME signature
}

// Total is the number of changes across all repairs.
func (c RepairCounts) Total() int {
	return c.AttachmentCounts + c.ThreadIDs + c.Risk + c.AttachmentLists + c.Zips + c.SecretScans + c.CJK + c.Fold +
		c.Signatures
}

// Repair runs every startup repair that has work to do, parsing each blob
// that needs any of them once.
func (im *Importer) Repair(ctx context.Context) (RepairCounts, error) {
	return im.repair(ctx, repairAll)
}

// BackfillAttachmentCounts re-counts attachments for rows counted before
// inline images stopped counting.
func (im *Importer) BackfillAttachmentCounts(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairAttachmentCount)
	return c.AttachmentCounts, err
}

// BackfillThreadIDs derives thread_id for rows that have none yet.
func (im *Importer) BackfillThreadIDs(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairThreadID)
	return c.ThreadIDs, err
}

// BackfillRisk runs the phishing heuristics over rows never assessed.
func (im *Importer) BackfillRisk(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairRisk)
	return c.Risk, err
}

// BackfillAttachments records the attachments of rows imported before the
// attachments table existed.
func (im *Importer) BackfillAttachments(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairAttachmentList)
	return c.AttachmentLists, err
}

// BackfillZipEntries indexes the files inside zip attachments recorded
// before zip contents were indexed. Each zip is marked when read
// (unreadable ones too).
func (im *Importer) BackfillZipEntries(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairZips)
	return c.Zips, err
}

// BackfillSecretScan scans for secrets every row imported before secret
// masking existed, or scanned by an older rule set (see store/secrets.go).
// An unreadable blob is skipped, and stays unsearchable by text for AI
// agents until it can be read.
func (im *Importer) BackfillSecretScan(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairSecretScan)
	return c.SecretScans, err
}

// BackfillCJK indexes the Chinese and Japanese text of rows imported before
// the CJK index existed (see store/cjk.go). An unreadable blob is skipped and
// tried again on the next start.
func (im *Importer) BackfillCJK(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairCJK)
	return c.CJK, err
}

// BackfillFold indexes the accent-folded words of rows imported before the
// fold index existed (see store/fold.go). An unreadable blob is skipped and
// tried again on the next start.
func (im *Importer) BackfillFold(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairFold)
	return c.Fold, err
}

// BackfillSignatures records which rows imported before signed mail was
// recognised carry a PGP or S/MIME signature. An unreadable blob is skipped
// and tried again on the next start.
func (im *Importer) BackfillSignatures(ctx context.Context) (int, error) {
	c, err := im.repair(ctx, repairSignature)
	return c.Signatures, err
}

// repairParse is parser.Parse, swappable so tests can count parses.
var repairParse = parser.Parse

// repairRow is one stored message and everything it is missing.
type repairRow struct {
	id              int64
	sha             string
	kinds           repairKind
	attachmentCount int   // recorded count, for repairAttachmentCount
	zips            []int // attachment indexes, for repairZips

	parsed *parser.Parsed // nil when the blob is missing or unparseable
}

// repair runs the repairs in kinds. Rows are parsed by importWorkers
// goroutines and written by this one, so the database still sees a single
// writer.
func (im *Importer) repair(ctx context.Context, kinds repairKind) (RepairCounts, error) {
	var c RepairCounts
	rows, version, err := im.repairsDue(ctx, kinds)
	if err != nil || ctx.Err() != nil {
		return c, firstErr(err, ctx.Err())
	}
	if len(rows) > 0 {
		err = im.runRepairs(ctx, rows, &c)
	}
	if err == nil && version > 0 {
		err = im.Store.SetUserVersion(ctx, version)
	}
	return c, err
}

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// repairsDue lists the rows that need any of kinds, in id order, and the
// user_version to record once they are done (0 when no gated repair ran).
func (im *Importer) repairsDue(ctx context.Context, kinds repairKind) ([]*repairRow, int, error) {
	byID := map[int64]*repairRow{}
	need := func(id int64, sha string, k repairKind) *repairRow {
		r := byID[id]
		if r == nil {
			r = &repairRow{id: id, sha: sha}
			byID[id] = r
		}
		r.kinds |= k
		return r
	}
	v, err := im.Store.UserVersion(ctx)
	if err != nil {
		return nil, 0, err
	}
	version := 0
	gated := func(k repairKind, at int) bool {
		if kinds&k == 0 || v >= at {
			return false
		}
		version = max(version, at)
		return true
	}
	addRows := func(k repairKind, list func(context.Context) ([]store.BackfillRow, error)) error {
		rs, err := list(ctx)
		for _, r := range rs {
			need(r.ID, r.SHA256, k)
		}
		return err
	}

	if gated(repairAttachmentCount, attachmentCountVersion) {
		rs, err := im.Store.ListEmailAttachmentCounts(ctx)
		if err != nil {
			return nil, 0, err
		}
		for _, r := range rs {
			need(r.ID, r.SHA256, repairAttachmentCount).attachmentCount = r.AttachmentCount
		}
	}
	if gated(repairThreadID, threadIDVersion) {
		if err := addRows(repairThreadID, im.Store.ListEmailsMissingThreadID); err != nil {
			return nil, 0, err
		}
	}
	if gated(repairRisk, riskVersion) {
		if err := addRows(repairRisk, im.Store.ListEmailsMissingRisk); err != nil {
			return nil, 0, err
		}
	}
	if kinds&repairAttachmentList != 0 {
		if err := addRows(repairAttachmentList, im.Store.ListEmailsMissingAttachments); err != nil {
			return nil, 0, err
		}
	}
	if kinds&repairZips != 0 {
		// A row whose attachments are recorded by this pass is not listed
		// here, and needs no zip repair: its list is written with the zips.
		zs, err := im.Store.ListUnscannedZips(ctx)
		if err != nil {
			return nil, 0, err
		}
		for _, z := range zs {
			r := need(z.EmailID, z.SHA256, repairZips)
			r.zips = append(r.zips, z.Index)
		}
	}
	if kinds&repairSecretScan != 0 {
		if err := addRows(repairSecretScan, im.Store.ListEmailsNeedingSecretScan); err != nil {
			return nil, 0, err
		}
	}

	if kinds&repairCJK != 0 {
		if err := addRows(repairCJK, im.Store.ListEmailsMissingCJK); err != nil {
			return nil, 0, err
		}
	}
	if kinds&repairFold != 0 {
		if err := addRows(repairFold, im.Store.ListEmailsMissingFold); err != nil {
			return nil, 0, err
		}
	}
	if kinds&repairSignature != 0 {
		if err := addRows(repairSignature, im.Store.ListEmailsMissingSignature); err != nil {
			return nil, 0, err
		}
	}

	rows := make([]*repairRow, 0, len(byID))
	for _, r := range byID {
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(a, b *repairRow) int { return cmp.Compare(a.id, b.id) })
	return rows, version, nil
}

// runRepairs parses rows on importWorkers goroutines and applies each as it
// arrives. On a write error or cancel it stops handing out rows, lets the
// workers drain, and returns the error.
func (im *Importer) runRepairs(ctx context.Context, rows []*repairRow, c *RepairCounts) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	workers := max(importWorkers, 1)
	in := make(chan *repairRow)
	out := make(chan *repairRow, workers)
	go func() {
		defer close(in)
		for _, r := range rows {
			select {
			case in <- r:
			case <-ctx.Done():
				return
			}
		}
	}()
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := range in {
				r.parsed = im.parseForRepair(r.sha)
				out <- r
			}
		}()
	}
	go func() {
		wg.Wait()
		close(out)
	}()

	var err error
	for r := range out {
		if err != nil {
			continue // draining
		}
		if err = im.applyRepair(ctx, r, c); err != nil {
			cancel()
		}
		r.parsed = nil
	}
	return firstErr(err, ctx.Err())
}

// parseForRepair re-reads a stored message. A missing blob is the
// drift-repair flow's case and an unparseable one keeps whatever it has, so
// both give nil. A blob that panics the parser is logged and skipped: it
// would otherwise crash every start, since an unfinished pass repeats.
func (im *Importer) parseForRepair(sha string) (p *parser.Parsed) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("repair: parser panic", "sha256", sha, "panic", fmt.Sprint(rec))
			p = nil
		}
	}()
	f, err := os.Open(im.Paths.BlobFor(sha))
	if err != nil {
		return nil
	}
	defer f.Close()
	p, err = repairParse(f)
	if err != nil {
		return nil
	}
	return p
}

// applyRepair writes everything r was missing.
func (im *Importer) applyRepair(ctx context.Context, r *repairRow, c *RepairCounts) error {
	p := r.parsed
	if p == nil {
		return nil
	}
	st := im.Store
	if r.kinds&repairAttachmentCount != 0 && p.AttachmentCount != r.attachmentCount {
		if err := st.SetEmailAttachmentCount(ctx, r.id, p.AttachmentCount); err != nil {
			return err
		}
		c.AttachmentCounts++
	}
	if r.kinds&repairThreadID != 0 && p.ThreadID != "" {
		if err := st.SetEmailThreadID(ctx, r.id, p.ThreadID); err != nil {
			return err
		}
		c.ThreadIDs++
	}
	if r.kinds&repairRisk != 0 {
		if err := st.SetEmailRisk(ctx, r.id, p.Risk); err != nil {
			return err
		}
		c.Risk++
	}
	if r.kinds&repairAttachmentList != 0 && len(p.Attachments) > 0 {
		if err := st.SetEmailAttachments(ctx, r.id, attachmentMeta(p)); err != nil {
			return err
		}
		c.AttachmentLists++
	}
	for _, idx := range r.zips {
		z := &parser.Zip{} // gone from the message: mark it unreadable
		if idx < len(p.Attachments) && p.Attachments[idx].Zip != nil {
			z = p.Attachments[idx].Zip
		}
		if err := st.SetZipEntries(ctx, r.id, idx, zipMeta(z)); err != nil {
			return err
		}
		c.Zips++
	}
	if r.kinds&repairSecretScan != 0 {
		if err := st.SetSecretScan(ctx, r.id, p.BodyText); err != nil {
			return err
		}
		c.SecretScans++
	}
	if r.kinds&repairCJK != 0 {
		if err := st.SetCJKIndex(ctx, r.id, p.BodyText); err != nil {
			return err
		}
		c.CJK++
	}
	if r.kinds&repairFold != 0 {
		if err := st.SetFoldIndex(ctx, r.id, p.BodyText); err != nil {
			return err
		}
		c.Fold++
	}
	if r.kinds&repairSignature != 0 {
		if err := st.SetEmailSignature(ctx, r.id, p.Signature); err != nil {
			return err
		}
		c.Signatures++
	}
	return nil
}
