package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hwhang0917/local-eml/internal/store"
)

// benchEML builds a message of roughly real-world shape: an HTML body, a
// reply header on most, a binary attachment, and a zip on every tenth.
func benchEML(i int, rnd *rand.Rand) string {
	var b strings.Builder
	boundary := "B" + strconv.Itoa(i)
	fmt.Fprintf(&b, "From: sender%d@example.com\r\nTo: me@example.com\r\nSubject: Report %d\r\n", i%300, i)
	fmt.Fprintf(&b, "Date: %s\r\nMessage-ID: <m%d@example.com>\r\n", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i)*time.Hour).Format(time.RFC1123Z), i)
	if i%3 != 0 {
		fmt.Fprintf(&b, "In-Reply-To: <m%d@example.com>\r\nReferences: <m%d@example.com>\r\n", i-i%3, i-i%3)
	}
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<html><body>", boundary)
	for p := 0; p < 30; p++ {
		fmt.Fprintf(&b, "<p>Paragraph %d of message %d: please review the invoice and the quarterly numbers at https://example.com/x/%d before Friday.</p>\r\n", p, i, rnd.Intn(1e6))
	}
	b.WriteString("</body></html>\r\n")
	att := make([]byte, 16<<10)
	rnd.Read(att)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: application/pdf; name=\"doc%d.pdf\"\r\nContent-Disposition: attachment; filename=\"doc%d.pdf\"\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n", boundary, i, i, wrap76(base64.StdEncoding.EncodeToString(att)))
	if i%10 == 0 {
		var zb bytes.Buffer
		zw := zip.NewWriter(&zb)
		for f := 0; f < 5; f++ {
			w, _ := zw.Create(fmt.Sprintf("dir/file%d.txt", f))
			w.Write(bytes.Repeat([]byte("data "), 200))
		}
		zw.Close()
		fmt.Fprintf(&b, "--%s\r\nContent-Type: application/zip; name=\"bundle%d.zip\"\r\nContent-Disposition: attachment; filename=\"bundle%d.zip\"\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n", boundary, i, i, wrap76(base64.StdEncoding.EncodeToString(zb.Bytes())))
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.String()
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76])
		b.WriteString("\r\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}

// TestRepairTiming times the startup repairs on a library where every one of
// them is due, as after upgrading from a very old version. Opt-in:
// LOCAL_EML_REPAIR_BENCH_N=10000 go test ./internal/importer -run RepairTiming -v
// LOCAL_EML_REPAIR_BENCH_ONLY=secrets times a single due repair instead.
func TestRepairTiming(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("LOCAL_EML_REPAIR_BENCH_N"))
	if n == 0 {
		t.Skip("set LOCAL_EML_REPAIR_BENCH_N")
	}
	ctx := context.Background()
	p := newTestPaths(t)
	st, err := store.Open(ctx, p.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	im := &Importer{Store: st, Paths: p}
	rnd := rand.New(rand.NewSource(1))
	dir := t.TempDir()
	start := time.Now()
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("m%06d.eml", i)
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(benchEML(i, rnd)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := im.ImportFile(ctx, path, name); err != nil {
			t.Fatal(err)
		}
		os.Remove(path)
	}
	t.Logf("imported %d in %s", n, time.Since(start).Round(time.Millisecond))
	resets := []string{
		`UPDATE emails SET thread_id = NULL, risk = NULL, secret_scan = NULL`,
		`DELETE FROM attachments`,
		`PRAGMA user_version = 0`,
	}
	if os.Getenv("LOCAL_EML_REPAIR_BENCH_ONLY") == "secrets" {
		// The common case: one repair due, as after a secret rule update.
		resets = []string{`UPDATE emails SET secret_scan = NULL`}
	}
	if os.Getenv("LOCAL_EML_REPAIR_BENCH_ONLY") == "fold" {
		// After the update that added accent folding (store/fold.go).
		resets = []string{`UPDATE emails SET fold_indexed = NULL`,
			`INSERT INTO emails_fts_fold(emails_fts_fold) VALUES('delete-all')`}
	}
	for _, q := range resets {
		if _, err := st.DB.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	start = time.Now()
	got, err := im.Repair(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("all repairs: %s %+v", time.Since(start).Round(time.Millisecond), got)
	start = time.Now()
	if _, err := im.Repair(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("second start (nothing due): %s", time.Since(start).Round(time.Millisecond))
}
