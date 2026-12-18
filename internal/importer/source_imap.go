package importer

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	imap "github.com/emersion/go-imap/v2"

	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/store"
)

// DefaultIMAPFolder is selected when a config names none.
const DefaultIMAPFolder = "INBOX"

// Well-known IMAP ports: implicit TLS, and the plaintext port upgraded with
// STARTTLS.
const (
	imapsPort        = 993
	imapStartTLSPort = 143
)

type IMAPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	// OAuthToken, when set, signs in with SASL XOAUTH2 instead of the
	// password: it returns a current access token (Microsoft accounts).
	// It is called on every connection, so a long-lived watcher picks up a
	// refreshed token when it reconnects.
	OAuthToken func(ctx context.Context) (string, error)
	// Gmail reads the mailbox over the Gmail API instead of IMAP (Google
	// sign-in: IMAP would need the full-access scope, the API reads with
	// gmail.readonly). OAuthToken is required; Host and Port only name the
	// account (imap.gmail.com, like a password Gmail profile).
	Gmail bool
	// Folders are the mailboxes to import, as the user named them. Each is
	// matched against the server's folder list first; empty means INBOX.
	Folders []string

	// Sync mode (optional). When Incremental is true, a folder whose cursor's
	// UIDVALIDITY still matches the server's only fetches UIDs past the
	// cursor. A folder with no cursor, or a UIDVALIDITY mismatch (the old
	// numbers are no longer trustworthy), is scanned in full.
	Incremental bool
	Cursors     map[string]store.FolderCursor
}

// Mailboxes are the folders to import: the configured ones, else INBOX.
func (c IMAPConfig) Mailboxes() []string {
	var out []string
	for _, f := range c.Folders {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return []string{DefaultIMAPFolder}
	}
	return out
}

// ImportsInbox reports whether INBOX is among the folders imported. Live
// push (IMAP IDLE) only ever watches INBOX, so a profile without it is
// polled only.
func (c IMAPConfig) ImportsInbox() bool {
	for _, f := range c.Mailboxes() {
		if strings.EqualFold(f, DefaultIMAPFolder) {
			return true
		}
	}
	return false
}

// SyncResult captures what the source observed during Scan: the cursor of
// every folder it read and the server's folder list. The caller persists
// both so the next run can be incremental and the form can show the folders.
type SyncResult struct {
	Cursors map[string]store.FolderCursor
	Folders []store.IMAPFolder
}

// SyncReporter is satisfied by Sources that can report a SyncResult after
// Scan returns. The server reads it once the job finishes and persists the
// cursor on the profile.
type SyncReporter interface {
	SyncResult() (SyncResult, bool)
}

// imapSession isolates the go-imap client so imapSource is unit-testable with a fake.
type imapSession interface {
	// List returns the folders that can be selected.
	List() ([]store.IMAPFolder, error)
	// Select opens folder read-only and returns its UIDVALIDITY. UIDs and
	// Fetch work on the folder selected last.
	Select(folder string) (uint32, error)
	UIDs(minUID uint32) ([]imap.UID, error)
	Fetch(uid imap.UID) ([]byte, error)
	Close() error
}

type imapSource struct {
	cfg     IMAPConfig
	dial    func(IMAPConfig) (imapSession, error)
	session imapSession
	result  SyncResult
	hasRun  bool

	// mu guards selected: items of several folders share one connection,
	// so opening one re-selects its folder when another is open.
	mu       sync.Mutex
	selected string
}

func NewIMAPSource(cfg IMAPConfig) SourceCloser {
	if cfg.Gmail {
		return newGmailSource(cfg)
	}
	return &imapSource{cfg: cfg, dial: newIMAPSession}
}

// Origin is the login: one sidebar entry per user@host, with each mailbox
// as a folder.
func (s *imapSource) Origin() (Origin, bool) {
	return IMAPOrigin(s.cfg.Username, s.cfg.Host), true
}

// IMAPOrigin is the folder-view identity of an IMAP login.
func IMAPOrigin(username, host string) Origin {
	name := username
	if !strings.Contains(name, "@") {
		name += "@" + host
	}
	return Origin{Kind: store.SourceIMAP, Key: strings.ToLower(username + "@" + host), Name: name}
}

// labelFolders is how many folder names a job label spells out before it
// only counts the rest.
const labelFolders = 3

func (s *imapSource) Label() string {
	folders := s.cfg.Mailboxes()
	shown := strings.Join(folders[:min(len(folders), labelFolders)], ",")
	if n := len(folders) - labelFolders; n > 0 {
		shown += fmt.Sprintf(" +%d", n)
	}
	return fmt.Sprintf("imap://%s@%s/%s", s.cfg.Username, s.cfg.Host, shown)
}

