package store

import (
	"context"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func TestListEmailsGroupedByThread(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	day := func(d int) time.Time { return time.Date(2026, 1, d, 12, 0, 0, 0, time.UTC) }
	rows := []EmailRow{
		{Email: Email{SHA256: "a1", Subject: "kickoff", ThreadID: "root@x", SentAt: day(1)}, BodyText: "hello"},
		{Email: Email{SHA256: "a2", Subject: "Re: kickoff", ThreadID: "root@x", SentAt: day(3)}, BodyText: "reply"},
		{Email: Email{SHA256: "b1", Subject: "loner", SentAt: day(2)}, BodyText: "alone"},
	}
	for _, r := range rows {
		if _, err := s.InsertEmail(ctx, r); err != nil {
			t.Fatal(err)
		}
	}

	got, total, err := s.ListEmails(ctx, ListOptions{GroupThreads: true, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(got) != 2 {
		t.Fatalf("grouped list: %d rows (total %d), want 2", len(got), total)
	}
	// Default sort is sent_at DESC; the thread's representative is its newest.
	if got[0].SHA256 != "a2" || got[0].ThreadCount != 2 {
		t.Errorf("row 0 = %s count %d, want a2 count 2", got[0].SHA256, got[0].ThreadCount)
	}
	if got[1].SHA256 != "b1" || got[1].ThreadCount != 1 {
		t.Errorf("row 1 = %s count %d, want b1 count 1", got[1].SHA256, got[1].ThreadCount)
	}

	// A search matching only the root still surfaces the conversation, counted
	// by matching members.
	got, total, err = s.ListEmails(ctx, ListOptions{GroupThreads: true, Query: "hello", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || got[0].SHA256 != "a1" || got[0].ThreadCount != 1 {
		t.Fatalf("grouped search: %+v (total %d)", got, total)
	}

	// Ungrouped listing is unchanged: three rows, no thread counts.
	got, total, err = s.ListEmails(ctx, ListOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || got[0].ThreadCount != 0 {
		t.Fatalf("flat list changed: total %d, count %d", total, got[0].ThreadCount)
	}
}

// Both page strategies of listGrouped (walk the sort order, or rank the
// matches) must agree with a plain reading of "newest matching message per
// conversation", including same-second ties, filters that match only part of
// a conversation, other sort columns and paging.
func TestListEmailsGroupedMatchesBruteForce(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	r := rand.New(rand.NewSource(7))
	type msg struct {
		id      int64
		thread  string
		sent    int64
		subject string
		starred bool
	}
	var all []msg
	for i := 0; i < 300; i++ {
		m := msg{
			// Coarse times so some messages of a conversation share a second.
			sent:    1700000000 + int64(r.Intn(60))*3600,
			subject: fmt.Sprintf("s%03d", r.Intn(40)),
			starred: r.Intn(3) == 0,
		}
		if r.Intn(4) != 0 {
			m.thread = fmt.Sprintf("t%d", r.Intn(60))
		}
		id, err := s.InsertEmail(ctx, EmailRow{Email: Email{
			SHA256: fmt.Sprintf("%064x", i), Subject: m.subject, ThreadID: m.thread,
			SentAt: time.Unix(m.sent, 0),
		}})
		if err != nil {
			t.Fatal(err)
		}
		m.id = id
		if m.starred {
			if err := s.SetEmailStarred(ctx, fmt.Sprintf("%064x", i), true); err != nil {
				t.Fatal(err)
			}
		}
		all = append(all, m)
	}

	expect := func(starredOnly bool) (heads map[int64]int) {
		newest := map[string]msg{}
		count := map[string]int{}
		heads = map[int64]int{}
		for _, m := range all {
			if starredOnly && !m.starred {
				continue
			}
			if m.thread == "" {
				heads[m.id] = 1
				continue
			}
			count[m.thread]++
			if n, ok := newest[m.thread]; !ok || m.sent > n.sent || (m.sent == n.sent && m.id > n.id) {
				newest[m.thread] = m
			}
		}
		for tid, m := range newest {
			heads[m.id] = count[tid]
		}
		return heads
	}

	defer func(v int) { groupWalkMin = v }(groupWalkMin)
	for _, walkMin := range []int{0, 1 << 30} {
		groupWalkMin = walkMin
		for _, starred := range []bool{false, true} {
			want := expect(starred)
			for _, sort := range []string{"sent_at", "subject"} {
				got := map[int64]int{}
				var total int
				for off := 0; ; off += 7 {
					page, n, err := s.ListEmails(ctx, ListOptions{GroupThreads: true, StarredOnly: starred,
						Sort: sort, Order: "desc", Limit: 7, Offset: off})
					if err != nil {
						t.Fatal(err)
					}
					total = n
					if len(page) == 0 {
						break
					}
					for _, e := range page {
						got[e.ID] = e.ThreadCount
					}
				}
				if total != len(want) || fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("walkMin=%d starred=%v sort=%s: total %d, %d heads; want %d\n got %v\nwant %v",
						walkMin, starred, sort, total, len(got), len(want), got, want)
				}
			}
		}
	}
}
