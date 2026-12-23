// Package webpush sends a notification to a browser that asked for them (the web page on an iPhone, an
// iPad or a computer), through the push server its browser named: Apple's, Google's, Mozilla's or
// Microsoft's. What it says is encrypted for that one browser (RFC 8291, RFC 8188), so the push server
// carries it without reading it, and each send is signed with the homelab's own key (VAPID, RFC 8292),
// so nobody else can send to that browser.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// Subscription is where one browser gets its notifications, as its PushSubscription says it. It is of
// no use without the homelab's own key, which it was made for.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	// P256dh and Auth are the browser's public key and its secret, in base64url.
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// services are the browsers' own push servers. A paired device says where its notifications go, so only
// these are taken: the homelab never calls an address of a device's choosing.
var services = []string{
	"push.apple.com",            // Safari, and every browser on an iPhone or iPad
	"fcm.googleapis.com",        // Chrome, Brave, Samsung Internet
	"push.services.mozilla.com", // Firefox
	"notify.windows.com",        // Edge
}

// Check says what is wrong with a subscription a device sent, if anything.
func (s Subscription) Check() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || len(s.Endpoint) > 1024 {
		return errors.New("that is not a browser's notification address")
	}
	known := false
	for _, host := range services {
		known = known || u.Hostname() == host || strings.HasSuffix(u.Hostname(), "."+host)
	}
	if !known {
		return errors.New("this browser's notification service isn't one the homelab knows")
	}
	_, _, err = s.keys()
	return err
}

func (s Subscription) keys() (*ecdh.PublicKey, []byte, error) {
	raw, err := b64.DecodeString(strings.TrimRight(s.P256dh, "="))
	if err != nil {
		return nil, nil, errors.New("the browser's key doesn't read")
	}
	pub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, nil, errors.New("the browser's key doesn't read")
	}
	auth, err := b64.DecodeString(strings.TrimRight(s.Auth, "="))
	if err != nil || len(auth) != 16 {
		return nil, nil, errors.New("the browser's secret doesn't read")
	}
	return pub, auth, nil
}

// NewKey makes the homelab's own signing key, as .env keeps it.
func NewKey() (string, error) {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(k.Bytes()), nil
}

func readKey(key string) (*ecdh.PrivateKey, error) {
	raw, err := b64.DecodeString(strings.TrimSpace(key))
	if err == nil {
		var k *ecdh.PrivateKey
		if k, err = ecdh.P256().NewPrivateKey(raw); err == nil {
			return k, nil
		}
	}
	return nil, errKey
}

var errKey = errors.New("the notifications' key in .env doesn't read") // never the key itself

// PublicKey is what a browser needs to take notifications signed with key.
func PublicKey(key string) (string, error) {
	k, err := readKey(key)
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(k.PublicKey().Bytes()), nil
}

// ErrGone is a browser that takes no more notifications: turned off there, or the page removed from the
// Home Screen. Its subscription is of no more use.
var ErrGone = errors.New("this browser takes no more notifications")

// notNow is a push server, or the way to it, that didn't answer: worth trying again.
type notNow struct{ error }

func (e notNow) Unwrap() error { return e.error }

// CanGoLater says whether a send that failed with err may work later.
func CanGoLater(err error) bool {
	var e notNow
	return errors.As(err, &e)
}

// Sender signs and sends. Subject is who the push servers may ask about it: a web address.
type Sender struct {
	Key     string
	Subject string
	HTTP    *http.Client
	Now     func() time.Time
}

// How long a push server keeps a notification for a device that is off or away.
const keepFor = 12 * time.Hour

// maxText is the longest message sent: a push server takes 4096 bytes in all, encryption's own included.
const maxText = 3000

// Send sends text to one browser. An urgent one wakes a sleeping phone at once.
func (s Sender) Send(ctx context.Context, sub Subscription, text []byte, urgent bool) error {
	if err := sub.Check(); err != nil {
		return err
	}
	if len(text) > maxText {
		return errors.New("too long for a notification")
	}
	body, err := encrypt(sub, text)
	if err != nil {
		return err
	}
	auth, err := s.authorization(sub.Endpoint)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("that is not a browser's notification address")
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(int(keepFor.Seconds())))
	urgency := "normal"
	if urgent {
		urgency = "high"
	}
	req.Header.Set("Urgency", urgency)
	client := s.HTTP
	if client == nil {
		// Never followed elsewhere: only the browsers' own push servers are called.
		client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := client.Do(req)
	host := req.URL.Hostname() // an error's own text would hold the browser's whole address
	if err != nil {
		return notNow{fmt.Errorf("%s did not answer", host)}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return notNow{fmt.Errorf("%s answered %d", host, resp.StatusCode)}
	case resp.StatusCode >= 300:
		return fmt.Errorf("%s refused it (%d)", host, resp.StatusCode)
	}
	return nil
}

// authorization is VAPID's header: who sends, to which push server, until when, signed (ES256).
func (s Sender) authorization(endpoint string) (string, error) {
	k, err := readKey(s.Key)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", errors.New("that is not a browser's notification address")
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now().Add(12 * time.Hour).Unix(), "sub": s.Subject})
	if err != nil {
		return "", err
	}
	signed := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	public := k.PublicKey().Bytes() // 4, then x and y, 32 bytes each
	priv, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), k.Bytes())
	if err != nil {
		return "", errKey
	}
	sum := sha256.Sum256([]byte(signed))
	r, sig, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		return "", err
	}
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	sig.FillBytes(raw[32:])
	return "vapid t=" + signed + "." + b64.EncodeToString(raw) + ", k=" + b64.EncodeToString(public), nil
}

func encrypt(sub Subscription, text []byte) ([]byte, error) {
	once, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encryptWith(sub, text, once, salt)
}

// keyLen is a P-256 public key's length, uncompressed: the header has room for it in one byte.
const keyLen = 65

// encryptWith is RFC 8291: a key made once for this message, agreed with the browser's, and the whole
// message as RFC 8188's one record.
func encryptWith(sub Subscription, text []byte, once *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	browser, auth, err := sub.keys()
	if err != nil {
		return nil, err
	}
	shared, err := once.ECDH(browser)
	if err != nil {
		return nil, err
	}
	mine := once.PublicKey().Bytes()
	if len(mine) != keyLen {
		return nil, fmt.Errorf("the message's own key is %d bytes, not %d", len(mine), keyLen)
	}
	secret, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(browser.Bytes())+string(mine), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, secret, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := append([]byte{}, salt...)
	out = binary.BigEndian.AppendUint32(out, 4096)
	out = append(out, keyLen)
	out = append(out, mine...)
	return gcm.Seal(out, nonce, append(append([]byte{}, text...), 2), nil), nil // 2: the last record
}
