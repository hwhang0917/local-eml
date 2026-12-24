package updater

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// testdata/attestations-v0.23.0-linux-amd64.json is the attestations API
// response for local-eml-linux-amd64 of v0.23.0, as GitHub served it on
// 2026-12-20: the build provenance from release.yml plus GitHub's own
// release attestation.
const (
	v0230LinuxAMD64 = "21031b62a6d454e3d329dd4cc9d9ed6b3356ee71c3eacc7a2b974e5d8a02d4be"
	v0230Darwin     = "6324f67b839321e3fac887a7c5f1259910f07c521529bf60348c7b8459797154"
)

func loadAttestations(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/attestations-v0.23.0-linux-amd64.json")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVerifyAttestationsAcceptsRealRelease(t *testing.T) {
	body := loadAttestations(t)
	if err := verifyAttestations(body, "v0.23.0", "local-eml-linux-amd64", mustHex(t, v0230LinuxAMD64)); err != nil {
		t.Fatalf("genuine v0.23.0 provenance rejected: %v", err)
	}
	// The same statement covers every asset of the release.
	if err := verifyAttestations(body, "v0.23.0", "local-eml-darwin-amd64", mustHex(t, v0230Darwin)); err != nil {
		t.Fatalf("other asset in the same statement rejected: %v", err)
	}
}

