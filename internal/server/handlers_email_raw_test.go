package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
)

func TestEmailRawDownloadNamesFileAfterSubject(t *testing.T) {
	p := newTestPaths(t)
	sha := strings.Repeat("c", 64)
	// Subject: "회의록: 3/4 정리" — the colon and slash can't be in a file name.
	writeBlobAs(t, p, sha, "From: a@example.com\r\nSubject: =?UTF-8?B?7ZqM7J2Y66GdOiAzLzQg7KCV66as?=\r\n\r\nbody\r\n")
	s := &Server{Importer: &importer.Importer{Paths: p}, Token: testToken}

	rec := doJSON(t, s, http.MethodGet, "/api/emails/"+sha+"/raw", "")
	if d := rec.Header().Get("Content-Disposition"); d != "" {
		t.Errorf("plain raw has Content-Disposition %q, want none", d)
	}

	rec = doJSON(t, s, http.MethodGet, "/api/emails/"+sha+"/raw?download=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "message/rfc822" {
		t.Errorf("Content-Type = %q", ct)
	}
	d := rec.Header().Get("Content-Disposition")
	// 회의록_ 3_4 정리.eml, RFC 2231-encoded
	want := "attachment; filename*=utf-8''%ED%9A%8C%EC%9D%98%EB%A1%9D_%203_4%20%EC%A0%95%EB%A6%AC.eml"
	if d != want {
		t.Errorf("Content-Disposition = %q, want %q", d, want)
	}
	if !strings.Contains(rec.Body.String(), "body") {
		t.Errorf("body not served: %q", rec.Body.String())
	}
}

func TestEmailRawDownloadWithoutSubject(t *testing.T) {
	p := newTestPaths(t)
	sha := strings.Repeat("d", 64)
	writeBlobAs(t, p, sha, "From: a@example.com\r\n\r\nbody\r\n")
	s := &Server{Importer: &importer.Importer{Paths: p}, Token: testToken}

	d := doJSON(t, s, http.MethodGet, "/api/emails/"+sha+"/raw?download=1", "").Header().Get("Content-Disposition")
	if d != `attachment; filename=email-dddddddd.eml` {
		t.Errorf("Content-Disposition = %q", d)
	}
}
