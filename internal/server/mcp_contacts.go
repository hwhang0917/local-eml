package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/store"
)

// The contact tools give an agent the same view the Contacts pages give the
// user: who is in the archive, and one person's history at a glance. They
// read only addresses, names and counts; the mail itself stays behind
// search_emails and read_email.

const listContactsHelp = `List the people in the archive, one per email address, with how many messages each
is on (sent by them or to them), and the first and latest date. Sorted by most mail first by default.
The user's own addresses are left out (my_addresses lists them). Use get_contact for one person, and
search_emails with with:<address> to read the mail.`

const getContactHelp = `One person's history: the names they used, other addresses that went by the same name,
how many messages they sent and received, the first and latest email, mail per month and per year,
how many conversations and files there are. Read the mail with search_emails and with:<address>;
their files with list_attachments (sender = the address).`

type listContactsIn struct {
	Query       string `json:"query,omitempty" jsonschema:"text in the name or address"`
	StarredOnly bool   `json:"starred_only,omitempty" jsonschema:"only contacts the user starred"`
	WrittenTo   bool   `json:"written_to,omitempty" jsonschema:"only people the user sent mail to; leaves out newsletters and notifications"`
	Sort        string `json:"sort,omitempty" jsonschema:"count (default, most mail first), name, recent (latest email first) or first (longest known first)"`
	Limit       int    `json:"limit,omitempty" jsonschema:"results per page, 1 to 50, default 20"`
	Offset      int    `json:"offset,omitempty"`
}

type mcpContact struct {
	Address  string `json:"address" jsonschema:"pass to get_contact, or search_emails as with:<address>"`
	Name     string `json:"name,omitempty"`
	Emails   int    `json:"email_count"`
	FromThem int    `json:"from_them" jsonschema:"messages they sent"`
	ToThem   int    `json:"to_them" jsonschema:"messages they received, in To or Cc"`
	First    string `json:"first_email,omitempty"`
	Latest   string `json:"latest_email,omitempty"`
	Starred  bool   `json:"starred,omitempty"`
}

type listContactsOut struct {
	Total         int          `json:"total"`
	Offset        int          `json:"offset"`
	Contacts      []mcpContact `json:"contacts"`
	MyAddresses   []string     `json:"my_addresses,omitempty" jsonschema:"the user's own addresses, left out of the list"`
	SecretsMasked int          `json:"secrets_masked,omitempty"`
}

type getContactIn struct {
	Address string `json:"address" jsonschema:"an email address, e.g. from list_contacts or a message's from field"`
}

type mcpPeriod struct {
	Period string `json:"period" jsonschema:"YYYY or YYYY-MM"`
	Count  int    `json:"count"`
}

type getContactOut struct {
	mcpContact
	Domain           string       `json:"domain"`
	OtherNames       []string     `json:"other_names,omitempty" jsonschema:"other display names the address used"`
	SameNameAt       []mcpContact `json:"same_name_at,omitempty" jsonschema:"other addresses that mostly went by the same name; likely the same person"`
	IsMe             bool         `json:"is_me,omitempty" jsonschema:"the user marked this address as their own"`
	Conversations    int          `json:"conversation_count"`
	FilesSent        int          `json:"files_sent" jsonschema:"attachments on messages they sent"`
	PerYear          []mcpPeriod  `json:"per_year"`
	PerMonth         []mcpPeriod  `json:"per_month" jsonschema:"months with mail only"`
	SearchWithClause string       `json:"search_query" jsonschema:"pass to search_emails to list every message with this person"`
	SecretsMasked    int          `json:"secrets_masked,omitempty"`
}

var errNoSuchContact = errors.New("no message in the archive is from or to that address; use an address from list_contacts")

func toMCPContact(c store.Contact, m *masker) mcpContact {
	return mcpContact{
		Address:  c.Address,
		Name:     m.str(c.Name),
		Emails:   c.Count,
		FromThem: c.FromCount,
		ToThem:   c.ToCount,
		First:    mcpDate(c.FirstAt),
		Latest:   mcpDate(c.LastAt),
		Starred:  c.Starred,
	}
}

func (s *Server) mcpListContacts(ctx context.Context, in listContactsIn) (listContactsOut, error) {
	sort := strings.ToLower(strings.TrimSpace(in.Sort))
	switch sort {
	case "", "count", "name", "recent", "first":
	default:
		return listContactsOut{}, fmt.Errorf("sort must be count, name, recent or first")
	}
	list, err := s.Store.ListContacts(ctx, store.ContactListOptions{
		Query:       in.Query,
		StarredOnly: in.StarredOnly,
		WrittenTo:   in.WrittenTo,
		Sort:        sort,
		Limit:       mcpPage(in.Limit),
		Offset:      max(in.Offset, 0),
	})
	if err != nil {
		return listContactsOut{}, err
	}
	m := s.mcpMasker()
	out := listContactsOut{Total: list.Total, Offset: max(in.Offset, 0), MyAddresses: list.Me,
		Contacts: make([]mcpContact, 0, len(list.Items))}
	for _, c := range list.Items {
		out.Contacts = append(out.Contacts, toMCPContact(c, m))
	}
	out.SecretsMasked = m.n
	return out, nil
}

