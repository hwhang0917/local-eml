package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

func withWorkers(t *testing.T, n int) {
	t.Helper()
	old := importWorkers
	importWorkers = n
	t.Cleanup(func() { importWorkers = old })
}

func emlNumbered(i int) string {
	return fmt.Sprintf("From: a@example.com\r\nTo: b@example.com\r\nSubject: msg %d\r\n\r\nbody %d\r\n", i, i)
}

func textItem(name, body string) Item {
	return Item{Name: name, Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(body)), nil
	}}
}

// blobDirState lists the blob folder: real blobs and leftover spool files.
func blobDirState(t *testing.T, dir string) (blobs, spools int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".spool-") {
			spools++
		} else if !e.IsDir() {
			blobs++
		}
	}
	return blobs, spools
}

// Progress events must keep item order even though items are parsed in
// parallel, and in-batch copies, oversized and unreadable items must be
// reported as they were before the pipeline.
func TestRunSourcePipelineKeepsOrderAndOutcomes(t *testing.T) {
	for _, workers := range []int{1, 4} {
		t.Run(fmt.Sprintf("workers=%d", workers), func(t *testing.T) {
			withWorkers(t, workers)
			st := newTestStore(t)
			im := &Importer{Store: st, Paths: newTestPaths(t)}
			hub := NewHub()
			ctx := context.Background()
			if err := st.CreateImport(ctx, importStub("imp")); err != nil {
				t.Fatal(err)
			}

			var items []Item
			for i := 0; i < 40; i++ {
				items = append(items, textItem(fmt.Sprintf("m%02d.eml", i), emlNumbered(i)))
			}
			items = append(items,
				textItem("copy-of-m03.eml", emlNumbered(3)),
				Item{Name: "huge.eml", Open: func(context.Context) (io.ReadCloser, error) {
					return io.NopCloser(&repeatReader{r: strings.NewReader(minimalEML), src: minimalEML}), nil
				}},
				Item{Name: "broken.eml", Open: func(context.Context) (io.ReadCloser, error) {
					return nil, errors.New("boom")
				}},
				textItem("copy-of-m39.eml", emlNumbered(39)),
			)

			events, unsub := hub.Subscribe("imp")
			defer unsub()
			got := make(chan []Event, 1)
			go func() {
				var evs []Event
				for ev := range events {
					if ev.Type == EventItem {
						evs = append(evs, ev)
						if len(evs) == len(items) {
							break
						}
					}
				}
				got <- evs
			}()

			job := &Job{Importer: im, Hub: hub, Store: st, ID: "imp"}
			job.RunSource(ctx, stubSource{label: "stub", items: items})

			evs := <-got
			for i, ev := range evs {
				if ev.Path != items[i].Name || ev.Processed != i+1 {
					t.Fatalf("event %d = %s (%d), want %s (%d)", i, ev.Path, ev.Processed, items[i].Name, i+1)
				}
			}
			byName := map[string]Event{}
			for _, ev := range evs {
				byName[ev.Path] = ev
			}
			for _, name := range []string{"copy-of-m03.eml", "copy-of-m39.eml"} {
				if !byName[name].Duplicate {
					t.Errorf("%s not reported as duplicate", name)
				}
			}
			if msg := byName["huge.eml"].Message; !strings.Contains(msg, ErrMessageTooLarge.Error()) {
				t.Errorf("huge.eml message = %q", msg)
			}
			if msg := byName["broken.eml"].Message; msg != "boom" {
				t.Errorf("broken.eml message = %q", msg)
			}

			imp, err := st.GetImport(ctx, "imp")
			if err != nil {
				t.Fatal(err)
			}
			if imp.Status != "done" || imp.Processed != len(items) || imp.Duplicates != 2 || imp.Errors != 2 {
				t.Errorf("import = %+v", imp)
			}
			blobs, spools := blobDirState(t, im.Paths.EML)
			if blobs != 40 || spools != 0 {
				t.Errorf("blobs=%d spools=%d, want 40 and 0", blobs, spools)
			}
		})
	}
}

