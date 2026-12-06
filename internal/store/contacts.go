package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"
	"time"
)

// ErrContactNotFound means no visible message carries the address.
var ErrContactNotFound = errors.New("contact not found")

// Contacts are the people in the archive, one per email address. Every
// address on a message (From, To, Cc) is kept in email_addrs, lower-cased, so
// "everything with this person" is an index lookup instead of a LIKE over the
// raw headers, where bob@x.com would also match jimbob@x.com.

// Roles an address plays on a message.
const (
	addrFrom = 0
	addrTo   = 1
	addrCc   = 2
)

// Settings keys for the contact list. Both are JSON arrays of addresses.
const (
	// settingContactsStarred holds the contacts the user starred.
	settingContactsStarred = "contacts_starred"
	// settingContactsMe holds the user's own addresses, hidden from the list.
	// Unset means "guess" (see guessMe); an empty array means "none".
	settingContactsMe = "contacts_me"
)

// meShare is how much of the archive an address must have received before it
// is guessed to be the archive owner's own.
const meShare = 0.3

// emailAddr is one address on one message.
type emailAddr struct {
	role int
	addr string
	name string
}

// messageAddrs lists the distinct addresses on a message, From first. Values
// without an @ (undisclosed-recipients:;, junk) are left out.
func messageAddrs(from string, to, cc []string) []emailAddr {
	var out []emailAddr
	seen := map[string]bool{}
	add := func(role int, name, addr string) {
		addr = strings.ToLower(strings.TrimSpace(addr))
		if !strings.Contains(addr, "@") || len(addr) > 320 {
			return
		}
		key := fmt.Sprintf("%d %s", role, addr)
		if seen[key] {
			return
		}
		seen[key] = true
		name = strings.TrimSpace(strings.Trim(strings.TrimSpace(name), `"'`))
		if strings.EqualFold(name, addr) {
			name = ""
		}
		out = append(out, emailAddr{role: role, addr: addr, name: name})
	}
	if from != "" {
		name, addr := splitFrom(from)
		add(addrFrom, name, addr)
	}
	for _, l := range []struct {
		role int
		list []string
	}{{addrTo, to}, {addrCc, cc}} {
		for _, a := range parseAddrList(l.list) {
			add(l.role, a.Name, a.Address)
		}
	}
	return out
}

// parseAddrList reads a To or Cc list as stored: the header split on commas,
// which also splits a quoted "Doe, Jane" name. Parsing the rejoined header
// undoes that; when net/mail rejects it, each piece is read on its own.
func parseAddrList(parts []string) []mail.Address {
	if len(parts) == 0 {
		return nil
	}
	if list, err := mail.ParseAddressList(strings.Join(parts, ", ")); err == nil {
		out := make([]mail.Address, len(list))
		for i, a := range list {
			out[i] = *a
		}
		return out
	}
	out := make([]mail.Address, 0, len(parts))
	for _, p := range parts {
		name, addr := splitFrom(p)
		out = append(out, mail.Address{Name: name, Address: addr})
	}
	return out
}

func insertEmailAddrs(ctx context.Context, ex interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, emailID int64, addrs []emailAddr) error {
	for _, a := range addrs {
		if _, err := ex.ExecContext(ctx,
			`INSERT OR IGNORE INTO email_addrs (email_id, role, addr, name) VALUES (?,?,?,?)`,
			emailID, a.role, a.addr, a.name); err != nil {
			return err
		}
	}
	return nil
}

