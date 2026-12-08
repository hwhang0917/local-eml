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
