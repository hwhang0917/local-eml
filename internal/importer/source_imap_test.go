package importer

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	imap "github.com/emersion/go-imap/v2"

	"github.com/hwhang0917/local-eml/internal/store"
)

// fakeFolder is one mailbox of a fakeIMAP beyond INBOX.
type fakeFolder struct {
	uids        []imap.UID
	bodies      map[imap.UID]string
	uidValidity uint32
	special     string
}

// fakeIMAP serves INBOX from its own fields and any other folder from
// folders.
type fakeIMAP struct {
	uids        []imap.UID
	bodies      map[imap.UID]string
	fetchErr    map[imap.UID]error
	uidsErr     error
	uidValidity uint32
	lastMinUID  uint32
	closed      bool

	folders  map[string]*fakeFolder
	order    []string // folder names after INBOX, in list order
	selected string
	selects  []string
	minUIDs  map[string]uint32
}

func (f *fakeIMAP) current() *fakeFolder {
	if f.selected == "INBOX" {
		return &fakeFolder{uids: f.uids, bodies: f.bodies, uidValidity: f.uidValidity}
	}
	return f.folders[f.selected]
}

func (f *fakeIMAP) List() ([]store.IMAPFolder, error) {
	out := []store.IMAPFolder{{Name: "INBOX", Delim: "/"}}
	for _, name := range f.order {
		out = append(out, store.IMAPFolder{Name: name, Delim: "/", Special: f.folders[name].special})
	}
	return out, nil
}

func (f *fakeIMAP) Select(folder string) (uint32, error) {
	f.selected = folder
	f.selects = append(f.selects, folder)
	cur := f.current()
	if cur == nil {
		return 0, errors.New("no such folder")
	}
	return cur.uidValidity, nil
}

func (f *fakeIMAP) UIDs(minUID uint32) ([]imap.UID, error) {
	f.lastMinUID = minUID
	if f.minUIDs == nil {
		f.minUIDs = map[string]uint32{}
	}
	f.minUIDs[f.selected] = minUID
	if f.uidsErr != nil {
		return nil, f.uidsErr
	}
	var out []imap.UID
	for _, u := range f.current().uids {
		if uint32(u) >= minUID {
			out = append(out, u)
		}
	}
	return out, nil
}

func (f *fakeIMAP) Fetch(uid imap.UID) ([]byte, error) {
	if f.fetchErr != nil {
		if err := f.fetchErr[uid]; err != nil {
			return nil, err
		}
	}
	return []byte(f.current().bodies[uid]), nil
}

func (f *fakeIMAP) Close() error { f.closed = true; return nil }

func sourceWithFake(f *fakeIMAP, cfg IMAPConfig) *imapSource {
	return &imapSource{cfg: cfg, dial: func(IMAPConfig) (imapSession, error) { return f, nil }}
}

func TestIMAPSourceScanMapsUIDsToItems(t *testing.T) {
	f := &fakeIMAP{
		uids:   []imap.UID{7, 9},
		bodies: map[imap.UID]string{7: "SEVEN", 9: "NINE"},
	}
	src := sourceWithFake(f, IMAPConfig{Host: "h", Username: "u"})
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("want 2 items, got %d", len(items))
	}
	rc, err := items[0].Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	if string(b) != "SEVEN" {
		t.Errorf("body = %q, want SEVEN", string(b))
	}
}

func TestIMAPSourceFetchErrorSurfaces(t *testing.T) {
	f := &fakeIMAP{
		uids:     []imap.UID{1},
		fetchErr: map[imap.UID]error{1: errors.New("boom")},
	}
	src := sourceWithFake(f, IMAPConfig{Host: "h", Username: "u"})
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := items[0].Open(context.Background()); err == nil {
		t.Error("expected Open error, got nil")
	}
}

func TestIMAPSourceLabel(t *testing.T) {
	def := &imapSource{cfg: IMAPConfig{Host: "mail.example.com", Username: "alice"}}
	if got := def.Label(); got != "imap://alice@mail.example.com/INBOX" {
		t.Errorf("label = %q", got)
	}
	named := &imapSource{cfg: IMAPConfig{Host: "h", Username: "u", Folders: []string{"Archive"}}}
	if got := named.Label(); got != "imap://u@h/Archive" {
		t.Errorf("label = %q", got)
	}
	many := &imapSource{cfg: IMAPConfig{Host: "h", Username: "u", Folders: []string{"A", "B", "C", "D", "E"}}}
	if got := many.Label(); got != "imap://u@h/A,B,C +2" {
		t.Errorf("label = %q", got)
	}
}

