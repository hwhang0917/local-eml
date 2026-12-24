package updater

import (
	"context"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Build provenance check.
//
// SHA256SUMS sits in the same GitHub release as the binary, so whoever could
// replace one could replace both. release.yml also signs a SLSA provenance
// statement for every asset through Sigstore: GitHub Actions proves to
// Sigstore's certificate authority (Fulcio) that the job is release.yml in
// this repository at a given tag, Fulcio issues a short-lived certificate
// naming exactly that, and the signature is recorded in Sigstore's public
// transparency log (Rekor). A stolen release-upload token can't get such a
// certificate, so before an update is installed we fetch that statement and
// require that:
//
//   - the certificate chains to Sigstore's public-good root (embedded below),
//     and the signature was logged in Rekor while the certificate was valid;
//   - the certificate was issued to a GitHub-hosted run of release.yml in
//     hwhang0917/local-eml (pinned by repository and owner id as well as by
//     name, so a re-created repository of the same name doesn't pass) for
//     the very tag being installed;
//   - the signed statement is SLSA provenance and lists the file under its
//     own asset name with its SHA-256 (so another platform's binary from the
//     same release can't stand in for it).
//
// The statement is fetched from GitHub's attestations API, which serves
// public repositories without sign-in.

// attestationsAPI is a var so tests can point it at a local server.
var attestationsAPI = "https://api.github.com/repos/hwhang0917/local-eml/attestations/sha256:"

const (
	repoURI       = "https://github.com/hwhang0917/local-eml"
	repoID        = "1243134032"
	repoOwnerURI  = "https://github.com/hwhang0917"
	repoOwnerID   = "33582774"
	workflowPath  = ".github/workflows/release.yml"
	actionsIssuer = "https://token.actions.githubusercontent.com"
	slsaV1        = "https://slsa.dev/provenance/v1"
)

// sigstoreTrustedRoot is Sigstore's public-good trusted root (Fulcio CAs,
// Rekor and CT log keys, timestamp authority), copied unchanged from
// https://github.com/sigstore/root-signing/blob/main/targets/trusted_root.json
// (Copyright The Sigstore Authors, Apache-2.0; see THIRD_PARTY_NOTICES.txt).
// The checks themselves are in sigstore.go.
//
// Two things would stop in-app updates with a clear error until the app is
// updated by other means (install script, package manager) and this code is
// refreshed: Sigstore rotating to a key that isn't in this file, and GitHub's
// attestations moving to Rekor v2, which sigstore.go doesn't read yet (the
// file already lists the Rekor v2 key). Both are announced well ahead.
//
//go:embed sigstore_trusted_root.json
var sigstoreTrustedRoot []byte

var trustedRoot = sync.OnceValues(func() (*sigstoreRoot, error) {
	return parseTrustedRoot(sigstoreTrustedRoot)
})

// ErrNoProvenance means no attestation for the file passed the checks.
var ErrNoProvenance = errors.New("no valid build provenance")

// VerifyProvenance checks that the release asset name with SHA-256 sha256Hex
// was built by release.yml in this repository for tag, using the signed
// attestations GitHub stores for that digest. It returns nil only when one of
// them passes every check in the comment above. Like every other request it
// goes through netguard, so Offline mode refuses it.
func VerifyProvenance(ctx context.Context, tag, name, sha256Hex string) error {
	digest, err := hex.DecodeString(sha256Hex)
	if err != nil || len(digest) != 32 {
		return fmt.Errorf("bad sha256 %q", sha256Hex)
	}
	body, err := httpGetWith(ctx, attestationsAPI+strings.ToLower(sha256Hex), 30*time.Second,
		func(r *http.Request) {
			r.Header.Set("Accept", "application/vnd.github+json")
			r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		})
	if err != nil {
		return fmt.Errorf("fetch attestations: %w", err)
	}
	return verifyAttestations(body, tag, name, digest)
}

// verifyAttestations checks the attestations API response body. Split out so
// tests can feed recorded responses. Certificate and key validity are judged
// at the times Rekor and the timestamp authority vouch for, not the local
// clock, so a recorded bundle stays verifiable.
func verifyAttestations(body []byte, tag, name string, digest []byte) error {
	var resp struct {
		Attestations []struct {
			Bundle json.RawMessage `json:"bundle"`
		} `json:"attestations"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return fmt.Errorf("decode attestations: %w", err)
	}
	if len(resp.Attestations) == 0 {
		return fmt.Errorf("%w: GitHub has no attestation for this file", ErrNoProvenance)
	}
	tr, err := trustedRoot()
	if err != nil {
		return fmt.Errorf("load sigstore trusted root: %w", err)
	}
	// A file can carry several attestations (GitHub adds its own release
	// attestation, for one); any one that passes is enough.
	var errs []error
	for i, a := range resp.Attestations {
		err := verifyBundle(a.Bundle, tr, tag, name, digest)
		if err == nil {
			return nil
		}
		errs = append(errs, fmt.Errorf("attestation %d: %w", i+1, err))
	}
	return fmt.Errorf("%w: %w", ErrNoProvenance, errors.Join(errs...))
}

// checkReleaseIdentity checks that a verified certificate was issued to a
// GitHub-hosted run of release.yml in this repository for tag.
func checkReleaseIdentity(cert *x509.Certificate, tag string) error {
	ref := "refs/tags/" + tag
	signer := repoURI + "/" + workflowPath + "@" + ref
	if len(cert.URIs) != 1 || cert.URIs[0].String() != signer {
		got := make([]string, len(cert.URIs))
		for i, u := range cert.URIs {
			got[i] = u.String()
		}
		return fmt.Errorf("certificate is for %v, want %s", got, signer)
	}
	want := []struct {
		oid   int
		name  string
		value string
	}{
		{8, "OIDC issuer", actionsIssuer},
		{9, "build signer", signer},
		{11, "runner", "github-hosted"},
		{12, "source repository", repoURI},
		{14, "source ref", ref},
		{15, "repository id", repoID},
		{16, "repository owner", repoOwnerURI},
		{17, "repository owner id", repoOwnerID},
	}
	for _, w := range want {
		got, ok := fulcioExtension(cert, w.oid)
		if !ok || got != w.value {
			return fmt.Errorf("certificate %s is %q, want %q", w.name, got, w.value)
		}
	}
	return nil
}

func verifyBundle(raw json.RawMessage, tr *sigstoreRoot, tag, name string, digest []byte) error {
	if tag == "" {
		return errors.New("no release tag to check against")
	}
	vb, err := verifySigstoreBundle(raw, tr)
	if err != nil {
		return err
	}
	if err := checkReleaseIdentity(vb.leaf, tag); err != nil {
		return err
	}
	var st struct {
		Type          string `json:"_type"`
		PredicateType string `json:"predicateType"`
		Subject       []struct {
			Name   string            `json:"name"`
			Digest map[string]string `json:"digest"`
		} `json:"subject"`
	}
	if err := json.Unmarshal(vb.payload, &st); err != nil {
		return fmt.Errorf("parse statement: %w", err)
	}
	if st.Type != "https://in-toto.io/Statement/v1" || st.PredicateType != slsaV1 {
		return errors.New("attestation is not SLSA provenance")
	}
	want := hex.EncodeToString(digest)
	for _, sub := range st.Subject {
		if sub.Name == name && strings.EqualFold(sub.Digest["sha256"], want) {
			return nil
		}
	}
	return fmt.Errorf("statement does not list %s with this digest", name)
}
