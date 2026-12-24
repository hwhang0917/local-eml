package sigstoreoracle

// GitHub doesn't write Rekor v2 bundles for local-eml yet, so these tests make
// their own: a throwaway Fulcio CA, CT log, Rekor v2 log and timestamp
// authority, and bundles for a local-eml release signed through them. Each
// flaw below is signed properly, which flipping bytes in a finished bundle
// can't do.

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"testing"
	"time"

	"github.com/digitorus/timestamp"
	"github.com/hwhang0917/local-eml/internal/updater"
	"github.com/sigstore/sigstore-go/pkg/root"
)

const (
	virtualHost  = "log2099-1.rekor.example"
	virtualTag   = "v9.9.9"
	virtualAsset = "local-eml-linux-amd64"
)

var virtualDigest = bytes.Repeat([]byte{0x42}, 32)

// flaw changes one thing about the bundle or the trusted root.
type flaw struct {
	noTimestamp       bool
	otherTSA          bool // timestamp by an authority the root doesn't list
	stampOtherSig     bool
	stampLate         bool // after the signing certificate ran out
	tsaExpiredInRoot  bool
	tsaEKUNotCritical bool
	tsaIsCA           bool
	otherLogKey       bool // checkpoint signed by a key the root doesn't list
	origin            string
	entryForOtherSig  bool // logged properly, but for another signature
	noSCT             bool
	otherCTKey        bool
	otherCA           bool
	repo              string
	embedTSACert      bool
	curve             elliptic.Curve
	index, size       int
	witnessFirst      bool
}

type ca struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func newKey(c elliptic.Curve) *ecdsa.PrivateKey { return must(ecdsa.GenerateKey(c, rand.Reader)) }

// issue signs template with parent, or with its own key when parent is nil.
func issue(template *x509.Certificate, key *ecdsa.PrivateKey, parent *ca) ca {
	template.SerialNumber = must(rand.Int(rand.Reader, big.NewInt(1<<62)))
	p := ca{template, key}
	if parent != nil {
		p = *parent
	}
	der := must(x509.CreateCertificate(rand.Reader, template, p.cert, &key.PublicKey, p.key))
	return ca{must(x509.ParseCertificate(der)), key}
}

func newCA(name string, now time.Time, parent *ca) ca {
	return issue(&x509.Certificate{
		Subject:               pkix.Name{CommonName: name, Organization: []string{"virtual"}},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		IsCA:                  true,
		BasicConstraintsValid: true,
	}, newKey(elliptic.P384()), parent)
}

func newTSA(now time.Time, f flaw) (leaf, root ca) {
	root = newCA("tsa-root", now, nil)
	eku := must(asn1.Marshal([]asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 8}}))
	leaf = issue(&x509.Certificate{
		Subject:               pkix.Name{CommonName: "tsa"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		IsCA:                  f.tsaIsCA,
		BasicConstraintsValid: true,
		ExtraExtensions: []pkix.Extension{{
			Id: asn1.ObjectIdentifier{2, 5, 29, 37}, Critical: !f.tsaEKUNotCritical, Value: eku,
		}},
	}, newKey(elliptic.P256()), &root)
	return leaf, root
}

func fulcioExt(n int, v string) pkix.Extension {
	return pkix.Extension{
		Id:    asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, n},
		Value: must(asn1.MarshalWithParams(v, "utf8")),
	}
}

// sctExtension signs the certificate the CT log would see: template as issued,
// without an SCT list.
func sctExtension(precert *x509.Certificate, issuer *x509.Certificate, logID [32]byte, key *ecdsa.PrivateKey, now time.Time) pkix.Extension {
	ts := binary.BigEndian.AppendUint64(nil, uint64(now.UnixMilli()))
	issuerHash := sha256.Sum256(issuer.RawSubjectPublicKeyInfo)
	tbs := precert.RawTBSCertificate
	msg := append([]byte{0, 0}, ts...)
	msg = append(msg, 0, 1)
	msg = append(msg, issuerHash[:]...)
	msg = append(msg, byte(len(tbs)>>16), byte(len(tbs)>>8), byte(len(tbs)))
	msg = append(msg, tbs...)
	msg = append(msg, 0, 0)
	h := sha256.Sum256(msg)
	sig := must(ecdsa.SignASN1(rand.Reader, key, h[:]))
	sct := append([]byte{0}, logID[:]...)
	sct = append(sct, ts...)
	sct = append(sct, 0, 0, 4, 3)
	sct = binary.BigEndian.AppendUint16(sct, uint16(len(sig)))
	sct = append(sct, sig...)
	list := binary.BigEndian.AppendUint16(nil, uint16(len(sct)+2))
	list = binary.BigEndian.AppendUint16(list, uint16(len(sct)))
	list = append(list, sct...)
	return pkix.Extension{Id: asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 11129, 2, 4, 2}, Value: must(asn1.Marshal(list))}
}

