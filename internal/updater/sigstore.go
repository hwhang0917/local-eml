package updater

// A small verifier for the Sigstore bundles that actions/attest-build-provenance
// writes: a DSSE envelope signed with a short-lived Fulcio certificate and
// recorded in Sigstore's public log, Rekor. It uses the standard library, plus
// github.com/smallstep/pkcs7 (which the app already ships for S/MIME) to read
// signed timestamps.
//
// Portions of this file are adapted from sigstore-go v1.3.0
// (https://github.com/sigstore/sigstore-go: pkg/verify/tlog.go,
// pkg/verify/sct.go, pkg/tlog/entry.go, pkg/verify/signature.go) and from the
// Sigstore libraries it calls for Rekor v2 and timestamps
// (https://github.com/sigstore/rekor-tiles: pkg/verify, pkg/note,
// pkg/types/hashedrekord; https://github.com/sigstore/timestamp-authority:
// pkg/verification), Copyright 2022, 2023 and 2025 The Sigstore Authors, licensed
// under the Apache License, Version 2.0 (see LICENSE-sigstore in this directory
// and THIRD_PARTY_NOTICES.txt). Changes: rewritten without their dependencies
// and cut down to the one bundle type Local Eml checks; the inclusion proof
// check follows RFC 9162 directly. sigstore-go itself is used, unmodified, only
// by the tests in sigstoreoracle/, which run both verifiers on the same real
// and tampered bundles and fail if they disagree, so it is not in the shipped
// binary.
//
// What is checked, in order:
//
//  1. The log entry, in either format:
//     Rekor v1: the signed entry timestamp (SET), which also gives the signing
//     time; the inclusion proof against a checkpoint signed by the same key;
//     and that the entry records this envelope's payload hash, signature and
//     certificate.
//     Rekor v2: that the entry is exactly the one this envelope and certificate
//     produce, and its inclusion proof against a checkpoint signed by the log.
//     These entries carry no time of their own.
//  2. The signing time: from the SET (v1) or from a timestamp over the
//     signature by a trusted timestamp authority (v2). When a bundle has both,
//     both must pass the checks below.
//  3. The certificate: valid at the signing time, and chaining to a Fulcio CA
//     that was valid then, for code signing.
//  4. An embedded SCT from a CT log in the trusted root.
//  5. The DSSE signature over the payload with the certificate's key.

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/sha256"
	_ "crypto/sha512" // SHA-384 and SHA-512 for crypto.Hash
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/smallstep/pkcs7"
)

const (
	bundleV03      = "application/vnd.dev.sigstore.bundle.v0.3+json"
	inTotoPayload  = "application/vnd.in-toto+json"
	maxTlogEntries = 32
	maxTimestamps  = 32
	maxProofHashes = 64
	keyP256SHA256  = "PKIX_ECDSA_P256_SHA_256"
	keyEd25519     = "PKIX_ED25519"
)

// errUnreadable marks a bundle this version doesn't know how to check: a newer
// format, or a signer, log or timestamp authority missing from the embedded
// trusted root. It says nothing about whether the bundle is genuine.
var errUnreadable = errors.New("not something this version can check")

func unreadable(format string, a ...any) error {
	return fmt.Errorf("%w: %w", errUnreadable, fmt.Errorf(format, a...))
}

// oidSCTList is the X.509 extension that carries embedded SCTs (RFC 6962).
var oidSCTList = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 11129, 2, 4, 2}

// Object identifiers in an RFC 3161 timestamp token.
var (
	oidContentType = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidTSTInfo     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 1, 4}
	oidExtKeyUsage = asn1.ObjectIdentifier{2, 5, 29, 37}
)

// hashByOID lists the hashes accepted in a timestamp.
var hashByOID = map[string]crypto.Hash{
	"2.16.840.1.101.3.4.2.1": crypto.SHA256,
	"2.16.840.1.101.3.4.2.2": crypto.SHA384,
	"2.16.840.1.101.3.4.2.3": crypto.SHA512,
}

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
	key   crypto.PublicKey // *ecdsa.PublicKey (P-256) or ed25519.PublicKey
	valid validFor
}

