package companion

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Lock is a device's Face ID lock (Touch ID, a fingerprint, or its code): the public half of a passkey
// its browser made and keeps. While it is on, the homelab answers the device nothing until the passkey
// signs for it, so neither whoever picks it up nor a copy of its token gets anything (WebAuthn; the
// page's side is web/dist/companion.js).
type Lock struct {
	// Credential is the passkey's id, which the page asks its browser for (base64url).
	Credential string `json:"credential"`
	// Key is its public key (a SubjectPublicKeyInfo, base64url).
	Key string `json:"key"`
	// Origin is the page's address it was made at: a passkey answers only there.
	Origin string `json:"origin"`
}

// UnlockHeader carries what an unlock gave the page, kept in the page alone and gone when it closes.
const UnlockHeader = "X-Homelab-Unlock"

const (
	// lockIdle is how long an unlock lasts with nothing asked, as when the page went to the background.
	lockIdle = 5 * time.Minute
	// lockMost is how long it lasts at most.
	lockMost = 12 * time.Hour
	// lockFresh is how long after Face ID a change is made without asking again.
	lockFresh = 5 * time.Minute
	// challengeFor is how long there is to answer one.
	challengeFor = 2 * time.Minute
)

// unlocked is one page's unlock.
type unlocked struct {
	device           string
	opened, lastUsed time.Time
}

// challenge is what a device's passkey is to sign next, once.
type challenge struct {
	value string
	until time.Time
}

// Signed is a passkey's answer to a challenge, as the browser gives it (each base64url).
type Signed struct {
	ClientData string `json:"clientData"`
	AuthData   string `json:"authData"`
	Signature  string `json:"signature"`
}

var (
	errLock = errors.New("That passkey isn't this device's. Can't get past it? Remove this device on the computer, then pair it again")
	// errUnverified is a password app that signed without asking who it was.
	errUnverified = errors.New("Your password app didn't check it's you. Turn the lock on again and pick Passwords")
	errLate       = errors.New("That took too long. Try again")
)

var b64 = base64.RawURLEncoding

// publicKey is the lock's key: P-256 as phones and Macs make, or RSA as Windows Hello does.
func (l Lock) publicKey() (crypto.PublicKey, error) {
	der, err := b64.DecodeString(l.Key)
	if err != nil {
		return nil, errLock
	}
	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, errLock
	}
	switch k := key.(type) {
	case *ecdsa.PublicKey:
		if k.Curve == elliptic.P256() {
			return k, nil
		}
	case *rsa.PublicKey:
		if k.N.BitLen() >= 2048 {
			return k, nil
		}
	}
	return nil, errLock
}

// host is the site a passkey made at the lock's address belongs to; only an https page has one (or
// this computer's own, which nobody else reaches).
func (l Lock) host() (string, error) {
	u, err := url.Parse(l.Origin)
	if err != nil || u.Host == "" || u.Scheme+"://"+u.Host != l.Origin || (u.Scheme != "https" && u.Hostname() != "localhost") {
		return "", errLock
	}
	return u.Hostname(), nil
}

// Check reports whether s is the lock's passkey signing want, asked for with the person verified
// (WebAuthn's "verifying an authentication assertion").
func (l Lock) Check(s Signed, want string) error {
	key, err := l.publicKey()
	if err != nil {
		return err
	}
	host, err := l.host()
	if err != nil {
		return err
	}
	client, err1 := b64.DecodeString(s.ClientData)
	auth, err2 := b64.DecodeString(s.AuthData)
	sig, err3 := b64.DecodeString(s.Signature)
	if errors.Join(err1, err2, err3) != nil {
		return errLock
	}
	var said struct{ Type, Challenge, Origin string }
	if json.Unmarshal(client, &said) != nil || said.Type != "webauthn.get" || said.Origin != l.Origin ||
		want == "" || subtle.ConstantTimeCompare([]byte(said.Challenge), []byte(want)) != 1 {
		return errLock
	}
	// The authenticator's data: the site's hash, then its flags (bit 0 someone is there, bit 2 it is them).
	site := sha256.Sum256([]byte(host))
	const present, verified = 1 << 0, 1 << 2
	if len(auth) < 37 || subtle.ConstantTimeCompare(auth[:32], site[:]) != 1 || auth[32]&present == 0 {
		return errLock
	}
	if auth[32]&verified == 0 {
		return errUnverified
	}
	clientSum := sha256.Sum256(client)
	sum := sha256.Sum256(append(auth[:len(auth):len(auth)], clientSum[:]...))
	switch k := key.(type) {
	case *ecdsa.PublicKey:
		if ecdsa.VerifyASN1(k, sum[:], sig) {
			return nil
		}
	case *rsa.PublicKey:
		if rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig) == nil {
			return nil
		}
	}
	return errLock
}

