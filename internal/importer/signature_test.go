package importer

import (
	"context"
	"testing"

	"github.com/hwhang0917/local-eml/internal/mailsig"
	"github.com/hwhang0917/local-eml/internal/store"
)

const pgpSignedEML = "From: alice@example.com\r\n" +
	"To: bob@example.com\r\n" +
	"Subject: signed\r\n" +
	"Date: Wed, 20 May 2026 09:00:00 +0900\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/signed; micalg=pgp-sha256; protocol=\"application/pgp-signature\"; boundary=b\r\n\r\n" +
	"--b\r\nContent-Type: text/plain\r\n\r\nhello\r\n" +
	"--b\r\nContent-Type: application/pgp-signature; name=signature.asc\r\n\r\n" +
	"-----BEGIN PGP SIGNATURE-----\r\n\r\niQEz\r\n-----END PGP SIGNATURE-----\r\n--b--\r\n"

// Import records the signature kind, and the startup repair fills it in for
// rows stored before signatures were recognised; is:signed finds them.
func TestSignatureImportAndBackfill(t *testing.T) {
	ctx := context.Background()
	p := newTestPaths(t)
	st, err := store.Open(ctx, p.DBFile())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	im := &Importer{Store: st, Paths: p}

	dir := t.TempDir()
	signed, err := im.ImportFile(ctx, writeEML(t, dir, "signed.eml", pgpSignedEML), "signed.eml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := im.ImportFile(ctx, writeEML(t, dir, "plain.eml", threadRootEML), "plain.eml"); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		e, err := st.GetEmailBySHA(ctx, signed.SHA256)
		if err != nil {
			t.Fatal(err)
		}
		if e.Signature != mailsig.KindPGP {
			t.Fatalf("%s: signature = %q, want pgp", when, e.Signature)
		}
		for q, want := range map[string]int{"is:signed": 1, "-is:signed": 1} {
			_, total, err := st.ListEmails(ctx, store.ListOptions{Query: q})
			if err != nil {
				t.Fatal(err)
			}
			if total != want {
				t.Fatalf("%s: %s found %d, want %d", when, q, total, want)
			}
		}
	}
	check("after import")
	if n, err := im.BackfillSignatures(ctx); err != nil || n != 0 {
		t.Fatalf("nothing to repair after import, got n=%d err=%v", n, err)
	}

	// Rows from before the column existed.
	if _, err := st.DB.ExecContext(ctx, `UPDATE emails SET signature = NULL`); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := st.ListEmails(ctx, store.ListOptions{Query: "is:signed"}); total != 0 {
		t.Fatalf("unrepaired rows should not count as signed, found %d", total)
	}
	n, err := im.BackfillSignatures(ctx)
	if err != nil || n != 2 {
		t.Fatalf("backfill: n=%d err=%v, want 2 rows", n, err)
	}
	check("after backfill")
	if n, err := im.BackfillSignatures(ctx); err != nil || n != 0 {
		t.Fatalf("second backfill should be a no-op, got n=%d err=%v", n, err)
	}
}
