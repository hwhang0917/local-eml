package importer

import (
	"context"
	"io"
	"math/rand"
	"sync/atomic"
	"testing"

	"github.com/hwhang0917/local-eml/internal/parser"
	"github.com/hwhang0917/local-eml/internal/store"
)

// withRepairParse swaps the parser the repair pass uses for the test.
func withRepairParse(t *testing.T, f func(io.Reader) (*parser.Parsed, error)) {
	t.Helper()
	old := repairParse
	repairParse = f
	t.Cleanup(func() { repairParse = old })
}

// Every repair due at once still reads each blob once, and fills it all in.
func TestRepairParsesEachBlobOnce(t *testing.T) {
	ctx := context.Background()
	p := newTestPaths(t)
	st, err := store.Open(ctx, p.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	im := &Importer{Store: st, Paths: p}
	withWorkers(t, 3)

	rnd := rand.New(rand.NewSource(1))
	dir := t.TempDir()
	const n = 12 // includes zips at 0 and 10
	for i := range n {
		if _, err := im.ImportFile(ctx, writeEML(t, dir, "m.eml", benchEML(i, rnd)), "m.eml"); err != nil {
			t.Fatal(err)
		}
	}
	var snapshot struct{ attachments, zipped int }
	count := func(q string) int {
		var c int
		if err := st.DB.QueryRowContext(ctx, q).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	snapshot.attachments = count(`SELECT count(*) FROM attachments`)
	snapshot.zipped = count(`SELECT count(*) FROM attachments WHERE entry_count > 0`)
	if snapshot.zipped != 2 {
		t.Fatalf("fixture has %d indexed zips, want 2", snapshot.zipped)
	}

	// A database from before all of it existed.
	for _, q := range []string{
		`UPDATE emails SET thread_id = NULL, risk = NULL, secret_scan = NULL, cjk_indexed = NULL, fold_indexed = NULL`,
		`DELETE FROM attachments`,
		`PRAGMA user_version = 0`,
	} {
		if _, err := st.DB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var parses atomic.Int32
	withRepairParse(t, func(r io.Reader) (*parser.Parsed, error) {
		parses.Add(1)
		return parser.Parse(r)
	})

	c, err := im.Repair(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := parses.Load(); got != n {
		t.Errorf("parsed %d times for %d messages", got, n)
	}
	want := RepairCounts{ThreadIDs: n, Risk: n, AttachmentLists: n, SecretScans: n, CJK: n, Fold: n}
	if c != want {
		t.Errorf("counts = %+v, want %+v", c, want)
	}
	if got := count(`SELECT count(*) FROM emails WHERE thread_id IS NULL OR risk IS NULL OR secret_scan IS NULL`); got != 0 {
		t.Errorf("%d rows still missing data", got)
	}
	if got := count(`SELECT count(*) FROM attachments`); got != snapshot.attachments {
		t.Errorf("attachments = %d, want %d", got, snapshot.attachments)
	}
	if got := count(`SELECT count(*) FROM attachments WHERE entry_count > 0`); got != snapshot.zipped {
		t.Errorf("indexed zips = %d, want %d", got, snapshot.zipped)
	}
	if v, _ := st.UserVersion(ctx); v != riskVersion {
		t.Errorf("user_version = %d, want %d", v, riskVersion)
	}

	parses.Store(0)
	if c, err := im.Repair(ctx); err != nil || c.Total() != 0 || parses.Load() != 0 {
		t.Fatalf("second start = %+v, %v, %d parses; want nothing", c, err, parses.Load())
	}
}

// A blob that panics the parser is skipped instead of crashing the app, and
// the other rows are still repaired.
func TestRepairSurvivesParserPanic(t *testing.T) {
	ctx := context.Background()
	p := newTestPaths(t)
	st, err := store.Open(ctx, p.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	im := &Importer{Store: st, Paths: p}
	withWorkers(t, 2)
	rnd := rand.New(rand.NewSource(1))
	for i := range 4 {
		if _, err := im.ImportFile(ctx, writeEML(t, t.TempDir(), "m.eml", benchEML(i+1, rnd)), "m.eml"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE emails SET secret_scan = NULL`); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	withRepairParse(t, func(r io.Reader) (*parser.Parsed, error) {
		if calls.Add(1) == 1 {
			panic("bad blob")
		}
		return parser.Parse(r)
	})
	n, err := im.BackfillSecretScan(ctx)
	if err != nil || n != 3 {
		t.Fatalf("backfill = %d, %v; want 3", n, err)
	}
}

// A stopped pass leaves the version marker alone, so it runs again next start.
func TestRepairCancelKeepsMarker(t *testing.T) {
	p := newTestPaths(t)
	st, err := store.Open(context.Background(), p.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	im := &Importer{Store: st, Paths: p}
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := im.ImportFile(ctx, writeEML(t, t.TempDir(), "m.eml", benchEML(1, rand.New(rand.NewSource(1)))), "m.eml"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE emails SET risk = NULL; PRAGMA user_version = 0`); err != nil {
		t.Fatal(err)
	}
	withRepairParse(t, func(r io.Reader) (*parser.Parsed, error) {
		cancel() // stopped while the pass is running
		return parser.Parse(r)
	})
	if _, err := im.Repair(ctx); err == nil {
		t.Fatal("want an error from a stopped pass")
	}
	if v, _ := st.UserVersion(context.Background()); v != 0 {
		t.Fatalf("user_version = %d after a stopped pass, want 0", v)
	}
}
