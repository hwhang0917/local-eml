package server

import "testing"

func TestAnnounceClosingReachesOpenStreams(t *testing.T) {
	s := &Server{}
	ch, cancel := s.mail.subscribe()
	defer cancel()
	if got := s.OpenStreams(); got != 1 {
		t.Fatalf("OpenStreams = %d, want 1", got)
	}
	s.AnnounceClosing("Local Eml | abcd1234")
	ev := <-ch
	if ev.Type != mailEventClosing || ev.Title != "Local Eml | abcd1234" {
		t.Fatalf("event = %+v", ev)
	}
	cancel()
	if got := s.OpenStreams(); got != 0 {
		t.Fatalf("OpenStreams after close = %d, want 0", got)
	}
}
