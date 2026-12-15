// Package netguard is the one gate every outbound connection goes through.
//
// Local Eml only reaches the internet for a short list of things the user
// asked for: IMAP (and Microsoft sign-in for it), S3 and the update check. Each of those builds its dialer
// or HTTP client here, so Offline mode can refuse them all in one place, and
// a test (outbound_test.go in this package) fails when code anywhere else
// opens a connection of its own.
//
// Offline mode refuses before anything leaves the computer: no DNS lookup,
// no TCP connection, not even to a proxy on 127.0.0.1, since a proxy would
// carry the request on.
package netguard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync/atomic"
	"syscall"
	"time"
)

// ErrOffline is returned for any connection attempted while Offline mode is
// on. Callers can test for it with errors.Is to show a plain message instead
// of a network error.
var ErrOffline = errors.New("offline mode is on: Local Eml makes no network connections")

var (
	offline atomic.Bool
	forced  atomic.Bool
)

// SetOffline turns Offline mode on or off. While it is forced on (Force),
// turning it off does nothing and reports false.
func SetOffline(on bool) bool {
	if !on && forced.Load() {
		return false
	}
	offline.Store(on)
	return true
}

// Force turns Offline mode on for the life of the process, for the
// --offline flag and LOCAL_EML_OFFLINE. The switch in Settings can't undo it.
func Force() {
	forced.Store(true)
	offline.Store(true)
}

// Offline reports whether Offline mode is on.
func Offline() bool { return offline.Load() }

// Forced reports whether Offline mode was forced on at start.
func Forced() bool { return forced.Load() }

// Check returns ErrOffline while Offline mode is on. Handlers call it first
// so the user gets a clear refusal before a job starts.
func Check() error {
	if offline.Load() {
		return ErrOffline
	}
	return nil
}

// control runs after the address is resolved and before the socket
// connects. It is the last line: whatever path led here, nothing connects
// while offline.
func control(_, _ string, _ syscall.RawConn) error {
	return Check()
}

// resolver refuses DNS lookups while offline, so not even the name of the
// server leaves the computer. PreferGo makes every lookup use Dial below;
// releases are built without cgo, so this is the resolver in use anyway.
var resolver = &net.Resolver{
	PreferGo: true,
	Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		if err := Check(); err != nil {
			return nil, err
		}
		d := net.Dialer{Control: control}
		return d.DialContext(ctx, network, address)
	},
}

// Dialer returns a dialer that refuses to connect or look up names while
// Offline mode is on. timeout 0 means no dial timeout.
func Dialer(timeout time.Duration) *net.Dialer {
	return &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
		Control:   control,
		Resolver:  resolver,
	}
}

// Transport returns an HTTP transport like http.DefaultTransport (proxy from
// the environment, HTTP/2, the usual timeouts) whose connections go through
// Dialer.
func Transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = Dialer(30 * time.Second).DialContext
	return t
}

// guardedTransport refuses a request outright while offline, before the
// transport looks for an idle connection it opened earlier: a kept-alive
// connection would otherwise carry one more request after the switch.
type guardedTransport struct{ next http.RoundTripper }

func (g guardedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := Check(); err != nil {
		return nil, err
	}
	return g.next.RoundTrip(r)
}

// Client returns an HTTP client whose requests are refused while Offline
// mode is on.
func Client(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: guardedTransport{next: Transport()}}
}

// errNotLoopback is returned when a loopback-only client is pointed anywhere
// but this computer.
var errNotLoopback = errors.New("netguard: only connections to this computer are allowed here")

// loopbackControl lets a socket connect only to 127.0.0.0/8 or ::1.
func loopbackControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return errNotLoopback
	}
	return nil
}

// LoopbackClient returns an HTTP client that can only reach this computer:
// another Local Eml on a local port, the MCP bridge, a local AI model
// server. It ignores proxy settings and works in Offline mode, because
// nothing it sends leaves the machine. Use "127.0.0.1" or "[::1]" in its
// URLs: names are resolved, and a name that resolves elsewhere is refused.
func LoopbackClient(timeout time.Duration) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	d := &net.Dialer{Timeout: 5 * time.Second, Control: loopbackControl}
	t.DialContext = d.DialContext
	return &http.Client{Timeout: timeout, Transport: t}
}
