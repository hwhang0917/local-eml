package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/store"
)

// Every entry must come back byte for byte, also when compressors are
// reused from the pool across entries and across zips.
func TestZipEntriesRoundTripWithPooledCompressors(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	var files [][]byte
	for i := 0; i < 30; i++ {
		b := make([]byte, 1+rng.Intn(200_000))
		for j := range b {
			b[j] = "ABCDEFGHabcdefgh0123456789+/\r\n"[rng.Intn(30)]
		}
		files = append(files, b)
	}
	for round := 0; round < 2; round++ {
		var buf bytes.Buffer
		zw := newZipWriter(&buf)
		for i, b := range files {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%02d.eml", i), Method: zip.Deflate})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(b); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		for i, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, files[i]) {
				t.Fatalf("round %d: %s differs after round trip", round, f.Name)
			}
		}
	}
}

// slowFakeS3 delays every upload and records how many overlap.
type slowFakeS3 struct {
	*fakeS3
	delay     time.Duration
	inFlight  atomic.Int32
	maxFlight atomic.Int32
}

func (f *slowFakeS3) PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	n := f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	for {
		m := f.maxFlight.Load()
		if n <= m || f.maxFlight.CompareAndSwap(m, n) {
			break
		}
	}
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return f.fakeS3.PutObject(ctx, in, opts...)
}

func manyRows(n int) []store.EmailRow {
	rows := make([]store.EmailRow, n)
	for i := range rows {
		rows[i] = entry(fmt.Sprintf("%08x", i+1), fmt.Sprintf("m%d.eml", i))
	}
	return rows
}