func (k logKey) verify(msg, sig []byte) bool {
	switch pub := k.key.(type) {
	case *ecdsa.PublicKey:
		h := sha256.Sum256(msg)
		return ecdsa.VerifyASN1(pub, h[:], sig)
	case ed25519.PublicKey:
		return ed25519.Verify(pub, msg, sig)
	}
	return false
}

type caChain struct {
	roots, intermediates *x509.CertPool
	valid                validFor
}

// tsa is a timestamp authority: its signing certificate, and the chain above it.
type tsa struct {
	caChain
	leaf *x509.Certificate
}

type sigstoreRoot struct {
	rekor  map[string]logKey // by hex log id
	ctlogs map[string]logKey
	cas    []caChain
	tsas   []tsa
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
	type rawCA struct {
		CertChain struct {
			Certificates []struct {
				RawBytes []byte `json:"rawBytes"`
			} `json:"certificates"`
		} `json:"certChain"`
		ValidFor validFor `json:"validFor"`
	}
	var raw struct {
		MediaType string   `json:"mediaType"`
		Tlogs     []rawKey `json:"tlogs"`
		CTLogs    []rawKey `json:"ctlogs"`
		CAs       []rawCA  `json:"certificateAuthorities"`
		TSAs      []rawCA  `json:"timestampAuthorities"`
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
			host := ""
			if u, err := url.Parse(k.BaseURL); err == nil {
				host = u.Hostname()
			}
			details := k.PublicKey.KeyDetails
			if details != keyP256SHA256 && details != keyEd25519 {
				continue
			}
			pub, err := x509.ParsePKIXPublicKey(k.PublicKey.RawBytes)
			if err != nil {
				return nil, err
			}
			// The log id is derived from the key; don't take it on trust.
			var id [sha256.Size]byte
			switch pub := pub.(type) {
			case *ecdsa.PublicKey:
				id = sha256.Sum256(k.PublicKey.RawBytes)
			case ed25519.PublicKey:
				// As in signed notes: name, newline, algorithm 1, key.
				id = sha256.Sum256(append([]byte(host+"\n\x01"), pub...))
			default:
				return nil, fmt.Errorf("log %x has an unexpected key type %T", k.LogID.KeyID, pub)
			}
			if !bytes.Equal(id[:], k.LogID.KeyID) {
				return nil, fmt.Errorf("log id %x does not match its key", k.LogID.KeyID)
			}
			out[hex.EncodeToString(k.LogID.KeyID)] = logKey{host: host, key: pub, valid: k.PublicKey.ValidFor}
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
	// chain splits a CA's certificates: the last is the root.
	chain := func(ca rawCA) (caChain, []*x509.Certificate, error) {
		c := caChain{roots: x509.NewCertPool(), intermediates: x509.NewCertPool(), valid: ca.ValidFor}
		var certs []*x509.Certificate
		for i, raw := range ca.CertChain.Certificates {
			cert, err := x509.ParseCertificate(raw.RawBytes)
			if err != nil {
				return c, nil, err
			}
			certs = append(certs, cert)
			if i == len(ca.CertChain.Certificates)-1 {
				c.roots.AddCert(cert)
			} else {
				c.intermediates.AddCert(cert)
			}
		}
		if len(certs) == 0 {
			return c, nil, errors.New("empty certificate chain")
		}
		return c, certs, nil
	}
	for _, raw := range raw.CAs {
		c, _, err := chain(raw)
		if err != nil {
			return nil, fmt.Errorf("certificate authority: %w", err)
		}
		r.cas = append(r.cas, c)
	}
	for _, raw := range raw.TSAs {
		c, certs, err := chain(raw)
		if err != nil {
			return nil, fmt.Errorf("timestamp authority: %w", err)
		}
		r.tsas = append(r.tsas, tsa{caChain: c, leaf: certs[0]})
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
		Timestamps  struct {
			RFC3161 []struct {
				SignedTimestamp []byte `json:"signedTimestamp"`
			} `json:"rfc3161Timestamps"`
		} `json:"timestampVerificationData"`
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
	leaf    *x509.Certificate
	payload []byte      // the in-toto statement
	times   []time.Time // every trusted signing time; at least one
}

// verifySigstoreBundle runs checks 1–5 from the file comment. It says nothing
// about who signed or what was signed; the caller checks the certificate's
// identity and the statement.
func verifySigstoreBundle(raw []byte, tr *sigstoreRoot) (*verifiedBundle, error) {
	var b sigstoreBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("parse bundle: %w", err)
	}
	if b.MediaType != bundleV03 {
		return nil, unreadable("bundle type %q", b.MediaType)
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

	// 1. Transparency log. One verified entry is enough.
	entries := b.VerificationMaterial.TlogEntries
	if len(entries) == 0 {
		return nil, errors.New("bundle has no transparency log entry")
	}
	if len(entries) > maxTlogEntries {
		return nil, fmt.Errorf("too many transparency log entries: %d", len(entries))
	}
	var log *logKey
	var times []time.Time
	var errs []error
	for _, e := range entries {
		l, t, err := verifyTlogEntry(e, tr, env.PayloadType, env.Payload, sig, leaf)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		log = &l
		if !t.IsZero() {
			times = append(times, t)
		}
		break
	}
	if log == nil {
		return nil, fmt.Errorf("transparency log: %w", errors.Join(errs...))
	}

	// 2. Signing time. A timestamp that doesn't verify doesn't count; without
	// any trusted time the bundle fails.
	stamps := b.VerificationMaterial.Timestamps.RFC3161
	if len(stamps) > maxTimestamps {
		return nil, fmt.Errorf("too many timestamps: %d", len(stamps))
	}
	errs = nil
	for _, s := range stamps {
		t, err := verifyTimestamp(s.SignedTimestamp, sig, tr)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		times = append(times, t)
	}
	if len(times) == 0 {
		if len(errs) == 0 {
			return nil, errors.New("bundle has no trusted signing time")
		}
		return nil, fmt.Errorf("signing time: %w", errors.Join(errs...))
	}

	// 3. Log key, certificate and chain, at every signing time.
	var issuer *x509.Certificate
	for _, when := range times {
		if !log.valid.contains(when) {
			return nil, errors.New("log key was not valid at the signing time")
		}
		if when.Before(leaf.NotBefore) || when.After(leaf.NotAfter) {
			return nil, fmt.Errorf("certificate was not valid at %s", when.UTC().Format(time.RFC3339))
		}
		if issuer = fulcioIssuer(leaf, tr, when); issuer == nil {
			return nil, unreadable("certificate does not chain to a trusted Fulcio CA")
		}
	}

	// 4. Certificate transparency.
	if err := verifyEmbeddedSCT(leaf, issuer, tr); err != nil {
		return nil, fmt.Errorf("certificate transparency: %w", err)
	}

	// 5. The envelope signature.
	if err := verifySignature(leaf.PublicKey, dssePAE(env.PayloadType, env.Payload), sig); err != nil {
		return nil, fmt.Errorf("envelope signature: %w", err)
	}
	return &verifiedBundle{leaf: leaf, payload: env.Payload, times: times}, nil
}

// fulcioIssuer returns the certificate that issued leaf, if leaf chains to a
// Fulcio CA trusted at when.
func fulcioIssuer(leaf *x509.Certificate, tr *sigstoreRoot, when time.Time) *x509.Certificate {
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
			return chains[0][1]
		}
	}
	return nil
}

