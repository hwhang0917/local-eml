package updater

import (
	"context"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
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
// Rekor and CT log keys, timestamp authority), copied from
// https://github.com/sigstore/root-signing/blob/main/targets/trusted_root.json.
// It already lists the Rekor v2 log, so bundles written after Sigstore moves
// to it still verify. If Sigstore ever rotates a key that isn't in here,
// in-app updates stop with a clear error until this file is refreshed; the
// install script and package managers keep working meanwhile.
//
//go:embed sigstore_trusted_root.json
var sigstoreTrustedRoot []byte

var trustedRoot = sync.OnceValues(func() (*root.TrustedRoot, error) {
	return root.NewTrustedRootFromJSON(sigstoreTrustedRoot)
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

// releaseIdentity is the certificate a genuine release build carries.
func releaseIdentity(tag string) (verify.CertificateIdentity, error) {
	ref := "refs/tags/" + tag
	signer := repoURI + "/" + workflowPath + "@" + ref
	san, err := verify.NewSANMatcher(signer, "")
	if err != nil {
		return verify.CertificateIdentity{}, err
	}
	issuer, err := verify.NewIssuerMatcher(actionsIssuer, "")
	if err != nil {
		return verify.CertificateIdentity{}, err
	}
	return verify.NewCertificateIdentity(san, issuer, certificate.Extensions{
		BuildSignerURI:                  signer,
		RunnerEnvironment:               "github-hosted",
		SourceRepositoryURI:             repoURI,
		SourceRepositoryRef:             ref,
		SourceRepositoryIdentifier:      repoID,
		SourceRepositoryOwnerURI:        repoOwnerURI,
		SourceRepositoryOwnerIdentifier: repoOwnerID,
	})
}

func verifyBundle(raw json.RawMessage, tr root.TrustedMaterial, tag, name string, digest []byte) error {
	if tag == "" {
		return errors.New("no release tag to check against")
	}
	var b bundle.Bundle
	if err := b.UnmarshalJSON(raw); err != nil {
		return fmt.Errorf("parse bundle: %w", err)
	}
	// One Rekor entry, an SCT from the CT log, and a trusted time (Rekor's
	// integration time or a timestamp authority's) inside the certificate's
	// ten-minute life. These are the defaults `gh attestation verify` uses
	// for public repositories.
	v, err := verify.NewVerifier(tr,
		verify.WithTransparencyLog(1),
		verify.WithSignedCertificateTimestamps(1),
		verify.WithObserverTimestamps(1),
	)
	if err != nil {
		return err
	}
	id, err := releaseIdentity(tag)
	if err != nil {
		return err
	}
	res, err := v.Verify(&b, verify.NewPolicy(
		verify.WithArtifactDigest("sha256", digest),
		verify.WithCertificateIdentity(id),
	))
	if err != nil {
		return err
	}
	if res.Statement == nil || res.Statement.GetPredicateType() != slsaV1 {
		return errors.New("attestation is not SLSA provenance")
	}
	want := hex.EncodeToString(digest)
	for _, sub := range res.Statement.GetSubject() {
		if sub.GetName() == name && strings.EqualFold(sub.GetDigest()["sha256"], want) {
			return nil
		}
	}
	return fmt.Errorf("statement does not list %s with this digest", name)
}
