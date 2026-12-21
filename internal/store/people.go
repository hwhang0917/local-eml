package store

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// FindPeopleOptions describe a half-remembered person: one or more guesses
// at the name, and optionally when they wrote.
type FindPeopleOptions struct {
	// Name holds the guesses, e.g. "Thomas? Tomas" or "Tom Mueller / Müller".
	Name string
	// From and To bound the period (Unix seconds, To exclusive); 0 leaves
	// that side open.
	From, To int64
	Limit    int
}

// PersonMatch is one contact that fits a guess.
type PersonMatch struct {
	Contact
	// Score is 0 to 1; 1 is an exact match of every guessed word.
	Score float64
	// Why says which word matched which guess and how.
	Why string
	// InPeriod counts the contact's messages in the period, when one was given.
	InPeriod int
}

// PeopleResult is FindPeople's answer. OutsidePeriod is set when a period
// was given but nobody who fits the name has mail in it, so the matches
// shown are from other times.
type PeopleResult struct {
	Matches       []PersonMatch
	OutsidePeriod bool
}

// ErrNoGuess means the name had no words to match.
var ErrNoGuess = errors.New("name has no words to match")

// FindPeople ranks contacts by how well a name, which the user may only half
// remember, fits their display names and address: exact words, nicknames
// (Tom for Thomas), sound-alikes (Tomas, Tomasz), small typos and partial
// words all count, from best to weakest. With a period, people with mail in
// it come first and anyone without is left out, unless that would leave
// nobody.
func (s *Store) FindPeople(ctx context.Context, opts FindPeopleOptions) (*PeopleResult, error) {
	guesses := guessAlternatives(opts.Name)
	if len(guesses) == 0 {
		return nil, ErrNoGuess
	}
	opts.Limit = ClampPageSize(opts.Limit)
	aggs, err := s.allContacts(ctx)
	if err != nil {
		return nil, err
	}
	me, _, err := s.MyAddresses(ctx)
	if err != nil {
		return nil, err
	}
	isMe := setOf(me)

	var matches []PersonMatch
	for addr, c := range aggs {
		if isMe[addr] {
			continue
		}
		words := addressWords(addr)
		for n := range c.names {
			words = append(words, nameWords(n)...)
		}
		var best nameMatch
		for _, g := range guesses {
			if m, ok := matchGuess(g, words); ok && m.score > best.score {
				best = m
			}
		}
		if best.score == 0 {
			continue
		}
		matches = append(matches, PersonMatch{Contact: c.Contact, Score: best.score, Why: best.why})
	}

	res := &PeopleResult{}
	if (opts.From > 0 || opts.To > 0) && len(matches) > 0 {
		counts, err := s.countInPeriod(ctx, matches, opts.From, opts.To)
		if err != nil {
			return nil, err
		}
		kept := matches[:0:0]
		for _, m := range matches {
			m.InPeriod = counts[m.Address]
			if m.InPeriod > 0 {
				kept = append(kept, m)
			}
		}
		if len(kept) > 0 {
			matches = kept
		} else {
			res.OutsidePeriod = true
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.InPeriod != b.InPeriod {
			return a.InPeriod > b.InPeriod
		}
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Address < b.Address
	})
	if len(matches) > opts.Limit {
		matches = matches[:opts.Limit]
	}
	res.Matches = matches
	return res, nil
}

// countInPeriod counts each match's visible messages sent in [from, to).
func (s *Store) countInPeriod(ctx context.Context, matches []PersonMatch, from, to int64) (map[string]int, error) {
	if to <= 0 {
		to = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	}
	out := map[string]int{}
	// Chunked to stay well under SQLite's variable limit.
	const chunk = 500
	for start := 0; start < len(matches); start += chunk {
		part := matches[start:min(start+chunk, len(matches))]
		args := []any{from, to}
		for _, m := range part {
			args = append(args, m.Address)
		}
		rows, err := s.DB.QueryContext(ctx, `
			SELECT a.addr, COUNT(DISTINCT a.email_id)
			FROM email_addrs a JOIN emails e ON e.id = a.email_id
			WHERE e.sent_at > 0 AND e.sent_at >= ? AND e.sent_at < ? AND e.`+notQuarantined+`
			  AND a.addr IN (?`+strings.Repeat(",?", len(part)-1)+`)
			GROUP BY a.addr`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var addr string
			var n int
			if err := rows.Scan(&addr, &n); err != nil {
				rows.Close()
				return nil, err
			}
			out[addr] = n
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// PeriodBounds turns a search date (YYYY, YYYY-MM or YYYY-MM-DD) into the
// period's first second and the first second after it, in loc, as the
// after: and before: operators read it.
func PeriodBounds(v string, loc *time.Location) (start, end int64, ok bool) {
	return parsePeriod(strings.TrimSpace(v), loc)
}