func leafHash(b []byte) []byte {
	h := sha256.Sum256(append([]byte{0}, b...))
	return h[:]
}

func nodeHash(l, r []byte) []byte {
	h := sha256.Sum256(append(append([]byte{1}, l...), r...))
	return h[:]
}

// merkle returns the RFC 6962 root of leaves and the audit path for index i.
func merkle(leaves [][]byte, i int) (root []byte, path [][]byte) {
	if len(leaves) == 1 {
		return leaves[0], nil
	}
	k := 1
	for k*2 < len(leaves) {
		k *= 2
	}
	if i < k {
		l, p := merkle(leaves[:k], i)
		r, _ := merkle(leaves[k:], 0)
		return nodeHash(l, r), append(p, r)
	}
	l, _ := merkle(leaves[:k], 0)
	r, p := merkle(leaves[k:], i-k)
	return nodeHash(l, r), append(p, l)
}

func noteLine(name string, key ed25519.PrivateKey, text string) (line string, id [32]byte) {
	pub := key.Public().(ed25519.PublicKey)
	id = sha256.Sum256(append([]byte(name+"\n\x01"), pub...))
	sig := ed25519.Sign(key, []byte(text))
	return fmt.Sprintf("— %s %s\n", name, base64.StdEncoding.EncodeToString(append(id[:4:4], sig...))), id
}

