package importer

// This file is the proof behind "Local Eml never changes your mailbox": it
// runs the real IMAP code (the same go-imap client the app uses, over TLS)
// against a mock server that records every command the client sends, and
// fails if a single one could change the mailbox. The docs page "Read-only by
// design" links here.
//
// Two layers watch each connection:
//
//   - the wire: every command line the client sends is checked against an
//     allowlist. SELECT (read-write), STORE, EXPUNGE, MOVE, COPY, APPEND,
//     CREATE, DELETE, RENAME, (UN)SUBSCRIBE and CLOSE (which expunges) are all
//     outside it, and a FETCH must use BODY.PEEK, never BODY[] or RFC822, which
//     would mark the message read;
//   - the server: the mock's mailbox methods that write record a violation
//     and refuse, so a command the wire check somehow missed is still caught.
//
// TestReadOnlyGuardCatchesWrites shows the guard is not vacuous: a client that
// does write is caught on every count.

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"fmt"
	"math/big"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	imap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// readOnlyCommands are the only commands Local Eml may send. Everything else
// fails the test.
var readOnlyCommands = map[string]bool{
	"CAPABILITY": true, "ID": true, "ENABLE": true, "NOOP": true,
	"LOGIN": true, "AUTHENTICATE": true, "LOGOUT": true,
	"LIST": true, "LSUB": true, "NAMESPACE": true, "STATUS": true,
	"EXAMINE": true, // SELECT's read-only twin
	"SEARCH":  true, "UID SEARCH": true,
	"FETCH": true, "UID FETCH": true, // checked further: must PEEK
	"IDLE": true, "DONE": true,
}

// guard collects everything a connection did that could change the mailbox.
type guard struct {
	mu         sync.Mutex
	commands   []string // every command name the client sent, in order
	violations []string
}

func (g *guard) violate(format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	g.mu.Lock()
	g.violations = append(g.violations, msg)
	g.mu.Unlock()
	return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "read-only test server: " + msg}
}

func (g *guard) snapshot() (commands, violations []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.commands...), append([]string(nil), g.violations...)
}

// checkLine inspects one line the client sent.
func (g *guard) checkLine(line string) {
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return
	}
	fields := strings.Fields(line)
	var name string
	switch {
	case strings.EqualFold(fields[0], "DONE"):
		name = "DONE"
	case len(fields) >= 2:
		// "<tag> <command> ..." or "<tag> UID <command> ..."
		name = strings.ToUpper(fields[1])
		if name == "UID" && len(fields) >= 3 {
			name += " " + strings.ToUpper(fields[2])
		}
	default:
		// Literal data (a LOGIN password sent as a literal, say) — not a command.
		return
	}
	g.mu.Lock()
	g.commands = append(g.commands, name)
	g.mu.Unlock()

	if !readOnlyCommands[name] {
		_ = g.violate("client sent %s", name)
		return
	}
	if strings.HasSuffix(name, "FETCH") {
		up := strings.ToUpper(line)
		if strings.Contains(up, "BODY[") {
			_ = g.violate("FETCH without PEEK marks the message read: %s", line)
		}
		up = strings.NewReplacer("RFC822.SIZE", "", "RFC822.HEADER", "").Replace(up)
		if strings.Contains(up, "RFC822") {
			_ = g.violate("FETCH RFC822 marks the message read: %s", line)
		}
	}
}

// recordingConn passes a connection through, feeding every line the client
// sends to the guard.
type recordingConn struct {
	net.Conn
	g   *guard
	buf bytes.Buffer
}

func (c *recordingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.buf.Write(p[:n])
	for {
		i := bytes.IndexByte(c.buf.Bytes(), '\n')
		if i < 0 {
			break
		}
		c.g.checkLine(string(c.buf.Next(i + 1)))
	}
	return n, err
}

// guardListener accepts TCP connections, does the TLS handshake itself so the
// recorder sees plaintext, and hands the result to the IMAP server.
type guardListener struct {
	net.Listener
	tls *tls.Config
	g   *guard
}

func (l *guardListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &recordingConn{Conn: tls.Server(c, l.tls), g: l.g}, nil
}

// guardSession wraps the in-memory server's session and refuses, recording a
// violation, every method that writes.
type guardSession struct {
	imapserver.Session
	g *guard
}

func (s *guardSession) Select(mailbox string, o *imap.SelectOptions) (*imap.SelectData, error) {
	if o == nil || !o.ReadOnly {
		return nil, s.g.violate("SELECT %q read-write", mailbox)
	}
	return s.Session.Select(mailbox, o)
}

func (s *guardSession) Store(_ *imapserver.FetchWriter, _ imap.NumSet, f *imap.StoreFlags, _ *imap.StoreOptions) error {
	return s.g.violate("STORE %v", f.Flags)
}

func (s *guardSession) Expunge(*imapserver.ExpungeWriter, *imap.UIDSet) error {
	return s.g.violate("EXPUNGE")
}

func (s *guardSession) Copy(_ imap.NumSet, dest string) (*imap.CopyData, error) {
	return nil, s.g.violate("COPY to %q", dest)
}

