package dnsrelay

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

// upstream is a stand-in for AdGuard Home at 127.0.0.1: it answers each
// UDP packet, and each length-prefixed TCP message, with "answer to " and
// what it was asked, and counts what it was asked.
type upstream struct {
	addr  string
	mu    sync.Mutex
	asked int
}

// udpAndTCP listens on one port number for both UDP and TCP, as DNS does. A
// free UDP port's number may be taken or reserved for TCP (Windows sets
// aside ranges of TCP ports for Hyper-V: "bind: An attempt was made to
// access a socket in a way forbidden by its access permissions"), so it
// tries other ports until one is free for both. Half the tries start from a
// free TCP port, which the system never picks from a range it reserved, and
// ask UDP for that number: on GitHub's Windows runners 50 tries the other way
// round all landed in reserved TCP ranges (Dec 3, on main too).
func udpAndTCP(t *testing.T) (net.PacketConn, net.Listener) {
	t.Helper()
	var last error
	for i := range 50 {
		if i%2 == 0 {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			pc, err := net.ListenPacket("udp", ln.Addr().String())
			if err == nil {
				return pc, ln
			}
			ln.Close()
			last = err
			continue
		}
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ln, err := net.Listen("tcp", pc.LocalAddr().String())
		if err == nil {
			return pc, ln
		}
		pc.Close()
		last = err
	}
	t.Fatalf("no port free for both UDP and TCP: %v", last)
	return nil, nil
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	pc, ln := udpAndTCP(t)
	u := &upstream{addr: pc.LocalAddr().String()}
	t.Cleanup(func() { pc.Close(); ln.Close() })
	go func() {
		buf := make([]byte, 65535)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			u.count()
			_, _ = pc.WriteTo(append([]byte("answer to "), buf[:n]...), from)
		}
	}()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				for {
					var n uint16
					if binary.Read(c, binary.BigEndian, &n) != nil {
						return
					}
					msg := make([]byte, n)
					if _, err := io.ReadFull(c, msg); err != nil {
						return
					}
					u.count()
					out := append([]byte("answer to "), msg...)
					_ = binary.Write(c, binary.BigEndian, uint16(len(out)))
					_, _ = c.Write(out)
				}
			}()
		}
	}()
	return u
}

func (u *upstream) count() { u.mu.Lock(); u.asked++; u.mu.Unlock() }
func (u *upstream) times() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.asked
}

// start runs a relay at 127.0.0.1 on free ports, and returns where it
// listens; address answers for this machine's home-network address.
func start(t *testing.T, up string, address func() (string, error)) (at chan [2]net.Addr, stop func()) {
	t.Helper()
	at = make(chan [2]net.Addr, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	r := Relay{Upstream: up, Address: address, Port: 0, Follow: 20 * time.Millisecond,
		Listening: func(u, t net.Addr) { at <- [2]net.Addr{u, t} }}
	go func() { done <- r.Run(ctx) }()
	return at, func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("relay: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("the relay went on after it was stopped")
		}
	}
}

