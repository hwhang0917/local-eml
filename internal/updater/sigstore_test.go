package updater

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// provenanceBundle returns the release.yml bundle from the v0.23.0 fixture
// and its certificate.
func provenanceBundle(t *testing.T) ([]byte, *x509.Certificate) {
	t.Helper()
	var resp struct {
		Attestations []struct {
			Initiator string          `json:"initiator"`
			Bundle    json.RawMessage `json:"bundle"`
		} `json:"attestations"`
	}
	if err := json.Unmarshal(loadAttestations(t), &resp); err != nil {
		t.Fatal(err)
	}
	for _, a := range resp.Attestations {
		if a.Initiator != "user" {
			continue
		}
		var b sigstoreBundle
		if err := json.Unmarshal(a.Bundle, &b); err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(b.VerificationMaterial.Certificate.RawBytes)
		if err != nil {
			t.Fatal(err)
		}
		return a.Bundle, cert
	}
	t.Fatal("no provenance bundle in fixture")
	return nil, nil
}

func testRoot(t *testing.T) *sigstoreRoot {
	t.Helper()
	tr, err := parseTrustedRoot(sigstoreTrustedRoot)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestVerifySigstoreBundleReal(t *testing.T) {
	raw, cert := provenanceBundle(t)
	vb, err := verifySigstoreBundle(raw, testRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if !vb.leaf.Equal(cert) {
		t.Fatal("wrong leaf")
	}
	if len(vb.times) != 1 || vb.times[0].Before(cert.NotBefore) || vb.times[0].After(cert.NotAfter) {
		t.Fatalf("signing times %v, want one inside the certificate's life", vb.times)
	}
	if err := checkReleaseIdentity(vb.leaf, "v0.23.0"); err != nil {
		t.Fatal(err)
	}
}

// With the Fulcio CAs' validity moved away from the signing time, the chain
// must not verify.
func TestVerifySigstoreBundleNeedsCAValidAtSigningTime(t *testing.T) {
	raw, _ := provenanceBundle(t)
	tr := testRoot(t)
	end := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range tr.cas {
		tr.cas[i].valid.End = &end
	}
	_, err := verifySigstoreBundle(raw, tr)
	if err == nil || !strings.Contains(err.Error(), "does not chain to a trusted Fulcio CA") {
		t.Fatalf("got %v", err)
	}
}

func TestVerifySigstoreBundleNeedsKnownLogs(t *testing.T) {
	raw, _ := provenanceBundle(t)
	tr := testRoot(t)
	tr.rekor = map[string]logKey{}
	if _, err := verifySigstoreBundle(raw, tr); err == nil || !strings.Contains(err.Error(), "unknown log") {
		t.Fatalf("no Rekor key: got %v", err)
	}
	tr = testRoot(t)
	tr.ctlogs = map[string]logKey{}
	if _, err := verifySigstoreBundle(raw, tr); err == nil || !strings.Contains(err.Error(), "no SCT from a trusted CT log") {
		t.Fatalf("no CT key: got %v", err)
	}
}

func TestEmbeddedSCTNeedsTheRealIssuer(t *testing.T) {
	_, cert := provenanceBundle(t)
	// The leaf as its own "issuer": the issuer key hash changes, so the SCT
	// signature (over the precertificate) must fail.
	if err := verifyEmbeddedSCT(cert, cert, testRoot(t)); err == nil {
		t.Fatal("SCT verified against the wrong issuer")
	}
}

func TestRemoveSCTList(t *testing.T) {
	_, cert := provenanceBundle(t)
	tbs, err := removeSCTList(cert.RawTBSCertificate)
	if err != nil {
		t.Fatal(err)
	}
	if len(tbs) >= len(cert.RawTBSCertificate) {
		t.Fatal("nothing removed")
	}
	if _, err := removeSCTList(tbs); err == nil {
		t.Fatal("second removal should find no SCT list")
	}
}

func TestVerifyInclusion(t *testing.T) {
	leaf := func(b byte) []byte {
		h := sha256.Sum256([]byte{0, b})
		return h[:]
	}
	node := func(l, r []byte) []byte {
		h := sha256.New()
		h.Write([]byte{1})
		h.Write(l)
		h.Write(r)
		return h.Sum(nil)
	}
	// A tree of three leaves: root = H(H(a,b), c).
	a, b, c := leaf('a'), leaf('b'), leaf('c')
	ab := node(a, b)
	root := node(ab, c)
	ok := []struct {
		index int64
		h     []byte
		proof [][]byte
	}{
		{0, a, [][]byte{b, c}},
		{1, b, [][]byte{a, c}},
		{2, c, [][]byte{ab}},
	}
	for _, k := range ok {
		if err := verifyInclusion(k.index, 3, k.h, k.proof, root); err != nil {
			t.Errorf("index %d: %v", k.index, err)
		}
	}
	bad := []struct {
		name        string
		index, size int64
		h           []byte
		proof       [][]byte
	}{
		{"wrong leaf", 0, 3, b, [][]byte{b, c}},
		{"swapped index", 1, 3, a, [][]byte{b, c}},
		{"too short", 0, 3, a, [][]byte{b}},
		{"too long", 2, 3, c, [][]byte{ab, a}},
		{"index past end", 3, 3, c, [][]byte{ab}},
		{"negative index", -1, 3, a, [][]byte{b, c}},
		{"short hash", 2, 3, c, [][]byte{ab[:31]}},
	}
	for _, k := range bad {
		if err := verifyInclusion(k.index, k.size, k.h, k.proof, root); err == nil {
			t.Errorf("%s: accepted", k.name)
		}
	}
}

func TestCheckReleaseIdentity(t *testing.T) {
	_, cert := provenanceBundle(t)
	for _, tag := range []string{"v0.23.1", "v0.23", "0.23.0", ""} {
		if err := checkReleaseIdentity(cert, tag); err == nil {
			t.Errorf("tag %q accepted", tag)
		}
	}
	// A certificate from another repository: change one extension.
	other := *cert
	other.Extensions = append(other.Extensions[:0:0], cert.Extensions...)
	for i, ext := range other.Extensions {
		if ext.Id.String() == "1.3.6.1.4.1.57264.1.15" { // repository id
			e := ext
			e.Value = append([]byte(nil), ext.Value...)
			e.Value[len(e.Value)-1] ^= 1
			other.Extensions[i] = e
		}
	}
	if err := checkReleaseIdentity(&other, "v0.23.0"); err == nil || !strings.Contains(err.Error(), "repository id") {
		t.Fatalf("other repository id: got %v", err)
	}
}