// Cancelling mid-import must leave no spool files and no blob without a row.
func TestRunSourcePipelineCancelLeavesNoStrays(t *testing.T) {
	withWorkers(t, 4)
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := st.CreateImport(ctx, importStub("imp")); err != nil {
		t.Fatal(err)
	}
	var opened atomic.Int32
	var items []Item
	for i := 0; i < 200; i++ {
		body := emlNumbered(i)
		items = append(items, Item{Name: fmt.Sprintf("m%03d.eml", i), Open: func(context.Context) (io.ReadCloser, error) {
			if opened.Add(1) == 20 {
				cancel()
			}
			return io.NopCloser(strings.NewReader(body)), nil
		}})
	}
	job := &Job{Importer: im, Hub: NewHub(), Store: st, ID: "imp"}
	job.RunSource(ctx, stubSource{label: "stub", items: items})

	imp, err := st.GetImport(context.Background(), "imp")
	if err != nil {
		t.Fatal(err)
	}
	if imp.Status != "error" { // how a cancelled import is stored
		t.Fatalf("status = %q, want error", imp.Status)
	}
	if imp.Errors != 0 {
		t.Errorf("errors = %d: items stopped by the cancel were counted as failures", imp.Errors)
	}
	if imp.Processed >= len(items) {
		t.Fatalf("processed = %d, cancel had no effect", imp.Processed)
	}
	blobs, spools := blobDirState(t, im.Paths.EML)
	if spools != 0 {
		t.Errorf("%d spool files left behind", spools)
	}
	var rows int
	for _, it := range items {
		rc, _ := it.Open(context.Background())
		sp, err := im.spool(rc)
		if err != nil {
			t.Fatal(err)
		}
		sp.discard()
		if ok, _ := st.EmailExists(context.Background(), sp.sha); ok {
			rows++
		}
	}
	if blobs != rows {
		t.Errorf("blobs = %d but rows = %d: blobs without rows (or rows without blobs)", blobs, rows)
	}
}

// slowS3 serves objects with a delay and records how many GETs overlap.
type slowS3 struct {
	fakeS3
	delay     time.Duration
	inFlight  atomic.Int32
	maxFlight atomic.Int32
}

func (f *slowS3) GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	n := f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	for {
		m := f.maxFlight.Load()
		if n <= m || f.maxFlight.CompareAndSwap(m, n) {
			break
		}
	}
	time.Sleep(f.delay)
	return f.fakeS3.GetObject(ctx, in, opts...)
}

