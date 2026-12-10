package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hwhang0917/local-eml/internal/folderpick"
)

func TestFolderPicker(t *testing.T) {
	s, _ := newDriftServer(t)
	oldPick, oldAvail := pickFolder, folderPickerAvailable
	t.Cleanup(func() { pickFolder, folderPickerAvailable = oldPick, oldAvail })
	folderPickerAvailable = func(bool) bool { return true }

	if rec := doJSON(t, s, http.MethodGet, "/api/folder-picker", ""); !strings.Contains(rec.Body.String(), `"available":true`) {
		t.Fatalf("state: %s", rec.Body)
	}
	var gotStart string
	pickFolder = func(_ context.Context, _ bool, _, start string) (string, error) {
		gotStart = start
		return "/media/backup/Mail", nil
	}
	rec := doJSON(t, s, http.MethodPost, "/api/folder-picker", `{"title":"Backup folder","start":" /media "}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"/media/backup/Mail"`) || gotStart != "/media" {
		t.Fatalf("pick: %d %s start=%q", rec.Code, rec.Body, gotStart)
	}
	pickFolder = func(context.Context, bool, string, string) (string, error) { return "", folderpick.ErrCancelled }
	if rec := doJSON(t, s, http.MethodPost, "/api/folder-picker", `{}`); rec.Code != http.StatusNoContent {
		t.Fatalf("cancel: %d", rec.Code)
	}

	s.Demo = true
	if rec := doJSON(t, s, http.MethodGet, "/api/folder-picker", ""); !strings.Contains(rec.Body.String(), `"available":false`) {
		t.Fatalf("demo state: %s", rec.Body)
	}
	if rec := doJSON(t, s, http.MethodPost, "/api/folder-picker", `{}`); rec.Code != http.StatusForbidden {
		t.Fatalf("demo pick: %d", rec.Code)
	}
}
