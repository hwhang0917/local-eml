package importer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/netguard"
	"github.com/hwhang0917/local-eml/internal/store"
)

// Gmail over the Gmail API, for profiles that sign in with Google.
//
// Google's IMAP only takes the full-access https://mail.google.com/ scope
// ("read, write, send and permanently delete"). The Gmail API reads the
// same mailbox with gmail.readonly, so a Google sign-in uses it instead and
// Local Eml can't change anything even by mistake. Everything above the
// source (folder picking, cursors, background sync) is shared with IMAP:
//
//   - Folders are labels. System labels get the names Gmail's IMAP gives
//     them ("[Gmail]/Sent Mail"), so one account lands in the same folders
//     whichever way it was imported. "[Gmail]/All Mail" is every message
//     outside Spam and Trash.
//   - A folder's cursor is the mailbox's history ID when it was read. The
//     next sync asks the History API what was added since; when Google no
//     longer has that history (about a week), the folder is listed in full
//     and messages already in the library are skipped as duplicates.
//   - Each message is fetched in RFC 822 form (format=raw), byte for byte
//     what IMAP would give.

// gmailAPIBase is the Gmail API for the signed-in user. Tests swap it.
var gmailAPIBase = "https://gmail.googleapis.com/gmail/v1/users/me"

// gmailParallel caps messages fetched at once: Google allows 250 quota
// units a second per user and a message costs 5.
const gmailParallel = 8

// gmailMaxRetries is how often a rate-limited or failed request is tried
// again before the error is reported.
const gmailMaxRetries = 5

// gmailBackoff is the first wait before a retry; it doubles each time.
var gmailBackoff = time.Second

// Folder names of Gmail's system labels, as Gmail's IMAP names them.
const (
	gmailAllMail = "[Gmail]/All Mail"
)

var gmailSystemLabels = map[string]store.IMAPFolder{
	"INBOX":     {Name: "INBOX"},
	"SENT":      {Name: "[Gmail]/Sent Mail", Delim: "/", Special: "sent"},
	"DRAFT":     {Name: "[Gmail]/Drafts", Delim: "/", Special: "drafts"},
	"STARRED":   {Name: "[Gmail]/Starred", Delim: "/", Special: "flagged"},
	"IMPORTANT": {Name: "[Gmail]/Important", Delim: "/"},
	"SPAM":      {Name: "[Gmail]/Spam", Delim: "/", Special: "junk"},
	"TRASH":     {Name: "[Gmail]/Trash", Delim: "/", Special: "trash"},
}

// errGmailHistoryGone means the history ID is too old for Google to answer.
var errGmailHistoryGone = errors.New("gmail: history no longer available")

type gmailClient struct {
	token func(ctx context.Context) (string, error)
	http  *http.Client
	base  string
	sem   chan struct{}
}

func newGmailClient(cfg IMAPConfig) *gmailClient {
	return &gmailClient{
		token: cfg.OAuthToken,
		http:  netguard.Client(60 * time.Second),
		base:  gmailAPIBase,
		sem:   make(chan struct{}, gmailParallel),
	}
}

// gmailError is an error reply from the Gmail API.
type gmailError struct {
	Status  int
	Message string
}

func (e *gmailError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("gmail api: %d %s", e.Status, http.StatusText(e.Status))
	}
	return fmt.Sprintf("gmail api: %d %s", e.Status, e.Message)
}

// get calls path under the API base and decodes the JSON reply into out.
// A rate limit (429, or 403 with a rate reason) and a server error are
// retried with backoff.
func (c *gmailClient) get(ctx context.Context, path string, q url.Values, out any) error {
	if c.token == nil {
		return errors.New("gmail: no sign-in")
	}
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	wait := gmailBackoff
	for attempt := 0; ; attempt++ {
		tok, err := c.token(ctx)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Accept", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusOK {
			return json.Unmarshal(body, out)
		}
		ge := &gmailError{Status: resp.StatusCode}
		var eb struct {
			Error struct {
				Message string `json:"message"`
				Errors  []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}
		if json.Unmarshal(body, &eb) == nil {
			ge.Message = eb.Error.Message
		}
		retry := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if resp.StatusCode == http.StatusForbidden {
			for _, e := range eb.Error.Errors {
				if strings.Contains(e.Reason, "ateLimitExceeded") {
					retry = true
				}
			}
		}
		if !retry || attempt >= gmailMaxRetries {
			return ge
		}
		d := wait
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			d = time.Duration(s) * time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
		wait *= 2
	}
}