func (s *Server) mcpGetContact(ctx context.Context, in getContactIn) (getContactOut, error) {
	addr := strings.ToLower(strings.Trim(strings.TrimSpace(in.Address), "<>"))
	if addr == "" || len(addr) > maxAddrLen || !strings.Contains(addr, "@") {
		return getContactOut{}, errNoSuchContact
	}
	c, err := s.Store.GetContact(ctx, addr, localOffsetMinutes())
	if errors.Is(err, store.ErrContactNotFound) {
		return getContactOut{}, errNoSuchContact
	}
	if err != nil {
		return getContactOut{}, err
	}
	m := s.mcpMasker()
	out := getContactOut{
		mcpContact:       toMCPContact(c.Contact, m),
		Domain:           c.Domain,
		IsMe:             c.IsMe,
		Conversations:    c.ThreadCount,
		FilesSent:        c.AttachmentCount,
		PerYear:          make([]mcpPeriod, 0, len(c.PerYear)),
		PerMonth:         make([]mcpPeriod, 0, len(c.PerMonth)),
		SearchWithClause: "with:" + c.Address,
	}
	for _, n := range c.Names {
		if n.Name != c.Name {
			out.OtherNames = append(out.OtherNames, m.str(n.Name))
		}
	}
	for _, r := range c.Related {
		out.SameNameAt = append(out.SameNameAt, toMCPContact(r, m))
	}
	for _, y := range c.PerYear {
		out.PerYear = append(out.PerYear, mcpPeriod{Period: y.Year, Count: y.Count})
	}
	for _, mo := range c.PerMonth {
		out.PerMonth = append(out.PerMonth, mcpPeriod{Period: mo.Month, Count: mo.Count})
	}
	out.SecretsMasked = m.n
	return out, nil
}

// localOffsetMinutes buckets months the way mcpDate prints dates: in the
// archive's local time.
func localOffsetMinutes() int {
	_, off := time.Now().Zone()
	return off / 60
}

const findPersonHelp = `Find someone whose name the user only half remembers. Give every spelling they mention
in name ("Thomas? Tomas", "Tom Mueller / Müller"); titles like Mr. are ignored. Matches display
names and the address, and also counts nicknames (Tom for Thomas), names that sound alike
(Tomas, Tomasz), small typos and part of a word (mueller in tmueller). Best matches first; why
says how each one matched. With after and/or before, only people with mail in that period are
listed and in_period counts it; if nobody fits then, outside_period is true and the matches are
from other times. A remembered year is often off by one, so widen it a year each side. Then read
the mail with search_emails and the search_query of the person you pick.`

type findPersonIn struct {
	Name   string `json:"name" jsonschema:"the name or names to try, e.g. Thomas? Tomas"`
	After  string `json:"after,omitempty" jsonschema:"had mail on or after this, YYYY, YYYY-MM or YYYY-MM-DD"`
	Before string `json:"before,omitempty" jsonschema:"had mail before this, YYYY, YYYY-MM or YYYY-MM-DD; after 1995 with before 1996 is 1995 only"`
	Limit  int    `json:"limit,omitempty" jsonschema:"most people to return, 1 to 50, default 20"`
}

type mcpPerson struct {
	mcpContact
	Score       float64 `json:"score" jsonschema:"0 to 1; 1 means every word matched exactly"`
	Why         string  `json:"why" jsonschema:"which of their words matched which guess, and how"`
	InPeriod    int     `json:"in_period,omitempty" jsonschema:"their messages in the period asked for"`
	SearchQuery string  `json:"search_query" jsonschema:"pass to search_emails to list every message with this person"`
}

type findPersonOut struct {
	People        []mcpPerson `json:"people"`
	OutsidePeriod bool        `json:"outside_period,omitempty" jsonschema:"nobody who fits the name has mail in the period; these are from other times"`
	SecretsMasked int         `json:"secrets_masked,omitempty"`
}

func (s *Server) mcpFindPerson(ctx context.Context, in findPersonIn) (findPersonOut, error) {
	opts := store.FindPeopleOptions{Name: in.Name, Limit: mcpPage(in.Limit)}
	if v := strings.TrimSpace(in.After); v != "" {
		start, _, ok := store.PeriodBounds(v, time.Local)
		if !ok {
			return findPersonOut{}, fmt.Errorf("after must be YYYY, YYYY-MM or YYYY-MM-DD")
		}
		opts.From = start
	}
	if v := strings.TrimSpace(in.Before); v != "" {
		start, _, ok := store.PeriodBounds(v, time.Local)
		if !ok {
			return findPersonOut{}, fmt.Errorf("before must be YYYY, YYYY-MM or YYYY-MM-DD")
		}
		opts.To = start
	}
	res, err := s.Store.FindPeople(ctx, opts)
	if errors.Is(err, store.ErrNoGuess) {
		return findPersonOut{}, fmt.Errorf("name must have at least one word to look for")
	}
	if err != nil {
		return findPersonOut{}, err
	}
	m := s.mcpMasker()
	out := findPersonOut{People: make([]mcpPerson, 0, len(res.Matches)), OutsidePeriod: res.OutsidePeriod}
	for _, p := range res.Matches {
		out.People = append(out.People, mcpPerson{
			mcpContact:  toMCPContact(p.Contact, m),
			Score:       math.Round(p.Score*100) / 100,
			Why:         m.str(p.Why),
			InPeriod:    p.InPeriod,
			SearchQuery: "with:" + p.Address,
		})
	}
	out.SecretsMasked = m.n
	return out, nil
}
