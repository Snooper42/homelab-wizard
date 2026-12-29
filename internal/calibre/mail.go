package calibre

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Mail is the account Send to Kindle sends from.
type Mail struct {
	Host, User, Password, From string
	Port                       int
}

// MailFrom reads it from .env's KINDLE_SMTP_ settings; false with none set.
func MailFrom(env map[string]string) (Mail, bool, error) {
	get := func(k string) string {
		v := strings.TrimSpace(env["KINDLE_SMTP_"+k])
		if v == "__REPLACE_ME__" {
			return ""
		}
		return v
	}
	m := Mail{Host: get("HOST"), User: get("USER"), Password: get("PASSWORD"), From: get("FROM"), Port: 587}
	if m.Host == "" && m.User == "" && m.Password == "" {
		return Mail{}, false, nil
	}
	if m.From == "" {
		m.From = m.User
	}
	if p := get("PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return Mail{}, true, errors.New("KINDLE_SMTP_PORT isn't a port number")
		}
		m.Port = n
	}
	if m.Host == "" || m.User == "" || m.Password == "" {
		return Mail{}, true, errors.New("the mail account needs its server, user and password (KINDLE_SMTP_HOST, KINDLE_SMTP_USER, KINDLE_SMTP_PASSWORD)")
	}
	if h, _, err := net.SplitHostPort(m.Host); err == nil {
		return Mail{}, true, fmt.Errorf("KINDLE_SMTP_HOST is the server's name alone (%s); its port goes in KINDLE_SMTP_PORT", h)
	}
	if _, err := mail.ParseAddress(m.From); err != nil {
		return Mail{}, true, errors.New("KINDLE_SMTP_FROM (or KINDLE_SMTP_USER, without it) isn't an email address")
	}
	return m, true, nil
}

// encryption is mail_use_ssl: 2 for TLS from the start (port 465), else 1,
// STARTTLS. Never 0: a password does not go out in the clear.
func (m Mail) encryption() int {
	if m.Port == 465 {
		return 2
	}
	return 1
}

// ErrNotStarted: the app has never run, so it has no database to hold it yet.
var ErrNotStarted = errors.New("open Calibre-Web once first: it has no settings yet")

func openApp(dir, mode string) (*sql.DB, []byte, error) {
	path := filepath.Join(dir, "app.db")
	raw, err := lockedfile.ReadIn(dir, ".key")
	if err != nil || !isFile(path) {
		return nil, nil, ErrNotStarted
	}
	// SQLite opens it by its path, so a link is refused here: the folder is
	// the app's, and what a link leads to is not.
	for _, end := range []string{"", "-journal", "-wal", "-shm"} {
		if fi, err := os.Lstat(path + end); err == nil && !fi.Mode().IsRegular() {
			return nil, nil, fmt.Errorf("its app.db%s is not a plain file", end)
		}
	}
	key, err := base64.URLEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(key) != 32 {
		return nil, nil, errors.New("its key file (.key) can't be read")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode="+mode+"&_pragma=busy_timeout(5000)")
	return db, key, err
}

// HasMail reports whether the app, whose data is in dir, already sends from m.
func HasMail(dir string, m Mail) (bool, error) {
	db, key, err := openApp(dir, "ro")
	if err != nil {
		return false, err
	}
	defer db.Close()
	var host, user, from sql.NullString
	var port, ssl, kind sql.NullInt64
	var sealed []byte
	err = db.QueryRow("SELECT mail_server, mail_port, mail_use_ssl, mail_login, mail_from, mail_server_type, mail_password_e FROM settings").
		Scan(&host, &port, &ssl, &user, &from, &kind, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotStarted
	}
	if err != nil {
		return false, err
	}
	password, err := unseal(key, sealed)
	return err == nil && hmac.Equal(password, []byte(m.Password)) && host.String == m.Host && user.String == m.User &&
		from.String == m.From && int(port.Int64) == m.Port && int(ssl.Int64) == m.encryption() && kind.Int64 == 0, nil
}

// SetMail puts m in the app's settings, its password sealed with the app's
// own key as its page would. The app must be stopped: it keeps its settings
// in memory and writes them all back.
func SetMail(dir string, m Mail) error {
	db, key, err := openApp(dir, "rw")
	if err != nil {
		return err
	}
	defer db.Close()
	sealed, err := seal(key, []byte(m.Password), time.Now())
	if err != nil {
		return err
	}
	res, err := db.Exec("UPDATE settings SET mail_server = ?, mail_port = ?, mail_use_ssl = ?, mail_login = ?, mail_from = ?, mail_server_type = 0, mail_password_e = ?",
		m.Host, m.Port, m.encryption(), m.User, m.From, sealed)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotStarted
	}
	return nil
}

// seal and unseal are Fernet, as Python's cryptography has it (its spec:
// 0x80, the time, an IV, AES-128-CBC with PKCS#7, then HMAC-SHA256 of all
// that; the key is 16 bytes to sign with, then 16 to encrypt with).
func seal(key, plain []byte, at time.Time) ([]byte, error) {
	block, err := aes.NewCipher(key[16:])
	if err != nil {
		return nil, err
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	body := make([]byte, 0, len(plain)+pad)
	body = append(body, plain...)
	for range pad {
		body = append(body, byte(pad))
	}
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(body, body)
	out := binary.BigEndian.AppendUint64([]byte{0x80}, uint64(max(at.Unix(), 0)))
	out = append(append(out, iv...), body...)
	mac := hmac.New(sha256.New, key[:16])
	mac.Write(out)
	return []byte(base64.URLEncoding.EncodeToString(mac.Sum(out))), nil
}

func unseal(key, token []byte) ([]byte, error) {
	bad := errors.New("not sealed with this key")
	raw, err := base64.URLEncoding.DecodeString(string(token))
	const head = 1 + 8 + aes.BlockSize
	if err != nil || len(raw) < head+aes.BlockSize+sha256.Size || raw[0] != 0x80 {
		return nil, bad
	}
	signed, sum := raw[:len(raw)-sha256.Size], raw[len(raw)-sha256.Size:]
	mac := hmac.New(sha256.New, key[:16])
	mac.Write(signed)
	body := signed[head:]
	if !hmac.Equal(mac.Sum(nil), sum) || len(body)%aes.BlockSize != 0 {
		return nil, bad
	}
	block, err := aes.NewCipher(key[16:])
	if err != nil {
		return nil, err
	}
	cipher.NewCBCDecrypter(block, signed[9:head]).CryptBlocks(body, body)
	pad := int(body[len(body)-1])
	if pad < 1 || pad > aes.BlockSize {
		return nil, bad
	}
	return body[:len(body)-pad], nil
}