// ErrUnknownFolder is returned when a requested folder is not on the server.
var ErrUnknownFolder = errors.New("folder not found on the server")

// maxListedFolders caps how many folder names an unknown-folder error lists.
const maxListedFolders = 30

// ResolveIMAPFolders matches the folders the user named against the
// server's list: exactly first, then ignoring case when only one folder
// fits ("sent" finds "Sent"). A name that matches nothing fails with
// ErrUnknownFolder and the folders that do exist, so a typo is caught before
// anything is imported. Duplicates are dropped.
func ResolveIMAPFolders(requested []string, known []store.IMAPFolder) ([]store.IMAPFolder, error) {
	out := make([]store.IMAPFolder, 0, len(requested))
	seen := map[string]bool{}
	for _, want := range requested {
		f, ok := matchFolder(want, known)
		if !ok {
			names := make([]string, 0, len(known))
			for _, k := range known {
				names = append(names, k.Name)
			}
			if len(names) > maxListedFolders {
				names = append(names[:maxListedFolders], "…")
			}
			return nil, fmt.Errorf("%w: %q (available: %s)", ErrUnknownFolder, want, strings.Join(names, ", "))
		}
		if !seen[f.Name] {
			seen[f.Name] = true
			out = append(out, f)
		}
	}
	return out, nil
}

func matchFolder(want string, known []store.IMAPFolder) (store.IMAPFolder, bool) {
	for _, k := range known {
		if k.Name == want {
			return k, true
		}
	}
	var hit store.IMAPFolder
	n := 0
	for _, k := range known {
		if strings.EqualFold(k.Name, want) {
			hit = k
			n++
		}
	}
	return hit, n == 1
}

// itemFolder is where a mailbox shows in the folder view: its hierarchy
// written with "/" whatever separator the server uses ("INBOX.Work" is
// INBOX › Work).
func itemFolder(f store.IMAPFolder) string {
	if f.Delim != "" && f.Delim != "/" {
		return strings.ReplaceAll(f.Name, f.Delim, "/")
	}
	return f.Name
}

// cursorFor finds the saved cursor of folder. Cursors written before the
// name was resolved may spell INBOX in another case.
func (c IMAPConfig) cursorFor(folder string) (store.FolderCursor, bool) {
	if cur, ok := c.Cursors[folder]; ok {
		return cur, true
	}
	if strings.EqualFold(folder, DefaultIMAPFolder) {
		for name, cur := range c.Cursors {
			if strings.EqualFold(name, DefaultIMAPFolder) {
				return cur, true
			}
		}
	}
	return store.FolderCursor{}, false
}

func (s *imapSource) Scan(_ context.Context) ([]Item, error) {
	sess, err := s.dial(s.cfg)
	if err != nil {
		return nil, err
	}
	items, res, err := s.scan(sess)
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	s.session = sess
	s.result = res
	s.hasRun = true
	return items, nil
}

func (s *imapSource) scan(sess imapSession) ([]Item, SyncResult, error) {
	known, err := sess.List()
	if err != nil {
		return nil, SyncResult{}, err
	}
	folders, err := ResolveIMAPFolders(s.cfg.Mailboxes(), known)
	if err != nil {
		return nil, SyncResult{}, err
	}
	res := SyncResult{Cursors: map[string]store.FolderCursor{}, Folders: known}
	var items []Item
	for _, f := range folders {
		got, cur, err := s.scanFolder(sess, f)
		if err != nil {
			return nil, SyncResult{}, err
		}
		items = append(items, got...)
		if cur.UIDValidity != 0 {
			res.Cursors[f.Name] = cur
		}
	}
	return items, res, nil
}

// scanFolder lists one folder's new messages and the cursor that will mark
// them fetched.
func (s *imapSource) scanFolder(sess imapSession, f store.IMAPFolder) ([]Item, store.FolderCursor, error) {
	uidValidity, err := sess.Select(f.Name)
	if err != nil {
		return nil, store.FolderCursor{}, err
	}
	s.selected = f.Name

	var minUID, maxUID uint32
	if prev, ok := s.cfg.cursorFor(f.Name); s.cfg.Incremental && ok &&
		uidValidity != 0 && uidValidity == prev.UIDValidity {
		minUID = prev.LastUID + 1
		maxUID = prev.LastUID
	}

	rawUIDs, err := sess.UIDs(minUID)
	if err != nil {
		return nil, store.FolderCursor{}, err
	}
	name, folder := f.Name, itemFolder(f)
	items := make([]Item, 0, len(rawUIDs))
	for _, u := range rawUIDs {
		// Defensive filter: some servers expand UID N:* even when no message
		// has UID >= N. Drop anything that slipped in below the floor.
		if minUID > 0 && uint32(u) < minUID {
			continue
		}
		if uint32(u) > maxUID {
			maxUID = uint32(u)
		}
		uid := u
		items = append(items, Item{
			Name:   fmt.Sprintf("uid-%d.eml", uid),
			Folder: folder,
			Open: func(context.Context) (io.ReadCloser, error) {
				b, err := s.fetch(sess, name, uid)
				if err != nil {
					return nil, err
				}
				return io.NopCloser(bytes.NewReader(b)), nil
			},
		})
	}
	return items, store.FolderCursor{UIDValidity: uidValidity, LastUID: maxUID}, nil
}