func TestIMAPSourceCloseClosesSession(t *testing.T) {
	f := &fakeIMAP{uids: []imap.UID{1}, bodies: map[imap.UID]string{1: "x"}}
	src := sourceWithFake(f, IMAPConfig{Host: "h", Username: "u"})
	if _, err := src.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	if !f.closed {
		t.Error("Close did not close the session")
	}
}

func TestIMAPSourceIncrementalUsesSinceUID(t *testing.T) {
	f := &fakeIMAP{
		uids:        []imap.UID{42, 100},
		bodies:      map[imap.UID]string{42: "old", 100: "new"},
		uidValidity: 7,
	}
	src := sourceWithFake(f, IMAPConfig{
		Host: "h", Username: "u",
		Incremental: true, Cursors: map[string]store.FolderCursor{"INBOX": {UIDValidity: 7, LastUID: 50}},
	})
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if f.lastMinUID != 51 {
		t.Errorf("lastMinUID = %d, want 51 (SinceUID+1)", f.lastMinUID)
	}
	if len(items) != 1 {
		t.Fatalf("want 1 item (uid 100 only), got %d", len(items))
	}
	res, ok := src.SyncResult()
	if !ok {
		t.Fatalf("expected SyncResult ok")
	}
	if c := res.Cursors["INBOX"]; c.UIDValidity != 7 || c.LastUID != 100 {
		t.Errorf("cursor = %+v, want {7 100}", c)
	}
}

func TestIMAPSourceUIDValidityMismatchFallsBackToFullScan(t *testing.T) {
	f := &fakeIMAP{
		uids:        []imap.UID{1, 2, 3},
		bodies:      map[imap.UID]string{1: "a", 2: "b", 3: "c"},
		uidValidity: 999, // server moved
	}
	src := sourceWithFake(f, IMAPConfig{
		Host: "h", Username: "u",
		Incremental: true, Cursors: map[string]store.FolderCursor{"INBOX": {UIDValidity: 7, LastUID: 50}},
	})
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if f.lastMinUID != 0 {
		t.Errorf("lastMinUID = %d, want 0 (full scan after UIDVALIDITY mismatch)", f.lastMinUID)
	}
	if len(items) != 3 {
		t.Errorf("want 3 items after fallback, got %d", len(items))
	}
}

func TestIMAPSourceEmptyIncrementalKeepsSinceUID(t *testing.T) {
	f := &fakeIMAP{uidValidity: 9}
	src := sourceWithFake(f, IMAPConfig{
		Host: "h", Username: "u",
		Incremental: true, Cursors: map[string]store.FolderCursor{"INBOX": {UIDValidity: 9, LastUID: 200}},
	})
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("want 0 items, got %d", len(items))
	}
	res, ok := src.SyncResult()
	if !ok || res.Cursors["INBOX"].LastUID != 200 {
		t.Errorf("result = %+v ok=%v, want MaxUID=200 (preserve since)", res, ok)
	}
}

func TestIMAPSourceScanClosesSessionOnUIDsError(t *testing.T) {
	f := &fakeIMAP{uidsErr: errors.New("search failed")}
	src := sourceWithFake(f, IMAPConfig{Host: "h", Username: "u"})
	if _, err := src.Scan(context.Background()); err == nil {
		t.Fatal("expected Scan error, got nil")
	}
	if !f.closed {
		t.Error("session not closed after UIDs error (leak)")
	}
}

func TestRunSourceDrivesIMAPSource(t *testing.T) {
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	hub := NewHub()

	importID := "imap1"
	if err := st.CreateImport(context.Background(), importStub(importID)); err != nil {
		t.Fatal(err)
	}

	f := &fakeIMAP{
		uids:     []imap.UID{1, 2},
		bodies:   map[imap.UID]string{1: minimalEML},
		fetchErr: map[imap.UID]error{2: errors.New("nope")},
	}
	src := sourceWithFake(f, IMAPConfig{Host: "h", Username: "u"})

	job := &Job{Importer: im, Hub: hub, Store: st, ID: importID}
	job.RunSource(context.Background(), src)

	imp, err := st.GetImport(context.Background(), importID)
	if err != nil {
		t.Fatal(err)
	}
	if imp.Status != "done" {
		t.Errorf("status = %q, want done", imp.Status)
	}
	if imp.Total != 2 || imp.Processed != 2 || imp.Errors != 1 {
		t.Errorf("counters total=%d processed=%d errors=%d, want 2/2/1",
			imp.Total, imp.Processed, imp.Errors)
	}
}