// backfillEmailAddrs fills email_addrs for messages imported before it
// existed. A message with no usable address is looked at again on every
// start, which costs one indexed probe each.
func (s *Store) backfillEmailAddrs(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, IFNULL(from_addr, ''), IFNULL(to_addrs, ''), IFNULL(cc_addrs, '')
		FROM emails WHERE NOT EXISTS (SELECT 1 FROM email_addrs a WHERE a.email_id = emails.id)`)
	if err != nil {
		return err
	}
	type pending struct {
		id    int64
		addrs []emailAddr
	}
	var todo []pending
	for rows.Next() {
		var id int64
		var from, to, cc string
		if err := rows.Scan(&id, &from, &to, &cc); err != nil {
			rows.Close()
			return err
		}
		var toList, ccList []string
		_ = json.Unmarshal([]byte(to), &toList)
		_ = json.Unmarshal([]byte(cc), &ccList)
		if addrs := messageAddrs(from, toList, ccList); len(addrs) > 0 {
			todo = append(todo, pending{id, addrs})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(todo) == 0 {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, p := range todo {
		if err := insertEmailAddrs(ctx, tx, p.id, p.addrs); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Contact is one address and what the archive holds with it.
type Contact struct {
	Address string `json:"address"`
	// Name is the display name seen most often for the address.
	Name string `json:"name"`
	// Count is every visible message the address is on; FromCount the ones it
	// sent, ToCount the ones it received (To or Cc).
	Count     int       `json:"count"`
	FromCount int       `json:"from_count"`
	ToCount   int       `json:"to_count"`
	FirstAt   time.Time `json:"first_at"`
	LastAt    time.Time `json:"last_at"`
	Starred   bool      `json:"starred"`
}

// ContactListOptions filter and page the contact list.
type ContactListOptions struct {
	// Query matches anywhere in the address or a name, case-insensitively.
	Query       string
	StarredOnly bool
	// WrittenTo keeps only people the user sent mail to, which leaves out
	// newsletters, notifications and other senders nobody answers.
	WrittenTo bool
	Sort      string // count (default) | name | recent | first
	Order     string // asc | desc
	Limit     int
	Offset    int
}

// ContactList is one page of contacts.
type ContactList struct {
	Items []Contact `json:"items"`
	Total int       `json:"total"`
	// Me lists the addresses hidden as the user's own; MeGuessed says they
	// were guessed rather than chosen.
	Me        []string `json:"me"`
	MeGuessed bool     `json:"me_guessed"`
}

// contactAgg is the per-address aggregate both the list and one contact use.
type contactAgg struct {
	Contact
	names map[string]int
}

// aggregateContacts sums every visible message per address. addr limits it
// to one address when not "".
func (s *Store) aggregateContacts(ctx context.Context, addr string) (map[string]*contactAgg, error) {
	where := ""
	args := []any{}
	if addr != "" {
		where = " AND a.addr = ?"
		args = append(args, addr)
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT a.addr,
			COUNT(DISTINCT a.email_id),
			COUNT(DISTINCT CASE WHEN a.role = 0 THEN a.email_id END),
			COUNT(DISTINCT CASE WHEN a.role > 0 THEN a.email_id END),
			IFNULL(MIN(NULLIF(e.sent_at, 0)), 0), IFNULL(MAX(e.sent_at), 0)
		FROM email_addrs a JOIN emails e ON e.id = a.email_id
		WHERE e.`+notQuarantined+where+`
		GROUP BY a.addr`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*contactAgg{}
	for rows.Next() {
		c := &contactAgg{names: map[string]int{}}
		var first, last int64
		if err := rows.Scan(&c.Address, &c.Count, &c.FromCount, &c.ToCount, &first, &last); err != nil {
			return nil, err
		}
		c.FirstAt = timeFromUnix(first)
		c.LastAt = timeFromUnix(last)
		out[c.Address] = c
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// The names each address went by, and on how many messages; the one seen
	// most often is the contact's name.
	nrows, err := s.DB.QueryContext(ctx, `
		SELECT a.addr, a.name, COUNT(DISTINCT a.email_id)
		FROM email_addrs a JOIN emails e ON e.id = a.email_id
		WHERE a.name != '' AND e.`+notQuarantined+where+`
		GROUP BY a.addr, a.name`, args...)
	if err != nil {
		return nil, err
	}
	defer nrows.Close()
	for nrows.Next() {
		var addr, name string
		var n int
		if err := nrows.Scan(&addr, &name, &n); err != nil {
			return nil, err
		}
		if c := out[addr]; c != nil {
			c.names[name] += n
		}
	}
	if err := nrows.Err(); err != nil {
		return nil, err
	}
	for _, c := range out {
		c.Name = topName(c.names)
	}
	return out, nil
}

// topName is the most used name, ties to the alphabetically first.
func topName(names map[string]int) string {
	best, bestN := "", 0
	for n, c := range names {
		if c > bestN || (c == bestN && n < best) {
			best, bestN = n, c
		}
	}
	return best
}

func (s *Store) addrSetting(ctx context.Context, key string) ([]string, bool, error) {
	v, err := s.GetSetting(ctx, key)
	if err != nil || v == "" {
		return nil, false, err
	}
	var out []string
	if err := json.Unmarshal([]byte(v), &out); err != nil {
		return nil, false, nil
	}
	return out, true, nil
}

func (s *Store) setAddrSetting(ctx context.Context, key string, addrs []string) error {
	seen := map[string]bool{}
	clean := []string{}
	for _, a := range addrs {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		clean = append(clean, a)
	}
	sort.Strings(clean)
	b, _ := json.Marshal(clean)
	return s.SetSetting(ctx, key, string(b))
}

// MyAddresses returns the user's own addresses: the ones they chose, or a
// guess when they never chose (guessed is then true).
func (s *Store) MyAddresses(ctx context.Context) (addrs []string, guessed bool, err error) {
	addrs, set, err := s.addrSetting(ctx, settingContactsMe)
	if err != nil || set {
		return addrs, false, err
	}
	addrs, err = s.guessMe(ctx)
	return addrs, true, err
}

// guessMe takes IMAP login names that are addresses, and the address that
// received a large share of the archive: in a personal archive that is the
// owner, who would otherwise top their own contact list.
func (s *Store) guessMe(ctx context.Context) ([]string, error) {
	out := []string{}
	logins, err := s.imapLogins(ctx)
	if err != nil {
		return nil, err
	}
	out = append(out, logins...)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM emails WHERE `+notQuarantined).Scan(&total); err != nil {
		return nil, err
	}
	if total > 0 {
		var addr string
		var n int
		err := s.DB.QueryRowContext(ctx, `
			SELECT addr, COUNT(DISTINCT email_id) AS n FROM email_addrs
			WHERE role > 0 GROUP BY addr ORDER BY n DESC LIMIT 1`).Scan(&addr, &n)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if err == nil && float64(n) >= meShare*float64(total) {
			out = append(out, addr)
		}
	}
	sort.Strings(out)
	return compactStrings(out), nil
}

// imapLogins are the IMAP profile user names that are email addresses.
func (s *Store) imapLogins(ctx context.Context) ([]string, error) {
	return queryAll(ctx, s.DB, func(rs rowScanner) (string, error) {
		var u string
		err := rs.Scan(&u)
		return u, err
	}, `SELECT lower(username) FROM imap_profiles WHERE username LIKE '%_@_%'`)
}

func compactStrings(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// SetMyAddresses stores the user's own addresses, replacing any guess.
func (s *Store) SetMyAddresses(ctx context.Context, addrs []string) error {
	return s.setAddrSetting(ctx, settingContactsMe, addrs)
}

// StarredContacts lists the starred addresses.
func (s *Store) StarredContacts(ctx context.Context) ([]string, error) {
	addrs, _, err := s.addrSetting(ctx, settingContactsStarred)
	if addrs == nil {
		addrs = []string{}
	}
	return addrs, err
}

// SetContactStarred stars or unstars one address.
func (s *Store) SetContactStarred(ctx context.Context, addr string, starred bool) error {
	addr = strings.ToLower(strings.TrimSpace(addr))
	cur, err := s.StarredContacts(ctx)
	if err != nil {
		return err
	}
	next := []string{}
	for _, a := range cur {
		if a != addr {
			next = append(next, a)
		}
	}
	if starred {
		next = append(next, addr)
	}
	return s.setAddrSetting(ctx, settingContactsStarred, next)
}

// ListContacts pages through every address in the archive except the
// user's own, most mail first.
func (s *Store) ListContacts(ctx context.Context, opts ContactListOptions) (*ContactList, error) {
	opts.Limit = ClampPageSize(opts.Limit)
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	aggs, err := s.aggregateContacts(ctx, "")
	if err != nil {
		return nil, err
	}
	me, guessed, err := s.MyAddresses(ctx)
	if err != nil {
		return nil, err
	}
	starred, err := s.StarredContacts(ctx)
	if err != nil {
		return nil, err
	}
	isMe := setOf(me)
	isStarred := setOf(starred)
	var writtenTo map[string]bool
	if opts.WrittenTo {
		if writtenTo, err = s.addressesWrittenTo(ctx, me); err != nil {
			return nil, err
		}
	}
	q := strings.ToLower(strings.TrimSpace(opts.Query))

	items := []Contact{}
	for addr, c := range aggs {
		if isMe[addr] {
			continue
		}
		c.Starred = isStarred[addr]
		if opts.StarredOnly && !c.Starred {
			continue
		}
		if opts.WrittenTo && !writtenTo[addr] {
			continue
		}
		if q != "" && !contactMatches(c, q) {
			continue
		}
		items = append(items, c.Contact)
	}
	sortContacts(items, opts.Sort, opts.Order)

	list := &ContactList{Total: len(items), Me: me, MeGuessed: guessed}
	if opts.Offset < len(items) {
		end := min(opts.Offset+opts.Limit, len(items))
		list.Items = items[opts.Offset:end]
	} else {
		list.Items = []Contact{}
	}
	return list, nil
}

// addressesWrittenTo is every address on the To or Cc of mail sent from
// one of the user's own addresses.
func (s *Store) addressesWrittenTo(ctx context.Context, me []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(me) == 0 {
		return out, nil
	}
	args := make([]any, len(me))
	for i, a := range me {
		args[i] = a
	}
	addrs, err := queryAll(ctx, s.DB, func(rs rowScanner) (string, error) {
		var a string
		err := rs.Scan(&a)
		return a, err
	}, `SELECT DISTINCT addr FROM email_addrs WHERE role > 0 AND email_id IN (
		SELECT email_id FROM email_addrs WHERE role = 0
		AND addr IN (`+strings.TrimSuffix(strings.Repeat("?,", len(me)), ",")+`))`, args...)
	if err != nil {
		return nil, err
	}
	for _, a := range addrs {
		out[a] = true
	}
	return out, nil
}

// MyAddressesInfo is what the "My addresses" settings page shows.
type MyAddressesInfo struct {
	Addresses []string `json:"addresses"`
	// Guessed says Addresses is the app's guess; nothing was saved yet.
	Guessed bool `json:"guessed"`
	// Suggestions are likely own addresses not in the list: IMAP logins and
	// the addresses that received the most mail.
	Suggestions []Contact `json:"suggestions"`
}

// suggestionLimit caps the "add one of these" list; an address must have
// received at least 1/suggestShareDiv of the archive to be suggested.
const (
	suggestionLimit = 5
	suggestShareDiv = 20
)

// MyAddressesWithSuggestions returns the user's addresses and candidates.
func (s *Store) MyAddressesWithSuggestions(ctx context.Context) (*MyAddressesInfo, error) {
	me, guessed, err := s.MyAddresses(ctx)
	if err != nil {
		return nil, err
	}
	if me == nil {
		me = []string{}
	}
	info := &MyAddressesInfo{Addresses: me, Guessed: guessed, Suggestions: []Contact{}}
	isMe := setOf(me)
	candidates, err := queryAll(ctx, s.DB, func(rs rowScanner) (string, error) {
		var a string
		err := rs.Scan(&a)
		return a, err
	}, `SELECT addr FROM (
			SELECT lower(username) AS addr, 1e18 AS n FROM imap_profiles WHERE username LIKE '%_@_%'
			UNION ALL
			SELECT addr, COUNT(DISTINCT email_id) AS n FROM email_addrs WHERE role > 0 GROUP BY addr
		) GROUP BY addr ORDER BY MAX(n) DESC LIMIT ?`, suggestionLimit+len(me))
	if err != nil {
		return nil, err
	}
	logins, err := s.imapLogins(ctx)
	if err != nil {
		return nil, err
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM emails WHERE `+notQuarantined).Scan(&total); err != nil {
		return nil, err
	}
	isLogin := setOf(logins)
	for _, a := range candidates {
		if isMe[a] || len(info.Suggestions) >= suggestionLimit {
			continue
		}
		aggs, err := s.aggregateContacts(ctx, a)
		if err != nil {
			return nil, err
		}
		c := Contact{Address: a}
		if ag := aggs[a]; ag != nil {
			c = ag.Contact
		}
		// A busy colleague also receives a lot; an own address receives a
		// good share of the archive and more than it sends.
		if !isLogin[a] && (c.ToCount*suggestShareDiv < total || c.FromCount > c.ToCount) {
			continue
		}
		info.Suggestions = append(info.Suggestions, c)
	}
	return info, nil
}

