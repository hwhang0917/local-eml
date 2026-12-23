package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/textextract"
)

func TestAttachmentTextHandler(t *testing.T) {
	pdf, err := os.ReadFile("../textextract/testdata/korean.pdf")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("From: a@example.com\r\nSubject: text\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"B\"\r\n\r\n--B\r\nContent-Type: text/plain\r\n\r\nhi\r\n")
	for _, a := range []struct {
		name string
		data []byte
	}{{"lease.pdf", pdf}, {"broken.pdf", []byte("nope")}, {"photo.jpg", []byte("nope")}} {
		b.WriteString("--B\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=\"" + a.name +
			"\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(a.data) + "\r\n")
	}
	b.WriteString("--B--\r\n")
	p := newTestPaths(t)
	sha := strings.Repeat("e", 64)
	writeBlobAs(t, p, sha, b.String())
	s := &Server{Importer: &importer.Importer{Paths: p}, Token: testToken}
	base := "/api/emails/" + sha + "/attachments/"

	rec := doJSON(t, s, http.MethodGet, base+"0/text", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got attachmentText
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Sections) != 2 || got.Truncated || got.Sections[1].Number != 2 ||
		!strings.Contains(got.Sections[0].Text, "임대인과 임차인은 아래와 같이 계약을 체결한다.") {
		t.Errorf("text = %+v", got)
	}

	for path, want := range map[string]int{
		"1/text": http.StatusUnprocessableEntity,
		"2/text": http.StatusUnsupportedMediaType,
		"9/text": http.StatusNotFound,
		"x/text": http.StatusBadRequest,
	} {
		if rec := doJSON(t, s, http.MethodGet, base+path, ""); rec.Code != want {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestCapSections(t *testing.T) {
	out, cut := capSections([]textextract.Section{{Text: "한국어"}, {Text: "abc"}, {Text: "never"}}, 5)
	if !cut || len(out) != 2 || out[0].Text != "한국어" || out[1].Text != "ab" {
		t.Errorf("text: %+v cut=%v", out, cut)
	}
	rows := make([][]string, textViewMaxRows+1)
	for i := range rows {
		rows[i] = make([]string, textViewMaxCols+1)
	}
	out, cut = capSections([]textextract.Section{{Rows: rows}}, textViewMaxChars)
	if !cut || len(out[0].Rows) != textViewMaxRows || len(out[0].Rows[0]) != textViewMaxCols {
		t.Errorf("rows: %d x %d cut=%v", len(out[0].Rows), len(out[0].Rows[0]), cut)
	}
	if _, cut = capSections([]textextract.Section{{Text: "abc"}}, 5); cut {
		t.Error("a short text was cut")
	}
}
