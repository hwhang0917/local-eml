package server

import (
	"net/http"
	"strings"
)

// demoBlocked lists what the in-browser demo refuses. The demo runs inside a
// VM in the visitor's browser with no network, so these could only fail, and
// a public demo should not hand out a way to send mail anywhere. Reading,
// searching, local uploads and ZIP export keep working.
var demoBlocked = []struct{ method, prefix string }{
	{http.MethodPost, "/api/imports/s3"},
	{http.MethodPost, "/api/imports/imap"},
	{http.MethodPost, "/api/imap/"},
	{http.MethodPut, "/api/imap/"},
	{http.MethodPost, "/api/s3/"},
	{http.MethodPost, "/api/exports/s3"},
	{http.MethodPut, "/api/backup"},
	{http.MethodPost, "/api/backup/run"},
	{"", "/api/backup/encryption"},
	{http.MethodPost, "/api/restore/encrypted"},
	{http.MethodPost, "/api/restore/folder"},
	{http.MethodPost, "/api/folder-picker"},
	{http.MethodPut, "/api/mcp"},
	{http.MethodPost, "/api/mcp/token"},
	{"", "/api/update/"},
	{http.MethodPost, "/api/search/japanese"},
	{"", MCPPath},
}

// demoGuard refuses the requests in demoBlocked while demo mode is on.
func (s *Server) demoGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Demo && demoRefuses(r.Method, r.URL.Path) {
			http.Error(w, "not available in the demo", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func demoRefuses(method, path string) bool {
	for _, b := range demoBlocked {
		if (b.method == "" || b.method == method) && strings.HasPrefix(path, b.prefix) {
			return true
		}
	}
	return false
}