func setOf(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, v := range list {
		m[v] = true
	}
	return m
}

func contactMatches(c *contactAgg, q string) bool {
	if strings.Contains(c.Address, q) {
		return true
	}
	for n := range c.names {
		if strings.Contains(strings.ToLower(n), q) {
			return true
		}
	}
	return false
}

func sortContacts(items []Contact, by, order string) {
	asc := strings.EqualFold(order, "asc")
	label := func(c Contact) string {
		if c.Name != "" {
			return strings.ToLower(c.Name)
		}
		return c.Address
	}
	less := func(a, b Contact) int {
		switch by {
		case "name":
			return strings.Compare(label(a), label(b))
		case "recent":
			return a.LastAt.Compare(b.LastAt)
		case "first":
			return a.FirstAt.Compare(b.FirstAt)
		default:
			return a.Count - b.Count
		}
	}
	// Names read A to Z by default; every other column biggest or newest first.
	if by == "name" {
		asc = !strings.EqualFold(order, "desc")
	}
	sort.Slice(items, func(i, j int) bool {
		c := less(items[i], items[j])
		if c == 0 {
			return items[i].Address < items[j].Address
		}
		if asc {
			return c < 0
		}
		return c > 0
	})
}

// ContactName is one display name an address used, and on how many messages.
type ContactName struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ContactDetail is everything the contact page shows above its lists.
type ContactDetail struct {
	Contact
	Domain string        `json:"domain"`
	Names  []ContactName `json:"names"`
	// Related are other addresses that went by the same name: likely the
	// same person at work and at home.
	Related  []Contact    `json:"related"`
	PerMonth []MonthCount `json:"per_month"`
	PerYear  []YearCount  `json:"per_year"`
	// IsMe says the address is one of the user's own.
	IsMe bool `json:"is_me"`
	// AttachmentCount is how many files the address sent.
	AttachmentCount int `json:"attachment_count"`
	// ThreadCount is how many conversations the address is on.
	ThreadCount int `json:"thread_count"`
}

