package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func insertContactEmail(t *testing.T, s *Store, n int, from string, to, cc []string, sent time.Time) int64 {
	t.Helper()
	id, err := s.InsertEmail(context.Background(), EmailRow{Email: Email{
		SHA256:   fmt.Sprintf("%064x", n),
		Subject:  fmt.Sprintf("subject %d", n),
		FromAddr: from,
		ToAddrs:  to,
		CcAddrs:  cc,
		SentAt:   sent,
	}})
	if err != nil {
		t.Fatalf("insert %d: %v", n, err)
	}
	return id
}

func TestMessageAddrs(t *testing.T) {
	got := messageAddrs(`"Kim, Minsu" <Minsu@X.kr>`,
		// The stored list is the header split on commas, quoted name and all.
		[]string{`"Doe`, `Jane" <jane@y.com>`, "bob@z.com"},
		[]string{"undisclosed-recipients:;", "Bob <BOB@z.com>"})
	want := []emailAddr{
		{addrFrom, "minsu@x.kr", "Kim, Minsu"},
		{addrTo, "jane@y.com", "Doe, Jane"},
		{addrTo, "bob@z.com", ""},
		{addrCc, "bob@z.com", "Bob"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("messageAddrs = %v\nwant %v", got, want)
	}
}

func TestContacts_ListAndDetail(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	me := "me@home.org"
	d := func(y, m int) time.Time { return time.Date(y, time.Month(m), 10, 12, 0, 0, 0, time.UTC) }
	insertContactEmail(t, s, 1, "Landlord <rent@flat.com>", []string{me}, nil, d(2019, 3))
	insertContactEmail(t, s, 2, "Landlord <rent@flat.com>", []string{me}, nil, d(2024, 6))
	insertContactEmail(t, s, 3, me, []string{"Landlord <rent@flat.com>"}, nil, d(2024, 7))
	insertContactEmail(t, s, 4, "Alice <alice@work.com>", []string{me}, []string{"jimrent@flat.com"}, d(2023, 1))
	insertContactEmail(t, s, 5, "Landlord <landlord@home.net>", []string{me}, nil, d(2022, 1))

	list, err := s.ListContacts(ctx, ContactListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// me@home.org received every message, so it is guessed as the owner.
	if !list.MeGuessed || len(list.Me) != 1 || list.Me[0] != me {
		t.Fatalf("me = %v guessed %v", list.Me, list.MeGuessed)
	}
	if list.Total != 4 || list.Items[0].Address != "rent@flat.com" {
		t.Fatalf("list = %+v", list.Items)
	}
	top := list.Items[0]
	if top.Count != 3 || top.FromCount != 2 || top.ToCount != 1 || top.Name != "Landlord" {
		t.Errorf("top contact = %+v", top)
	}

	// Searching by name, and starring.
	if err := s.SetContactStarred(ctx, "Alice@Work.com", true); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListContacts(ctx, ContactListOptions{StarredOnly: true})
	if list.Total != 1 || list.Items[0].Address != "alice@work.com" || !list.Items[0].Starred {
		t.Errorf("starred = %+v", list.Items)
	}
	list, _ = s.ListContacts(ctx, ContactListOptions{Query: "landl"})
	if list.Total != 2 {
		t.Errorf("name search = %+v", list.Items)
	}

	c, err := s.GetContact(ctx, "rent@flat.com", 0)
	if err != nil {
		t.Fatal(err)
	}
	if c.Domain != "flat.com" || c.Count != 3 || c.ThreadCount != 3 || len(c.PerYear) != 2 || len(c.PerMonth) != 3 {
		t.Errorf("detail = %+v", c)
	}
	if !c.FirstAt.Equal(d(2019, 3)) || !c.LastAt.Equal(d(2024, 7)) {
		t.Errorf("first/last = %v %v", c.FirstAt, c.LastAt)
	}
	// Same name at another address.
	if len(c.Related) != 1 || c.Related[0].Address != "landlord@home.net" {
		t.Errorf("related = %+v", c.Related)
	}
	if _, err := s.GetContact(ctx, "nobody@x.com", 0); err != ErrContactNotFound {
		t.Errorf("missing contact err = %v", err)
	}

	// Choosing "me" explicitly replaces the guess.
	if err := s.SetMyAddresses(ctx, []string{}); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListContacts(ctx, ContactListOptions{})
	if list.MeGuessed || list.Total != 5 {
		t.Errorf("after clearing me: total %d guessed %v", list.Total, list.MeGuessed)
	}
}

func TestContacts_WithOperatorIsExact(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	insertContactEmail(t, s, 1, "bob@x.com", []string{"a@y.com"}, nil, now)
	insertContactEmail(t, s, 2, "jimbob@x.com", []string{"a@y.com"}, nil, now)
	insertContactEmail(t, s, 3, "c@z.com", nil, []string{"Bob <BOB@x.com>"}, now)

	count := func(q string) int {
		_, n, err := s.ListEmails(ctx, ListOptions{Query: q})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("with:bob@x.com"); n != 2 {
		t.Errorf("with:bob@x.com = %d, want 2", n)
	}
	if n := count("with:@x.com"); n != 3 {
		t.Errorf("with:@x.com = %d, want 3", n)
	}
	if n := count("-with:bob@x.com"); n != 1 {
		t.Errorf("-with:bob@x.com = %d, want 1", n)
	}

	n, err := s.SetContactCategory(ctx, "bob@x.com", nil)
	if err != nil || n != 0 {
		t.Errorf("clear category on uncategorised mail = %d, %v", n, err)
	}
	if _, err := s.SetContactCategory(ctx, "bob@x.com", func() *int64 { v := int64(9999); return &v }()); err != ErrCategoryNotFound {
		t.Errorf("unknown category err = %v", err)
	}
}

// Rows imported before email_addrs existed get filled on the next open.
func TestContacts_Backfill(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	insertContactEmail(t, s, 1, "Ann <ann@x.com>", []string{"b@y.com"}, nil, time.Now())
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM email_addrs`); err != nil {
		t.Fatal(err)
	}
	if err := s.backfillEmailAddrs(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM email_addrs`).Scan(&n)
	if n != 2 {
		t.Errorf("backfilled %d rows, want 2", n)
	}
	// Deleting the message takes its addresses with it.
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM emails`); err != nil {
		t.Fatal(err)
	}
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM email_addrs`).Scan(&n)
	if n != 0 {
		t.Errorf("%d address rows left after delete", n)
	}
}

func TestContacts_Me(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	insertContactEmail(t, s, 1, "Me <me@home.org>", []string{"friend@x.com"}, []string{"boss@x.com"}, now)
	insertContactEmail(t, s, 2, "news@shop.com", []string{"me@home.org"}, nil, now)
	insertContactEmail(t, s, 3, "friend@x.com", []string{"me@home.org"}, nil, now)
	insertContactEmail(t, s, 4, "Work Me <me@work.com>", []string{"client@y.com"}, nil, now)

	count := func(q string) int {
		_, n, err := s.ListEmails(ctx, ListOptions{Query: q})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Guessed: me@home.org got half the mail.
	if n := count("from:me"); n != 1 {
		t.Errorf("from:me (guessed) = %d, want 1", n)
	}
	if err := s.SetMyAddresses(ctx, []string{"me@home.org", "ME@work.com"}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{"from:me": 2, "to:me": 2, "cc:me": 0, "with:me": 4, "-from:me": 2, `from:"me"`: 2} {
		if n := count(q); n != want {
			t.Errorf("%s = %d, want %d", q, n, want)
		}
	}
	// "me" as a phrase is text: both "Me" and "Work Me" senders match.
	exp, err := s.ExportMatching(ctx, ListOptions{Query: "to:me"})
	if err != nil || len(exp) != 2 {
		t.Errorf("export to:me = %d, %v", len(exp), err)
	}

	list, err := s.ListContacts(ctx, ContactListOptions{WrittenTo: true})
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, c := range list.Items {
		got = append(got, c.Address)
	}
	if fmt.Sprint(got) != "[boss@x.com client@y.com friend@x.com]" && len(got) != 3 {
		t.Errorf("written to = %v", got)
	}
	for _, c := range list.Items {
		if c.Address == "news@shop.com" {
			t.Errorf("newsletter listed as written to")
		}
	}

	if err := s.SetMyAddresses(ctx, []string{}); err != nil {
		t.Fatal(err)
	}
	if n := count("from:me"); n != 0 {
		t.Errorf("from:me with no addresses = %d, want 0", n)
	}
	info, err := s.MyAddressesWithSuggestions(ctx)
	if err != nil || info.Guessed || len(info.Suggestions) == 0 || info.Suggestions[0].Address != "me@home.org" {
		t.Errorf("suggestions = %+v, %v", info, err)
	}
}

// The contact list is cached between requests; every kind of change it is
// computed from must show up on the next request.
func TestContacts_CacheFollowsChanges(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	insertContactEmail(t, s, 1, "Ann <ann@x.com>", []string{"owner@home.org"}, nil, now)
	insertContactEmail(t, s, 2, "bob@x.com", []string{"owner@home.org"}, nil, now)

	counts := func() map[string]int {
		t.Helper()
		list, err := s.ListContacts(ctx, ContactListOptions{})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, c := range list.Items {
			out[c.Address] = c.Count
		}
		return out
	}
	// owner@home.org got all the mail, so it's guessed to be the user's own.
	if got := counts(); fmt.Sprint(got) != "map[ann@x.com:1 bob@x.com:1]" {
		t.Fatalf("start: %v", got)
	}

	insertContactEmail(t, s, 3, "ann@x.com", []string{"owner@home.org"}, nil, now)
	if got := counts(); got["ann@x.com"] != 2 {
		t.Errorf("after a new message: %v", got)
	}

	if err := s.SetEmailFlag(ctx, fmt.Sprintf("%064x", 2), FlagSpam); err != nil {
		t.Fatal(err)
	}
	if got := counts(); got["bob@x.com"] != 0 {
		t.Errorf("after quarantining bob's mail: %v", got)
	}

	if err := s.DeleteEmailBySHA(ctx, fmt.Sprintf("%064x", 3)); err != nil {
		t.Fatal(err)
	}
	if got := counts(); got["ann@x.com"] != 1 {
		t.Errorf("after a delete: %v", got)
	}

	// Stars are per request, never written into the shared cache.
	if err := s.SetContactStarred(ctx, "ann@x.com", true); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListContacts(ctx, ContactListOptions{StarredOnly: true})
	if err != nil || len(list.Items) != 1 || !list.Items[0].Starred {
		t.Fatalf("starred: %+v, %v", list, err)
	}
	if err := s.SetContactStarred(ctx, "ann@x.com", false); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListContacts(ctx, ContactListOptions{}); list.Items[0].Starred {
		t.Errorf("unstarred contact still starred: %+v", list.Items[0])
	}

	// An IMAP login is part of the "me" guess.
	if _, err := s.UpsertIMAPProfile(ctx, IMAPProfile{Name: "p", Host: "h", Username: "Ann@x.com"}); err != nil {
		t.Fatal(err)
	}
	me, guessed, err := s.MyAddresses(ctx)
	if err != nil || !guessed || fmt.Sprint(me) != "[ann@x.com owner@home.org]" {
		t.Errorf("me after adding an IMAP login = %v (guessed %v), %v", me, guessed, err)
	}
}