func TestIMAPSourceImportsSeveralFolders(t *testing.T) {
	f := &fakeIMAP{
		uids: []imap.UID{1, 2}, bodies: map[imap.UID]string{1: "in1", 2: "in2"}, uidValidity: 3,
		folders: map[string]*fakeFolder{
			"Sent":      {uids: []imap.UID{1}, bodies: map[imap.UID]string{1: "sent1"}, uidValidity: 4},
			"Work.2024": {uids: []imap.UID{5, 6}, bodies: map[imap.UID]string{5: "w5", 6: "w6"}, uidValidity: 5},
			"Trash":     {uids: []imap.UID{9}, bodies: map[imap.UID]string{9: "x"}, uidValidity: 6, special: "trash"},
		},
		order: []string{"Sent", "Work.2024", "Trash"},
	}
	src := sourceWithFake(f, IMAPConfig{
		Host: "h", Username: "u", Folders: []string{"inbox", "sent", "Work.2024"},
		Incremental: true,
		// INBOX was synced before; Sent and Work never were.
		Cursors: map[string]store.FolderCursor{"INBOX": {UIDValidity: 3, LastUID: 1}},
	})
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		rc, err := it.Open(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		got = append(got, it.Folder+":"+string(b))
	}
	want := []string{"INBOX:in2", "Sent:sent1", "Work.2024:w5", "Work.2024:w6"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("items = %v, want %v", got, want)
	}
	if f.minUIDs["INBOX"] != 2 || f.minUIDs["Sent"] != 0 {
		t.Errorf("min UIDs = %v, want INBOX from 2, Sent in full", f.minUIDs)
	}
	res, _ := src.SyncResult()
	if res.Cursors["INBOX"].LastUID != 2 || res.Cursors["Sent"].LastUID != 1 || res.Cursors["Work.2024"].LastUID != 6 {
		t.Errorf("cursors = %+v", res.Cursors)
	}
	if len(res.Folders) != 4 {
		t.Errorf("folder list = %+v, want all 4", res.Folders)
	}
}

func TestIMAPSourceUnknownFolderFailsWithList(t *testing.T) {
	f := &fakeIMAP{
		folders: map[string]*fakeFolder{"Sent": {}},
		order:   []string{"Sent"},
	}
	src := sourceWithFake(f, IMAPConfig{Host: "h", Username: "u", Folders: []string{"INBOX", "Snet"}})
	_, err := src.Scan(context.Background())
	if !errors.Is(err, ErrUnknownFolder) {
		t.Fatalf("err = %v, want ErrUnknownFolder", err)
	}
	if !strings.Contains(err.Error(), `"Snet"`) || !strings.Contains(err.Error(), "INBOX, Sent") {
		t.Errorf("error should name the typo and the folders that exist: %v", err)
	}
	if !f.closed {
		t.Error("session not closed after a failed scan")
	}
	if len(f.selects) != 0 {
		t.Errorf("selected %v before validating every name", f.selects)
	}
}

func TestResolveIMAPFoldersAmbiguousCase(t *testing.T) {
	known := []store.IMAPFolder{{Name: "Work"}, {Name: "WORK"}}
	if _, err := ResolveIMAPFolders([]string{"work"}, known); !errors.Is(err, ErrUnknownFolder) {
		t.Errorf("two case-insensitive matches must not pick one: %v", err)
	}
	got, err := ResolveIMAPFolders([]string{"WORK", "WORK"}, known)
	if err != nil || len(got) != 1 || got[0].Name != "WORK" {
		t.Errorf("exact match = %v, %v", got, err)
	}
}

func TestFoldersFromListSkipsNoselectAndTagsSpecialUse(t *testing.T) {
	got := foldersFromList([]*imap.ListData{
		{Mailbox: "[Gmail]", Delim: '/', Attrs: []imap.MailboxAttr{imap.MailboxAttrNoSelect}},
		{Mailbox: "[Gmail]/Trash", Delim: '/', Attrs: []imap.MailboxAttr{imap.MailboxAttrTrash, imap.MailboxAttrHasNoChildren}},
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "[Gmail]/All Mail", Delim: '/', Attrs: []imap.MailboxAttr{"\\all"}},
	})
	want := []store.IMAPFolder{
		{Name: "INBOX", Delim: "/"},
		{Name: "[Gmail]/Trash", Delim: "/", Special: "trash"},
		{Name: "[Gmail]/All Mail", Delim: "/", Special: "all"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestItemFolderUsesSlashes(t *testing.T) {
	if got := itemFolder(store.IMAPFolder{Name: "INBOX.Work.2024", Delim: "."}); got != "INBOX/Work/2024" {
		t.Errorf("got %q", got)
	}
}