type gmailLabel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// labels lists the mailbox's labels as folders, keyed by folder name to
// the label ID ("" for All Mail).
func (c *gmailClient) labels(ctx context.Context) ([]store.IMAPFolder, map[string]string, error) {
	var body struct {
		Labels []gmailLabel `json:"labels"`
	}
	if err := c.get(ctx, "/labels", nil, &body); err != nil {
		return nil, nil, err
	}
	ids := map[string]string{gmailAllMail: ""}
	var system, user []store.IMAPFolder
	for _, l := range body.Labels {
		if f, ok := gmailSystemLabels[l.ID]; ok {
			system = append(system, f)
			ids[f.Name] = l.ID
			continue
		}
		if l.Type != "user" || l.Name == "" {
			continue // UNREAD, CHAT, CATEGORY_*: views, not folders
		}
		user = append(user, store.IMAPFolder{Name: l.Name, Delim: "/"})
		ids[l.Name] = l.ID
	}
	system = append(system, store.IMAPFolder{Name: gmailAllMail, Delim: "/", Special: "all"})
	sort.Slice(system, func(i, j int) bool {
		// INBOX first, then the rest by name.
		if (system[i].Name == "INBOX") != (system[j].Name == "INBOX") {
			return system[i].Name == "INBOX"
		}
		return system[i].Name < system[j].Name
	})
	sort.Slice(user, func(i, j int) bool { return user[i].Name < user[j].Name })
	return append(system, user...), ids, nil
}

// folders is what the form's Scan button shows.
func (c *gmailClient) folders(ctx context.Context) ([]store.IMAPFolder, error) {
	f, _, err := c.labels(ctx)
	return f, err
}

// historyID is the mailbox's current position in its change history.
func (c *gmailClient) historyID(ctx context.Context) (uint64, error) {
	var body struct {
		HistoryID string `json:"historyId"`
	}
	if err := c.get(ctx, "/profile", nil, &body); err != nil {
		return 0, err
	}
	return strconv.ParseUint(body.HistoryID, 10, 64)
}

// spamOrTrash labels are left out of All Mail, as Gmail does.
func spamOrTrash(labelID string) bool { return labelID == "SPAM" || labelID == "TRASH" }