func (s *guardSession) Move(_ *imapserver.MoveWriter, _ imap.NumSet, dest string) error {
	return s.g.violate("MOVE to %q", dest)
}

func (s *guardSession) Append(mailbox string, _ imap.LiteralReader, _ *imap.AppendOptions) (*imap.AppendData, error) {
	return nil, s.g.violate("APPEND to %q", mailbox)
}

func (s *guardSession) Create(mailbox string, _ *imap.CreateOptions) error {
	return s.g.violate("CREATE %q", mailbox)
}

func (s *guardSession) Delete(mailbox string) error {
	return s.g.violate("DELETE %q", mailbox)
}

func (s *guardSession) Rename(from, to string, _ *imap.RenameOptions) error {
	return s.g.violate("RENAME %q to %q", from, to)
}

func (s *guardSession) Subscribe(mailbox string) error {
	return s.g.violate("SUBSCRIBE %q", mailbox)
}

func (s *guardSession) Unsubscribe(mailbox string) error {
	return s.g.violate("UNSUBSCRIBE %q", mailbox)
}

// mockMailbox is a running read-only test server with a seeded account.
type mockMailbox struct {
	cfg   IMAPConfig
	user  *imapmemserver.User
	g     *guard
	clean *tls.Config // trusts the server's certificate
}

func newMockMailbox(t *testing.T) *mockMailbox {
	t.Helper()
	serverTLS, clientTLS := selfSignedTLS(t)

	mem := imapmemserver.New()
	user := imapmemserver.NewUser("archive@example.com", "hunter2")
	mem.AddUser(user)
	g := &guard{}

	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &guardSession{Session: mem.NewSession(), g: g}, nil, nil
		},
		Caps: imap.CapSet{
			imap.CapIMAP4rev1: {}, imap.CapIdle: {}, imap.CapMove: {},
			imap.CapUIDPlus: {},
		},
		// The listener already speaks TLS; the server just doesn't know it.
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

	port := ln.Addr().(*net.TCPAddr).Port
	return &mockMailbox{
		cfg:   IMAPConfig{Host: "127.0.0.1", Port: port, Username: "archive@example.com", Password: "hunter2"},
		user:  user,
		g:     g,
		clean: clientTLS,
	}
}

