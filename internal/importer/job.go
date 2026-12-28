package importer

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/hwhang0917/local-eml/internal/store"
)

// Job drives one import or export: it owns the progress stream and the
// imports row for ID. The exporter embeds it so both share one lifecycle.
type Job struct {
	Importer *Importer
	Hub      *Hub
	Store    *store.Store
	ID       string
	Logger   *slog.Logger
}

// Log returns the job's logger, or the default one when none was set.
func (j *Job) Log() *slog.Logger {
	if j.Logger != nil {
		return j.Logger
	}
	return slog.Default()
}

func (j *Job) RunSource(ctx context.Context, src Source) {
	defer j.Hub.Close(j.ID)
	if c, ok := src.(io.Closer); ok {
		defer c.Close()
	}

	log := j.Log().With(slog.String("source", src.Label()))
	start := time.Now()
	log.Info("import job started")

	j.Publish(Event{Type: EventStep, Phase: "Scanning " + src.Label()})
	items, err := src.Scan(ctx)
	if err != nil {
		log.Error("source scan failed", slog.String("err", err.Error()))
		j.Fail("", err)
		return
	}

	total := len(items)
	log.Info("source scan complete", slog.Int("total", total))
	_ = j.Store.SetImportTotal(ctx, j.ID, total)
	j.Publish(Event{Type: EventStep, Phase: fmt.Sprintf("Importing %d emails", total), Total: total})

	var processed, duplicates, skipped, errs int
	cancelled := false
	folders := newFolderLinker(src, j.Store, log)
	for o := range j.pipeline(ctx, items, fetchConcurrency(src)) {
		if ctx.Err() != nil {
			cancelled = true
			j.drop(o)
			continue // drain, so no spooled file outlives the job
		}
		res, stopped := j.finishItem(ctx, o, total, folders)
		if stopped {
			cancelled = true
			continue
		}
		processed++
		switch {
		case res == nil:
			errs++
		case res.Duplicate:
			duplicates++
		case res.Blocked:
			skipped++
		}
	}
	if cancelled {
		log.Warn("import job cancelled",
			slog.Int("processed", processed), slog.Int("total", total))
		j.MarkCancelled(processed, total)
	} else {
		j.MarkDone(total)
	}

	log.Info("import job finished",
		slog.Int("processed", processed),
		slog.Int("duplicates", duplicates),
		slog.Int("skipped", skipped),
		slog.Int("errors", errs),
		slog.Int("total", total),
		slog.Duration("elapsed", time.Since(start)),
	)
}

// importWorkers is how many messages are parsed at once. Parsing is about
// two thirds of import time and each message is independent, so it scales
// with cores; four keeps the memory of messages in flight (each held whole
// while parsed) modest. A var so tests can change it.
var importWorkers = min(runtime.NumCPU(), 4)

// outcome is one item's result, delivered to the writer in item order.
type outcome struct {
	it   Item
	idx  int
	pr   prepared
	err  error
	done chan struct{} // closed once pr and err are set
}

// drop releases what an outcome holds without committing it.
func (j *Job) drop(o *outcome) {
	<-o.done
	o.pr.discard()
}

// ParallelFetcher is a Source whose items may be opened and read at the
// same time, such as objects in an S3 bucket. Other sources are read one
// item at a time, in order.
type ParallelFetcher interface {
	// FetchConcurrency is how many items may be downloaded at once.
	FetchConcurrency() int
}

// fetchConcurrency is how many items of src the pipeline reads at once.
func fetchConcurrency(src Source) int {
	if pf, ok := src.(ParallelFetcher); ok {
		return max(pf.FetchConcurrency(), 1)
	}
	return 1
}

// pipeline reads items (one at a time in order, unless the source allows
// more), parses up to importWorkers of them at once, and yields their
// outcomes in item order, so the single database writer and the progress
// stream see the same sequence as before. Only a few items per worker and
// fetcher are in flight; downloads go to disk, not memory.
func (j *Job) pipeline(ctx context.Context, items []Item, fetchers int) <-chan *outcome {
	workers := max(importWorkers, 1)
	fetchers = max(fetchers, 1)
	ordered := make(chan *outcome, 2*workers+fetchers)
	type task struct {
		o  *outcome
		sp spooled
	}
	fetch := make(chan *outcome)
	work := make(chan task)
	var fetchWG, parseWG sync.WaitGroup
	for w := 0; w < workers; w++ {
		parseWG.Add(1)
		go func() {
			defer parseWG.Done()
			for t := range work {
				t.o.pr, t.o.err = j.Importer.prepare(ctx, t.sp, t.o.it.Name)
				close(t.o.done)
			}
		}()
	}
	// With one fetcher, items are opened strictly in order: an IMAP
	// connection or an mbox file can only be read that way.
	for f := 0; f < fetchers; f++ {
		fetchWG.Add(1)
		go func() {
			defer fetchWG.Done()
			for o := range fetch {
				sp, err := j.spoolItem(ctx, o.it)
				if err != nil {
					o.err = err
					close(o.done)
					continue
				}
				work <- task{o: o, sp: sp}
			}
		}()
	}
	go func() {
		defer close(ordered)
		defer func() {
			close(fetch)
			fetchWG.Wait()
			close(work)
			parseWG.Wait()
		}()
		for i, it := range items {
			if ctx.Err() != nil {
				return
			}
			o := &outcome{it: it, idx: i + 1, done: make(chan struct{})}
			ordered <- o // blocks while the writer is behind: bounds work in flight
			fetch <- o
		}
	}()
	return ordered
}