// list returns the IDs of every message with labelID ("" is All Mail),
// newest first as Gmail lists them.
func (c *gmailClient) list(ctx context.Context, labelID string) ([]string, error) {
	q := url.Values{"maxResults": {"500"}}
	if labelID != "" {
		q.Set("labelIds", labelID)
	}
	if spamOrTrash(labelID) {
		q.Set("includeSpamTrash", "true")
	}
	var ids []string
	for {
		var body struct {
			Messages []struct {
				ID string `json:"id"`
			} `json:"messages"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := c.get(ctx, "/messages", q, &body); err != nil {
			return nil, err
		}
		for _, m := range body.Messages {
			ids = append(ids, m.ID)
		}
		if body.NextPageToken == "" {
			return ids, nil
		}
		q.Set("pageToken", body.NextPageToken)
	}
}

// added returns the IDs of messages added to labelID ("" is All Mail) since
// the history ID start. It reports errGmailHistoryGone when Google no longer
// keeps history that old.
func (c *gmailClient) added(ctx context.Context, start uint64, labelID string) ([]string, error) {
	q := url.Values{
		"startHistoryId": {strconv.FormatUint(start, 10)},
		"historyTypes":   {"messageAdded"},
		"maxResults":     {"500"},
	}
	if labelID != "" {
		q.Set("labelId", labelID)
	}
	var ids []string
	seen := map[string]bool{}
	for {
		var body struct {
			History []struct {
				MessagesAdded []struct {
					Message struct {
						ID       string   `json:"id"`
						LabelIDs []string `json:"labelIds"`
					} `json:"message"`
				} `json:"messagesAdded"`
			} `json:"history"`
			NextPageToken string `json:"nextPageToken"`
		}
		err := c.get(ctx, "/history", q, &body)
		var ge *gmailError
		if errors.As(err, &ge) && ge.Status == http.StatusNotFound {
			return nil, errGmailHistoryGone
		}
		if err != nil {
			return nil, err
		}
		for _, h := range body.History {
			for _, a := range h.MessagesAdded {
				m := a.Message
				if seen[m.ID] || (labelID == "" && hasSpamOrTrash(m.LabelIDs)) {
					continue
				}
				seen[m.ID] = true
				ids = append(ids, m.ID)
			}
		}
		if body.NextPageToken == "" {
			return ids, nil
		}
		q.Set("pageToken", body.NextPageToken)
	}
}

func hasSpamOrTrash(labels []string) bool {
	for _, l := range labels {
		if spamOrTrash(l) {
			return true
		}
	}
	return false
}

// raw fetches one message as the RFC 822 bytes Gmail stores.
func (c *gmailClient) raw(ctx context.Context, id string) ([]byte, error) {
	select {
	case c.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.sem }()
	var body struct {
		Raw string `json:"raw"`
	}
	if err := c.get(ctx, "/messages/"+url.PathEscape(id), url.Values{"format": {"raw"}}, &body); err != nil {
		return nil, err
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(body.Raw, "="))
	if err != nil {
		return nil, fmt.Errorf("gmail: message %s: %w", id, err)
	}
	return b, nil
}

type gmailSource struct {
	cfg    IMAPConfig
	client *gmailClient
	result SyncResult
	hasRun bool
}

func newGmailSource(cfg IMAPConfig) SourceCloser {
	return &gmailSource{cfg: cfg, client: newGmailClient(cfg)}
}

func (s *gmailSource) Origin() (Origin, bool) {
	return IMAPOrigin(s.cfg.Username, s.cfg.Host), true
}

func (s *gmailSource) Label() string {
	folders := s.cfg.Mailboxes()
	shown := strings.Join(folders[:min(len(folders), labelFolders)], ",")
	if n := len(folders) - labelFolders; n > 0 {
		shown += fmt.Sprintf(" +%d", n)
	}
	return fmt.Sprintf("gmail://%s/%s", s.cfg.Username, shown)
}

func (s *gmailSource) Scan(ctx context.Context) ([]Item, error) {
	known, ids, err := s.client.labels(ctx)
	if err != nil {
		return nil, err
	}
	folders, err := ResolveIMAPFolders(s.cfg.Mailboxes(), known)
	if err != nil {
		return nil, err
	}
	// Taken before listing, so a message that arrives meanwhile is found
	// again next time rather than missed.
	hid, err := s.client.historyID(ctx)
	if err != nil {
		return nil, err
	}
	res := SyncResult{Cursors: map[string]store.FolderCursor{}, Folders: known}
	var items []Item
	for _, f := range folders {
		labelID := ids[f.Name]
		var msgs []string
		prev, ok := s.cfg.cursorFor(f.Name)
		if s.cfg.Incremental && ok && prev.HistoryID > 0 {
			msgs, err = s.client.added(ctx, prev.HistoryID, labelID)
			if errors.Is(err, errGmailHistoryGone) {
				slog.Info("gmail history expired; listing the folder in full", slog.String("folder", f.Name))
				msgs, err = s.client.list(ctx, labelID)
			}
		} else {
			msgs, err = s.client.list(ctx, labelID)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		// UIDValidity marks the cursor as set; Gmail has no UIDs.
		res.Cursors[f.Name] = store.FolderCursor{UIDValidity: 1, HistoryID: hid}
		folder := itemFolder(f)
		for _, id := range msgs {
			id := id
			items = append(items, Item{
				Name:   "gmail-" + id + ".eml",
				Folder: folder,
				Open: func(ctx context.Context) (io.ReadCloser, error) {
					b, err := s.client.raw(ctx, id)
					if err != nil {
						return nil, err
					}
					return io.NopCloser(bytes.NewReader(b)), nil
				},
			})
		}
	}
	s.result, s.hasRun = res, true
	return items, nil
}

func (s *gmailSource) SyncResult() (SyncResult, bool) { return s.result, s.hasRun }

func (s *gmailSource) Close() error { return nil }
