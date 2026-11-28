// Package dnsprobe asks a DNS server a question no cache can answer, to
// tell whether it still reaches the internet's DNS.
//
// A name looked up before (apple.com) can come from the server's cache long
// after it lost its upstream, so a check that asks for one passes while
// every new lookup fails. A fresh random name under example.com (reserved by
// RFC 2606, so it never exists) has to go upstream every time, and a working
// resolver says "no such name" quickly.
package dnsprobe

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"time"
)

// Answers reports whether the DNS server at addr ("host:port") answers a
// lookup of a fresh name within timeout. Any answer counts, found or not; no
// answer, a refusal, or a server failure (SERVFAIL: it could not ask its
// upstream) is the error.
func Answers(ctx context.Context, addr string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	}}
	_, err := r.LookupNetIP(ctx, "ip4", Name())
	var de *net.DNSError
	if err == nil || errors.As(err, &de) && de.IsNotFound {
		return nil
	}
	return err
}

// Name is a fresh name that does not exist: homelab-dns-check-<random> under
// example.com, ending in a dot so no search domain is added. It reads as
// what it is in AdGuard Home's query log.
func Name() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "homelab-dns-check-" + hex.EncodeToString(b) + ".example.com."
}
