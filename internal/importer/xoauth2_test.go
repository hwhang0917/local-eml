package importer

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
)

// xoauth2Session adds XOAUTH2 to the in-memory server, the way Outlook.com
// offers it: the access token stands in for the password.
type xoauth2Session struct {
	*guardSession
	mem   imapserver.Session
	token string
	seen  *[]string
}

func (s *xoauth2Session) AuthenticateMechanisms() []string { return []string{"XOAUTH2"} }

func (s *xoauth2Session) Authenticate(mech string) (sasl.Server, error) {
	if mech != "XOAUTH2" {
		return nil, errors.New("unsupported mechanism")
	}
	return &xoauth2Server{s: s}, nil
}

type xoauth2Server struct {
	s       *xoauth2Session
	failing bool
}

func (x *xoauth2Server) Next(resp []byte) ([]byte, bool, error) {
	if x.failing {
		// The client's empty reply to the error challenge.
		return nil, true, errors.New("AUTHENTICATE failed")
	}
	*x.s.seen = append(*x.s.seen, string(resp))
	parts := strings.Split(string(resp), "\x01")
	if len(parts) != 4 || !strings.HasPrefix(parts[0], "user=") || parts[2] != "" || parts[3] != "" {
		return nil, true, errors.New("malformed XOAUTH2 response")
	}
	user := strings.TrimPrefix(parts[0], "user=")
	if parts[1] != "auth=Bearer "+x.s.token {
		x.failing = true
		return []byte(`{"status":"401","schemes":"bearer","scope":"https://outlook.office.com/IMAP.AccessAsUser.All"}`), false, nil
	}
	return nil, true, x.s.mem.Login(user, "hunter2")
}

func TestXOAUTH2Login(t *testing.T) {
	serverTLS, clientTLS := selfSignedTLS(t)
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("me@outlook.com", "hunter2")
	mem.AddUser(user)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	g := &guard{}
	var seen []string
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			inner := mem.NewSession()
			return &xoauth2Session{guardSession: &guardSession{Session: inner, g: g}, mem: inner, token: "AT-1", seen: &seen}, nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapSASLIR: {}},
		InsecureAuth: true,
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(&guardListener{Listener: ln, tls: serverTLS, g: g}) }()
	t.Cleanup(func() { _ = srv.Close() })
	testTLSConfig = clientTLS
	t.Cleanup(func() { testTLSConfig = nil })

	calls := 0
	cfg := IMAPConfig{
		Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Username: "me@outlook.com",
		OAuthToken: func(context.Context) (string, error) { calls++; return "AT-1", nil },
	}
	folders, err := ListIMAPFolders(cfg)
	if err != nil {
		t.Fatalf("list with a good token: %v", err)
	}
	if len(folders) != 1 || folders[0].Name != "INBOX" {
		t.Fatalf("folders = %+v", folders)
	}
	if calls != 1 {
		t.Errorf("token asked %d times, want 1", calls)
	}
	if len(seen) != 1 || seen[0] != "user=me@outlook.com\x01auth=Bearer AT-1\x01\x01" {
		t.Errorf("initial response = %q", seen)
	}
	cmds, v := g.snapshot()
	if len(v) > 0 {
		t.Errorf("writes: %q", v)
	}
	for _, c := range cmds {
		if c == "LOGIN" {
			t.Errorf("sent LOGIN with a token configured")
		}
	}

	// A token the server refuses fails the login cleanly.
	cfg.OAuthToken = func(context.Context) (string, error) { return "stale", nil }
	if _, err := ListIMAPFolders(cfg); err == nil || !strings.Contains(err.Error(), "imap login") {
		t.Fatalf("stale token: err = %v", err)
	}
	// A token that can't be had is reported without logging in.
	cfg.OAuthToken = func(context.Context) (string, error) { return "", errors.New("sign in again") }
	if _, err := ListIMAPFolders(cfg); err == nil || !strings.Contains(err.Error(), "sign in again") {
		t.Fatalf("no token: err = %v", err)
	}
}