// dssePAE is the DSSE pre-authentication encoding that gets signed.
func dssePAE(payloadType string, payload []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "DSSEv1 %d %s %d ", len(payloadType), payloadType, len(payload))
	b.Write(payload)
	return b.Bytes()
}

// signingAlgorithm returns the hash that goes with a certificate's key, and the
// names Sigstore gives the pair (P-256 with SHA-256, and so on).
func signingAlgorithm(pub crypto.PublicKey) (h crypto.Hash, hashName, keyDetails string, err error) {
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return 0, "", "", unreadable("signing key type %T", pub)
	}
	switch ec.Curve.Params().BitSize {
	case 256:
		return crypto.SHA256, "SHA2_256", keyP256SHA256, nil
	case 384:
		return crypto.SHA384, "SHA2_384", "PKIX_ECDSA_P384_SHA_384", nil
	case 521:
		return crypto.SHA512, "SHA2_512", "PKIX_ECDSA_P521_SHA_512", nil
	}
	return 0, "", "", unreadable("signing key curve")
}

func digest(h crypto.Hash, msg []byte) []byte {
	w := h.New()
	w.Write(msg)
	return w.Sum(nil)
}

// verifySignature checks an ASN.1 ECDSA signature.
func verifySignature(pub crypto.PublicKey, msg, sig []byte) error {
	h, _, _, err := signingAlgorithm(pub)
	if err != nil {
		return err
	}
	if !ecdsa.VerifyASN1(pub.(*ecdsa.PublicKey), digest(h, msg), sig) {
		return errors.New("signature does not match")
	}
	return nil
}