// relatedLimit caps the "also writes from" list.
const relatedLimit = 10

// GetContact returns one address's page, or ErrContactNotFound when no visible
// message carries it. tzOffsetMinutes buckets the months as Stats does.
func (s *Store) GetContact(ctx context.Context, addr string, tzOffsetMinutes int) (*ContactDetail, error) {
	addr = strings.ToLower(strings.TrimSpace(addr))
	aggs, err := s.aggregateContacts(ctx, addr)
	if err != nil {
		return nil, err
	}
	c := aggs[addr]
	if c == nil {
		return nil, ErrContactNotFound
	}
	d := &ContactDetail{Contact: c.Contact, Names: []ContactName{}, Related: []Contact{}}
	if i := strings.LastIndexByte(addr, '@'); i >= 0 {
		d.Domain = addr[i+1:]
	}
	for n, cnt := range c.names {
		d.Names = append(d.Names, ContactName{Name: n, Count: cnt})
	}
	sort.Slice(d.Names, func(i, j int) bool {
		if d.Names[i].Count != d.Names[j].Count {
			return d.Names[i].Count > d.Names[j].Count
		}
		return d.Names[i].Name < d.Names[j].Name
	})

	starred, err := s.StarredContacts(ctx)
	if err != nil {
		return nil, err
	}
	d.Starred = setOf(starred)[addr]
	me, _, err := s.MyAddresses(ctx)
	if err != nil {
		return nil, err
	}
	d.IsMe = setOf(me)[addr]

	if tzOffsetMinutes > maxTZOffsetMinutes || tzOffsetMinutes < -maxTZOffsetMinutes {
		tzOffsetMinutes = 0
	}
	shift := fmt.Sprintf("%+d minutes", tzOffsetMinutes)
	const mine = `FROM emails WHERE sent_at > 0 AND ` + notQuarantined + `
		AND id IN (SELECT email_id FROM email_addrs WHERE addr = ?)`
	if d.PerMonth, err = queryAll(ctx, s.DB, func(rs rowScanner) (MonthCount, error) {
		var mc MonthCount
		err := rs.Scan(&mc.Month, &mc.Count, &mc.Bytes)
		return mc, err
	}, `SELECT strftime('%Y-%m', sent_at, 'unixepoch', ?), COUNT(*), IFNULL(SUM(size_bytes), 0) `+mine+
		` GROUP BY 1 ORDER BY 1`, shift, addr); err != nil {
		return nil, err
	}
	if d.PerYear, err = queryAll(ctx, s.DB, func(rs rowScanner) (YearCount, error) {
		var yc YearCount
		err := rs.Scan(&yc.Year, &yc.Count)
		return yc, err
	}, `SELECT strftime('%Y', sent_at, 'unixepoch', ?), COUNT(*) `+mine+` GROUP BY 1 ORDER BY 1`, shift, addr); err != nil {
		return nil, err
	}

	if err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM attachments WHERE email_id IN (
			SELECT a.email_id FROM email_addrs a JOIN emails e ON e.id = a.email_id
			WHERE a.addr = ? AND a.role = 0 AND e.`+notQuarantined+`)`, addr).Scan(&d.AttachmentCount); err != nil {
		return nil, err
	}
	if err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT COALESCE(thread_id, 'solo:' || id)) FROM emails
		WHERE `+notQuarantined+` AND id IN (SELECT email_id FROM email_addrs WHERE addr = ?)`,
		addr).Scan(&d.ThreadCount); err != nil {
		return nil, err
	}

	if c.Name != "" {
		related, err := queryAll(ctx, s.DB, func(rs rowScanner) (string, error) {
			var a string
			err := rs.Scan(&a)
			return a, err
		}, `SELECT DISTINCT addr FROM email_addrs WHERE name = ? COLLATE NOCASE AND addr != ? LIMIT ?`,
			c.Name, addr, relatedLimit*3)
		if err != nil {
			return nil, err
		}
		for _, r := range related {
			ra, err := s.aggregateContacts(ctx, r)
			if err != nil {
				return nil, err
			}
			// Only where the name is what the address mostly goes by: a shared
			// mailbox that once forwarded as "Alice" is not Alice.
			if rc := ra[r]; rc != nil && strings.EqualFold(rc.Name, c.Name) {
				d.Related = append(d.Related, rc.Contact)
			}
		}
		sort.Slice(d.Related, func(i, j int) bool { return d.Related[i].Count > d.Related[j].Count })
		if len(d.Related) > relatedLimit {
			d.Related = d.Related[:relatedLimit]
		}
	}
	return d, nil
}

// SetContactCategory sets (or with nil clears) the category of every visible
// message the address is on, and returns how many changed.
func (s *Store) SetContactCategory(ctx context.Context, addr string, categoryID *int64) (int64, error) {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if categoryID != nil {
		if _, err := s.getCategory(ctx, s.DB, *categoryID); err != nil {
			return 0, err
		}
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE emails SET category_id = ?
		WHERE `+notQuarantined+` AND category_id IS NOT ?
		  AND id IN (SELECT email_id FROM email_addrs WHERE addr = ?)`,
		nullable(categoryID), nullable(categoryID), addr)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
