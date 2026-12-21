package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSoundKey(t *testing.T) {
	alike := [][]string{
		{"thomas", "tomas", "tomasz", "tamas"},
		{"stephen", "steven"},
		{"catherine", "katherine", "kathryn", "katharina"},
		{"philip", "phillip", "filip"},
		{"mueller", "muller", "miller"},
		{"schmidt", "smith", "schmitt"},
		{"mohammed", "muhammad", "mohamad"},
		{"jon", "john"},
	}
	for _, g := range alike {
		for _, w := range g[1:] {
			if soundKey(g[0]) != soundKey(w) {
				t.Errorf("soundKey(%s)=%q, soundKey(%s)=%q, want equal", g[0], soundKey(g[0]), w, soundKey(w))
			}
		}
	}
	for _, p := range [][2]string{{"thomas", "james"}, {"maria", "mark"}, {"anna", "ian"}} {
		if soundKey(p[0]) == soundKey(p[1]) {
			t.Errorf("soundKey(%s) == soundKey(%s) = %q", p[0], p[1], soundKey(p[0]))
		}
	}
	if soundKey("김철수") != "" {
		t.Error("non-Latin words have no sound key")
	}
}

func TestMatchWord(t *testing.T) {
	for _, c := range []struct{ q, w, want string }{
		{"thomas", "thomas", matchExact},
		{"tom", "thomas", matchNickname},
		{"bill", "william", matchNickname},
		{"thom", "thompson", matchPrefix},
		{"tomas", "thomas", matchSound},
		{"tonas", "tomas", matchSpelling},
		{"ellen", "allen", matchSpelling},
		{"mueller", "tommueller", matchPart},
		{"철수", "김철수", matchPart},
		{"tom", "atomic", ""},
		{"al", "alice", ""},
		{"ann", "dan", ""},
	} {
		if got := matchWord(c.q, c.w); got != c.want {
			t.Errorf("matchWord(%q, %q) = %q, want %q", c.q, c.w, got, c.want)
		}
	}
}

func TestGuessAlternatives(t *testing.T) {
	got := guessAlternatives("Mr. Thomas? Tomas or Tom Müller / ")
	want := "[[thomas] [tomas] [tom muller]]"
	if s := fmtWords(got); s != want {
		t.Errorf("guessAlternatives = %s, want %s", s, want)
	}
	if len(guessAlternatives(" ? / Mr. ")) != 0 {
		t.Error("only punctuation and titles should give no guesses")
	}
}

func fmtWords(g [][]string) string {
	var parts []string
	for _, ws := range g {
		parts = append(parts, "["+strings.Join(ws, " ")+"]")
	}
	return "[" + strings.Join(parts, " ") + "]"
}

func TestFindPeople(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	me := "me@home.org"
	y := func(year int) time.Time { return time.Date(year, 6, 1, 12, 0, 0, 0, time.UTC) }
	n := 0
	add := func(from string, year int) {
		n++
		insertContactEmail(t, s, n, from, []string{me}, nil, y(year))
	}
	add("Tomasz Kowalski <tk@pl.example>", 1995)
	add("Tomasz Kowalski <tk@pl.example>", 1996)
	add("Thomas Müller <tmueller@de.example>", 2010)
	add("Tom Baker <tb@uk.example>", 1995)
	add("Tim Brown <tim@uk.example>", 1995)
	add("James Thompson <james@us.example>", 1995)
	add("news@shop.example", 1995)

	find := func(name, after, before string) *PeopleResult {
		t.Helper()
		opts := FindPeopleOptions{Name: name}
		if after != "" {
			opts.From, _, _ = PeriodBounds(after, time.UTC)
		}
		if before != "" {
			opts.To, _, _ = PeriodBounds(before, time.UTC)
		}
		res, err := s.FindPeople(ctx, opts)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	addrs := func(r *PeopleResult) string {
		var out []string
		for _, m := range r.Matches {
			out = append(out, m.Address)
		}
		return strings.Join(out, " ")
	}

	// Every Thomas-like name, best first: exact, then the nickname Tom, then
	// Tomasz, which starts with Tomas. Tim, Thompson and the shop don't fit.
	r := find("Mr. Thomas? Tomas?", "", "")
	if got := addrs(r); got != "tmueller@de.example tb@uk.example tk@pl.example" {
		t.Errorf("no period: %s", got)
	}
	if !strings.Contains(r.Matches[2].Why, "tomasz (starts with tomas)") {
		t.Errorf("Tomasz should match as a longer Tomas: %+v", r.Matches[2])
	}

	// In 1995 Thomas Müller hadn't written yet.
	r = find("Thomas? Tomas?", "1995", "1996")
	if got := addrs(r); got != "tb@uk.example tk@pl.example" || r.OutsidePeriod {
		t.Errorf("1995: %s (outside %v)", got, r.OutsidePeriod)
	}
	if r.Matches[1].InPeriod != 1 || r.Matches[1].Count != 2 {
		t.Errorf("in-period count: %+v", r.Matches[1])
	}

	// Nobody by that name in 1980: show the matches from other years and say so.
	r = find("Thomas", "1980", "1981")
	if !r.OutsidePeriod || len(r.Matches) == 0 {
		t.Errorf("1980: %+v", r)
	}

	// Two words: both must fit, through the address too.
	if got := addrs(find("Tom Mueller", "", "")); got != "tmueller@de.example" {
		t.Errorf("Tom Mueller: %s", got)
	}
	// The user's own address is never a match.
	if got := addrs(find("me", "", "")); got != "" {
		t.Errorf("me: %s", got)
	}
	if _, err := s.FindPeople(ctx, FindPeopleOptions{Name: " ? "}); err != ErrNoGuess {
		t.Errorf("empty name: %v", err)
	}
}
