package sigstoreoracle

// Differential tests: the hand-written verifier in ../sigstore.go must accept
// and reject what sigstore-go (github.com/sigstore/sigstore-go, the reference
// Go implementation, used the way `gh attestation verify` does) accepts and
// rejects. This is a separate module so sigstore-go never enters local-eml's
// go.mod or binary. Run with: cd internal/updater/sigstoreoracle && go test ./...

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/updater"
	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

// The release identity, written out again here rather than shared, so a
// mistake in the updater's copy can't hide in both.
const (
	repoURI       = "https://github.com/hwhang0917/local-eml"
	repoID        = "1243134032"
	repoOwnerURI  = "https://github.com/hwhang0917"
	repoOwnerID   = "33582774"
	workflowPath  = ".github/workflows/release.yml"
	actionsIssuer = "https://token.actions.githubusercontent.com"
	slsaV1        = "https://slsa.dev/provenance/v1"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// oracleVerify is the same policy as verifyBundle, done by sigstore-go.
func oracleVerify(raw []byte, tr root.TrustedMaterial, tag, name string, digest []byte) error {
	var b bundle.Bundle
	if err := b.UnmarshalJSON(raw); err != nil {
		return err
	}
	v, err := verify.NewVerifier(tr,
		verify.WithTransparencyLog(1),
		verify.WithSignedCertificateTimestamps(1),
		verify.WithObserverTimestamps(1),
	)
	if err != nil {
		return err
	}
	ref := "refs/tags/" + tag
	signer := repoURI + "/" + workflowPath + "@" + ref
	san, _ := verify.NewSANMatcher(signer, "")
	iss, _ := verify.NewIssuerMatcher(actionsIssuer, "")
	id, err := verify.NewCertificateIdentity(san, iss, certificate.Extensions{
		BuildSignerURI:                  signer,
		RunnerEnvironment:               "github-hosted",
		SourceRepositoryURI:             repoURI,
		SourceRepositoryRef:             ref,
		SourceRepositoryIdentifier:      repoID,
		SourceRepositoryOwnerURI:        repoOwnerURI,
		SourceRepositoryOwnerIdentifier: repoOwnerID,
	})
	if err != nil {
		return err
	}
	res, err := v.Verify(&b, verify.NewPolicy(verify.WithArtifactDigest("sha256", digest), verify.WithCertificateIdentity(id)))
	if err != nil {
		return err
	}
	if res.Statement.GetPredicateType() != slsaV1 {
		return fmt.Errorf("predicate %s", res.Statement.GetPredicateType())
	}
	for _, s := range res.Statement.GetSubject() {
		if s.GetName() == name && s.GetDigest()["sha256"] == hex.EncodeToString(digest) {
			return nil
		}
	}
	return fmt.Errorf("no subject %s", name)
}

type fixtureBundle struct {
	file, tag, asset string
	digest           []byte
	raw              []byte
}

// loadFixtureBundles returns every bundle in testdata, with the tag, asset
// name and digest it should verify for (read from its own statement, which
// the verifiers then check independently).
func loadFixtureBundles(t *testing.T) []fixtureBundle {
	t.Helper()
	files, err := filepath.Glob("../testdata/attestations-*.json")
	if err != nil || len(files) < 3 {
		t.Fatalf("want at least 3 fixtures, got %v %v", files, err)
	}
	var out []fixtureBundle
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var resp struct {
			Attestations []struct {
				Bundle json.RawMessage `json:"bundle"`
			} `json:"attestations"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			t.Fatal(err)
		}
		for _, a := range resp.Attestations {
			var b struct {
				DSSEEnvelope struct {
					Payload []byte `json:"payload"`
				} `json:"dsseEnvelope"`
			}
			if err := json.Unmarshal(a.Bundle, &b); err != nil {
				t.Fatal(err)
			}
			var st struct {
				Subject []struct {
					Name   string            `json:"name"`
					Digest map[string]string `json:"digest"`
				} `json:"subject"`
				Predicate struct {
					Tag             string `json:"tag"`
					BuildDefinition struct {
						ExternalParameters struct {
							Workflow struct {
								Ref string `json:"ref"`
							} `json:"workflow"`
						} `json:"externalParameters"`
					} `json:"buildDefinition"`
				} `json:"predicate"`
			}
			if err := json.Unmarshal(b.DSSEEnvelope.Payload, &st); err != nil {
				t.Fatal(err)
			}
			tag := st.Predicate.Tag
			if ref := st.Predicate.BuildDefinition.ExternalParameters.Workflow.Ref; ref != "" {
				tag = ref[len("refs/tags/"):]
			}
			fb := fixtureBundle{file: filepath.Base(f), tag: tag, raw: a.Bundle}
			for _, s := range st.Subject {
				if d := s.Digest["sha256"]; d != "" && s.Name != "" {
					fb.asset = s.Name
					fb.digest = mustHex(t, d)
					break
				}
			}
			out = append(out, fb)
		}
	}
	return out
}

func agree(t *testing.T, label string, otr root.TrustedMaterial, raw []byte, tag, asset string, digest []byte) bool {
	t.Helper()
	mine := updater.CheckBundle(raw, tag, asset, digest)
	ref := oracleVerify(raw, otr, tag, asset, digest)
	switch {
	case mine == nil && ref != nil:
		t.Errorf("%s: we accept what sigstore-go rejects: %v", label, ref)
	case mine != nil && ref == nil && !strings.Contains(label, ".inclusionProof.treeSize"):
		// The one place we are deliberately stricter: the checkpoint's
		// tree size must match the proof's (sigstore-go compares only the
		// root hash).
		t.Errorf("%s: we reject what sigstore-go accepts: %v", label, mine)
	}
	return mine == nil
}

func oracleRoot(t *testing.T) root.TrustedMaterial {
	t.Helper()
	otr, err := root.NewTrustedRootFromJSON(updater.TrustedRootJSON())
	if err != nil {
		t.Fatal(err)
	}
	return otr
}

// Real bundles, and the same bundles checked against the wrong tag, asset
// name or file.
func TestSigstoreMatchesReferenceOnRealBundles(t *testing.T) {
	otr := oracleRoot(t)
	accepted := 0
	for _, fb := range loadFixtureBundles(t) {
		label := fb.file + " " + fb.tag
		if agree(t, label, otr, fb.raw, fb.tag, fb.asset, fb.digest) {
			accepted++
		}
		agree(t, label+" wrong tag", otr, fb.raw, fb.tag+".1", fb.asset, fb.digest)
		agree(t, label+" wrong asset", otr, fb.raw, fb.tag, fb.asset+"x", fb.digest)
		other := bytes.Repeat([]byte{0xab}, 32)
		agree(t, label+" wrong digest", otr, fb.raw, fb.tag, fb.asset, other)
	}
	// Each fixture holds our build provenance (accepted) and GitHub's own
	// release attestation (rejected by both: not our signer).
	if accepted != 3 {
		t.Fatalf("%d bundles accepted, want 3", accepted)
	}
}

// Every string and number in every bundle, changed in a few places: the two
// verifiers must agree on each result, and nothing tampered may pass.
func TestSigstoreMatchesReferenceOnTamperedBundles(t *testing.T) {
	otr := oracleRoot(t)
	n := 0
	for _, fb := range loadFixtureBundles(t) {
		var doc any
		if err := json.Unmarshal(fb.raw, &doc); err != nil {
			t.Fatal(err)
		}
		for _, m := range mutations(doc, "") {
			n++
			raw, err := json.Marshal(m.doc)
			if err != nil {
				t.Fatal(err)
			}
			if agree(t, fb.file+" "+m.label, otr, raw, fb.tag, fb.asset, fb.digest) && !unsignedField(doc, m.label) {
				t.Errorf("%s %s: tampered bundle accepted", fb.file, m.label)
			}
		}
	}
	t.Logf("%d tampered bundles checked", n)
	if n < 300 {
		t.Fatalf("only %d mutations; fixture walk is broken", n)
	}
}

// unsignedField reports whether a mutation touched a part of the bundle that
// no signature covers, so both verifiers rightly ignore it: the kindVersion
// label (the signed body carries the real kind) and the signer name on the
// checkpoint's signature line (the key hint and signature identify the
// signer).
func unsignedField(doc any, label string) bool {
	if strings.Contains(label, ".kindVersion.") {
		return true
	}
	const env = ".verificationMaterial.tlogEntries[0].inclusionProof.checkpoint.envelope char "
	if !strings.HasPrefix(label, env) {
		return false
	}
	pos, err := strconv.Atoi(strings.TrimPrefix(label, env))
	if err != nil {
		return false
	}
	vm := doc.(map[string]any)["verificationMaterial"].(map[string]any)
	ip := vm["tlogEntries"].([]any)[0].(map[string]any)["inclusionProof"].(map[string]any)
	note := ip["checkpoint"].(map[string]any)["envelope"].(string)
	start := strings.Index(note, "\n\n— ") + len("\n\n— ")
	end := start + strings.Index(note[start:], " ")
	return pos >= start && pos < end
}

type mutation struct {
	label string
	doc   any
}

// mutations returns copies of doc with one leaf value changed. Base64 values
// get a byte flipped at the start, middle and end of the decoded bytes, so
// the result still decodes; other strings get one character changed; numbers
// and numeric strings are bumped by one.
func mutations(doc any, path string) []mutation {
	var out []mutation
	switch v := doc.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, m := range mutations(v[k], path+"."+k) {
				c := shallowMap(v)
				c[k] = m.doc
				out = append(out, mutation{m.label, c})
			}
		}
	case []any:
		for i := range v {
			for _, m := range mutations(v[i], fmt.Sprintf("%s[%d]", path, i)) {
				c := append([]any(nil), v...)
				c[i] = m.doc
				out = append(out, mutation{m.label, c})
			}
		}
	case string:
		if _, err := strconv.ParseInt(v, 10, 64); err == nil {
			n, _ := strconv.ParseInt(v, 10, 64)
			out = append(out, mutation{path + " +1", strconv.FormatInt(n+1, 10)})
			break
		}
		if b, err := base64.StdEncoding.DecodeString(v); err == nil && len(b) >= 4 {
			for _, i := range []int{0, len(b) / 2, len(b) - 1} {
				c := append([]byte(nil), b...)
				c[i] ^= 0x01
				out = append(out, mutation{fmt.Sprintf("%s byte %d", path, i), base64.StdEncoding.EncodeToString(c)})
			}
			break
		}
		if v == "" {
			break
		}
		for _, i := range []int{0, len(v) / 2, len(v) - 1} {
			c := []byte(v)
			c[i] ^= 0x01
			out = append(out, mutation{fmt.Sprintf("%s char %d", path, i), string(c)})
		}
	}
	return out
}

func shallowMap(m map[string]any) map[string]any {
	c := make(map[string]any, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}
