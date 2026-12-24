package updater

// A small verifier for the Sigstore bundles that actions/attest-build-provenance
// writes: a DSSE envelope signed with a short-lived Fulcio certificate and
// recorded in Rekor v1. It uses only the standard library.
//
// Portions of this file are adapted from sigstore-go v1.3.0
// (https://github.com/sigstore/sigstore-go: pkg/verify/tlog.go,
// pkg/verify/sct.go, pkg/tlog/entry.go, pkg/verify/signature.go),
// Copyright 2023 The Sigstore Authors, licensed under the Apache License,
// Version 2.0 (see LICENSE-sigstore in this directory and
// THIRD_PARTY_NOTICES.txt). Changes: rewritten on the Go standard library and
// cut down to the one bundle type Local Eml checks; the inclusion proof check
// follows RFC 9162 directly. sigstore-go itself is used, unmodified, only in
// this package's tests (sigstore_oracle_test.go), which run both verifiers on
// the same real and tampered bundles and fail if they ever disagree, so it is
// not in the shipped binary.
//
// What is checked, in order:
//
//  1. The Rekor entry: its signed entry timestamp (SET) from a Rekor key in the
//     trusted root, valid at the entry's integration time; its inclusion proof
//     against a checkpoint signed by the same key; and that the entry records
//     this envelope's payload hash, signature and certificate.
//  2. The certificate: valid at the integration time, and chaining to a Fulcio
//     CA that was valid then, for code signing.
//  3. An embedded SCT from a CT log in the trusted root.
//  4. The DSSE signature over the payload with the certificate's key.
//
// Rekor v2 entries (no SET, time from a timestamp authority) are refused with
// a clear error; GitHub's attestations still use Rekor v1.

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	bundleV03       = "application/vnd.dev.sigstore.bundle.v0.3+json"
	inTotoPayload   = "application/vnd.in-toto+json"
	maxTlogEntries  = 32
	maxProofHashes  = 64
	keyP256SHA256   = "PKIX_ECDSA_P256_SHA_256"
	timeLayoutProto = time.RFC3339Nano
)

// oidSCTList is the X.509 extension that carries embedded SCTs (RFC 6962).
var oidSCTList = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 11129, 2, 4, 2}

// --- trusted root ---------------------------------------------------------

type validFor struct {
	Start *time.Time `json:"start"`
	End   *time.Time `json:"end"`
}

func (v validFor) contains(t time.Time) bool {
	if v.Start == nil || t.Before(*v.Start) {
		return false // a key with no start time is never trusted
	}
	return v.End == nil || !t.After(*v.End)
}

type logKey struct {
	host  string
	key   *ecdsa.PublicKey
	valid validFor
}

type caChain struct {
	roots, intermediates *x509.CertPool
	valid                validFor
}

type sigstoreRoot struct {
	rekor  map[string]logKey // by hex log id
	ctlogs map[string]logKey
	cas    []caChain
}

