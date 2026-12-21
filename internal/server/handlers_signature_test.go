package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func getSignature(t *testing.T, s *Server, sha string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/emails/"+sha+"/signature", nil))
	var body map[string]any
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return rec.Code, body
}

func TestEmailSignatureEndpoint(t *testing.T) {
	s, p := newDriftServer(t)
	for _, tc := range []struct {
		name, eml, kind, status, reason string
	}{
		{"unsigned", driftEML, "", "", ""},
		{"PGP is reported, not checked",
			"From: a@example.com\r\nContent-Type: multipart/signed; protocol=\"application/pgp-signature\"; boundary=b\r\n\r\n" +
				"--b\r\nContent-Type: text/plain\r\n\r\nhi\r\n--b\r\nContent-Type: application/pgp-signature\r\n\r\nsig\r\n--b--\r\n",
			"pgp", "not_checked", "pgp"},
		{"broken S/MIME is unreadable",
			"From: a@example.com\r\nContent-Type: multipart/signed; protocol=\"application/pkcs7-signature\"; boundary=b\r\n\r\n" +
				"--b\r\nContent-Type: text/plain\r\n\r\nhi\r\n--b\r\nContent-Type: application/pkcs7-signature\r\n" +
				"Content-Transfer-Encoding: base64\r\n\r\nAAEC\r\n--b--\r\n",
			"smime", "unreadable", "malformed"},
	} {
		sha := shaFor(tc.eml)
		writeBlobAs(t, p, sha, tc.eml)
		code, body := getSignature(t, s, sha)
		if code != http.StatusOK {
			t.Fatalf("%s: status %d", tc.name, code)
		}
		if body["kind"] != tc.kind {
			t.Errorf("%s: kind %v, want %q", tc.name, body["kind"], tc.kind)
		}
		if tc.status != "" && (body["status"] != tc.status || body["reason"] != tc.reason) {
			t.Errorf("%s: %v/%v, want %s/%s", tc.name, body["status"], body["reason"], tc.status, tc.reason)
		}
	}
	if code, _ := getSignature(t, s, shaFor("missing")); code != http.StatusNotFound {
		t.Errorf("missing blob: status %d, want 404", code)
	}
}

func shaFor(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
