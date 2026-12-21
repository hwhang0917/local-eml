package mailsig

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/jhillyerd/enmime"
	"github.com/smallstep/pkcs7"
)

// pki is a throwaway certificate authority and one signer it issued.
type pki struct {
	root    *x509.Certificate
	inter   *x509.Certificate
	leaf    *x509.Certificate
	leafKey *ecdsa.PrivateKey
	// interKey signs certificates under inter.
	interKey *ecdsa.PrivateKey
}

var serial int64

func mkCert(t *testing.T, tmpl *x509.Certificate, parent *x509.Certificate, pub any, signer any) *x509.Certificate {
	t.Helper()
	serial++
	tmpl.SerialNumber = big.NewInt(serial)
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func key(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newPKI issues root → intermediate → leaf for addr, valid from notBefore
// for a year.
func newPKI(t *testing.T, addr string, notBefore time.Time) *pki {
	t.Helper()
	rootKey, interKey, leafKey := key(t), key(t), key(t)
	ca := func(cn string) *x509.Certificate {
		return &x509.Certificate{
			Subject:               pkix.Name{CommonName: cn},
			NotBefore:             notBefore.Add(-time.Hour),
			NotAfter:              notBefore.AddDate(5, 0, 0),
			IsCA:                  true,
			BasicConstraintsValid: true,
			KeyUsage:              x509.KeyUsageCertSign,
		}
	}
	root := mkCert(t, ca("Test Root"), nil, &rootKey.PublicKey, rootKey)
	inter := mkCert(t, ca("Test Email CA"), root, &interKey.PublicKey, rootKey)
	leaf := mkCert(t, &x509.Certificate{
		Subject:        pkix.Name{CommonName: "Alice Example", Organization: []string{"Example Org"}},
		EmailAddresses: []string{addr},
		NotBefore:      notBefore,
		NotAfter:       notBefore.AddDate(1, 0, 0),
		KeyUsage:       x509.KeyUsageDigitalSignature,
		ExtKeyUsage:    []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection},
	}, inter, &leafKey.PublicKey, interKey)
	return &pki{root: root, inter: inter, leaf: leaf, leafKey: leafKey, interKey: interKey}
}

// trust makes VerifySMIME trust p's root for the rest of the test.
func (p *pki) trust(t *testing.T) {
	t.Helper()
	old := roots
	pool := x509.NewCertPool()
	pool.AddCert(p.root)
	roots = func() *x509.CertPool { return pool }
	t.Cleanup(func() { roots = old })
}

func (p *pki) sign(t *testing.T, content []byte, detached bool) []byte {
	t.Helper()
	sd, err := pkcs7.NewSignedData(content)
	if err != nil {
		t.Fatal(err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	var parents []*x509.Certificate
	if p.inter != nil {
		parents = append(parents, p.inter)
	}
	if err := sd.AddSignerChain(p.leaf, p.leafKey, parents, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	if detached {
		sd.Detach()
	}
	der, err := sd.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func b64(der []byte) string {
	s := base64.StdEncoding.EncodeToString(der)
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s + "\r\n")
	return b.String()
}

const signedPart = "Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Transfer-Encoding: 7bit\r\n\r\n" +
	"Quarterly figures attached in spirit.\r\n"

// detachedMessage builds a multipart/signed message around signedPart, the
// way Thunderbird and Outlook send one.
func detachedMessage(t *testing.T, p *pki, from string) []byte {
	t.Helper()
	sig := p.sign(t, []byte(signedPart), true)
	return []byte("From: " + from + "\r\n" +
		"To: bob@example.com\r\n" +
		"Subject: Signed\r\n" +
		"Date: " + p.leaf.NotBefore.Add(24*time.Hour).Format(time.RFC1123Z) + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		`Content-Type: multipart/signed; protocol="application/pkcs7-signature"; micalg=sha-256; boundary="b1"` + "\r\n\r\n" +
		"This is a cryptographically signed message in MIME format.\r\n\r\n" +
		"--b1\r\n" + signedPart + "\r\n" +
		"--b1\r\n" +
		"Content-Type: application/pkcs7-signature; name=smime.p7s\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"Content-Disposition: attachment; filename=smime.p7s\r\n\r\n" +
		b64(sig) + "\r\n" +
		"--b1--\r\n")
}

func TestVerifySMIMEVerified(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	p.trust(t)
	r := VerifySMIME(detachedMessage(t, p, "Alice <alice@example.com>"), "Alice <Alice@Example.com>", time.Time{})
	if r.Status != StatusVerified || r.Reason != "" {
		t.Fatalf("status %s/%s, want verified", r.Status, r.Reason)
	}
	if r.AddressMismatch {
		t.Error("address mismatch for the certificate's own address (case differs)")
	}
	if r.Signer == nil || r.Signer.Name != "Alice Example" || r.Signer.Org != "Example Org" ||
		r.Signer.Issuer != "Test Email CA" || len(r.Signer.Emails) != 1 || r.Signer.Emails[0] != "alice@example.com" {
		t.Errorf("signer = %+v", r.Signer)
	}
	if r.SignedAt == nil {
		t.Error("signing time not read")
	}
}

// Mail saved with Unix line endings (mbox, some archivers) lost the CRs the
// sender signed; the check must put them back.
func TestVerifySMIMEUnixLineEndings(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	p.trust(t)
	raw := bytes.ReplaceAll(detachedMessage(t, p, "alice@example.com"), []byte("\r\n"), []byte("\n"))
	if r := VerifySMIME(raw, "alice@example.com", time.Time{}); r.Status != StatusVerified {
		t.Fatalf("status %s/%s, want verified", r.Status, r.Reason)
	}
}

func TestVerifySMIMEChangedContent(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	p.trust(t)
	raw := bytes.Replace(detachedMessage(t, p, "alice@example.com"), []byte("Quarterly"), []byte("Quarterlx"), 1)
	r := VerifySMIME(raw, "alice@example.com", time.Time{})
	if r.Status != StatusInvalid || r.Reason != ReasonChanged {
		t.Fatalf("status %s/%s, want invalid/changed", r.Status, r.Reason)
	}
}

func TestVerifySMIMEUnknownIssuer(t *testing.T) {
	// The real roots: a made-up CA isn't in Mozilla's list.
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	r := VerifySMIME(detachedMessage(t, p, "alice@example.com"), "alice@example.com", time.Time{})
	if r.Status != StatusUntrusted || r.Reason != ReasonUnknownIssuer {
		t.Fatalf("status %s/%s, want untrusted/unknown_issuer", r.Status, r.Reason)
	}
}

func TestVerifySMIMESelfSigned(t *testing.T) {
	k := key(t)
	self := mkCert(t, &x509.Certificate{
		Subject:        pkix.Name{CommonName: "Me"},
		EmailAddresses: []string{"me@example.com"},
		NotBefore:      time.Now().Add(-time.Hour),
		NotAfter:       time.Now().Add(time.Hour),
	}, nil, &k.PublicKey, k)
	p := &pki{leaf: self, leafKey: k}
	r := VerifySMIME(detachedMessage(t, p, "me@example.com"), "me@example.com", time.Time{})
	if r.Status != StatusUntrusted || r.Reason != ReasonSelfSigned {
		t.Fatalf("status %s/%s, want untrusted/self_signed", r.Status, r.Reason)
	}
}

// Old mail signed with a certificate that has since expired still checks
// out: validity is judged at the signing time the signature records.
func TestVerifySMIMEExpiredSinceStillVerifies(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().AddDate(-3, 0, 0))
	p.trust(t)
	// A signature with no signed attributes records no signing time, so the
	// Date header decides.
	sd, err := pkcs7.NewSignedData([]byte(signedPart))
	if err != nil {
		t.Fatal(err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := sd.SignWithoutAttr(p.leaf, p.leafKey, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	sd.AddCertificate(p.inter)
	sd.Detach()
	der, err := sd.Finish()
	if err != nil {
		t.Fatal(err)
	}
	then := p.leaf.NotBefore.Add(48 * time.Hour)
	raw := replaceSignature(t, detachedMessage(t, p, "alice@example.com"), der)
	if r := VerifySMIME(raw, "alice@example.com", then); r.Status != StatusVerified {
		t.Fatalf("no signing time, Date inside validity: status %s/%s, want verified", r.Status, r.Reason)
	}
	if r := VerifySMIME(raw, "alice@example.com", time.Time{}); r.Status != StatusUntrusted || r.Reason != ReasonExpired {
		t.Fatalf("no signing time, no Date: status %s/%s, want untrusted/expired", r.Status, r.Reason)
	}
	// Signed now, with a certificate that expired: the signer's software
	// recorded a time outside the certificate's life.
	raw = detachedMessage(t, p, "alice@example.com")
	if r := VerifySMIME(raw, "alice@example.com", time.Time{}); r.Status != StatusUntrusted || r.Reason != ReasonExpired {
		t.Fatalf("signed after expiry: status %s/%s, want untrusted/expired", r.Status, r.Reason)
	}
}

// replaceSignature swaps the base64 signature in a detachedMessage.
func replaceSignature(t *testing.T, raw, der []byte) []byte {
	t.Helper()
	i := bytes.Index(raw, []byte("filename=smime.p7s\r\n\r\n"))
	j := bytes.LastIndex(raw, []byte("\r\n--b1--"))
	if i < 0 || j < 0 {
		t.Fatal("no signature part")
	}
	i += len("filename=smime.p7s\r\n\r\n")
	out := append([]byte{}, raw[:i]...)
	out = append(out, b64(der)...)
	return append(out, raw[j:]...)
}

// SHA-1 signatures are checked and, when they match, count as verified
// with a warning: SHA-1 collisions can be bought, but most mail signed
// before ~2017 used it.
func TestVerifySMIMESHA1VerifiedButWeak(t *testing.T) {
	p := newPKI(t, "old@example.com", time.Now().Add(-24*time.Hour))
	p.trust(t)
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	leaf := mkCert(t, &x509.Certificate{
		Subject:        pkix.Name{CommonName: "Old"},
		EmailAddresses: []string{"old@example.com"},
		NotBefore:      time.Now().Add(-time.Hour),
		NotAfter:       time.Now().Add(time.Hour),
		ExtKeyUsage:    []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection},
	}, p.inter, &k.PublicKey, p.interKey)
	sd, err := pkcs7.NewSignedData([]byte(signedPart))
	if err != nil {
		t.Fatal(err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA1)
	if err := sd.AddSignerChain(leaf, k, []*x509.Certificate{p.inter}, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	sd.Detach()
	der, err := sd.Finish()
	if err != nil {
		t.Fatal(err)
	}
	raw := replaceSignature(t, detachedMessage(t, p, "old@example.com"), der)
	r := VerifySMIME(raw, "old@example.com", time.Time{})
	if r.Status != StatusVerified || !r.WeakAlgorithm {
		t.Fatalf("status %s/%s weak=%v, want verified and weak", r.Status, r.Reason, r.WeakAlgorithm)
	}
	// Tampering is still caught.
	r = VerifySMIME(bytes.Replace(raw, []byte("Quarterly"), []byte("Quarterlx"), 1), "old@example.com", time.Time{})
	if r.Status != StatusInvalid || r.Reason != ReasonChanged {
		t.Fatalf("tampered: status %s/%s, want invalid/changed", r.Status, r.Reason)
	}
}

func TestVerifySMIMEAddressMismatch(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	p.trust(t)
	r := VerifySMIME(detachedMessage(t, p, "ceo@example.net"), "CEO <ceo@example.net>", time.Time{})
	if r.Status != StatusVerified || !r.AddressMismatch {
		t.Fatalf("status %s, mismatch %v; want verified with a mismatch", r.Status, r.AddressMismatch)
	}
}

func TestVerifySMIMEOpaque(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	p.trust(t)
	raw := []byte("From: alice@example.com\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: application/pkcs7-mime; smime-type=signed-data; name=smime.p7m\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + b64(p.sign(t, []byte(signedPart), false)))
	env, err := enmime.ReadEnvelope(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if k := Detect(env); k != KindSMIME {
		t.Fatalf("Detect = %q, want smime", k)
	}
	if r := VerifySMIME(raw, "alice@example.com", time.Time{}); r.Status != StatusVerified {
		t.Fatalf("status %s/%s, want verified", r.Status, r.Reason)
	}
}

// Mailing lists wrap a signed message in multipart/mixed to add a footer.
func TestVerifySMIMENestedInMixed(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	p.trust(t)
	inner := detachedMessage(t, p, "alice@example.com")
	ct := inner[bytes.Index(inner, []byte("Content-Type: multipart/signed")):]
	raw := []byte("From: alice@example.com\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=outer\r\n\r\n" +
		"--outer\r\n" + string(ct) + "\r\n--outer\r\n" +
		"Content-Type: text/plain\r\n\r\nList footer\r\n--outer--\r\n")
	env, err := enmime.ReadEnvelope(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if k := Detect(env); k != KindSMIME {
		t.Fatalf("Detect = %q, want smime", k)
	}
	if r := VerifySMIME(raw, "alice@example.com", time.Time{}); r.Status != StatusVerified {
		t.Fatalf("status %s/%s, want verified", r.Status, r.Reason)
	}
}

func TestVerifySMIMEMalformed(t *testing.T) {
	for name, raw := range map[string]string{
		"garbage signature": "Content-Type: multipart/signed; protocol=\"application/pkcs7-signature\"; boundary=s\r\n\r\n" +
			"--s\r\nContent-Type: text/plain\r\n\r\nbody\r\n--s\r\n" +
			"Content-Type: application/pkcs7-signature\r\nContent-Transfer-Encoding: base64\r\n\r\nAAECAwQ=\r\n--s--\r\n",
		"no signature part": "Content-Type: multipart/signed; protocol=\"application/pkcs7-signature\"; boundary=s\r\n\r\n" +
			"--s\r\nContent-Type: text/plain\r\n\r\nbody\r\n--s--\r\n",
		"not signed":  "Content-Type: text/plain\r\n\r\nhello\r\n",
		"empty":       "",
		"no boundary": "Content-Type: multipart/signed; protocol=\"application/pkcs7-signature\"\r\n\r\nx",
	} {
		r := VerifySMIME([]byte(raw), "", time.Time{})
		if r.Status != StatusUnreadable {
			t.Errorf("%s: status %s, want unreadable", name, r.Status)
		}
	}
}

func detect(t *testing.T, raw string) string {
	t.Helper()
	env, err := enmime.ReadEnvelope(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return Detect(env)
}

func TestDetect(t *testing.T) {
	pgpMIME := "Content-Type: multipart/signed; micalg=pgp-sha256;\r\n protocol=\"application/pgp-signature\"; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nhello\r\n--b\r\n" +
		"Content-Type: application/pgp-signature; name=signature.asc\r\n\r\n" +
		"-----BEGIN PGP SIGNATURE-----\r\n\r\niQEz\r\n-----END PGP SIGNATURE-----\r\n--b--\r\n"
	inline := "Content-Type: text/plain\r\n\r\n-----BEGIN PGP SIGNED MESSAGE-----\r\nHash: SHA256\r\n\r\nhello\r\n" +
		"-----BEGIN PGP SIGNATURE-----\r\n\r\niQEz\r\n-----END PGP SIGNATURE-----\r\n"
	quoted := "Content-Type: text/plain\r\n\r\nThanks!\r\n\r\n> -----BEGIN PGP SIGNED MESSAGE-----\r\n> hello\r\n" +
		"> -----BEGIN PGP SIGNATURE-----\r\n> iQEz\r\n"
	fake := "Content-Type: multipart/signed; protocol=\"application/pkcs7-signature\"; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/html\r\n\r\n<p>Your account</p>\r\n--b--\r\n"
	encrypted := "Content-Type: application/pkcs7-mime; smime-type=enveloped-data; name=smime.p7m\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\nMIAGCSqGSIb3DQEHA6CAMIACAQA=\r\n"
	for name, tc := range map[string]struct{ raw, want string }{
		"PGP/MIME":                 {pgpMIME, KindPGP},
		"inline PGP":               {inline, KindPGPInline},
		"quoted inline PGP":        {quoted, ""},
		"plain":                    {"Content-Type: text/plain\r\n\r\nhello\r\n", ""},
		"declared, no signature":   {fake, ""},
		"encrypted, not signed":    {encrypted, ""},
		"protocol param in caps":   {strings.Replace(pgpMIME, "application/pgp-signature\"", "Application/PGP-Signature\"", 1), KindPGP},
		"x-pkcs7 S/MIME signature": {strings.NewReplacer("application/pgp-signature", "application/x-pkcs7-signature").Replace(pgpMIME), KindSMIME},
	} {
		if got := detect(t, tc.raw); got != tc.want {
			t.Errorf("%s: Detect = %q, want %q", name, got, tc.want)
		}
	}
	if Detect(nil) != "" {
		t.Error("Detect(nil) should be empty")
	}
}

func TestContentTypeIs(t *testing.T) {
	signedDER := newPKI(t, "a@example.com", time.Now()).sign(t, []byte("x"), true)
	if !contentTypeIs(signedDER, oidSignedData) {
		t.Error("DER signed-data not recognised")
	}
	// The same, re-encoded with an indefinite outer length as Thunderbird
	// writes it.
	ber := append([]byte{0x30, 0x80}, signedDER[2+lenOfLen(signedDER):]...)
	ber = append(ber, 0, 0)
	if !contentTypeIs(ber, oidSignedData) {
		t.Error("BER signed-data not recognised")
	}
	if contentTypeIs([]byte{1, 2, 3}, oidSignedData) {
		t.Error("garbage recognised")
	}
}

// lenOfLen is how many bytes a DER length field takes after the first.
func lenOfLen(der []byte) int {
	if der[1] < 0x80 {
		return 0
	}
	return int(der[1] & 0x7f)
}

func TestBundledRoots(t *testing.T) {
	pool := parseRoots(rootsPEM)
	if n := len(pool.Subjects()); n < 50 { //nolint:staticcheck // counting is all this needs
		t.Fatalf("only %d bundled roots", n)
	}
}

// A root's distrust date stops it vouching for certificates issued later.
func TestRootDistrustAfter(t *testing.T) {
	p := newPKI(t, "alice@example.com", time.Now().Add(-24*time.Hour))
	block := func(distrust string) []byte {
		h := map[string]string{"Label": "Test Root"}
		if distrust != "" {
			h["Email-Distrust-After"] = distrust
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: h, Bytes: p.root.Raw})
	}
	raw := detachedMessage(t, p, "alice@example.com")
	for _, tc := range []struct {
		distrust string
		want     Status
	}{
		{"", StatusVerified},
		{time.Now().AddDate(-1, 0, 0).UTC().Format(time.RFC3339), StatusUntrusted},
		{time.Now().AddDate(1, 0, 0).UTC().Format(time.RFC3339), StatusVerified},
	} {
		pool := parseRoots(block(tc.distrust))
		old := roots
		roots = func() *x509.CertPool { return pool }
		r := VerifySMIME(raw, "alice@example.com", time.Time{})
		roots = old
		if r.Status != tc.want {
			t.Errorf("distrust %q: status %s/%s, want %s", tc.distrust, r.Status, r.Reason, tc.want)
		}
	}
}

func TestSplitMultipart(t *testing.T) {
	body := []byte("preamble\r\n--x\r\nA\r\n--x  \r\nB\r\nB2\r\n--x--\r\nepilogue")
	parts := splitMultipart(body, "x")
	if len(parts) != 2 || string(parts[0]) != "A" || string(parts[1]) != "B\r\nB2" {
		t.Fatalf("parts = %q", parts)
	}
	// "--xy" is another boundary, not this one.
	if p := splitMultipart([]byte("--x\r\nA\r\n--xy\r\nB\r\n--x--\r\n"), "x"); len(p) != 1 || string(p[0]) != "A\r\n--xy\r\nB" {
		t.Fatalf("parts = %q", p)
	}
}

func TestCanonicalCRLF(t *testing.T) {
	if got := string(canonicalCRLF([]byte("a\nb\r\nc\n"))); got != "a\r\nb\r\nc\r\n" {
		t.Fatalf("got %q", got)
	}
}