// virtualBundle returns a Rekor v2 bundle for a local-eml release and the
// trusted root it verifies with.
func virtualBundle(f flaw) (bundleJSON, rootJSON []byte) {
	b64 := base64.StdEncoding.EncodeToString
	now := time.Now().UTC().Truncate(time.Second)
	if f.curve == nil {
		f.curve = elliptic.P256()
	}
	if f.repo == "" {
		f.repo = repoURI
	}
	if f.origin == "" {
		f.origin = virtualHost
	}
	if f.size == 0 {
		f.size = 1
	}

	// Signing certificate, with its SCT.
	fulcioRoot := newCA("fulcio-root", now, nil)
	fulcio := newCA("fulcio", now, &fulcioRoot)
	ctKey := newKey(elliptic.P256())
	ctSPKI := must(x509.MarshalPKIXPublicKey(&ctKey.PublicKey))
	ctID := sha256.Sum256(ctSPKI)
	ref := "refs/tags/" + virtualTag
	signer := f.repo + "/" + workflowPath + "@" + ref
	tmpl := x509.Certificate{
		NotBefore:   now.Add(-time.Minute),
		NotAfter:    now.Add(9 * time.Minute),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		URIs:        []*url.URL{must(url.Parse(signer))},
		ExtraExtensions: []pkix.Extension{
			fulcioExt(8, actionsIssuer), fulcioExt(9, signer), fulcioExt(11, "github-hosted"),
			fulcioExt(12, f.repo), fulcioExt(14, ref), fulcioExt(15, repoID),
			fulcioExt(16, repoOwnerURI), fulcioExt(17, repoOwnerID),
		},
	}
	leafKey := newKey(f.curve)
	serial := must(rand.Int(rand.Reader, big.NewInt(1<<62)))
	sign := func() *x509.Certificate {
		t := tmpl
		t.SerialNumber = serial
		return must(x509.ParseCertificate(must(x509.CreateCertificate(rand.Reader, &t, fulcio.cert, &leafKey.PublicKey, fulcio.key))))
	}
	leaf := sign()
	if !f.noSCT {
		k := ctKey
		if f.otherCTKey {
			k = newKey(elliptic.P256())
		}
		tmpl.ExtraExtensions = append(tmpl.ExtraExtensions, sctExtension(leaf, fulcio.cert, ctID, k, now))
		leaf = sign()
	}

	// Envelope.
	statement := must(json.Marshal(map[string]any{
		"_type":         "https://in-toto.io/Statement/v1",
		"predicateType": slsaV1,
		"subject":       []any{map[string]any{"name": virtualAsset, "digest": map[string]string{"sha256": fmt.Sprintf("%x", virtualDigest)}}},
		"predicate":     map[string]any{"buildDefinition": map[string]any{}},
	}))
	const payloadType = "application/vnd.in-toto+json"
	pae := fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(statement), statement)
	var digest []byte
	hashName, details := "SHA2_256", "PKIX_ECDSA_P256_SHA_256"
	switch f.curve {
	case elliptic.P384():
		h := sha512.Sum384(pae)
		digest, hashName, details = h[:], "SHA2_384", "PKIX_ECDSA_P384_SHA_384"
	default:
		h := sha256.Sum256(pae)
		digest = h[:]
	}
	sig := must(ecdsa.SignASN1(rand.Reader, leafKey, digest))

	// Log entry.
	logged := sig
	if f.entryForOtherSig {
		logged = must(ecdsa.SignASN1(rand.Reader, leafKey, digest))
	}
	body := fmt.Appendf(nil, `{"apiVersion":"0.0.2","kind":"hashedrekord","spec":{"hashedRekordV002":{"data":{"algorithm":"%s","digest":"%s"},"signature":{"content":"%s","verifier":{"keyDetails":"%s","x509Certificate":{"rawBytes":"%s"}}}}}}`,
		hashName, b64(digest), b64(logged), details, b64(leaf.Raw))
	leaves := make([][]byte, f.size)
	for i := range leaves {
		leaves[i] = leafHash([]byte{byte(i)})
	}
	leaves[f.index] = leafHash(body)
	treeRoot, path := merkle(leaves, f.index)
	hashes := make([]string, len(path))
	for i, p := range path {
		hashes[i] = b64(p)
	}
	logPub, logKey := must2(ed25519.GenerateKey(rand.Reader))
	noteKey := logKey
	if f.otherLogKey {
		_, noteKey = must2(ed25519.GenerateKey(rand.Reader))
	}
	text := fmt.Sprintf("%s\n%d\n%s\n", f.origin, f.size, b64(treeRoot))
	_, logID := noteLine(virtualHost, logKey, "")
	line, _ := noteLine(f.origin, noteKey, text)
	if f.witnessFirst {
		_, w := must2(ed25519.GenerateKey(rand.Reader))
		wl, _ := noteLine("witness.example", w, text)
		line = wl + line
	}

	// Timestamp.
	tsaLeaf, tsaRoot := newTSA(now, f)
	stampedSig, stampTime, stamper := sig, now, tsaLeaf
	if f.stampOtherSig {
		stampedSig = must(ecdsa.SignASN1(rand.Reader, leafKey, digest))
	}
	if f.stampLate {
		stampTime = now.Add(20 * time.Minute)
	}
	if f.otherTSA {
		stamper, _ = newTSA(now, f)
	}
	imprint := sha256.Sum256(stampedSig)
	ts := timestamp.Timestamp{
		HashAlgorithm:     crypto.SHA256,
		HashedMessage:     imprint[:],
		Time:              stampTime,
		Policy:            asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 2},
		SerialNumber:      big.NewInt(7),
		Accuracy:          time.Second,
		AddTSACertificate: f.embedTSACert,
	}
	stamps := []any{}
	if !f.noTimestamp {
		stamps = append(stamps, map[string]any{"signedTimestamp": b64(must(ts.CreateResponseWithOpts(stamper.cert, stamper.key, crypto.SHA256)))})
	}

	idx := fmt.Sprint(f.index)
	bundleJSON = must(json.Marshal(map[string]any{
		"mediaType": "application/vnd.dev.sigstore.bundle.v0.3+json",
		"verificationMaterial": map[string]any{
			"certificate": map[string]any{"rawBytes": b64(leaf.Raw)},
			"tlogEntries": []any{map[string]any{
				"logIndex":          idx,
				"logId":             map[string]any{"keyId": b64(logID[:])},
				"kindVersion":       map[string]any{"kind": "hashedrekord", "version": "0.0.2"},
				"canonicalizedBody": b64(body),
				"inclusionProof": map[string]any{
					"logIndex": idx, "treeSize": fmt.Sprint(f.size), "rootHash": b64(treeRoot), "hashes": hashes,
					"checkpoint": map[string]any{"envelope": text + "\n" + line},
				},
			}},
			"timestampVerificationData": map[string]any{"rfc3161Timestamps": stamps},
		},
		"dsseEnvelope": map[string]any{
			"payload": b64(statement), "payloadType": payloadType,
			"signatures": []any{map[string]any{"sig": b64(sig)}},
		},
	}))

	start := now.Add(-12 * time.Hour).Format(time.RFC3339)
	valid := map[string]any{"start": start}
	tsaValid := map[string]any{"start": start}
	if f.tsaExpiredInRoot {
		tsaValid["end"] = now.Add(-time.Hour).Format(time.RFC3339)
	}
	if f.otherCA {
		fulcioRoot = newCA("fulcio-root", now, nil)
		fulcio = newCA("fulcio", now, &fulcioRoot)
	}
	chain := func(cs ...ca) map[string]any {
		var out []any
		for _, c := range cs {
			out = append(out, map[string]any{"rawBytes": b64(c.cert.Raw)})
		}
		return map[string]any{"certificates": out}
	}
	log := func(host string, spki []byte, details string, id []byte) map[string]any {
		return map[string]any{
			"baseUrl": "https://" + host, "hashAlgorithm": "SHA2_256",
			"publicKey": map[string]any{"rawBytes": b64(spki), "keyDetails": details, "validFor": valid},
			"logId":     map[string]any{"keyId": b64(id)},
		}
	}
	rootJSON = must(json.Marshal(map[string]any{
		"mediaType": "application/vnd.dev.sigstore.trustedroot+json;version=0.1",
		"tlogs":     []any{log(virtualHost, must(x509.MarshalPKIXPublicKey(logPub)), "PKIX_ED25519", logID[:])},
		"ctlogs":    []any{log("ct.example", ctSPKI, "PKIX_ECDSA_P256_SHA_256", ctID[:])},
		"certificateAuthorities": []any{map[string]any{
			"uri": "https://fulcio.example", "certChain": chain(fulcio, fulcioRoot), "validFor": valid,
		}},
		"timestampAuthorities": []any{map[string]any{
			"uri": "https://tsa.example", "certChain": chain(tsaLeaf, tsaRoot), "validFor": tsaValid,
		}},
	}))
	return bundleJSON, rootJSON
}