// fetch reads one message, selecting its folder first when another one is
// open.
func (s *imapSource) fetch(sess imapSession, folder string, uid imap.UID) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selected != folder {
		if _, err := sess.Select(folder); err != nil {
			s.selected = ""
			return nil, err
		}
		s.selected = folder
	}
	return sess.Fetch(uid)
}

func (s *imapSource) SyncResult() (SyncResult, bool) {
	return s.result, s.hasRun
}

func (s *imapSource) Close() error {
	if s.session != nil {
		return s.session.Close()
	}
	return nil
}

// imapClientSession is the real adapter over go-imap/v2. It sits behind
// imapSession; imap_readonly_test.go runs it against a mock server that fails
// on any command that could change the mailbox.
type imapClientSession struct {
	client      *imapclient.Client
	log         *slog.Logger
	bodySection *imap.FetchItemBodySection
}

// imapDialTimeout matches go-imap's own default for a dialer it makes.
const imapDialTimeout = 30 * time.Second

// testTLSConfig lets the read-only test (imap_readonly_test.go) trust its
// mock server's certificate. It is always nil outside tests.
var testTLSConfig *tls.Config

// dialIMAP connects to the configured server and logs in. opts may be nil;
// it carries the unilateral-data handler the IDLE watcher listens on.
func dialIMAP(cfg IMAPConfig, opts *imapclient.Options) (*imapclient.Client, *slog.Logger, error) {
	if testTLSConfig != nil {
		o := imapclient.Options{}
		if opts != nil {
			o = *opts
		}
		o.TLSConfig = testTLSConfig
		opts = &o
	}
	port := cfg.Port
	if port == 0 {
		port = imapsPort
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(port))
	log := slog.Default().With(slog.String("addr", addr), slog.String("user", cfg.Username))

	// Every IMAP connection goes through netguard, so Offline mode refuses
	// it before even the server's name is looked up.
	if opts == nil {
		opts = &imapclient.Options{}
	} else {
		o := *opts
		opts = &o
	}
	opts.Dialer = netguard.Dialer(imapDialTimeout)

	// A token is fetched (and refreshed if needed) before connecting, so a
	// sign-in that has expired doesn't open a connection for nothing.
	var token string
	if cfg.OAuthToken != nil {
		ctx, cancel := context.WithTimeout(context.Background(), imapDialTimeout)
		t, err := cfg.OAuthToken(ctx)
		cancel()
		if err != nil {
			log.Error("imap oauth token failed", slog.String("err", err.Error()))
			return nil, log, fmt.Errorf("imap login: %w", err)
		}
		token = t
	}

	var (
		c   *imapclient.Client
		err error
	)
	if port == imapStartTLSPort {
		log.Info("imap dial starttls")
		c, err = imapclient.DialStartTLS(addr, opts)
	} else {
		log.Info("imap dial tls")
		c, err = imapclient.DialTLS(addr, opts)
	}
	if err != nil {
		log.Error("imap dial failed", slog.String("err", err.Error()))
		return nil, log, fmt.Errorf("imap dial: %w", err)
	}

	if cfg.OAuthToken != nil {
		if err := c.Authenticate(xoauth2Client{user: cfg.Username, token: token}); err != nil {
			log.Error("imap oauth login failed", slog.String("err", err.Error()))
			_ = c.Close()
			return nil, log, fmt.Errorf("imap login: %w", err)
		}
		log.Info("imap logged in", slog.String("auth", "xoauth2"))
		return c, log, nil
	}
	if err := c.Login(cfg.Username, cfg.Password).Wait(); err != nil {
		log.Error("imap login failed", slog.String("err", err.Error()))
		_ = c.Close()
		return nil, log, fmt.Errorf("imap login: %w", err)
	}
	log.Info("imap logged in")
	return c, log, nil
}

