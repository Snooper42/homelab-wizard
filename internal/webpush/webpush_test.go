package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"
)

// RFC 8291's own example (section 5): the same keys, salt and text give the same bytes.
func TestTheStandardsOwnExample(t *testing.T) {
	sub := Subscription{
		P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		Auth:   "BTBZMqHH6r4Tts7J_aSIgg",
	}
	raw, _ := b64.DecodeString("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	once, err := ecdh.P256().NewPrivateKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	salt, _ := b64.DecodeString("DGv6ra1nlYgDCS1FRnbzlw")
	got, err := encryptWith(sub, []byte("When I grow up, I want to be a watermelon"), once, salt)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Fatalf("got  %s\nwant %s", b64.EncodeToString(got), want)
	}
}

// browser is a browser's side of it: its keys, and what it reads.
type browser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return browser{k, auth}
}

func (b browser) sub(endpoint string) Subscription {
	return Subscription{Endpoint: endpoint, P256dh: b64.EncodeToString(b.key.PublicKey().Bytes()), Auth: b64.EncodeToString(b.auth)}
}

func (b browser) read(t *testing.T, body []byte) string {
	t.Helper()
	salt, server := body[:16], body[21:86]
	pub, err := ecdh.P256().NewPublicKey(server)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := b.key.ECDH(pub)
	secret, _ := hkdf.Key(sha256.New, shared, b.auth, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(server), 32)
	key, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	text, err := gcm.Open(nil, nonce, body[86:], nil)
	if err != nil {
		t.Fatal("the browser can't read it: ", err)
	}
	return strings.TrimSuffix(string(text), "\x02")
}

type server struct {
	status int
	err    error
	req    *http.Request
	body   []byte
}

func (s *server) RoundTrip(r *http.Request) (*http.Response, error) {
	s.req = r
	s.body, _ = io.ReadAll(r.Body)
	if s.err != nil {
		return nil, s.err
	}
	return &http.Response{StatusCode: s.status, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
}

// A notification reaches its browser, and nothing on the way can read it; the push server can check who
// sent it.
func TestOnlyThatBrowserReadsIt(t *testing.T) {
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	b, srv := newBrowser(t), &server{status: 201}
	s := Sender{Key: key, Subject: "https://example.test", HTTP: &http.Client{Transport: srv}, Now: func() time.Time { return now }}
	if err := s.Send(context.Background(), b.sub("https://web.push.apple.com/abc"), []byte("Plex is down"), true); err != nil {
		t.Fatal(err)
	}
	if got := b.read(t, srv.body); got != "Plex is down" {
		t.Errorf("the browser read %q", got)
	}
	if strings.Contains(string(srv.body), "Plex") {
		t.Error("the push server can read it")
	}
	h := srv.req.Header
	if h.Get("Content-Encoding") != "aes128gcm" || h.Get("TTL") != "43200" || h.Get("Urgency") != "high" {
		t.Errorf("headers: %v", h)
	}
	token, public, ok := strings.Cut(strings.TrimPrefix(h.Get("Authorization"), "vapid t="), ", k=")
	if want, _ := PublicKey(key); !ok || public != want {
		t.Fatalf("signed as %q", h.Get("Authorization"))
	}
	parts := strings.Split(token, ".")
	raw, _ := b64.DecodeString(public)
	sig, _ := b64.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(raw[1:33]), Y: new(big.Int).SetBytes(raw[33:])}
	if len(sig) != 64 || !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("the signature doesn't check")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	data, _ := b64.DecodeString(parts[1])
	_ = json.Unmarshal(data, &claims)
	if claims.Aud != "https://web.push.apple.com" || claims.Sub != "https://example.test" || claims.Exp != now.Add(12*time.Hour).Unix() {
		t.Errorf("claims: %s", data)
	}
	if strings.Contains(h.Get("Authorization"), key) {
		t.Error("the private key is in the header")
	}
}

// What each answer means: gone for good, worth trying again, or refused; and no error holds the
// browser's address, which is as good as a password.
func TestWhatThePushServerAnswers(t *testing.T) {
	key, _ := NewKey()
	b := newBrowser(t)
	for _, c := range []struct {
		status      int
		err         error
		gone, later bool
	}{
		{status: 201}, {status: 410, gone: true}, {status: 404, gone: true}, {status: 429, later: true}, {status: 503, later: true}, {status: 403},
		{err: errors.New("dial https://web.push.apple.com/private-path"), later: true},
	} {
		s := Sender{Key: key, Subject: "https://example.test", HTTP: &http.Client{Transport: &server{status: c.status, err: c.err}}}
		err := s.Send(context.Background(), b.sub("https://web.push.apple.com/private-path"), []byte("x"), false)
		if (err == nil) != (c.status == 201) || errors.Is(err, ErrGone) != c.gone || CanGoLater(err) != c.later {
			t.Errorf("%d, %v: %v", c.status, c.err, err)
		}
		if err != nil && strings.Contains(err.Error(), "private-path") {
			t.Errorf("the error holds the browser's address: %v", err)
		}
	}
}

// Only the browsers' own push servers are ever called, whatever a paired device says.
func TestOnlyTheBrowsersOwnServers(t *testing.T) {
	good := newBrowser(t)
	for _, u := range []string{"https://web.push.apple.com/a", "https://fcm.googleapis.com/fcm/send/a", "https://updates.push.services.mozilla.com/wpush/v2/a", "https://wns2-by3p.notify.windows.com/w/?token=a"} {
		if err := good.sub(u).Check(); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	srv := &server{status: 201}
	key, _ := NewKey()
	for _, u := range []string{"", "http://web.push.apple.com/a", "https://127.0.0.1:8099/a", "https://10.0.0.30/", "https://evilpush.apple.com.example.test/", "https://notpush.apple.com/", "https://web.push.apple.com:8443/a", "https://user@web.push.apple.com/a"} {
		sub := good.sub(u)
		if sub.Check() == nil {
			t.Errorf("%q was taken", u)
		}
		if (Sender{Key: key, HTTP: &http.Client{Transport: srv}}).Send(context.Background(), sub, []byte("x"), false) == nil || srv.req != nil {
			t.Fatalf("%q was called", u)
		}
	}
	for _, sub := range []Subscription{{Endpoint: "https://web.push.apple.com/a"}, {Endpoint: "https://web.push.apple.com/a", P256dh: good.sub("").P256dh, Auth: "AAAA"}} {
		if sub.Check() == nil {
			t.Errorf("%+v was taken", sub)
		}
	}
}

// A key that doesn't read is said so without repeating it, and a text too long isn't sent.
func TestWhatIsNotSent(t *testing.T) {
	b := newBrowser(t).sub("https://web.push.apple.com/a")
	if _, err := PublicKey("not-a-real-key"); err == nil || strings.Contains(err.Error(), "not-a-real-key") {
		t.Errorf("a bad key: %v", err)
	}
	srv := &server{status: 201}
	if err := (Sender{Key: "not-a-real-key", HTTP: &http.Client{Transport: srv}}).Send(context.Background(), b, []byte("x"), false); err == nil {
		t.Error("sent with a bad key")
	}
	key, _ := NewKey()
	if err := (Sender{Key: key, HTTP: &http.Client{Transport: srv}}).Send(context.Background(), b, make([]byte, maxText+1), false); err == nil || srv.req != nil {
		t.Error("a text too long was sent")
	}
}