func askUDP(t *testing.T, at net.Addr, msg string) (string, error) {
	t.Helper()
	c, err := net.Dial("udp", at.String())
	if err != nil {
		return "", err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write([]byte(msg)); err != nil {
		return "", err
	}
	buf := make([]byte, 65535)
	n, err := c.Read(buf)
	return string(buf[:n]), err
}

func askTCP(t *testing.T, at net.Addr, msgs ...string) ([]string, error) {
	t.Helper()
	c, err := net.Dial("tcp", at.String())
	if err != nil {
		return nil, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	var got []string
	for _, m := range msgs {
		_ = binary.Write(c, binary.BigEndian, uint16(len(m)))
		_, _ = c.Write([]byte(m))
		var n uint16
		if err := binary.Read(c, binary.BigEndian, &n); err != nil {
			return got, err
		}
		out := make([]byte, n)
		if _, err := io.ReadFull(c, out); err != nil {
			return got, err
		}
		got = append(got, string(out))
	}
	return got, nil
}

func wait(t *testing.T, at chan [2]net.Addr) [2]net.Addr {
	t.Helper()
	select {
	case a := <-at:
		return a
	case <-time.After(3 * time.Second):
		t.Fatal("the relay never listened")
	}
	return [2]net.Addr{}
}

// A lookup and its answer pass as they are, over UDP and over TCP (one
// connection, two lookups), to AdGuard Home and back.
func TestRelayPassesLookupsAndAnswers(t *testing.T) {
	up := newUpstream(t)
	at, stop := start(t, up.addr, func() (string, error) { return "127.0.0.1", nil })
	defer stop()
	a := wait(t, at)
	if got, err := askUDP(t, a[0], "\x12\x34example.com?"); err != nil || got != "answer to \x12\x34example.com?" {
		t.Fatalf("UDP: %q, %v", got, err)
	}
	got, err := askTCP(t, a[1], "first", "second")
	if err != nil || strings.Join(got, "|") != "answer to first|answer to second" {
		t.Fatalf("TCP: %q, %v", got, err)
	}
	if up.times() != 3 {
		t.Fatalf("AdGuard Home was asked %d times, want 3", up.times())
	}
	// A big answer (DNS over UDP with EDNS, up to 4 KB and more) passes whole.
	big := strings.Repeat("x", 4000)
	if got, err := askUDP(t, a[0], big); err != nil || got != "answer to "+big {
		t.Fatalf("a big lookup: %d bytes, %v", len(got), err)
	}
}

// Only a home network, the tailnet and this machine are answered.
func TestAllowed(t *testing.T) {
	for addr, want := range map[string]bool{
		"10.0.0.195": true, "192.168.1.23": true, "172.17.0.1": true, "127.0.0.1": true,
		"100.64.0.7": true, "100.127.255.1": true, "169.254.10.1": true,
		"::1": true, "fd7a:115c:a1e0::1": true, "fe80::1": true, "::ffff:10.0.0.5": true,
		"8.8.8.8": false, "100.128.0.1": false, "203.0.113.9": false, "2001:db8::1": false,
	} {
		if got := Allowed(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Allowed(%s) = %v, want %v", addr, got, want)
		}
	}
	if Allowed(netip.Addr{}) {
		t.Error("an unknown caller is answered")
	}
}

// With no home-network address it doesn't listen; when one comes, it
// does; when it goes, it stops; when it comes back, it listens again.
func TestRelayFollowsTheAddress(t *testing.T) {
	up := newUpstream(t)
	var mu sync.Mutex
	now, fail := "", errors.New("no network")
	set := func(ip string) { mu.Lock(); now = ip; mu.Unlock() }
	at, stop := start(t, up.addr, func() (string, error) {
		mu.Lock()
		defer mu.Unlock()
		if now == "" {
			return "", fail
		}
		return now, nil
	})
	defer stop()
	select {
	case <-at:
		t.Fatal("listening with no address")
	case <-time.After(100 * time.Millisecond):
	}
	set("127.0.0.1")
	a := wait(t, at)
	if got, err := askUDP(t, a[0], "one"); err != nil || got != "answer to one" {
		t.Fatalf("after the address came: %q, %v", got, err)
	}
	set("")
	time.Sleep(150 * time.Millisecond)
	if _, err := askTCP(t, a[1], "two"); err == nil {
		t.Fatal("still listening with the address gone")
	}
	set("127.0.0.1")
	b := wait(t, at)
	if got, err := askTCP(t, b[1], "three"); err != nil || got[0] != "answer to three" {
		t.Fatalf("after the address came back: %q, %v", got, err)
	}
}

// A port it can't take is said, with where, rather than relaying nowhere.
func TestRelaySaysWhenThePortIsTaken(t *testing.T) {
	taken, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	port := taken.LocalAddr().(*net.UDPAddr).Port
	var said bytes.Buffer
	r := Relay{Upstream: "127.0.0.1:1", Address: func() (string, error) { return "127.0.0.1", nil }, Port: port,
		Say: func(f string, a ...any) { said.WriteString(f) }}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err = r.Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "couldn't take port") || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("a taken port: %v", err)
	}
}