// spoolItem opens one item and copies it next to the blobs.
func (j *Job) spoolItem(ctx context.Context, it Item) (spooled, error) {
	rc, err := it.Open(ctx)
	if err != nil {
		return spooled{}, err
	}
	defer rc.Close()
	return j.Importer.spool(rc)
}

// finishItem commits one outcome and records it. The result is nil for an
// item that failed. One that failed only because the job was cancelled is not
// recorded: stopped is true instead.
func (j *Job) finishItem(ctx context.Context, o *outcome, total int, folders *folderLinker) (res *Result, stopped bool) {
	<-o.done
	log := j.Log().With(slog.String("item", o.it.Name), slog.Int("idx", o.idx), slog.Int("total", total))
	err := o.err
	var folderID int64
	if err == nil {
		if !o.pr.blocked { // a skipped message must not leave an empty folder
			folderID = folders.folderID(context.WithoutCancel(ctx), o.it.Folder)
		}
		o.pr.row.FolderID = folderID
		res, err = j.Importer.commit(ctx, o.pr)
	}
	if err != nil && ctx.Err() != nil {
		return nil, true
	}
	if err != nil {
		log.Warn("item import failed", slog.String("err", err.Error()))
		j.RecordItemError(ctx, o.it.Name, err, o.idx, total)
		return nil, false
	}
	if res.Blocked {
		j.recordSkipped(context.WithoutCancel(ctx), o.it.Name, res.SHA256, o.idx, total)
		return res, false
	}
	// The row is in, so count and file it even if the job was cancelled meanwhile.
	if res.Duplicate {
		folders.linkDuplicate(context.WithoutCancel(ctx), folderID, res.SHA256)
	}
	j.RecordItem(context.WithoutCancel(ctx), o.it.Name, res.SHA256, res.Duplicate, o.idx, total)
	log.Debug("item processed",
		slog.String("sha256", res.SHA256), slog.Bool("duplicate", res.Duplicate))
	return res, false
}

// RecordItem counts one processed item and streams it.
func (j *Job) RecordItem(ctx context.Context, name, sha string, duplicate bool, idx, total int) {
	dup := 0
	if duplicate {
		dup = 1
	}
	_ = j.Store.IncImportCounters(ctx, j.ID, 1, dup, 0)
	j.Publish(Event{Type: EventItem, Path: name, SHA256: sha,
		Duplicate: duplicate, Processed: idx, Total: total})
}

// recordSkipped counts one item left out because it is blocked and streams it.
func (j *Job) recordSkipped(ctx context.Context, name, sha string, idx, total int) {
	_ = j.Store.IncImportSkipped(ctx, j.ID)
	j.Publish(Event{Type: EventItem, Path: name, SHA256: sha,
		Skipped: true, Processed: idx, Total: total})
}

// RecordItemError counts one failed item, keeps its message for the error
// list and streams it.
func (j *Job) RecordItemError(ctx context.Context, name string, cause error, idx, total int) {
	_ = j.Store.RecordImportError(ctx, j.ID, name, cause.Error())
	_ = j.Store.IncImportCounters(ctx, j.ID, 1, 0, 1)
	j.Publish(Event{Type: EventItem, Path: name, Message: cause.Error(),
		Processed: idx, Total: total})
}

// Terminal writes use a fresh context: the job's own ctx is already cancelled
// when the user aborted, but the final state still has to be recorded.

// Fail ends the job before its items ran, e.g. when the source cannot be
// listed. phase names where it stopped and may be empty.
func (j *Job) Fail(phase string, cause error) {
	_ = j.Store.UpdateImportStatus(context.Background(), j.ID, store.ImportError)
	j.Publish(Event{Type: EventError, Phase: phase, Message: cause.Error()})
}

// MarkCancelled records a user abort after processed of total items.
func (j *Job) MarkCancelled(processed, total int) {
	j.Publish(Event{Type: EventStep, Phase: "Cancelled"})
	_ = j.Store.UpdateImportStatus(context.Background(), j.ID, store.ImportError)
	j.Publish(Event{Type: EventError, Phase: "Cancelled",
		Message: "cancelled", Processed: processed, Total: total})
}

// MarkDone records a completed run.
func (j *Job) MarkDone(total int) {
	j.Publish(Event{Type: EventStep, Phase: "Finalizing"})
	_ = j.Store.UpdateImportStatus(context.Background(), j.ID, store.ImportDone)
	j.Publish(Event{Type: EventDone, Processed: total, Total: total})
}

// Publish streams ev to whoever is watching this job.
func (j *Job) Publish(ev Event) {
	j.Hub.Publish(j.ID, ev)
}

// IsEML reports whether name carries the .eml extension, case-insensitively.
func IsEML(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".eml")
}