func must2[A, B any](a A, b B, err error) (A, B) {
	if err != nil {
		panic(err)
	}
	return a, b
}

func TestRekorV2MatchesReference(t *testing.T) {
	cases := []struct {
		name string
		f    flaw
		ok   bool
	}{
		{"single entry", flaw{}, true},
		{"first of seven", flaw{size: 7}, true},
		{"middle of seven", flaw{size: 7, index: 3}, true},
		{"last of seven", flaw{size: 7, index: 6}, true},
		{"witness signs first", flaw{witnessFirst: true}, true},
		{"timestamp brings its certificate", flaw{embedTSACert: true}, true},
		{"P-384 signer", flaw{curve: elliptic.P384()}, true},

		{"no timestamp", flaw{noTimestamp: true}, false},
		{"unknown timestamp authority", flaw{otherTSA: true}, false},
		{"unknown timestamp authority with certificate", flaw{otherTSA: true, embedTSACert: true}, false},
		{"timestamp for another signature", flaw{stampOtherSig: true}, false},
		{"timestamp after the certificate ran out", flaw{stampLate: true}, false},
		{"timestamp authority no longer trusted", flaw{tsaExpiredInRoot: true}, false},
		{"timestamp authority EKU not critical", flaw{tsaEKUNotCritical: true}, false},
		{"timestamp authority certificate is a CA", flaw{tsaIsCA: true}, false},
		{"checkpoint signed by another key", flaw{otherLogKey: true}, false},
		{"checkpoint for another log", flaw{origin: "other.example"}, false},
		{"entry for another signature", flaw{entryForOtherSig: true}, false},
		{"no SCT", flaw{noSCT: true}, false},
		{"SCT by another key", flaw{otherCTKey: true}, false},
		{"unknown Fulcio CA", flaw{otherCA: true}, false},
		{"another repository", flaw{repo: "https://github.com/someone/else"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, rootJSON := virtualBundle(c.f)
			mine := updater.CheckBundle(raw, rootJSON, virtualTag, virtualAsset, virtualDigest)
			ref := oracleVerify(raw, must(root.NewTrustedRootFromJSON(rootJSON)), virtualTag, virtualAsset, virtualDigest)
			if (mine == nil) != c.ok || (ref == nil) != c.ok {
				t.Fatalf("want accepted=%v\n  ours:        %v\n  sigstore-go: %v", c.ok, mine, ref)
			}
		})
	}
}
