package importer

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"golang.org/x/text/encoding/korean"

	"github.com/hwhang0917/local-eml/internal/store"
)

type zipEntry struct {
	name    string
	body    string
	nonUTF8 bool // store the name as raw bytes without the UTF-8 flag
}

func writeZip(t *testing.T, entries []zipEntry) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "takeout-20261216T021627Z-1-001.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate, NonUTF8: e.nonUTF8})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

const otherMbox = "From carol@example.com Tue Jan  3 09:00:00 2023\r\n" +
	"From: carol@example.com\r\nTo: b@example.com\r\nSubject: inbox one\r\n\r\nhello\r\n" +
	"\r\n" +
	"From dave@example.com Tue Jan  3 10:00:00 2023\r\n" +
	"From: dave@example.com\r\nTo: b@example.com\r\nSubject: inbox two\r\n\r\nhi\r\n"

// A Gmail Takeout export is a zip holding Takeout/<Mail>/<label>.mbox, with
// the folder names in the account's language. Every message of every mbox
// is imported, filed under a folder named after its mbox.
func TestZipImportsTakeoutMbox(t *testing.T) {
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	zipPath := writeZip(t, []zipEntry{
		{name: "Takeout/"},
		{name: "Takeout/archive_browser.html", body: "<html></html>"},
		{name: "Takeout/메일/"},
		{name: "Takeout/메일/별표.mbox", body: fixtureMbox},
		{name: "Takeout/메일/받은편지함.mbox", body: otherMbox},
		{name: "Takeout/메일/loose.eml", body: emlNumbered(1)},
	})
	runOrigin(t, st, im, "takeout", WithOrigin(NewZipSource(zipPath), FileOrigin(store.SourceZip, "takeout.zip")))

	imp, err := st.GetImport(context.Background(), "takeout")
	if err != nil {
		t.Fatal(err)
	}
	if imp.Processed != 6 || imp.Errors != 0 {
		t.Fatalf("import: %+v", imp)
	}
	emails, total, err := st.ListEmails(context.Background(), store.ListOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if total != 6 {
		t.Fatalf("want 6 emails, got %d", total)
	}
	got := map[string][]string{}
	for _, e := range emails {
		got[e.Subject] = folderPaths(t, st, e.SHA256)
	}
	want := map[string]string{
		"first":     "takeout.zip:Takeout/메일/별표",
		"second":    "takeout.zip:Takeout/메일/별표",
		"third":     "takeout.zip:Takeout/메일/별표",
		"inbox one": "takeout.zip:Takeout/메일/받은편지함",
		"inbox two": "takeout.zip:Takeout/메일/받은편지함",
		"msg 1":     "takeout.zip:Takeout/메일",
	}
	for subj, folder := range want {
		if f := got[subj]; len(f) != 1 || f[0] != folder {
			t.Errorf("%q in %v, want %s", subj, f, folder)
		}
	}
}

// A zip made on Korean Windows stores names in CP949 without the UTF-8 flag;
// the folder must still come out as readable Korean.
func TestZipMboxLegacyKoreanName(t *testing.T) {
	enc, err := korean.EUCKR.NewEncoder().String("메일/별표.mbox")
	if err != nil {
		t.Fatal(err)
	}
	src := NewZipSource(writeZip(t, []zipEntry{{name: enc, body: fixtureMbox, nonUTF8: true}}))
	defer src.Close()
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("want 3 items, got %d", len(items))
	}
	var folders []string
	for _, it := range items {
		folders = append(folders, it.Folder)
	}
	sort.Strings(folders)
	if folders[0] != "메일/별표" || items[0].Name != "별표.mbox#00001.eml" {
		t.Fatalf("folder %q name %q", folders[0], items[0].Name)
	}
}