func TestVerifyAttestationsRejects(t *testing.T) {
	body := loadAttestations(t)
	other := strings.Repeat("ab", 32)
	cases := []struct {
		name, tag, asset, digest string
		body                     []byte
		want                     string // in the error
	}{
		// A swapped binary: its digest isn't in the signed statement.
		{"different file", "v0.23.0", "local-eml-linux-amd64", other, body, "does not list local-eml-linux-amd64 with this digest"},
		// Signed for v0.23.0, offered as another version.
		{"wrong tag", "v0.24.0", "local-eml-linux-amd64", v0230LinuxAMD64, body, "release.yml@refs/tags/v0.24.0"},
		// Another platform's genuine binary offered under this asset name.
		{"other platform's file", "v0.23.0", "local-eml-linux-amd64", v0230Darwin, body, "does not list local-eml-linux-amd64"},
		{"empty tag", "", "local-eml-linux-amd64", v0230LinuxAMD64, body, "no release tag"},
		{"no attestations", "v0.23.0", "local-eml-linux-amd64", v0230LinuxAMD64, []byte(`{"attestations":[]}`), "no attestation"},
		{"not json", "v0.23.0", "local-eml-linux-amd64", v0230LinuxAMD64, []byte(`<html>`), "decode attestations"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := verifyAttestations(c.body, c.tag, c.asset, mustHex(t, c.digest))
			if err == nil {
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

// Tampering with any signed part of the bundle must fail: the statement, the
// signature, the certificate, or the Rekor entry.
func TestVerifyAttestationsRejectsTampering(t *testing.T) {
	body := string(loadAttestations(t))
	for field, want := range map[string]string{
		`"payload":"`:              "payload hash does not match",                  // the signed statement
		`"sig":"`:                  "entry signature does not match",               // the DSSE signature
		`"rawBytes":"`:             "entry certificate does not match",             // the Fulcio certificate
		`"signedEntryTimestamp":"`: "signed entry timestamp does not verify",       // Rekor's promise
		`"rootHash":"`:             "inclusion proof does not match the root hash", // Rekor's inclusion proof
	} {
		t.Run(field, func(t *testing.T) {
			tampered := flipAfterEach(body, field)
			if tampered == body {
				t.Fatalf("fixture has no %s", field)
			}
			if err := verifyAttestations([]byte(tampered), "v0.23.0", "local-eml-linux-amd64", mustHex(t, v0230LinuxAMD64)); err == nil {
				t.Fatal("tampered bundle accepted")
			} else if !errors.Is(err, ErrNoProvenance) || !strings.Contains(err.Error(), want) {
				t.Fatalf("want ErrNoProvenance mentioning %q, got %v", want, err)
			}
		})
	}
}

// flipAfterEach changes one base64 character, 40 characters into the value
// that follows each occurrence of prefix.
func flipAfterEach(s, prefix string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, prefix)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		j := i + len(prefix) + 40
		b.WriteString(s[:j])
		c := s[j]
		if c == 'A' {
			c = 'B'
		} else {
			c = 'A'
		}
		b.WriteByte(c)
		s = s[j+1:]
	}
}

// GitHub's own release attestation is signed by GitHub, not by release.yml
// through Sigstore's public CA, so on its own it must not pass.
func TestVerifyAttestationsRejectsGitHubReleaseAttestationAlone(t *testing.T) {
	var resp struct {
		Attestations []map[string]any `json:"attestations"`
	}
	if err := json.Unmarshal(loadAttestations(t), &resp); err != nil {
		t.Fatal(err)
	}
	var only []map[string]any
	for _, a := range resp.Attestations {
		if a["initiator"] == "github" {
			only = append(only, a)
		}
	}
	if len(only) != 1 {
		t.Fatalf("fixture has %d GitHub release attestations, want 1", len(only))
	}
	body, _ := json.Marshal(map[string]any{"attestations": only})
	err := verifyAttestations(body, "v0.23.0", "local-eml-linux-amd64", mustHex(t, v0230LinuxAMD64))
	if err == nil {
		t.Fatal("GitHub release attestation alone accepted")
	}
	// Someone who swaps a release file can't get provenance for it, but
	// GitHub's own attestation still turns up. That is a missing provenance,
	// not a format we can't read, or the app would suggest installing it by
	// other means.
	if errors.Is(err, ErrUnreadable) || !errors.Is(err, ErrNoProvenance) {
		t.Fatalf("want ErrNoProvenance only, got %v", err)
	}
}

// Provenance in an unknown format, or signed through keys we don't have, is
// reported apart from provenance that fails the checks.
func TestVerifyAttestationsUnreadable(t *testing.T) {
	const v03 = "sigstore.bundle.v0.3+json"
	future := strings.ReplaceAll(string(loadAttestations(t)), v03, "sigstore.bundle.v9+json")
	if future == string(loadAttestations(t)) {
		t.Fatal("fixture has no v0.3 bundles")
	}
	digest := mustHex(t, v0230LinuxAMD64)
	err := verifyAttestations([]byte(future), "v0.23.0", "local-eml-linux-amd64", digest)
	if !errors.Is(err, ErrUnreadable) || errors.Is(err, ErrNoProvenance) {
		t.Fatalf("newer format: want ErrUnreadable only, got %v", err)
	}

	// One that can be read and fails the checks outweighs one that can't.
	var a, b struct {
		Attestations []json.RawMessage `json:"attestations"`
	}
	if err := errors.Join(json.Unmarshal([]byte(future), &a), json.Unmarshal(loadAttestations(t), &b)); err != nil {
		t.Fatal(err)
	}
	a.Attestations = append(a.Attestations, b.Attestations...)
	mixed, _ := json.Marshal(a)
	err = verifyAttestations(mixed, "v0.24.0", "local-eml-linux-amd64", digest)
	if errors.Is(err, ErrUnreadable) || !errors.Is(err, ErrNoProvenance) {
		t.Fatalf("mixed: want ErrNoProvenance only, got %v", err)
	}
}

func TestVerifyProvenanceNotFound(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	old := attestationsAPI
	attestationsAPI = srv.URL + "/"
	defer func() { attestationsAPI = old }()
	if err := VerifyProvenance(context.Background(), "v0.23.0", "x", v0230LinuxAMD64); !errors.Is(err, ErrNoProvenance) {
		t.Fatalf("404: got %v", err)
	}
}

func TestVerifyProvenanceFetchesByDigest(t *testing.T) {
	body := loadAttestations(t)
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Write(body)
	}))
	defer srv.Close()
	old := attestationsAPI
	attestationsAPI = srv.URL + "/attestations/sha256:"
	defer func() { attestationsAPI = old }()

	if err := VerifyProvenance(context.Background(), "v0.23.0", "local-eml-linux-amd64", strings.ToUpper(v0230LinuxAMD64)); err != nil {
		t.Fatal(err)
	}
	if want := "/attestations/sha256:" + v0230LinuxAMD64; gotPath != want {
		t.Fatalf("fetched %s, want %s", gotPath, want)
	}
	if err := VerifyProvenance(context.Background(), "v0.23.0", "local-eml-linux-amd64", "nothex"); err == nil {
		t.Fatal("bad digest accepted")
	}
}