// --- Rekor ----------------------------------------------------------------

// verifyTlogEntry checks a log entry for this envelope and returns the log and,
// for Rekor v1, the integration time (zero for v2, which has none).
func verifyTlogEntry(e tlogEntry, tr *sigstoreRoot, payloadType string, payload, sig []byte, leaf *x509.Certificate) (logKey, time.Time, error) {
	fail := func(err error) (logKey, time.Time, error) { return logKey{}, time.Time{}, err }
	// The bundle's own kindVersion label is unsigned; the kind that counts is
	// the one in the logged body.
	var kind struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
	}
	if err := json.Unmarshal(e.CanonicalizedBody, &kind); err != nil {
		return fail(fmt.Errorf("parse entry body: %w", err))
	}
	v1 := kind.Kind == "dsse" && kind.APIVersion == "0.0.1"
	v2 := kind.Kind == "hashedrekord" && kind.APIVersion == "0.0.2"
	if !v1 && !v2 {
		return fail(unreadable("log entry kind %q %q", kind.Kind, kind.APIVersion))
	}
	log, ok := tr.rekor[hex.EncodeToString(e.LogID.KeyID)]
	if !ok {
		return fail(unreadable("entry from unknown log %x", e.LogID.KeyID))
	}
	p := e.InclusionProof
	if p == nil {
		return fail(errors.New("entry has no inclusion proof"))
	}
	leafHash := sha256.Sum256(append([]byte{0}, e.CanonicalizedBody...))
	if err := verifyInclusion(p.LogIndex, p.TreeSize, leafHash[:], p.Hashes, p.RootHash); err != nil {
		return fail(err)
	}
	if err := verifyCheckpoint(p.Checkpoint.Envelope, log, e.LogID.KeyID, p.TreeSize, p.RootHash, v2); err != nil {
		return fail(err)
	}
	if v2 {
		if e.InclusionPromise != nil {
			return fail(errors.New("Rekor v2 entry has a signed entry timestamp"))
		}
		if e.LogIndex != p.LogIndex {
			return fail(errors.New("entry index does not match the inclusion proof"))
		}
		want, err := rekorV2Body(payloadType, payload, sig, leaf)
		if err != nil {
			return fail(err)
		}
		if !bytes.Equal(e.CanonicalizedBody, want) {
			return fail(errors.New("entry does not match the envelope"))
		}
		return log, time.Time{}, nil
	}
	if e.InclusionPromise == nil {
		return fail(errors.New("Rekor v1 entry has no signed entry timestamp"))
	}
	// The SET signs the RFC 8785 canonical JSON of these four fields. Keys
	// are already in sorted order and none of the values needs escaping.
	set := fmt.Sprintf(`{"body":%q,"integratedTime":%d,"logID":%q,"logIndex":%d}`,
		base64.StdEncoding.EncodeToString(e.CanonicalizedBody), e.IntegratedTime, hex.EncodeToString(e.LogID.KeyID), e.LogIndex)
	if !log.verify([]byte(set), e.InclusionPromise.SignedEntryTimestamp) {
		return fail(errors.New("signed entry timestamp does not verify"))
	}
	if err := matchRekorV1Body(e.CanonicalizedBody, payload, sig, leaf); err != nil {
		return fail(err)
	}
	return log, time.Unix(e.IntegratedTime, 0), nil
}

