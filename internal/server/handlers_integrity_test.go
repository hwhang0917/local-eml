package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func getIntegrity(t *testing.T, s *Server, method, path string) integrityStatus {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, newLoopbackRequest(method, path, nil))
	if rec.Code != http.StatusOK && rec.Code != http.StatusAccepted {
		t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body.String())
	}
	var st integrityStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestVerifyLibraryFindsChangedAndMissing(t *testing.T) {
	s, p := newDriftServer(t)
	ctx := context.Background()
	var shas []string
	for _, subj := range []string{"kept", "edited", "deleted"} {
		res, err := s.Importer.ImportReader(ctx, strings.NewReader(strings.Replace(driftEML, "drifted message", subj, 1)), subj+".eml")
		if err != nil {
			t.Fatal(err)
		}
		shas = append(shas, res.SHA256)
	}
	if st := getIntegrity(t, s, http.MethodGet, "/api/integrity"); st.Last != nil || st.Running {
		t.Fatalf("before any run: %+v", st)
	}

	writeBlobAs(t, p, shas[1], "tampered")
	if err := os.Remove(p.BlobFor(shas[2])); err != nil {
		t.Fatal(err)
	}

	getIntegrity(t, s, http.MethodPost, "/api/integrity/verify")
	var st integrityStatus
	deadline := time.Now().Add(5 * time.Second)
	for {
		st = getIntegrity(t, s, http.MethodGet, "/api/integrity")
		if !st.Running && st.Last != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("verification never finished: %+v", st)
		}
		time.Sleep(5 * time.Millisecond)
	}
	l := st.Last
	if l.Total != 3 || l.Unchanged != 1 || l.Changed != 1 || l.Missing != 1 {
		t.Fatalf("last = %+v", l)
	}
	subjects := map[string]string{}
	for _, p := range l.Problems {
		subjects[p.Status] = p.Subject
	}
	if subjects["changed"] != "edited" || subjects["missing"] != "deleted" {
		t.Errorf("problems = %+v", l.Problems)
	}
}
