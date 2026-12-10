package netguard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func reset(t *testing.T) {
	t.Helper()
	forced.Store(false)
	offline.Store(false)
	t.Cleanup(func() { forced.Store(false); offline.Store(false) })
}

func TestClientRefusedOffline(t *testing.T) {
	reset(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	c := Client(5 * time.Second)

	res, err := c.Get(srv.URL)
	if err != nil {
		t.Fatalf("online: %v", err)
	}
	res.Body.Close()

	// The connection above is idle in the pool now; Offline mode must not
	// let it carry another request.
	SetOffline(true)
	if _, err := c.Get(srv.URL); !errors.Is(err, ErrOffline) {
		t.Fatalf("offline: got %v, want ErrOffline", err)
	}
}

func TestDialerRefusesBeforeLookup(t *testing.T) {
	reset(t)
	SetOffline(true)
	// The resolver refuses to send the DNS query; the net package wraps that
	// in a DNSError that keeps only the message.
	_, err := Dialer(time.Second).DialContext(context.Background(), "tcp", "mail.example.invalid:993")
	if err == nil || !strings.Contains(err.Error(), ErrOffline.Error()) {
		t.Fatalf("got %v, want ErrOffline", err)
	}
	// Even an address on this computer: it could be a proxy that forwards.
	_, err = Dialer(time.Second).DialContext(context.Background(), "tcp", "127.0.0.1:9")
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("loopback: got %v, want ErrOffline", err)
	}
}

func TestForcedCannotBeTurnedOff(t *testing.T) {
	reset(t)
	Force()
	if SetOffline(false) {
		t.Fatal("SetOffline(false) succeeded while forced")
	}
	if !Offline() {
		t.Fatal("offline mode turned off while forced")
	}
}

func TestLoopbackClient(t *testing.T) {
	reset(t)
	SetOffline(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	c := LoopbackClient(5 * time.Second)
	res, err := c.Get(srv.URL)
	if err != nil {
		t.Fatalf("loopback while offline: %v", err)
	}
	res.Body.Close()

	// 192.0.2.0/24 is reserved for documentation; the refusal comes before
	// any packet is sent.
	if _, err := c.Get("http://192.0.2.1/"); !errors.Is(err, errNotLoopback) {
		t.Fatalf("non-loopback: got %v, want errNotLoopback", err)
	}
}
