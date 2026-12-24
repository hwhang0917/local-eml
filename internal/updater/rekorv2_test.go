package updater

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// The sample is a real GitHub Actions provenance bundle logged to Rekor v2,
// from Sigstore's conformance tests (Apache-2.0, see LICENSE-sigstore), with
// the staging root it verifies with. sigstoreoracle/ checks far more variants.
func rekorV2Sample(t *testing.T) (map[string]any, []byte) {
	t.Helper()
	raw, err := os.ReadFile("testdata/rekor-v2/bundle.sigstore.json")
	if err != nil {
		t.Fatal(err)
	}
	rootJSON, err := os.ReadFile("testdata/rekor-v2/trusted_root.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc, rootJSON
}

func TestVerifySigstoreBundleRekorV2(t *testing.T) {
	material := func(d map[string]any) map[string]any { return d["verificationMaterial"].(map[string]any) }
	entry := func(d map[string]any) map[string]any {
		return material(d)["tlogEntries"].([]any)[0].(map[string]any)
	}
	cases := []struct {
		name       string
		edit       func(map[string]any)
		want       string // in the error; empty means it verifies
		unreadable bool
	}{
		{name: "as published", edit: func(map[string]any) {}},
		{name: "no timestamp", edit: func(d map[string]any) { delete(material(d), "timestampVerificationData") }, want: "time"},
		{name: "no log entry", edit: func(d map[string]any) { delete(material(d), "tlogEntries") }, want: "log"},
		{name: "no inclusion proof", edit: func(d map[string]any) { delete(entry(d), "inclusionProof") }, want: "inclusion proof"},
		{name: "unknown log", edit: func(d map[string]any) {
			entry(d)["logId"] = map[string]any{"keyId": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}
		}, want: "unknown log", unreadable: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, rootJSON := rekorV2Sample(t)
			c.edit(doc)
			raw, _ := json.Marshal(doc)
			tr, err := parseTrustedRoot(rootJSON)
			if err != nil {
				t.Fatal(err)
			}
			vb, err := verifySigstoreBundle(raw, tr)
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				if len(vb.times) != 1 || !bytes.Contains(vb.payload, []byte(slsaV1)) {
					t.Fatalf("times %v, payload %.80s", vb.times, vb.payload)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error about %q", err, c.want)
			}
			if errors.Is(err, errUnreadable) != c.unreadable {
				t.Fatalf("unreadable = %v: %v", !c.unreadable, err)
			}
		})
	}
}

// The staging sample must not pass with the root the app ships.
func TestRekorV2SampleNeedsItsOwnRoot(t *testing.T) {
	doc, _ := rekorV2Sample(t)
	raw, _ := json.Marshal(doc)
	if _, err := verifySigstoreBundle(raw, testRoot(t)); !errors.Is(err, errUnreadable) {
		t.Fatalf("got %v", err)
	}
}

// GitHub's bundles will come through Sigstore's production Rekor v2 log and
// timestamp authority, so the shipped root has to list both.
func TestShippedRootKnowsRekorV2(t *testing.T) {
	tr := testRoot(t)
	v2 := 0
	for _, l := range tr.rekor {
		if strings.HasPrefix(l.host, "log2025-") {
			v2++
		}
	}
	if v2 == 0 || len(tr.tsas) == 0 {
		t.Fatalf("%d Rekor v2 logs, %d timestamp authorities", v2, len(tr.tsas))
	}
}
