package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hwhang0917/local-eml/internal/paths"
)

// One library, one server. Two servers on the same library would race on
// its database, and a second app-mode launch would open a window onto a
// fresh server instead of the one already running. Every server on the
// persistent library holds instance.lock for as long as it runs and writes
// the port it got into instance, so a new launch can find it on any port.

// errInstanceLocked means another process holds the library's lock.
var errInstanceLocked = errors.New("another local-eml is running on this library")

// instanceWait bounds how long a launch that lost the lock waits for the
// winner to start listening and write its port down.
const instanceWait = 15 * time.Second

func instanceLockFile(p paths.Paths) string { return filepath.Join(p.Base, "instance.lock") }
func instanceFile(p paths.Paths) string     { return filepath.Join(p.Base, "instance") }

// claimInstance takes the library's lock. It returns errInstanceLocked when
// another process holds it, and a release func otherwise. The OS drops the
// lock when the process dies, so a crash never leaves the library locked.
func claimInstance(p paths.Paths) (release func(), err error) {
	f, err := os.OpenFile(instanceLockFile(p), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		_ = os.Remove(instanceFile(p))
		_ = unlockFile(f)
		_ = f.Close()
	}, nil
}

// writeInstance records the port this server listens on, as "<pid> <port>".
func writeInstance(p paths.Paths, port int) {
	_ = os.WriteFile(instanceFile(p), []byte(strconv.Itoa(os.Getpid())+" "+strconv.Itoa(port)), 0o600)
}

// recordedPort returns the port the library's running server wrote down, or
// 0 when there is none. A record whose writer is gone (it crashed, so nobody
// holds the lock) is stale: another program may have that port by now.
func recordedPort(p paths.Paths) int {
	port := readInstance(p)
	if port == 0 {
		return 0
	}
	if release, err := claimInstance(p); err == nil {
		release() // also removes the stale record
		return 0
	}
	return port
}

func readInstance(p paths.Paths) int {
	b, err := os.ReadFile(instanceFile(p))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) != 2 {
		return 0
	}
	port, err := strconv.Atoi(fields[1])
	if err != nil || port <= 0 || port > 65535 {
		return 0
	}
	return port
}

// claimOrFind takes the library's lock, or finds the server that holds it.
// The holder may be just starting (not answering yet) or just stopping (not
// answering any more, about to let go), so it keeps trying both for at most
// d. It returns errInstanceLocked with the holder's port, which is 0 when
// the holder never answered.
func claimOrFind(p paths.Paths, d time.Duration, find func() int) (release func(), port int, err error) {
	deadline := time.Now().Add(d)
	for {
		release, err = claimInstance(p)
		if !errors.Is(err, errInstanceLocked) {
			return release, 0, err
		}
		if port = find(); port != 0 || time.Now().After(deadline) {
			return nil, port, errInstanceLocked
		}
		time.Sleep(250 * time.Millisecond)
	}
}