// trackOpens wraps items to record how many are open at once.
func trackOpens(items []Item, inFlight, maxFlight *atomic.Int32) []Item {
	out := make([]Item, len(items))
	for i, it := range items {
		open := it.Open
		out[i] = Item{Name: it.Name, Open: func(ctx context.Context) (io.ReadCloser, error) {
			n := inFlight.Add(1)
			defer inFlight.Add(-1)
			for {
				m := maxFlight.Load()
				if n <= m || maxFlight.CompareAndSwap(m, n) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			return open(ctx)
		}}
	}
	return out
}

// An S3 import downloads several objects at once but still reports and
// stores them in listing order.
func TestRunSourceS3DownloadsInParallelInOrder(t *testing.T) {
	withWorkers(t, 2)
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	hub := NewHub()
	ctx := context.Background()
	if err := st.CreateImport(ctx, importStub("imp")); err != nil {
		t.Fatal(err)
	}
	fake := &slowS3{delay: 50 * time.Millisecond, fakeS3: fakeS3{objects: map[string]string{}}}
	var contents []types.Object
	for i := 0; i < 40; i++ {
		key := fmt.Sprintf("mail/m%02d.eml", i)
		fake.objects[key] = emlNumbered(i)
		contents = append(contents, types.Object{Key: aws.String(key)})
	}
	fake.pages = []*s3.ListObjectsV2Output{{Contents: contents}}
	src := &s3Source{cfg: S3Config{Bucket: "bkt"}, client: fake}

	events, unsub := hub.Subscribe("imp")
	defer unsub()
	got := make(chan []string, 1)
	go func() {
		var names []string
		for ev := range events {
			if ev.Type == EventItem {
				names = append(names, ev.Path)
			}
		}
		got <- names
	}()

	start := time.Now()
	job := &Job{Importer: im, Hub: hub, Store: st, ID: "imp"}
	job.RunSource(ctx, src)
	elapsed := time.Since(start)

	names := <-got
	if len(names) != 40 {
		t.Fatalf("%d item events, want 40", len(names))
	}
	for i, n := range names {
		if want := fmt.Sprintf("mail/m%02d.eml", i); n != want {
			t.Fatalf("event %d = %s, want %s", i, n, want)
		}
	}
	if m := fake.maxFlight.Load(); m < 2 || m > int32(s3FetchConcurrency) {
		t.Errorf("max concurrent GETs = %d, want 2..%d", m, s3FetchConcurrency)
	}
	// One at a time would take 40 × 50 ms = 2 s. The delay is long next to
	// the per-message commit (about 12 ms under -race), so the bound tests
	// download overlap and not how fast the CI runner writes SQLite.
	if elapsed > 1500*time.Millisecond {
		t.Errorf("import took %v: downloads did not overlap", elapsed)
	}
	imp, err := st.GetImport(ctx, "imp")
	if err != nil {
		t.Fatal(err)
	}
	if imp.Status != "done" || imp.Processed != 40 || imp.Errors != 0 {
		t.Errorf("import = %+v", imp)
	}
	if blobs, spools := blobDirState(t, im.Paths.EML); blobs != 40 || spools != 0 {
		t.Errorf("blobs=%d spools=%d, want 40 and 0", blobs, spools)
	}
}

// Sources that don't allow it (IMAP, mbox, zip) are still opened one item
// at a time, even with several parse workers.
func TestRunSourceOpensSequentialSourcesOneAtATime(t *testing.T) {
	withWorkers(t, 4)
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	ctx := context.Background()
	if err := st.CreateImport(ctx, importStub("imp")); err != nil {
		t.Fatal(err)
	}
	var items []Item
	for i := 0; i < 30; i++ {
		items = append(items, textItem(fmt.Sprintf("m%02d.eml", i), emlNumbered(i)))
	}
	var inFlight, maxFlight atomic.Int32
	job := &Job{Importer: im, Hub: NewHub(), Store: st, ID: "imp"}
	job.RunSource(ctx, stubSource{label: "stub", items: trackOpens(items, &inFlight, &maxFlight)})
	if m := maxFlight.Load(); m != 1 {
		t.Errorf("max items open at once = %d, want 1", m)
	}
}

// Cancelling while several downloads are running leaves nothing behind.
func TestRunSourceS3CancelLeavesNoStrays(t *testing.T) {
	withWorkers(t, 2)
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := st.CreateImport(ctx, importStub("imp")); err != nil {
		t.Fatal(err)
	}
	fake := &slowS3{delay: 10 * time.Millisecond, fakeS3: fakeS3{objects: map[string]string{}}}
	var contents []types.Object
	for i := 0; i < 200; i++ {
		key := fmt.Sprintf("m%03d.eml", i)
		fake.objects[key] = emlNumbered(i)
		contents = append(contents, types.Object{Key: aws.String(key)})
	}
	fake.pages = []*s3.ListObjectsV2Output{{Contents: contents}}
	time.AfterFunc(60*time.Millisecond, cancel)
	job := &Job{Importer: im, Hub: NewHub(), Store: st, ID: "imp"}
	job.RunSource(ctx, &s3Source{cfg: S3Config{Bucket: "bkt"}, client: fake})

	imp, err := st.GetImport(context.Background(), "imp")
	if err != nil {
		t.Fatal(err)
	}
	if imp.Processed >= 200 {
		t.Fatalf("processed = %d, cancel had no effect", imp.Processed)
	}
	if imp.Errors != 0 {
		t.Errorf("errors = %d: items stopped by the cancel were counted as failures", imp.Errors)
	}
	blobs, spools := blobDirState(t, im.Paths.EML)
	if spools != 0 {
		t.Errorf("%d spool files left behind", spools)
	}
	rows := 0
	for key := range fake.objects {
		sp, err := im.spool(strings.NewReader(fake.objects[key]))
		if err != nil {
			t.Fatal(err)
		}
		sp.discard()
		if ok, _ := st.EmailExists(context.Background(), sp.sha); ok {
			rows++
		}
	}
	if blobs != rows || imp.Processed != rows {
		t.Errorf("blobs = %d, rows = %d, processed = %d", blobs, rows, imp.Processed)
	}
}