func newIMAPSession(cfg IMAPConfig) (imapSession, error) {
	c, log, err := dialIMAP(cfg, nil)
	if err != nil {
		return nil, err
	}
	return &imapClientSession{
		client: c,
		log:    log,
		// The server declares the literal's length; asking for one byte past
		// the cap keeps a hostile size from being read into memory whole, and
		// lets Fetch tell an oversized message apart from an exact fit.
		bodySection: &imap.FetchItemBodySection{
			Specifier: imap.PartSpecifierNone,
			Peek:      true,
			Partial:   &imap.SectionPartial{Offset: 0, Size: MaxMessageBytes + 1},
		},
	}, nil
}

// ListIMAPFolders logs in and returns the folders that can be imported.
func ListIMAPFolders(cfg IMAPConfig) ([]store.IMAPFolder, error) {
	if cfg.Gmail {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		return newGmailClient(cfg).folders(ctx)
	}
	sess, err := newIMAPSession(cfg)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	return sess.List()
}

// specialUses maps RFC 6154 attributes to IMAPFolder.Special.
var specialUses = map[imap.MailboxAttr]string{
	imap.MailboxAttrSent:    "sent",
	imap.MailboxAttrDrafts:  "drafts",
	imap.MailboxAttrTrash:   "trash",
	imap.MailboxAttrJunk:    "junk",
	imap.MailboxAttrArchive: "archive",
	imap.MailboxAttrAll:     "all",
	imap.MailboxAttrFlagged: "flagged",
}

func (s *imapClientSession) List() ([]store.IMAPFolder, error) {
	var opts *imap.ListOptions
	if s.client.Caps().Has(imap.CapSpecialUse) {
		opts = &imap.ListOptions{ReturnSpecialUse: true}
	}
	data, err := s.client.List("", "*", opts).Collect()
	if err != nil {
		s.log.Error("imap list failed", slog.String("err", err.Error()))
		return nil, fmt.Errorf("imap list: %w", err)
	}
	return foldersFromList(data), nil
}

// foldersFromList keeps the mailboxes that can be selected (a \Noselect
// parent such as Gmail's "[Gmail]" holds no mail of its own), INBOX first
// and the rest in the server's order.
func foldersFromList(data []*imap.ListData) []store.IMAPFolder {
	out := make([]store.IMAPFolder, 0, len(data))
	for _, d := range data {
		f := store.IMAPFolder{Name: d.Mailbox}
		if d.Delim != 0 {
			f.Delim = string(d.Delim)
		}
		skip := false
		for _, a := range d.Attrs {
			switch {
			case strings.EqualFold(string(a), string(imap.MailboxAttrNoSelect)),
				strings.EqualFold(string(a), string(imap.MailboxAttrNonExistent)):
				skip = true
			default:
				for attr, role := range specialUses {
					if strings.EqualFold(string(a), string(attr)) {
						f.Special = role
					}
				}
			}
		}
		if skip {
			continue
		}
		if strings.EqualFold(f.Name, DefaultIMAPFolder) {
			out = append([]store.IMAPFolder{f}, out...)
			continue
		}
		out = append(out, f)
	}
	return out
}

func (s *imapClientSession) Select(folder string) (uint32, error) {
	data, err := s.client.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		s.log.Error("imap select failed",
			slog.String("folder", folder), slog.String("err", err.Error()))
		return 0, fmt.Errorf("imap select %q: %w", folder, err)
	}
	s.log.Info("imap folder selected",
		slog.String("folder", folder),
		slog.Uint64("uid_validity", uint64(data.UIDValidity)),
		slog.Uint64("messages", uint64(data.NumMessages)),
	)
	return data.UIDValidity, nil
}

func (s *imapClientSession) UIDs(minUID uint32) ([]imap.UID, error) {
	criteria := &imap.SearchCriteria{}
	if minUID > 0 {
		var set imap.UIDSet
		set.AddRange(imap.UID(minUID), 0)
		criteria.UID = []imap.UIDSet{set}
	}
	data, err := s.client.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, fmt.Errorf("imap search: %w", err)
	}
	return data.AllUIDs(), nil
}

func (s *imapClientSession) Fetch(uid imap.UID) ([]byte, error) {
	opts := &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{s.bodySection}}
	msgs, err := s.client.Fetch(imap.UIDSetNum(uid), opts).Collect()
	if err != nil {
		return nil, fmt.Errorf("imap fetch uid %d: %w", uid, err)
	}
	if len(msgs) == 0 {
		return nil, fmt.Errorf("imap fetch uid %d: no message returned", uid)
	}
	body := msgs[0].FindBodySection(s.bodySection)
	if body == nil {
		return nil, fmt.Errorf("imap fetch uid %d: empty body", uid)
	}
	if len(body) > MaxMessageBytes {
		return nil, fmt.Errorf("imap fetch uid %d: %w", uid, ErrMessageTooLarge)
	}
	return body, nil
}

func (s *imapClientSession) Close() error {
	_ = s.client.Logout().Wait()
	return s.client.Close()
}
