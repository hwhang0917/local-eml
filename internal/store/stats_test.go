package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSplitFrom(t *testing.T) {
	for _, c := range []struct{ in, name, addr string }{
		{"Alice <Alice@Example.com>", "Alice", "alice@example.com"},
		{"alice@example.com", "", "alice@example.com"},
		{`"Kim, Minsu" <minsu@x.kr>`, "Kim, Minsu", "minsu@x.kr"},
		// net/mail rejects the unquoted dot; the <> fallback still finds the address.
		{"J. Doe <j@x.com>", "J. Doe", "j@x.com"},
		{"not an address", "", "not an address"},
	} {
		name, addr := splitFrom(c.in)
		if name != c.name || addr != c.addr {
			t.Errorf("splitFrom(%q) = %q, %q; want %q, %q", c.in, name, addr, c.name, c.addr)
		}
	}
}

// The SPA iterates every list without a null check, so an empty library must
// report [] rather than null.
func TestStats_EmptyLibraryListsAreEmptyNotNull(t *testing.T) {
	s := newTestStore(t)
	st, err := s.Stats(context.Background(), 0)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("stats JSON has a null list: %s", b)
	}
}

// The timeline buckets in the caller's zone: 2023-12-31 20:00 UTC is already
// Monday 2024-01-01 05:00 in Seoul (+540), and an undated message is left out.
func TestStatsTimelineUsesCallerZone(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	sent := time.Date(2023, 12, 31, 20, 0, 0, 0, time.UTC)
	for i, at := range []time.Time{sent, sent.Add(time.Minute), {}} {
		if _, err := s.InsertEmail(ctx, EmailRow{Email: Email{
			SHA256: strings.Repeat(string(rune('a'+i)), 64), SentAt: at, SizeBytes: 100,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	utc, err := s.Stats(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(utc.PerYear) != 1 || utc.PerYear[0] != (YearCount{"2023", 2}) ||
		len(utc.PerMonth) != 1 || utc.PerMonth[0] != (MonthCount{"2023-12", 2, 200}) ||
		utc.Heatmap[0][20] != 2 || utc.UndatedCount != 1 {
		t.Errorf("UTC: years %v months %v sun20 %d undated %d",
			utc.PerYear, utc.PerMonth, utc.Heatmap[0][20], utc.UndatedCount)
	}
	seoul, err := s.Stats(ctx, 540)
	if err != nil {
		t.Fatal(err)
	}
	if len(seoul.PerYear) != 1 || seoul.PerYear[0] != (YearCount{"2024", 2}) ||
		len(seoul.PerMonth) != 1 || seoul.PerMonth[0] != (MonthCount{"2024-01", 2, 200}) ||
		seoul.Heatmap[1][5] != 2 {
		t.Errorf("Seoul: years %v months %v mon05 %d", seoul.PerYear, seoul.PerMonth, seoul.Heatmap[1][5])
	}
}
