package importer

import (
	"context"
	"io"
	"os"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

// A job skips blocked messages, counts them apart from duplicates and errors,
// and leaves neither files nor an empty folder behind.
func TestJobSkipsBlockedMessages(t *testing.T) {
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	ctx := context.Background()
	items := []Item{textItem("0.eml", emlNumbered(0)), textItem("1.eml", emlNumbered(1))}
	run := func(id string, items []Item, folder string) *store.Import {
		t.Helper()
		if err := st.CreateImport(ctx, importStub(id)); err != nil {
			t.Fatal(err)
		}
		for i := range items {
			items[i].Folder = folder
		}
		src := WithOrigin(stubSource{label: "stub", items: items}, FileOrigin(store.SourceMbox, id+".mbox"))
		(&Job{Importer: im, Hub: NewHub(), Store: st, ID: id}).RunSource(ctx, src)
		imp, err := st.GetImport(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return imp
	}
	run("first", items, "")

	sum, err := hashReader(mustOpen(t, items[0]))
	if err != nil {
		t.Fatal(err)
	}
	if deleted, err := st.DeleteEmailsBySHA(ctx, []string{sum}, true); err != nil || len(deleted) != 1 {
		t.Fatalf("delete: %v %v", deleted, err)
	}
	if err := os.Remove(im.Paths.BlobFor(sum)); err != nil {
		t.Fatal(err)
	}

	got := run("again", items, "")
	if got.Processed != 2 || got.Skipped != 1 || got.Duplicates != 1 || got.Errors != 0 {
		t.Fatalf("counters: %+v", got)
	}
	if blobs, spools := blobDirState(t, im.Paths.EML); blobs != 1 || spools != 0 {
		t.Fatalf("blobs=%d spools=%d, want 1 and 0", blobs, spools)
	}

	run("only-blocked", items[:1], "Old")
	var folders int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM folders WHERE path = 'Old'`).Scan(&folders); err != nil || folders != 0 {
		t.Fatalf("empty folder made for a skipped message: %d %v", folders, err)
	}
}

func mustOpen(t *testing.T, it Item) io.Reader {
	t.Helper()
	rc, err := it.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rc.Close() })
	return rc
}
