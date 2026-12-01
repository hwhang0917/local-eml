package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/store"
)

func zipBytes(t *testing.T, files map[string]string, encrypted bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		if encrypted {
			h.Flags = 0x1
		}
		fw, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipEML(t *testing.T) string {
	good := base64.StdEncoding.EncodeToString(zipBytes(t, map[string]string{
		"contracts/": "", "contracts/2024 견적서.xlsx": "x", "photo.jpg": "y",
	}, false))
	locked := base64.StdEncoding.EncodeToString(zipBytes(t, map[string]string{"salary.xlsx": "z"}, true))
	return strings.ReplaceAll(`From: alice@example.com
Subject: Zips
Date: Wed, 20 May 2026 11:30:00 +0900
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="B"

--B
Content-Type: text/plain

see attached
--B
Content-Type: application/octet-stream
Content-Disposition: attachment; filename="bundle.zip"
Content-Transfer-Encoding: base64

`+good+`
--B
Content-Type: application/zip
Content-Disposition: attachment; filename="locked.zip"
Content-Transfer-Encoding: base64

`+locked+`
--B
Content-Type: application/zip
Content-Disposition: attachment; filename="broken.zip"

PK not really a zip
--B--
`, "\n", "\r\n")
}

func TestZipEntriesIndexedAndSearchable(t *testing.T) {
	ctx := context.Background()
	p := newTestPaths(t)
	st, err := store.Open(ctx, p.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	im := &Importer{Store: st, Paths: p}
	res, err := im.ImportFile(ctx, writeEML(t, t.TempDir(), "z.eml", zipEML(t)), "z.eml")
	if err != nil {
		t.Fatal(err)
	}

	check := func(label string) {
		t.Helper()
		l, err := st.ListAttachments(ctx, store.AttachmentListOptions{Name: "견적"})
		if err != nil {
			t.Fatal(err)
		}
		if len(l.Items) != 1 || l.Items[0].Filename != "bundle.zip" {
			t.Fatalf("%s: search inside zip = %+v", label, l.Items)
		}
		a := l.Items[0]
		if a.EntryCount != 2 || a.EntryMatchCount != 1 || a.EntryMatches[0].Name != "contracts/2024 견적서.xlsx" {
			t.Fatalf("%s: matches = %+v", label, a)
		}
		all, _ := st.ListAttachments(ctx, store.AttachmentListOptions{})
		counts := map[string]int{}
		for _, a := range all.Items {
			counts[a.Filename] = a.EntryCount
		}
		if counts["bundle.zip"] != 2 || counts["locked.zip"] != 1 || counts["broken.zip"] != 0 {
			t.Fatalf("%s: entry counts = %v", label, counts)
		}
		locked, _ := st.ListAttachments(ctx, store.AttachmentListOptions{Name: "salary"})
		if len(locked.Items) != 1 || !locked.Items[0].EntryMatches[0].Encrypted {
			t.Fatalf("%s: encrypted zip entry = %+v", label, locked.Items)
		}
		// Library search reaches inside zips too, free text and filename:.
		for _, q := range []string{"견적서", "filename:salary"} {
			lst, _, err := st.ListEmails(ctx, store.ListOptions{Query: q, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(lst) != 1 || lst[0].SHA256 != res.SHA256 {
				t.Fatalf("%s: library search %q = %d items", label, q, len(lst))
			}
		}
	}
	check("import")

	// Rows recorded before zip indexing existed: the backfill fills them in.
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM zip_entries`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.ExecContext(ctx, `UPDATE attachments SET entry_count = NULL`); err != nil {
		t.Fatal(err)
	}
	n, err := im.BackfillZipEntries(ctx)
	if err != nil || n != 3 {
		t.Fatalf("backfill = %d, %v; want 3 zips", n, err)
	}
	check("backfill")
	if n, err := im.BackfillZipEntries(ctx); err != nil || n != 0 {
		t.Fatalf("second backfill = %d, %v; want a no-op", n, err)
	}

	// Deleting the message takes its zip entries along.
	if _, err := st.DB.ExecContext(ctx, `DELETE FROM emails`); err != nil {
		t.Fatal(err)
	}
	var left int
	_ = st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM zip_entries`).Scan(&left)
	if left != 0 {
		t.Fatalf("%d zip entries outlived their email", left)
	}
}