// AdGuard Home not answering: the caller gets nothing back (and asks
// again, as with any DNS server that is down), and the relay goes on.
func TestRelayGoesOnWhenAdguardDoesNotAnswer(t *testing.T) {
	dead, err := net.ListenPacket("udp", "127.0.0.1:0") // takes lookups, answers none
	if err != nil {
		t.Fatal(err)
	}
	defer dead.Close()
	at, stop := start(t, dead.LocalAddr().String(), func() (string, error) { return "127.0.0.1", nil })
	defer stop()
	a := wait(t, at)
	if _, err := askUDP(t, a[0], "anyone?"); err == nil {
		t.Fatal("an answer from nowhere")
	}
	c, err := net.Dial("tcp", a[1].String())
	if err != nil {
		t.Fatalf("the relay stopped after AdGuard Home didn't answer: %v", err)
	}
	c.Close()
}

// Switched off while it runs, it lets the port go within a tick, rather
// than holding it until the agent starts again.
func TestRelayStopsWhenSwitchedOff(t *testing.T) {
	up := newUpstream(t)
	var mu sync.Mutex
	on := true
	at := make(chan [2]net.Addr, 1)
	r := Relay{Upstream: up.addr, Address: func() (string, error) { return "127.0.0.1", nil }, Port: 0, Follow: time.Hour, Tick: 10 * time.Millisecond,
		Listening: func(u, t net.Addr) { at <- [2]net.Addr{u, t} },
		On:        func() bool { mu.Lock(); defer mu.Unlock(); return on }}
	done := make(chan error, 1)
	go func() { done <- r.Run(context.Background()) }()
	a := wait(t, at)
	mu.Lock()
	on = false
	mu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("switched off: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("still running, switched off")
	}
	if c, err := net.Dial("tcp", a[1].String()); err == nil {
		c.Close()
		t.Fatal("the port still taken after it stopped")
	}
}

// It tells where it answers each time that changes, and that it stopped.
func TestRelaySaysWhereItAnswers(t *testing.T) {
	up := newUpstream(t)
	var mu sync.Mutex
	var told []string
	addr := "127.0.0.1"
	r := Relay{Upstream: up.addr, Port: 0, Follow: 10 * time.Millisecond, Tick: 10 * time.Millisecond,
		Address: func() (string, error) {
			mu.Lock()
			defer mu.Unlock()
			if addr == "" {
				return "", errors.New("no network")
			}
			return addr, nil
		},
		Now: func(at string) { mu.Lock(); told = append(told, at); mu.Unlock() }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	waitFor := func(n int) []string {
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			mu.Lock()
			if len(told) >= n {
				out := append([]string(nil), told...)
				mu.Unlock()
				return out
			}
			mu.Unlock()
		}
		t.Fatalf("told %v, want %d", told, n)
		return nil
	}
	if got := waitFor(1); !strings.HasPrefix(got[0], "127.0.0.1:") {
		t.Fatalf("listening: %q", got)
	}
	mu.Lock()
	addr = ""
	mu.Unlock()
	if got := waitFor(2); got[1] != "" {
		t.Fatalf("stopped: %q", got)
	}
	cancel()
	<-done
}

// The Status file: written, read back, and nothing when there is none.
func TestStatusRoundTrip(t *testing.T) {
	p := StatusPath(t.TempDir())
	if s := LoadStatus(p); s != (Status{}) {
		t.Fatalf("none: %+v", s)
	}
	at := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	want := Status{Listening: "10.0.0.16:53", At: at}
	if err := want.Save(p); err != nil {
		t.Fatal(err)
	}
	if got := LoadStatus(p); !got.At.Equal(at) || got.Listening != want.Listening || got.Problem != "" {
		t.Fatalf("read back %+v", got)
	}
}

// Each caller answered is told, by its address, over UDP and TCP.
func TestRelayTellsWhoItAnswered(t *testing.T) {
	up := newUpstream(t)
	var mu sync.Mutex
	var seen []string
	at := make(chan [2]net.Addr, 1)
	r := Relay{Upstream: up.addr, Address: func() (string, error) { return "127.0.0.1", nil }, Port: 0, Follow: time.Hour,
		Listening: func(u, t net.Addr) { at <- [2]net.Addr{u, t} },
		Seen:      func(from netip.Addr) { mu.Lock(); seen = append(seen, from.String()); mu.Unlock() }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	a := wait(t, at)
	if _, err := askUDP(t, a[0], "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := askTCP(t, a[1], "two"); err != nil {
		t.Fatal(err)
	}
	cancel()
	<-done
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != "127.0.0.1" || seen[1] != "127.0.0.1" {
		t.Fatalf("seen %v", seen)
	}
}