// rekorV2Body is the entry Rekor v2 logs for an envelope: the RFC 8785
// canonical JSON of a hashedrekord 0.0.2 over the envelope's signed bytes.
// None of the values needs escaping.
func rekorV2Body(payloadType string, payload, sig []byte, leaf *x509.Certificate) ([]byte, error) {
	h, hashName, keyDetails, err := signingAlgorithm(leaf.PublicKey)
	if err != nil {
		return nil, err
	}
	b64 := base64.StdEncoding.EncodeToString
	return fmt.Appendf(nil, `{"apiVersion":"0.0.2","kind":"hashedrekord","spec":{"hashedRekordV002":{`+
		`"data":{"algorithm":"%s","digest":"%s"},`+
		`"signature":{"content":"%s","verifier":{"keyDetails":"%s","x509Certificate":{"rawBytes":"%s"}}}}}}`,
		hashName, b64(digest(h, dssePAE(payloadType, payload))), b64(sig), keyDetails, b64(leaf.Raw)), nil
}

// matchRekorV1Body checks that a dsse 0.0.1 entry records this envelope: same
// payload hash, signature and certificate.
func matchRekorV1Body(raw, payload, sig []byte, leaf *x509.Certificate) error {
	var body struct {
		Spec struct {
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
	if err := json.Unmarshal(raw, &body); err != nil {
		return fmt.Errorf("parse entry body: %w", err)
	}
	ph := sha256.Sum256(payload)
	if body.Spec.PayloadHash.Algorithm != "sha256" || !strings.EqualFold(body.Spec.PayloadHash.Value, hex.EncodeToString(ph[:])) {
		return errors.New("entry payload hash does not match the envelope")
	}
	if len(body.Spec.Signatures) != 1 || !bytes.Equal(body.Spec.Signatures[0].Signature, sig) {
		return errors.New("entry signature does not match the envelope")
	}
	blk, _ := pem.Decode(body.Spec.Signatures[0].Verifier)
	if blk == nil || !bytes.Equal(blk.Bytes, leaf.Raw) {
		return errors.New("entry certificate does not match the bundle")
	}
	return nil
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
// inclusion proof. sigstore-go doesn't compare the proof's own size (v1), or
// its size and root (v2), with the checkpoint's; checking them is stricter and
// costs nothing. exact is for Rekor v2, where the origin and signer name are
// the log's host name; v1 adds a tree id to the origin, and its signer name is
// not checked (as in sigstore-go). Signatures by witnesses are ignored.
func verifyCheckpoint(note string, log logKey, logID []byte, size int64, root []byte, exact bool) error {
	i := strings.Index(note, "\n\n")
	if i < 0 || !strings.HasSuffix(note, "\n") {
		return errors.New("malformed checkpoint")
	}
	text, sigs := note[:i+1], note[i+2:]
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) < 3 {
		return errors.New("malformed checkpoint")
	}
	if lines[0] != log.host && (exact || !strings.HasPrefix(lines[0], log.host+" ")) {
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
		name, b64, ok := strings.Cut(rest, " ")
		if !ok || (exact && name != log.host) {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(raw) < 5 || !bytes.Equal(raw[:4], logID[:4]) {
			continue
		}
		if log.verify([]byte(text), raw[4:]) {
			return nil
		}
	}
	return errors.New("checkpoint is not signed by the log")
}

// --- timestamps -----------------------------------------------------------

// verifyTimestamp checks an RFC 3161 timestamp response over sig against the
// timestamp authorities in the trusted root, and returns its time.
func verifyTimestamp(raw, sig []byte, tr *sigstoreRoot) (time.Time, error) {
	fail := func(err error) (time.Time, error) { return time.Time{}, err }
	var resp struct {
		Status struct {
			Status int
		}
		Token asn1.RawValue `asn1:"optional"`
	}
	if rest, err := asn1.Unmarshal(raw, &resp); err != nil || len(rest) != 0 {
		return fail(errors.New("malformed timestamp response"))
	}
	if resp.Status.Status != 0 || len(resp.Token.FullBytes) == 0 {
		return fail(errors.New("timestamp was not granted"))
	}
	p7, err := pkcs7.Parse(resp.Token.FullBytes)
	if err != nil {
		return fail(fmt.Errorf("parse timestamp: %w", err))
	}
	if len(p7.Signers) != 1 {
		return fail(errors.New("timestamp needs exactly one signer"))
	}
	if _, ok := hashByOID[p7.Signers[0].DigestAlgorithm.Algorithm.String()]; !ok {
		return fail(errors.New("timestamp is signed with an unsupported hash"))
	}
	// The signed attributes must say the content is a timestamp, so nothing
	// else the authority may sign can pass for one.
	var contentType asn1.ObjectIdentifier
	if err := p7.UnmarshalSignedAttribute(oidContentType, &contentType); err != nil || !contentType.Equal(oidTSTInfo) {
		return fail(errors.New("signed content is not a timestamp"))
	}
	var info struct {
		Version int
		Policy  asn1.ObjectIdentifier
		Imprint struct {
			Algorithm struct {
				OID    asn1.ObjectIdentifier
				Params asn1.RawValue `asn1:"optional"`
			}
			Hash []byte
		}
		Serial *big.Int
		Time   time.Time `asn1:"generalized"`
	}
	if rest, err := asn1.Unmarshal(p7.Content, &info); err != nil || len(rest) != 0 || info.Version != 1 {
		return fail(errors.New("malformed timestamp"))
	}
	h, ok := hashByOID[info.Imprint.Algorithm.OID.String()]
	if !ok || !bytes.Equal(digest(h, sig), info.Imprint.Hash) {
		return fail(errors.New("timestamp is for a different signature"))
	}

	for _, a := range tr.tsas {
		// Only the authority's certificate from the trusted root may be the
		// signer; one the response brings along is ignored.
		p7.Certificates = []*x509.Certificate{a.leaf}
		if p7.Verify() != nil {
			continue
		}
		if !a.valid.contains(info.Time) {
			return fail(errors.New("timestamp authority was not trusted at the time it gives"))
		}
		if a.leaf.IsCA || !hasCriticalEKU(a.leaf) {
			return fail(errors.New("timestamp authority certificate is not for timestamping only"))
		}
		if _, err := a.leaf.Verify(x509.VerifyOptions{
			Roots:         a.roots,
			Intermediates: a.intermediates,
			CurrentTime:   info.Time,
			KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping},
		}); err != nil {
			return fail(fmt.Errorf("timestamp authority certificate: %w", err))
		}
		return info.Time, nil
	}
	return fail(unreadable("timestamp is not signed by a trusted timestamp authority"))
}

// hasCriticalEKU reports whether timestamping is the certificate's only
// extended key usage and is marked critical, as RFC 3161 requires.
func hasCriticalEKU(cert *x509.Certificate) bool {
	if len(cert.ExtKeyUsage) != 1 || cert.ExtKeyUsage[0] != x509.ExtKeyUsageTimeStamping || len(cert.UnknownExtKeyUsage) != 0 {
		return false
	}
	for _, ext := range cert.Extensions {
		if ext.Id.Equal(oidExtKeyUsage) {
			return ext.Critical
		}
	}
	return false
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
		if log.verify(m.Bytes(), rest[4:]) {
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