// An S3 export uploads several emails at once, still reports them in order,
// and uploads the database snapshot only after every email.
func TestS3ExportUploadsInParallelInOrder(t *testing.T) {
	rows := manyRows(40)
	exp, hub, id := newExporterFixture(t, rows)
	fake := &slowFakeS3{fakeS3: newFakeS3(), delay: 20 * time.Millisecond}
	job := exp.NewS3Job(id, importer.S3Config{Bucket: "b", Prefix: "out/"})
	job.newClient = func(context.Context, importer.S3Config) (s3UploadAPI, error) { return fake, nil }

	events, unsub := hub.Subscribe(id)
	defer unsub()
	got := make(chan []importer.Event, 1)
	go func() {
		var evs []importer.Event
		for ev := range events {
			if ev.Type == importer.EventItem {
				evs = append(evs, ev)
			}
		}
		got <- evs
	}()
	start := time.Now()
	job.Run(context.Background())
	elapsed := time.Since(start)

	evs := <-got
	if len(evs) != len(rows) {
		t.Fatalf("%d item events, want %d", len(evs), len(rows))
	}
	for i, ev := range evs {
		if ev.Processed != i+1 {
			t.Fatalf("event %d has processed=%d: out of order", i, ev.Processed)
		}
	}
	if m := fake.maxFlight.Load(); m < 2 || m > int32(s3UploadConcurrency) {
		t.Errorf("max concurrent uploads = %d, want 2..%d", m, s3UploadConcurrency)
	}
	// One at a time would take 40 × 20 ms = 800 ms.
	if elapsed > 600*time.Millisecond {
		t.Errorf("export took %v: uploads did not overlap", elapsed)
	}
	keys := emlKeys(t, fake.put, "out/") // the snapshot must be last
	if len(keys) != len(rows) {
		t.Errorf("uploaded %d emails, want %d", len(keys), len(rows))
	}
	imp, err := exp.Store.GetImport(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Status != "done" || imp.Processed != len(rows) || imp.Errors != 0 {
		t.Errorf("job = %+v", imp)
	}
}

// Cancelling mid-export stops new uploads, counts none as failed and skips
// the database snapshot.
func TestS3ExportCancelStopsCleanly(t *testing.T) {
	rows := manyRows(200)
	exp, _, id := newExporterFixture(t, rows)
	fake := &slowFakeS3{fakeS3: newFakeS3(), delay: 10 * time.Millisecond}
	job := exp.NewS3Job(id, importer.S3Config{Bucket: "b", Prefix: "out/"})
	job.newClient = func(context.Context, importer.S3Config) (s3UploadAPI, error) { return fake, nil }
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	job.Run(ctx)

	imp, err := exp.Store.GetImport(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Status == "done" {
		t.Fatal("export finished despite the cancel")
	}
	if imp.Errors != 0 {
		t.Errorf("errors = %d: uploads stopped by the cancel were counted as failures", imp.Errors)
	}
	if imp.Processed != len(fake.put) {
		t.Errorf("processed = %d, but %d uploads finished", imp.Processed, len(fake.put))
	}
	for _, k := range fake.put {
		if k == "out/"+DBObjectName {
			t.Error("database snapshot uploaded after a cancel")
		}
	}
	if inflight := fake.inFlight.Load(); inflight != 0 {
		t.Errorf("%d uploads still running after Run returned", inflight)
	}
}

// slowCopies wraps copyFile with a delay and records overlapping copies.
func slowCopies(t *testing.T, delay time.Duration) (maxFlight *atomic.Int32) {
	t.Helper()
	var inFlight atomic.Int32
	maxFlight = new(atomic.Int32)
	old := copyFile
	copyFile = func(src, dst string) error {
		n := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			m := maxFlight.Load()
			if n <= m || maxFlight.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(delay)
		return old(src, dst)
	}
	t.Cleanup(func() { copyFile = old })
	return maxFlight
}

// A backup copies several messages at once, copies each one intact, and
// counts a message whose file is missing as failed without stopping.
func TestBackupCopiesInParallel(t *testing.T) {
	rows := manyRows(60)
	exp, _, _ := newExporterFixture(t, rows)
	for i, r := range rows {
		if err := os.WriteFile(exp.Paths.BlobFor(r.SHA256), []byte(fmt.Sprintf("message %d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(exp.Paths.BlobFor(rows[7].SHA256)); err != nil {
		t.Fatal(err)
	}
	maxFlight := slowCopies(t, 10*time.Millisecond)
	dir := filepath.Join(t.TempDir(), "backup")

	start := time.Now()
	res, err := exp.BackupToFolder(context.Background(), dir, nil)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if res.Added != 59 || res.Failed != 1 || res.Total != 60 {
		t.Fatalf("result %+v, want 59 added, 1 failed", res)
	}
	for i, r := range rows {
		got, err := os.ReadFile(filepath.Join(dir, BackupEmailsDir, r.SHA256+".eml"))
		if i == 7 {
			if err == nil {
				t.Error("missing message produced a backup file")
			}
			continue
		}
		if err != nil || string(got) != fmt.Sprintf("message %d", i) {
			t.Fatalf("message %d: %q, %v", i, got, err)
		}
	}
	if m := maxFlight.Load(); m < 2 || m > int32(backupWorkers) {
		t.Errorf("max concurrent copies = %d, want 2..%d", m, backupWorkers)
	}
	// One at a time, the 59 slowed copies can't take less than 590 ms, so
	// anything shorter proves they overlapped. A fixed budget below that
	// (it was 400 ms) failed on loaded CI runners where the parallel run
	// itself took 415 ms.
	if serial := 59 * 10 * time.Millisecond; elapsed >= serial {
		t.Errorf("backup took %v, no faster than %v one at a time: copies did not overlap", elapsed, serial)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, BackupEmailsDir, "*.tmp")); len(left) > 0 {
		t.Errorf("temp files left: %v", left)
	}
}

// Cancelling a backup stops new copies, leaves no partial files and keeps
// the old database snapshot.
func TestBackupCancelLeavesNoPartialFiles(t *testing.T) {
	rows := manyRows(300)
	exp, _, _ := newExporterFixture(t, rows)
	slowCopies(t, 5*time.Millisecond)
	dir := filepath.Join(t.TempDir(), "backup")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Cancel once some copies have finished, not after a fixed time: on a
	// slow -race runner the setup before the first copy can outlast a timer.
	var copied atomic.Int32
	slow := copyFile
	copyFile = func(src, dst string) error {
		err := slow(src, dst)
		if copied.Add(1) == 20 {
			cancel()
		}
		return err
	}
	t.Cleanup(func() { copyFile = slow })

	res, err := exp.BackupToFolder(ctx, dir, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if res.Added == 0 || res.Added >= len(rows) {
		t.Fatalf("added %d of %d: cancel came too early or had no effect", res.Added, len(rows))
	}
	files, _ := filepath.Glob(filepath.Join(dir, BackupEmailsDir, "*.eml"))
	if len(files) != res.Added {
		t.Errorf("%d files but %d reported added", len(files), res.Added)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, BackupEmailsDir, "*.tmp")); len(left) > 0 {
		t.Errorf("temp files left: %v", left)
	}
	if _, err := os.Stat(filepath.Join(dir, DBObjectName)); err == nil {
		t.Error("database snapshot written by a cancelled backup")
	}
}
