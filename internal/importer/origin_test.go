package importer

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

// originStub is a stub source with an origin, as the server's file sources are.
type originStub struct {
	stubSource
	origin
}

func runOrigin(t *testing.T, st *store.Store, im *Importer, id string, src Source) {
	t.Helper()
	if err := st.CreateImport(context.Background(), importStub(id)); err != nil {
		t.Fatal(err)
	}
	(&Job{Importer: im, Hub: NewHub(), Store: st, ID: id}).RunSource(context.Background(), src)
}

func folderPaths(t *testing.T, st *store.Store, sha string) []string {
	t.Helper()
	fs, err := st.EmailFolders(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range fs {
		out = append(out, f.SourceName+":"+f.Path)
	}
	return out
}

func TestImportFilesMailInItsFolders(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}

	a, b := emlNumbered(1), emlNumbered(2)
	src := &originStub{stubSource: stubSource{label: "pst", items: []Item{
		{Name: "1", Folder: "Inbox", Open: textItem("1", a).Open},
		{Name: "2", Folder: "Inbox/Projects", Open: textItem("2", b).Open},
	}}}
	runOrigin(t, st, im, "i1", WithOrigin(src, FileOrigin(store.SourcePST, "C:\\mail\\2019-backup.pst")))

	shaA, shaB := sha(a), sha(b)
	if got := folderPaths(t, st, shaA); len(got) != 1 || got[0] != "2019-backup.pst:Inbox" {
		t.Fatalf("a filed in %v", got)
	}
	if got := folderPaths(t, st, shaB); len(got) != 1 || got[0] != "2019-backup.pst:Inbox/Projects" {
		t.Fatalf("b filed in %v", got)
	}

	// Mail imported before folders, and a source with no origin, is Unsorted;
	// importing the same file again files it without storing it twice.
	c := emlNumbered(3)
	runOrigin(t, st, im, "i2", stubSource{label: "resync", items: []Item{textItem("3", c)}})
	tree, err := st.FolderTree(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Unsorted != 1 || len(tree.Sources) != 1 {
		t.Fatalf("tree %+v", tree)
	}
	again := &originStub{stubSource: stubSource{label: "pst", items: []Item{
		{Name: "3", Folder: "Sent Items", Open: textItem("3", c).Open},
	}}}
	runOrigin(t, st, im, "i3", WithOrigin(again, FileOrigin(store.SourcePST, "2019-backup.pst")))
	if got := folderPaths(t, st, sha(c)); len(got) != 1 || got[0] != "2019-backup.pst:Sent Items" {
		t.Fatalf("re-import filed c in %v", got)
	}
	tree, _ = st.FolderTree(ctx)
	if tree.Unsorted != 0 || len(tree.Sources) != 1 {
		t.Fatalf("after re-import %+v", tree)
	}
	var sent *store.FolderCount
	for i, f := range tree.Sources[0].Folders {
		if f.Path == "Sent Items" {
			sent = &tree.Sources[0].Folders[i]
		}
	}
	if sent == nil || sent.Role != store.RoleSent || sent.Total != 1 {
		t.Fatalf("sent folder %+v in %+v", sent, tree.Sources[0].Folders)
	}
}

func TestZipFoldersComeFromEntryPaths(t *testing.T) {
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	zipPath := filepath.Join(t.TempDir(), "x.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	body := emlNumbered(7)
	for _, name := range []string{"top.eml", "work/2019/a.eml"} {
		w, _ := zw.Create(name)
		w.Write([]byte(body + name))
	}
	zw.Close()
	f.Close()
	runOrigin(t, st, im, "z", WithOrigin(NewZipSource(zipPath), FileOrigin(store.SourceZip, "export.zip")))
	if got := folderPaths(t, st, sha(body+"top.eml")); len(got) != 1 || got[0] != "export.zip:" {
		t.Fatalf("top.eml in %v", got)
	}
	if got := folderPaths(t, st, sha(body+"work/2019/a.eml")); len(got) != 1 || got[0] != "export.zip:work/2019" {
		t.Fatalf("a.eml in %v", got)
	}
}

func TestIMAPOriginNamesTheLogin(t *testing.T) {
	o := IMAPOrigin("Jamie", "Mail.Example.com")
	if o.Kind != store.SourceIMAP || o.Key != "jamie@mail.example.com" || o.Name != "Jamie@Mail.Example.com" {
		t.Fatalf("%+v", o)
	}
	if o := IMAPOrigin("a@example.com", "imap.example.com"); o.Name != "a@example.com" {
		t.Fatalf("%+v", o)
	}
}

func TestS3FolderIsKeyDirBelowPrefix(t *testing.T) {
	for _, c := range [][3]string{
		{"mail/", "mail/a.eml", ""},
		{"mail/", "mail/inbox/2019/a.eml", "inbox/2019"},
		{"", "x/a.eml", "x"},
	} {
		if got := s3Folder(c[0], c[1]); got != c[2] {
			t.Errorf("s3Folder(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func sha(s string) string {
	h, err := hashReader(strings.NewReader(s))
	if err != nil {
		panic(err)
	}
	return h
}