func parseTrustedRoot(data []byte) (*sigstoreRoot, error) {
	type rawKey struct {
		BaseURL   string `json:"baseUrl"`
		PublicKey struct {
			RawBytes   []byte   `json:"rawBytes"`
			KeyDetails string   `json:"keyDetails"`
			ValidFor   validFor `json:"validFor"`
		} `json:"publicKey"`
		LogID struct {
			KeyID []byte `json:"keyId"`
		} `json:"logId"`
	}
	var raw struct {
		MediaType string   `json:"mediaType"`
		Tlogs     []rawKey `json:"tlogs"`
		CTLogs    []rawKey `json:"ctlogs"`
		CAs       []struct {
			CertChain struct {
				Certificates []struct {
					RawBytes []byte `json:"rawBytes"`
				} `json:"certificates"`
			} `json:"certChain"`
			ValidFor validFor `json:"validFor"`
		} `json:"certificateAuthorities"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(raw.MediaType, "application/vnd.dev.sigstore.trustedroot+json") {
		return nil, fmt.Errorf("unexpected trusted root type %q", raw.MediaType)
	}
	keys := func(in []rawKey) (map[string]logKey, error) {
		out := map[string]logKey{}
		for _, k := range in {
			// Only ECDSA P-256 keys sign Rekor v1 entries and CT SCTs.
			// Others (the Ed25519 Rekor v2 log) are skipped.
			if k.PublicKey.KeyDetails != keyP256SHA256 {
				continue
			}
			pub, err := x509.ParsePKIXPublicKey(k.PublicKey.RawBytes)
			if err != nil {
				return nil, err
			}
			ec, ok := pub.(*ecdsa.PublicKey)
			if !ok {
				return nil, fmt.Errorf("log key %x is not ECDSA", k.LogID.KeyID)
			}
			// The log id is the SHA-256 of the key; don't take it on trust.
			if id := sha256.Sum256(k.PublicKey.RawBytes); !bytes.Equal(id[:], k.LogID.KeyID) {
				return nil, fmt.Errorf("log id %x does not match its key", k.LogID.KeyID)
			}
			host := ""
			if u, err := url.Parse(k.BaseURL); err == nil {
				host = u.Hostname()
			}
			out[hex.EncodeToString(k.LogID.KeyID)] = logKey{host: host, key: ec, valid: k.PublicKey.ValidFor}
		}
		return out, nil
	}
	r := &sigstoreRoot{}
	var err error
	if r.rekor, err = keys(raw.Tlogs); err != nil {
		return nil, fmt.Errorf("tlogs: %w", err)
	}
	if r.ctlogs, err = keys(raw.CTLogs); err != nil {
		return nil, fmt.Errorf("ctlogs: %w", err)
	}
	for _, ca := range raw.CAs {
		certs := ca.CertChain.Certificates
		if len(certs) == 0 {
			continue
		}
		c := caChain{roots: x509.NewCertPool(), intermediates: x509.NewCertPool(), valid: ca.ValidFor}
		for i, raw := range certs {
			cert, err := x509.ParseCertificate(raw.RawBytes)
			if err != nil {
				return nil, fmt.Errorf("certificate authority: %w", err)
			}
			if i == len(certs)-1 { // the chain ends at the root
				c.roots.AddCert(cert)
			} else {
				c.intermediates.AddCert(cert)
			}
		}
		r.cas = append(r.cas, c)
	}
	if len(r.rekor) == 0 || len(r.ctlogs) == 0 || len(r.cas) == 0 {
		return nil, errors.New("trusted root lacks Rekor, CT or Fulcio entries")
	}
	return r, nil
}

// --- bundle ---------------------------------------------------------------

type tlogEntry struct {
	LogIndex int64 `json:"logIndex,string"`
	LogID    struct {
		KeyID []byte `json:"keyId"`
	} `json:"logId"`
	IntegratedTime   int64 `json:"integratedTime,string"`
	InclusionPromise *struct {
		SignedEntryTimestamp []byte `json:"signedEntryTimestamp"`
	} `json:"inclusionPromise"`
	InclusionProof *struct {
		LogIndex   int64    `json:"logIndex,string"`
		RootHash   []byte   `json:"rootHash"`
		TreeSize   int64    `json:"treeSize,string"`
		Hashes     [][]byte `json:"hashes"`
		Checkpoint struct {
			Envelope string `json:"envelope"`
		} `json:"checkpoint"`
	} `json:"inclusionProof"`
	CanonicalizedBody []byte `json:"canonicalizedBody"`
}

type sigstoreBundle struct {
	MediaType            string `json:"mediaType"`
	VerificationMaterial struct {
		Certificate *struct {
			RawBytes []byte `json:"rawBytes"`
		} `json:"certificate"`
		TlogEntries []tlogEntry `json:"tlogEntries"`
	} `json:"verificationMaterial"`
	DSSEEnvelope *struct {
		Payload     []byte `json:"payload"`
		PayloadType string `json:"payloadType"`
		Signatures  []struct {
			Sig []byte `json:"sig"`
		} `json:"signatures"`
	} `json:"dsseEnvelope"`
}

// verifiedBundle is what a bundle proves once every check passes.
type verifiedBundle struct {
	leaf      *x509.Certificate
	payload   []byte // the in-toto statement
	timestamp time.Time
}

// verifySigstoreBundle runs checks 1–4 from the file comment. It says nothing
// about who signed or what was signed; the caller checks the certificate's
// identity and the statement.
func verifySigstoreBundle(raw []byte, tr *sigstoreRoot) (*verifiedBundle, error) {
	var b sigstoreBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("parse bundle: %w", err)
	}
	if b.MediaType != bundleV03 {
		return nil, fmt.Errorf("unsupported bundle type %q", b.MediaType)
	}
	env := b.DSSEEnvelope
	if env == nil {
		return nil, errors.New("bundle has no DSSE envelope")
	}
	if env.PayloadType != inTotoPayload {
		return nil, fmt.Errorf("unexpected payload type %q", env.PayloadType)
	}
	if len(env.Signatures) != 1 {
		return nil, errors.New("exactly one signature is required")
	}
	sig := env.Signatures[0].Sig
	if b.VerificationMaterial.Certificate == nil {
		return nil, errors.New("bundle has no signing certificate")
	}
	leaf, err := x509.ParseCertificate(b.VerificationMaterial.Certificate.RawBytes)
	if err != nil {
		return nil, fmt.Errorf("parse certificate: %w", err)
	}

	// 1. Transparency log. One verified entry is enough; its integration
	// time, vouched for by the SET, is the time the rest is judged at.
	entries := b.VerificationMaterial.TlogEntries
	if len(entries) == 0 {
		return nil, errors.New("bundle has no transparency log entry")
	}
	if len(entries) > maxTlogEntries {
		return nil, fmt.Errorf("too many transparency log entries: %d", len(entries))
	}
	var when time.Time
	var tlogErr error
	for _, e := range entries {
		t, err := verifyTlogEntry(e, tr, env.Payload, sig, leaf)
		if err == nil {
			when = t
			break
		}
		if tlogErr == nil {
			tlogErr = err
		}
	}
	if when.IsZero() {
		return nil, fmt.Errorf("transparency log: %w", tlogErr)
	}

	// 2. Certificate validity and chain, at the logged time.
	if when.Before(leaf.NotBefore) || when.After(leaf.NotAfter) {
		return nil, fmt.Errorf("certificate was not valid at %s", when.UTC().Format(time.RFC3339))
	}
	var chain []*x509.Certificate
	for _, ca := range tr.cas {
		if !ca.valid.contains(when) {
			continue
		}
		chains, err := leaf.Verify(x509.VerifyOptions{
			Roots:         ca.roots,
			Intermediates: ca.intermediates,
			CurrentTime:   when,
			KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		})
		if err == nil && len(chains) > 0 && len(chains[0]) >= 2 {
			chain = chains[0]
			break
		}
	}
	if chain == nil {
		return nil, errors.New("certificate does not chain to a trusted Fulcio CA")
	}

	// 3. Certificate transparency.
	if err := verifyEmbeddedSCT(leaf, chain[1], tr); err != nil {
		return nil, fmt.Errorf("certificate transparency: %w", err)
	}

	// 4. The envelope signature.
	if err := verifySignature(leaf.PublicKey, dssePAE(env.PayloadType, env.Payload), sig); err != nil {
		return nil, fmt.Errorf("envelope signature: %w", err)
	}
	return &verifiedBundle{leaf: leaf, payload: env.Payload, timestamp: when}, nil
}

// dssePAE is the DSSE pre-authentication encoding that gets signed.
func dssePAE(payloadType string, payload []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "DSSEv1 %d %s %d ", len(payloadType), payloadType, len(payload))
	b.Write(payload)
	return b.Bytes()
}

// verifySignature checks an ASN.1 ECDSA signature, hashing to match the
// curve as Sigstore does (P-256 with SHA-256, P-384 with SHA-384, P-521
// with SHA-512).
func verifySignature(pub crypto.PublicKey, msg, sig []byte) error {
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("unsupported key type %T", pub)
	}
	var digest []byte
	switch ec.Curve.Params().BitSize {
	case 256:
		h := sha256.Sum256(msg)
		digest = h[:]
	case 384:
		h := sha512.Sum384(msg)
		digest = h[:]
	case 521:
		h := sha512.Sum512(msg)
		digest = h[:]
	default:
		return errors.New("unsupported curve")
	}
	if !ecdsa.VerifyASN1(ec, digest, sig) {
		return errors.New("signature does not match")
	}
	return nil
}

func verifySHA256(key *ecdsa.PublicKey, msg, sig []byte) bool {
	h := sha256.Sum256(msg)
	return ecdsa.VerifyASN1(key, h[:], sig)
}

// --- Rekor ----------------------------------------------------------------

// verifyTlogEntry checks a Rekor v1 dsse entry and returns its integration
// time.
func verifyTlogEntry(e tlogEntry, tr *sigstoreRoot, payload, sig []byte, leaf *x509.Certificate) (time.Time, error) {
	// kindVersion is an unsigned label; the kind that counts is the one in
	// the signed body, checked below.
	if e.CanonicalizedBody == nil {
		return time.Time{}, errors.New("unsupported entry (only Rekor v1 dsse entries are supported)")
	}
	logID := hex.EncodeToString(e.LogID.KeyID)
	log, ok := tr.rekor[logID]
	if !ok {
		return time.Time{}, fmt.Errorf("entry from unknown log %s", logID)
	}
	if e.InclusionPromise == nil || e.InclusionProof == nil {
		return time.Time{}, errors.New("entry needs both a signed entry timestamp and an inclusion proof")
	}
	when := time.Unix(e.IntegratedTime, 0)
	if !log.valid.contains(when) {
		return time.Time{}, errors.New("log key was not valid at the integration time")
	}

	// The SET signs the RFC 8785 canonical JSON of these four fields. Keys
	// are already in sorted order and none of the values needs escaping.
	set := fmt.Sprintf(`{"body":%q,"integratedTime":%d,"logID":%q,"logIndex":%d}`,
		base64.StdEncoding.EncodeToString(e.CanonicalizedBody), e.IntegratedTime, logID, e.LogIndex)
	if !verifySHA256(log.key, []byte(set), e.InclusionPromise.SignedEntryTimestamp) {
		return time.Time{}, errors.New("signed entry timestamp does not verify")
	}

	p := e.InclusionProof
	leafHash := sha256.Sum256(append([]byte{0}, e.CanonicalizedBody...))
	if err := verifyInclusion(p.LogIndex, p.TreeSize, leafHash[:], p.Hashes, p.RootHash); err != nil {
		return time.Time{}, err
	}
	if err := verifyCheckpoint(p.Checkpoint.Envelope, log, e.LogID.KeyID, p.TreeSize, p.RootHash); err != nil {
		return time.Time{}, err
	}

	// The entry must be for this envelope: same payload hash, signature and
	// certificate.
	var body struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
		Spec       struct {
			PayloadHash struct {
				Algorithm string `json:"algorithm"`
				Value     string `json:"value"`
			} `json:"payloadHash"`
			Signatures []struct {
				Signature []byte `json:"signature"`
				Verifier  []byte `json:"verifier"`
			} `json:"signatures"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(e.CanonicalizedBody, &body); err != nil {
		return time.Time{}, fmt.Errorf("parse entry body: %w", err)
	}
	if body.Kind != "dsse" || body.APIVersion != "0.0.1" {
		return time.Time{}, errors.New("entry body is not a dsse 0.0.1 entry")
	}
	ph := sha256.Sum256(payload)
	if body.Spec.PayloadHash.Algorithm != "sha256" || !strings.EqualFold(body.Spec.PayloadHash.Value, hex.EncodeToString(ph[:])) {
		return time.Time{}, errors.New("entry payload hash does not match the envelope")
	}
	if len(body.Spec.Signatures) != 1 || !bytes.Equal(body.Spec.Signatures[0].Signature, sig) {
		return time.Time{}, errors.New("entry signature does not match the envelope")
	}
	blk, _ := pem.Decode(body.Spec.Signatures[0].Verifier)
	if blk == nil || !bytes.Equal(blk.Bytes, leaf.Raw) {
		return time.Time{}, errors.New("entry certificate does not match the bundle")
	}
	return when, nil
}

// verifyInclusion checks an RFC 6962 Merkle audit path (the algorithm in
// RFC 9162 section 2.1.3.2).
func verifyInclusion(index, size int64, leafHash []byte, proof [][]byte, root []byte) error {
	if index < 0 || size <= 0 || index >= size {
		return errors.New("inclusion proof index out of range")
	}
	if len(proof) > maxProofHashes {
		return errors.New("inclusion proof too long")
	}
	node := func(l, r []byte) []byte {
		h := sha256.New()
		h.Write([]byte{1})
		h.Write(l)
		h.Write(r)
		return h.Sum(nil)
	}
	fn, sn := index, size-1
	r := leafHash
	for _, p := range proof {
		if len(p) != sha256.Size {
			return errors.New("inclusion proof has a malformed hash")
		}
		if sn == 0 {
			return errors.New("inclusion proof too long")
		}
		if fn&1 == 1 || fn == sn {
			r = node(p, r)
			for fn&1 == 0 && fn != 0 {
				fn >>= 1
				sn >>= 1
			}
		} else {
			r = node(r, p)
		}
		fn >>= 1
		sn >>= 1
	}
	if sn != 0 {
		return errors.New("inclusion proof too short")
	}
	if !bytes.Equal(r, root) {
		return errors.New("inclusion proof does not match the root hash")
	}
	return nil
}

// verifyCheckpoint checks a signed tree head in the signed-note format:
//
//	<origin>\n<tree size>\n<base64 root hash>\n[other lines]\n\n— <name> <base64(key hint || signature)>\n
//
// It must be signed by log's key and name the same size and root as the
// inclusion proof. sigstore-go compares only the root; checking the size as
// well is stricter and costs nothing.
func verifyCheckpoint(note string, log logKey, logID []byte, size int64, root []byte) error {
	i := strings.Index(note, "\n\n")
	if i < 0 {
		return errors.New("malformed checkpoint")
	}
	text, sigs := note[:i+1], note[i+2:]
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) < 3 {
		return errors.New("malformed checkpoint")
	}
	if log.host != "" && !strings.HasPrefix(lines[0], log.host+" ") && lines[0] != log.host {
		return fmt.Errorf("checkpoint is for %q", lines[0])
	}
	n, err := strconv.ParseInt(lines[1], 10, 64)
	if err != nil || n != size {
		return errors.New("checkpoint tree size does not match the inclusion proof")
	}
	if h, err := base64.StdEncoding.DecodeString(lines[2]); err != nil || !bytes.Equal(h, root) {
		return errors.New("checkpoint root hash does not match the inclusion proof")
	}
	for _, line := range strings.Split(sigs, "\n") {
		rest, ok := strings.CutPrefix(line, "— ")
		if !ok {
			continue
		}
		// The key hint and signature identify the signer; the name before
		// them is not signed, so it is not checked (as in sigstore-go).
		_, b64, ok := strings.Cut(rest, " ")
		if !ok {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(raw) < 5 || !bytes.Equal(raw[:4], logID[:4]) {
			continue
		}
		if verifySHA256(log.key, []byte(text), raw[4:]) {
			return nil
		}
	}
	return errors.New("checkpoint is not signed by the log")
}

// --- certificate transparency ---------------------------------------------

// verifyEmbeddedSCT checks that one SCT embedded in leaf was signed by a CT
// log from the trusted root over the precertificate (leaf without the SCT
// list, issued by issuer), per RFC 6962 section 3.2.
func verifyEmbeddedSCT(leaf, issuer *x509.Certificate, tr *sigstoreRoot) error {
	var extVal []byte
	for _, ext := range leaf.Extensions {
		if ext.Id.Equal(oidSCTList) {
			extVal = ext.Value
		}
	}
	if extVal == nil {
		return errors.New("certificate has no embedded SCT")
	}
	var list []byte
	if rest, err := asn1.Unmarshal(extVal, &list); err != nil || len(rest) != 0 {
		return errors.New("malformed SCT list")
	}
	scts, err := splitTLSList(list)
	if err != nil {
		return err
	}
	tbs, err := removeSCTList(leaf.RawTBSCertificate)
	if err != nil {
		return err
	}
	issuerKeyHash := sha256.Sum256(issuer.RawSubjectPublicKeyInfo)
	for _, s := range scts {
		// version(1) log_id(32) timestamp(8) extensions<0..2^16-1>
		// hash_alg(1) sig_alg(1) signature<0..2^16-1>
		if len(s) < 1+32+8+2 || s[0] != 0 {
			continue
		}
		id, ts := s[1:33], s[33:41]
		extLen := int(binary.BigEndian.Uint16(s[41:43]))
		if len(s) < 43+extLen+4 {
			continue
		}
		exts := s[43 : 43+extLen]
		rest := s[43+extLen:]
		hashAlg, sigAlg := rest[0], rest[1]
		sigLen := int(binary.BigEndian.Uint16(rest[2:4]))
		if hashAlg != 4 || sigAlg != 3 || len(rest) != 4+sigLen { // SHA-256, ECDSA
			continue
		}
		log, ok := tr.ctlogs[hex.EncodeToString(id)]
		if !ok {
			continue
		}
		when := time.UnixMilli(int64(binary.BigEndian.Uint64(ts)))
		if !log.valid.contains(when) {
			continue
		}
		var m bytes.Buffer
		m.WriteByte(0)               // sct_version v1
		m.WriteByte(0)               // signature_type certificate_timestamp
		m.Write(ts)                  // timestamp
		m.Write([]byte{0, 1})        // entry_type precert_entry
		m.Write(issuerKeyHash[:])    // issuer_key_hash
		m.Write(uint24(len(tbs)))    // tbs_certificate length
		m.Write(tbs)                 //
		m.Write(uint16be(len(exts))) // extensions
		m.Write(exts)                //
		if verifySHA256(log.key, m.Bytes(), rest[4:]) {
			return nil
		}
	}
	return errors.New("no SCT from a trusted CT log verifies")
}

// splitTLSList splits a TLS vector of uint16-length-prefixed items, itself
// prefixed by a uint16 total length.
func splitTLSList(b []byte) ([][]byte, error) {
	if len(b) < 2 || int(binary.BigEndian.Uint16(b)) != len(b)-2 {
		return nil, errors.New("malformed SCT list")
	}
	b = b[2:]
	var out [][]byte
	for len(b) > 0 {
		if len(b) < 2 {
			return nil, errors.New("malformed SCT list")
		}
		n := int(binary.BigEndian.Uint16(b))
		if len(b) < 2+n {
			return nil, errors.New("malformed SCT list")
		}
		out = append(out, b[2:2+n])
		b = b[2+n:]
	}
	return out, nil
}

// removeSCTList re-encodes a TBSCertificate without its SCT list extension,
// which is the precertificate the CT log signed.
func removeSCTList(rawTBS []byte) ([]byte, error) {
	var tbs asn1.RawValue
	if rest, err := asn1.Unmarshal(rawTBS, &tbs); err != nil || len(rest) != 0 || tbs.Tag != asn1.TagSequence {
		return nil, errors.New("malformed TBSCertificate")
	}
	var fields []byte
	found := false
	for rest := tbs.Bytes; len(rest) > 0; {
		var f asn1.RawValue
		var err error
		if rest, err = asn1.Unmarshal(rest, &f); err != nil {
			return nil, errors.New("malformed TBSCertificate")
		}
		if f.Class != asn1.ClassContextSpecific || f.Tag != 3 {
			fields = append(fields, f.FullBytes...)
			continue
		}
		// [3] EXPLICIT Extensions ::= SEQUENCE OF Extension
		var seq asn1.RawValue
		if r, err := asn1.Unmarshal(f.Bytes, &seq); err != nil || len(r) != 0 || seq.Tag != asn1.TagSequence {
			return nil, errors.New("malformed extensions")
		}
		var kept []byte
		for er := seq.Bytes; len(er) > 0; {
			var ext asn1.RawValue
			if er, err = asn1.Unmarshal(er, &ext); err != nil {
				return nil, errors.New("malformed extension")
			}
			var id asn1.ObjectIdentifier
			if _, err := asn1.Unmarshal(ext.Bytes, &id); err != nil {
				return nil, errors.New("malformed extension")
			}
			if id.Equal(oidSCTList) {
				found = true
				continue
			}
			kept = append(kept, ext.FullBytes...)
		}
		newSeq, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSequence, IsCompound: true, Bytes: kept})
		if err != nil {
			return nil, err
		}
		wrapped, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 3, IsCompound: true, Bytes: newSeq})
		if err != nil {
			return nil, err
		}
		fields = append(fields, wrapped...)
	}
	if !found {
		return nil, errors.New("no SCT list in certificate")
	}
	return asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSequence, IsCompound: true, Bytes: fields})
}

func uint16be(n int) []byte { return []byte{byte(n >> 8), byte(n)} }
func uint24(n int) []byte   { return []byte{byte(n >> 16), byte(n >> 8), byte(n)} }

// --- Fulcio certificate fields --------------------------------------------

// fulcioExtension returns a Fulcio extension value (1.3.6.1.4.1.57264.1.<n>,
// n ≥ 8), which is a DER-encoded UTF8String.
func fulcioExtension(cert *x509.Certificate, n int) (string, bool) {
	oid := asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, n}
	for _, ext := range cert.Extensions {
		if !ext.Id.Equal(oid) {
			continue
		}
		var s string
		if rest, err := asn1.UnmarshalWithParams(ext.Value, &s, "utf8"); err != nil || len(rest) != 0 {
			return "", false
		}
		return s, true
	}
	return "", false
}