// SetLock turns a device's lock on or, with nil, off. Never on a wall screen, which nobody unlocks,
// nor on one paired without encryption, whose browser makes no passkey.
func (s *Store) SetLock(id string, l *Lock) (Device, error) {
	return s.change(id, func(d *Device) error {
		if l != nil {
			if d.Kiosk {
				return fmt.Errorf("%s %w", d.Name, ErrKiosk)
			}
			if d.Unencrypted {
				return fmt.Errorf("%s %w", d.Name, ErrUnencrypted)
			}
		}
		d.Lock = l
		return nil
	})
}

// unlock remembers that d's page was opened just now, and returns what it sends with each call.
func (s *Server) unlock(d Device) (string, error) {
	token, err := secret(32)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open == nil {
		s.open = map[string]unlocked{}
	}
	now := s.now()
	for k, u := range s.open {
		if !u.lasts(now) {
			delete(s.open, k)
		}
	}
	s.open[hash(token)] = unlocked{device: d.ID, opened: now, lastUsed: now}
	return token, nil
}

func (u unlocked) lasts(now time.Time) bool {
	return now.Sub(u.lastUsed) < lockIdle && now.Sub(u.opened) < lockMost
}

// opened is whether d may be answered: it has no lock, or r comes from a page it was unlocked on.
// fresh is whether that was recent enough for a change.
func (s *Server) opened(d Device, r *http.Request) (open, fresh bool) {
	if d.Lock == nil {
		return true, true
	}
	key := hash(r.Header.Get(UnlockHeader))
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.open[key]
	if !ok || u.device != d.ID || !u.lasts(now) {
		return false, false
	}
	u.lastUsed = now
	s.open[key] = u
	return true, now.Sub(u.opened) < lockFresh
}

// close locks d's pages again: the one that asks, or with "" every one.
func (s *Server) close(d Device, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, u := range s.open {
		if u.device == d.ID && (token == "" || k == hash(token)) {
			delete(s.open, k)
		}
	}
}

// ask makes d's next challenge; only the newest one counts.
func (s *Server) ask(d Device) (string, error) {
	value, err := secret(32)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked == nil {
		s.asked = map[string]challenge{}
	}
	s.asked[d.ID] = challenge{value: value, until: s.now().Add(challengeFor)}
	return value, nil
}

// answered takes d's challenge, which counts once; "" when there is none left to answer.
func (s *Server) answered(d Device) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.asked[d.ID]
	delete(s.asked, d.ID)
	if s.now().After(c.until) {
		return ""
	}
	return c.value
}

// failLocked says a device is locked: "locked" when nothing is answered, "again" when only a change
// waits for Face ID. The page asks for it, and calls again.
func failLocked(w http.ResponseWriter, how string) {
	writeJSON(w, http.StatusLocked, map[string]string{"error": "this device is locked", "lock": how})
}

// lock is a device's own lock: a challenge for its passkey, unlocking, turning the lock on or off, and
// locking again. On and off are each signed for too: on, so a passkey that can't unlock never locks the
// device; off, so whoever picks it up unlocked can't take the lock away.
func (s *Server) lock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		fail(w, http.StatusMethodNotAllowed, "POST what to do")
		return
	}
	d, ok := s.device(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "this phone is not paired")
		return
	}
	if !s.encrypted(r) {
		fail(w, http.StatusForbidden, "the lock needs the https link")
		return
	}
	var body struct {
		Do   string `json:"do"`
		Lock *Lock  `json:"lock"`
		Signed
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		fail(w, http.StatusBadRequest, "send {\"do\": \"...\"}")
		return
	}
	switch body.Do {
	case "ask":
		value, err := s.ask(d)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"challenge": value})
		return
	case "close":
		if t := r.Header.Get(UnlockHeader); t != "" {
			s.close(d, t)
		}
		writeJSON(w, http.StatusOK, map[string]string{})
		return
	case "open", "off":
		if d.Lock == nil {
			fail(w, http.StatusConflict, "this device has no lock")
			return
		}
	case "on":
		if d.Lock != nil {
			fail(w, http.StatusConflict, "this device is locked already: turn its lock off first")
			return
		}
		if body.Lock == nil || len(body.Lock.Credential) == 0 || len(body.Lock.Credential) > 2048 {
			fail(w, http.StatusBadRequest, "send the passkey")
			return
		}
	default:
		fail(w, http.StatusBadRequest, "ask, open, on, off or close")
		return
	}
	l := d.Lock
	if body.Do == "on" {
		l = body.Lock
	}
	want := s.answered(d)
	if want == "" {
		fail(w, http.StatusForbidden, errLate.Error())
		return
	}
	if err := l.Check(body.Signed, want); err != nil {
		fail(w, http.StatusForbidden, err.Error())
		return
	}
	switch body.Do {
	case "on":
		if _, err := s.Store.SetLock(d.ID, l); err != nil {
			fail(w, http.StatusForbidden, err.Error())
			return
		}
	case "off":
		if _, err := s.Store.SetLock(d.ID, nil); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.close(d, "")
		writeJSON(w, http.StatusOK, map[string]string{})
		return
	}
	token, err := s.unlock(d)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"unlock": token})
}