// seed puts messages in a folder directly, the way mail would arrive, and
// returns each message's SHA-256. Seeding bypasses the guard: it is the
// server's own doing, not the client's.
func (m *mockMailbox) seed(t *testing.T, folder string, n int) []string {
	t.Helper()
	if _, err := m.user.Status(folder, &imap.StatusOptions{}); err != nil {
		if err := m.user.Create(folder, nil); err != nil {
			t.Fatal(err)
		}
	}
	var shas []string
	for i := range n {
		body := fmt.Sprintf("From: sender%[2]d@example.com\r\nTo: archive@example.com\r\n"+
			"Subject: %[1]s message %[2]d\r\nMessage-ID: <%[1]s-%[2]d@example.com>\r\n"+
			"Date: Mon, 07 Dec 2026 10:%02[2]d:00 +0900\r\n\r\nbody %[2]d of %[1]s\r\n", folder, i)
		if _, err := m.user.Append(folder, bytes.NewReader([]byte(body)), &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		shas = append(shas, hex.EncodeToString(sum[:]))
	}
	return shas
}

func (m *mockMailbox) unseen(t *testing.T, folder string) (total, unseen uint32) {
	t.Helper()
	st, err := m.user.Status(folder, &imap.StatusOptions{NumMessages: true, NumUnseen: true})
	if err != nil {
		t.Fatal(err)
	}
	return *st.NumMessages, *st.NumUnseen
}

func selfSignedTLS(t *testing.T) (server, client *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "local-eml read-only test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}},
		&tls.Config{RootCAs: pool}
}

// TestIMAPImportNeverWritesToTheMailbox drives every IMAP path the app has
// — folder scan, full import of several folders, incremental sync, and the
// IDLE push watcher — and fails if any of it sends a command that could
// change the mailbox, or leaves a single message marked read.
func TestIMAPImportNeverWritesToTheMailbox(t *testing.T) {
	m := newMockMailbox(t)
	ctx := context.Background()
	want := map[string]bool{}
	for _, s := range m.seed(t, "INBOX", 5) {
		want[s] = true
	}
	for _, s := range m.seed(t, "Archive/2024", 3) {
		want[s] = true
	}

	// 1. Scan: the folder list the import form shows.
	folders, err := ListIMAPFolders(m.cfg)
	if err != nil {
		t.Fatalf("list folders: %v", err)
	}
	if len(folders) != 2 {
		t.Fatalf("folders = %+v, want INBOX and Archive/2024", folders)
	}

	// 2. A full import of both folders, through the real import pipeline.
	st := newTestStore(t)
	im := &Importer{Store: st, Paths: newTestPaths(t)}
	runIMAPImport := func(id string, cfg IMAPConfig) SyncResult {
		t.Helper()
		if err := st.CreateImport(ctx, importStub(id)); err != nil {
			t.Fatal(err)
		}
		src := NewIMAPSource(cfg)
		job := &Job{Importer: im, Hub: NewHub(), Store: st, ID: id}
		job.RunSource(ctx, src)
		imp, err := st.GetImport(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if imp.Status != "done" || imp.Errors != 0 {
			_, v := m.g.snapshot()
			t.Fatalf("import %s: status %q, %d errors; writes refused: %q", id, imp.Status, imp.Errors, v)
		}
		res, _ := src.(SyncReporter).SyncResult()
		return res
	}
	cfg := m.cfg
	cfg.Folders = []string{"INBOX", "Archive/2024"}
	res := runIMAPImport("full", cfg)

	// 3. New mail arrives; an incremental sync picks up only that.
	for _, s := range m.seed(t, "INBOX", 2) {
		want[s] = true
	}
	cfg.Incremental, cfg.Cursors = true, res.Cursors
	runIMAPImport("sync", cfg)

	// 4. The IDLE push watcher: connect, wait for news, stop.
	conn, err := dialIdle(m.cfg)
	if err != nil {
		t.Fatalf("idle dial: %v", err)
	}
	if !conn.SupportsIdle() {
		t.Fatal("mock server should offer IDLE")
	}
	if _, err := conn.Wait(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("idle wait: %v", err)
	}
	_ = conn.Close()

	// What the client sent: read-only, every byte of it.
	commands, violations := m.g.snapshot()
	for _, v := range violations {
		t.Errorf("write to the mailbox: %s", v)
	}
	seen := map[string]bool{}
	for _, c := range commands {
		seen[c] = true
	}
	for _, c := range []string{"LOGIN", "LIST", "EXAMINE", "UID SEARCH", "UID FETCH", "IDLE", "DONE", "LOGOUT"} {
		if !seen[c] {
			t.Errorf("never saw %s; the test may not be exercising what it claims (saw %v)", c, sortedKeys(seen))
		}
	}

	// What the server holds: unchanged, nothing marked read.
	for folder, n := range map[string]uint32{"INBOX": 7, "Archive/2024": 3} {
		total, unseen := m.unseen(t, folder)
		if total != n || unseen != n {
			t.Errorf("%s: %d messages, %d unread; want %d and %d", folder, total, unseen, n, n)
		}
	}

	// What the library holds: every message, byte for byte, under the
	// SHA-256 of what the server sent.
	entries, err := st.AllExportEntries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, e := range entries {
		got[e.SHA256] = true
		if sum, err := HashFile(im.Paths.BlobFor(e.SHA256)); err != nil || sum != e.SHA256 {
			t.Errorf("blob %s hashes to %s (%v)", e.SHA256, sum, err)
		}
	}
	if len(got) != len(want) {
		t.Errorf("library has %d messages, server %d", len(got), len(want))
	}
	for s := range want {
		if !got[s] {
			t.Errorf("message %s from the server is missing or altered in the library", s)
		}
	}
}

// TestReadOnlyGuardCatchesWrites proves the guard above would notice: a
// client that writes is flagged for each kind of write.
func TestReadOnlyGuardCatchesWrites(t *testing.T) {
	m := newMockMailbox(t)
	m.seed(t, "INBOX", 2)
	if err := m.user.Create("Trash", nil); err != nil {
		t.Fatal(err)
	}

	addr := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	c, err := imapclient.DialTLS(addr, &imapclient.Options{TLSConfig: m.clean})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login(m.cfg.Username, m.cfg.Password).Wait(); err != nil {
		t.Fatal(err)
	}
	// Errors are expected: the guard refuses each write.
	_, _ = c.Select("INBOX", nil).Wait()
	_, _ = c.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
	all := imap.SeqSetNum(1, 2)
	_ = c.Store(all, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close()
	_, _ = c.Fetch(all, &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{{}}}).Collect()
	_, _ = c.Copy(all, "Trash").Wait()
	_, _ = c.Move(all, "Trash").Wait()
	_ = c.Expunge().Close()
	_ = c.Create("New", nil).Wait()
	app := c.Append("INBOX", 4, nil)
	_, _ = app.Write([]byte("x\r\n\r"))
	_ = app.Close()
	_, _ = app.Wait()
	_ = c.Logout().Wait()

	_, violations := m.g.snapshot()
	joined := strings.Join(violations, "\n")
	for _, w := range []string{"client sent SELECT", "client sent STORE", "FETCH without PEEK",
		"client sent COPY", "client sent MOVE", "client sent EXPUNGE", "client sent CREATE", "client sent APPEND"} {
		if !strings.Contains(joined, w) {
			t.Errorf("guard missed %q; violations:\n%s", w, joined)
		}
	}
	// The second layer caught them too, even with the wire check removed.
	for _, w := range []string{`SELECT "INBOX" read-write`, "STORE", "COPY", "MOVE", "EXPUNGE", "CREATE", "APPEND"} {
		found := false
		for _, v := range violations {
			if strings.HasPrefix(v, w) {
				found = true
			}
		}
		if !found {
			t.Errorf("server-side guard missed %q", w)
		}
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
