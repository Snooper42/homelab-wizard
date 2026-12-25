package companion

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/engine"
)

const lockPage = "https://homelab.tail0000.ts.net"

// passkey stands in for a device's: it signs as a browser's does.
type passkey struct {
	lock Lock
	key  crypto.Signer
}

func newPasskey(t *testing.T, key crypto.Signer) passkey {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	return passkey{key: key, lock: Lock{Credential: b64.EncodeToString([]byte("a passkey")), Key: b64.EncodeToString(der), Origin: lockPage}}
}

func (p passkey) sign(t *testing.T, kind, challenge, origin, site string, flags byte) Signed {
	t.Helper()
	client, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": origin, "crossOrigin": false})
	rp := sha256.Sum256([]byte(site))
	auth := append(append(rp[:], flags), 0, 0, 0, 0)
	clientSum := sha256.Sum256(client)
	sum := sha256.Sum256(append(bytes.Clone(auth), clientSum[:]...))
	sig, err := p.key.Sign(rand.Reader, sum[:], crypto.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	return Signed{ClientData: b64.EncodeToString(client), AuthData: b64.EncodeToString(auth), Signature: b64.EncodeToString(sig)}
}

func (p passkey) good(t *testing.T, challenge string) Signed {
	return p.sign(t, "webauthn.get", challenge, lockPage, "homelab.tail0000.ts.net", 0x05)
}

func TestOnlyTheLocksOwnPasskeyOpensIt(t *testing.T) {
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	rs, _ := rsa.GenerateKey(rand.Reader, 2048)
	for name, key := range map[string]crypto.Signer{"a phone's": ec, "Windows Hello's": rs} {
		p := newPasskey(t, key)
		if err := p.lock.Check(p.good(t, "abc"), "abc"); err != nil {
			t.Errorf("%s passkey: %v", name, err)
		}
		other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		cut := p.good(t, "abc")
		cut.AuthData = cut.AuthData[:20]
		for why, s := range map[string]Signed{
			"another passkey":             newPasskey(t, other).good(t, "abc"),
			"an old challenge":            p.good(t, "abd"),
			"a passkey being made":        p.sign(t, "webauthn.create", "abc", lockPage, "homelab.tail0000.ts.net", 0x05),
			"another page":                p.sign(t, "webauthn.get", "abc", "https://evil.example.test", "homelab.tail0000.ts.net", 0x05),
			"another site":                p.sign(t, "webauthn.get", "abc", lockPage, "evil.example.test", 0x05),
			"nobody verified, only there": p.sign(t, "webauthn.get", "abc", lockPage, "homelab.tail0000.ts.net", 0x01),
			"cut short":                   cut,
			"nothing":                     {},
		} {
			if p.lock.Check(s, "abc") == nil {
				t.Errorf("%s passkey: %s opened it", name, why)
			}
		}
		if p.lock.Check(p.good(t, ""), "") == nil {
			t.Errorf("%s passkey: opened with no challenge asked", name)
		}
	}
	// A key too weak, or of another kind, and an address no passkey belongs to.
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if p := newPasskey(t, p384); p.lock.Check(p.good(t, "abc"), "abc") == nil {
		t.Error("a P-384 key is taken")
	}
	for _, origin := range []string{"http://homelab.example.test", "https://homelab.example.test/page", "", "homelab"} {
		p := newPasskey(t, ec)
		p.lock.Origin = origin
		if p.lock.Check(p.sign(t, "webauthn.get", "abc", origin, "homelab.example.test", 0x05), "abc") == nil {
			t.Errorf("%q is taken as a page", origin)
		}
	}
}

// locked is a homelab with one paired device, and what it says to it.
type lockedHome struct {
	t     *testing.T
	s     *Server
	h     http.Handler
	now   time.Time
	id    string
	token string
}

func newLockedHome(t *testing.T) *lockedHome {
	l := &lockedHome{t: t, now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)}
	store := NewStore(filepath.Join(t.TempDir(), "phones.json"))
	store.Now = func() time.Time { return l.now }
	answer := func(context.Context, []json.RawMessage) (any, []string, error) { return "done", nil, nil }
	l.s = &Server{Store: store, Now: store.Now, Changes: &engine.Hub{}, Methods: map[string]Method{"StatusBoard": {Call: answer}, "Restart": {Change: true, Call: answer}}}
	l.h = l.s.Handler()
	l.id, l.token = l.pair("iPad")
	return l
}

func (l *lockedHome) pair(name string) (id, token string) {
	code, err := l.s.Store.NewPairing(name, true, "")
	if err != nil {
		l.t.Fatal(err)
	}
	d, token, err := l.s.Store.Pair(code, "")
	if err != nil {
		l.t.Fatal(err)
	}
	return d.ID, token
}

func (l *lockedHome) ask(token, from, path, unlock string, body any) (int, map[string]any) {
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(data))
	r.RemoteAddr = from
	r.Header.Set("Authorization", "Bearer "+token)
	if unlock != "" {
		r.Header.Set(UnlockHeader, unlock)
	}
	w := httptest.NewRecorder()
	l.h.ServeHTTP(w, r)
	got := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	return w.Code, got
}

const lockTailnet = "100.100.1.2:5000"

func (l *lockedHome) do(p passkey, what string) (int, map[string]any) {
	l.t.Helper()
	_, c := l.ask(l.token, lockTailnet, "/api/lock", "", map[string]string{"do": "ask"})
	s := p.good(l.t, c["challenge"].(string))
	return l.ask(l.token, lockTailnet, "/api/lock", "", map[string]any{"do": what, "lock": p.lock, "clientData": s.ClientData, "authData": s.AuthData, "signature": s.Signature})
}

func TestALockedDeviceIsAnsweredNothing(t *testing.T) {
	l := newLockedHome(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p := newPasskey(t, key)
	call := func(method, unlock string) (int, string) {
		code, got := l.ask(l.token, lockTailnet, "/api/call/"+method, unlock, []any{})
		how, _ := got["lock"].(string)
		return code, how
	}
	if code, _ := call("Restart", ""); code != http.StatusOK {
		t.Fatalf("with no lock, a change: %d", code)
	}
	code, got := l.do(p, "on")
	first, _ := got["unlock"].(string)
	if code != http.StatusOK || first == "" {
		t.Fatalf("turning it on: %d %v", code, got)
	}
	for _, unlock := range []string{"", "guessed"} {
		if code, how := call("StatusBoard", unlock); code != http.StatusLocked || how != "locked" {
			t.Errorf("locked, with %q: %d %q", unlock, code, how)
		}
	}
	if code, _ := call("StatusBoard", first); code != http.StatusOK {
		t.Errorf("unlocked: %d", code)
	}
	// Status' own changes are not followed either.
	r := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	r.RemoteAddr = lockTailnet
	r.Header.Set("Authorization", "Bearer "+l.token)
	w := httptest.NewRecorder()
	l.h.ServeHTTP(w, r)
	if w.Code != http.StatusLocked {
		t.Errorf("locked, following changes: %d", w.Code)
	}
	// Another device's unlock is no use here, nor is the file's copy of anything.
	_, other := l.pair("iPhone")
	if code, _ := l.ask(other, lockTailnet, "/api/call/StatusBoard", "", []any{}); code != http.StatusOK {
		t.Errorf("a device with no lock: %d", code)
	}

	// A change asks again after five minutes; looking goes on while the page is used.
	l.now = l.now.Add(4 * time.Minute)
	if code, _ := call("Restart", first); code != http.StatusOK {
		t.Errorf("a change soon after: %d", code)
	}
	l.now = l.now.Add(2 * time.Minute)
	if code, how := call("Restart", first); code != http.StatusLocked || how != "again" {
		t.Errorf("a change later: %d %q", code, how)
	}
	if code, _ := call("StatusBoard", first); code != http.StatusOK {
		t.Errorf("looking later: %d", code)
	}
	_, got = l.do(p, "open")
	second, _ := got["unlock"].(string)
	if code, _ := call("Restart", second); code != http.StatusOK {
		t.Errorf("a change after Face ID: %d", code)
	}
	// Closed by the page, that unlock is over and the other isn't; nothing asked for five minutes, all are.
	l.ask(l.token, lockTailnet, "/api/lock", second, map[string]string{"do": "close"})
	if code, _ := call("StatusBoard", second); code != http.StatusLocked {
		t.Errorf("after the page closed it: %d", code)
	}
	if code, _ := call("StatusBoard", first); code != http.StatusOK {
		t.Errorf("the other page's unlock: %d", code)
	}
	l.now = l.now.Add(lockIdle)
	if code, _ := call("StatusBoard", first); code != http.StatusLocked {
		t.Errorf("after five minutes away: %d", code)
	}
	// Used all day, it still ends.
	_, got = l.do(p, "open")
	day, _ := got["unlock"].(string)
	for range int(lockMost/time.Minute) - 1 {
		l.now = l.now.Add(time.Minute)
		if code, _ := call("StatusBoard", day); code != http.StatusOK {
			t.Fatalf("in use: %d at %s", code, l.now)
		}
	}
	l.now = l.now.Add(time.Minute)
	if code, _ := call("StatusBoard", day); code != http.StatusLocked {
		t.Errorf("after 12 hours: %d", code)
	}

	// Off only with the passkey, and then as before.
	stranger, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if code, _ := l.do(newPasskey(t, stranger), "off"); code != http.StatusForbidden {
		t.Errorf("another passkey turning it off: %d", code)
	}
	if code, _ := l.do(p, "off"); code != http.StatusOK {
		t.Errorf("turning it off: %d", code)
	}
	if code, _ := call("Restart", ""); code != http.StatusOK {
		t.Errorf("after it's off: %d", code)
	}
}

func TestALockThatCannotUnlockIsNeverTurnedOn(t *testing.T) {
	l := newLockedHome(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p := newPasskey(t, key)
	wrong := p
	wrong.key = other
	if code, _ := l.do(wrong, "on"); code != http.StatusForbidden {
		t.Errorf("a passkey that doesn't match its key: %d", code)
	}
	// A challenge counts once, and not for long.
	_, c := l.ask(l.token, lockTailnet, "/api/lock", "", map[string]string{"do": "ask"})
	s := p.good(t, c["challenge"].(string))
	on := map[string]any{"do": "on", "lock": p.lock, "clientData": s.ClientData, "authData": s.AuthData, "signature": s.Signature}
	l.now = l.now.Add(challengeFor + time.Second)
	if code, _ := l.ask(l.token, lockTailnet, "/api/lock", "", on); code != http.StatusForbidden {
		t.Errorf("an answer that came late: %d", code)
	}
	if code, _ := l.do(p, "on"); code != http.StatusOK {
		t.Fatalf("turning it on: %d", code)
	}
	if code, _ := l.do(newPasskey(t, other), "on"); code != http.StatusConflict {
		t.Errorf("a second lock over the first: %d", code)
	}
	// Refused: over the home Wi-Fi, by no device, on a wall screen, what isn't asked for.
	if code, _ := l.ask(l.token, "192.168.1.20:5000", "/api/lock", "", map[string]string{"do": "ask"}); code != http.StatusForbidden {
		t.Errorf("over the home Wi-Fi: %d", code)
	}
	if code, _ := l.ask("nobody", lockTailnet, "/api/lock", "", map[string]string{"do": "ask"}); code != http.StatusUnauthorized {
		t.Errorf("a device that isn't paired: %d", code)
	}
	if code, _ := l.ask(l.token, lockTailnet, "/api/lock", "", map[string]string{"do": "wipe"}); code != http.StatusBadRequest {
		t.Errorf("something else: %d", code)
	}
	wall, _ := l.pair("Kitchen")
	if _, err := l.s.Store.MarkKiosk(wall); err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.Store.SetLock(wall, &p.lock); err == nil {
		t.Error("a wall screen has a lock")
	}
	plain, _ := l.pair("Old phone")
	if _, err := l.s.Store.MarkUnencrypted(plain); err != nil {
		t.Fatal(err)
	}
	if _, err := l.s.Store.SetLock(plain, &p.lock); err == nil {
		t.Error("a device paired over the home Wi-Fi has a lock")
	}
	// What the device learns of itself: its passkey's id, never the key.
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.RemoteAddr = lockTailnet
	r.Header.Set("Authorization", "Bearer "+l.token)
	w := httptest.NewRecorder()
	l.h.ServeHTTP(w, r)
	if !bytes.Contains(w.Body.Bytes(), []byte(`"lock":"`+p.lock.Credential+`"`)) || bytes.Contains(w.Body.Bytes(), []byte(p.lock.Key)) {
		t.Errorf("/api/me: %s", w.Body)
	}
}

// A password app that signed without asking who it was, and an answer too late, each say so.
func TestALockSaysWhyItDidNotOpen(t *testing.T) {
	l := newLockedHome(t)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	p := newPasskey(t, key)
	turnOn := func(wait time.Duration, flags byte) string {
		_, c := l.ask(l.token, lockTailnet, "/api/lock", "", map[string]string{"do": "ask"})
		l.now = l.now.Add(wait)
		s := p.sign(t, "webauthn.get", c["challenge"].(string), lockPage, "homelab.tail0000.ts.net", flags)
		code, got := l.ask(l.token, lockTailnet, "/api/lock", "", map[string]any{"do": "on", "lock": p.lock, "clientData": s.ClientData, "authData": s.AuthData, "signature": s.Signature})
		if code != http.StatusForbidden {
			t.Fatalf("turned on: %d %v", code, got)
		}
		why, _ := got["error"].(string)
		return why
	}
	if why := turnOn(0, 0x01); why != errUnverified.Error() {
		t.Errorf("nobody verified: %q", why)
	}
	if why := turnOn(3*time.Minute, 0x05); why != errLate.Error() {
		t.Errorf("too late: %q", why)
	}
	if code, _ := l.do(p, "on"); code != http.StatusOK {
		t.Errorf("a good answer after them: %d", code)
	}
}
