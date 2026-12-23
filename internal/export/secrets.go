package export

import (
	"encoding/csv"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// An export is made to be carried off: handed to another service, copied to
// a drive, shared. The apps' databases also hold what lets someone in
// (password hashes, sign-in tokens, other apps' keys), which no other
// service can use, so those are left out: whole databases (Locks), whole
// tables (lockTable), and cells (scrub).

// LeftOut stands in a cell for what was in it.
const LeftOut = "(left out)"

// Locks are the apps whose database is sign-ins, keys and their settings
// rather than anything of the household's: none of it is exported. The
// passwords themselves leave as Vaultwarden's encrypted export.
var Locks = []string{"beszel", "nginx-proxy-manager", "ntfy", "pocket-id", "uptime-kuma", "vaultwarden"}

// secretWords make a column's or a setting's name one of a secret.
var secretWords = []string{"apikey", "credential", "credentials", "jwk", "jwks", "jwt", "otp", "pass", "passkey", "passkeys", "passphrase", "passwd",
	"password", "passwords", "privatekey", "pwd", "salt", "secret", "secrets", "token", "tokens", "totp"}

// keyWords make "key" a secret's when just before it (api_key), and not on
// its own: a key is as often a row's id.
var keyWords = []string{"access", "api", "app", "auth", "client", "encryption", "license", "private", "secret", "security", "signing"}

// counted beside "tokens" makes it an amount of them (what a model read).
var counted = []string{"completion", "count", "input", "limit", "max", "output", "prompt", "total", "usage", "used"}

// nameWords splits a name into its words, in lower case: "smtpPassword",
// "SMTP_PASSWORD" and "smtp-password" are all smtp, password.
func nameWords(name string) []string {
	var out []string
	var word []rune
	end := func() {
		if len(word) > 0 {
			out, word = append(out, strings.ToLower(string(word))), nil
		}
	}
	rs := []rune(name)
	for i, r := range rs {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			end()
			continue
		case unicode.IsUpper(r) && i > 0 && (unicode.IsLower(rs[i-1]) || unicode.IsUpper(rs[i-1]) && i+1 < len(rs) && unicode.IsLower(rs[i+1])):
			end()
		}
		word = append(word, r)
	}
	end()
	return out
}

func anyOf(words, of []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(of, w) })
}

// endsIn is whether word ends in one of ends: names run together (authtoken, configkey).
func endsIn(word string, ends ...string) bool {
	return slices.ContainsFunc(ends, func(e string) bool { return strings.HasSuffix(word, e) })
}

// secretName is whether a column or a setting of this name holds a secret.
func secretName(name string) bool {
	words := nameWords(name)
	for i, w := range words {
		switch {
		case (w == "token" || w == "tokens") && anyOf(words, counted):
		case slices.Contains(secretWords, w), endsIn(w, "apikey", "passphrase", "password", "passwd", "secret", "token", "tokens"):
			return true
		case (w == "key" || w == "keys") && i > 0 && slices.Contains(keyWords, words[i-1]):
			return true
		}
	}
	return false
}

// lockTable is whether a table is of sign-ins: tokens, keys, sessions (a
// browser's, not what was listened to or read).
func lockTable(name string) bool {
	words := nameWords(name)
	if anyOf(words, []string{"session", "sessions"}) {
		return !anyOf(words, []string{"chat", "listening", "playback", "play", "reading", "sleep", "watch", "workout"})
	}
	return secretName(name) || anyOf(words, []string{"cookie", "cookies", "webauthn"})
}

var (
	jsonText = regexp.MustCompile(`"([A-Za-z0-9_. -]{1,80})"(\s*:\s*)"(?:[^"\\]|\\.)*"`)
	urlLogin = regexp.MustCompile(`(://)[^/\s:@"']*:[^/\s@"']+@`)
)

// scrubCell takes the secrets out of a cell that isn't one itself: those in
// a JSON of settings, and the sign-in in an address.
func scrubCell(s string) string {
	if strings.Contains(s, "://") {
		s = urlLogin.ReplaceAllString(s, "${1}"+LeftOut+"@")
	}
	if strings.Contains(s, "{") {
		s = jsonText.ReplaceAllStringFunc(s, func(m string) string {
			p := jsonText.FindStringSubmatch(m)
			if !secretName(p[1]) {
				return m
			}
			return `"` + p[1] + `"` + p[2] + `"` + LeftOut + `"`
		})
	}
	return s
}

// scrub copies a table's CSV (with a header row) from r to w without its
// secrets: a column named as one, a row's value where its key names one
// (settings kept as a key and a value), and scrubCell's. Empty stays empty.
func scrub(w io.Writer, r io.Reader) error {
	in, out := csv.NewReader(r), csv.NewWriter(w)
	in.FieldsPerRecord, in.LazyQuotes, in.ReuseRecord = -1, true, true
	var secret []bool
	names, value := []int{}, -1
	for first := true; ; first = false {
		row, err := in.Read()
		if err == io.EOF {
			out.Flush()
			return out.Error()
		}
		if err != nil {
			return err
		}
		if first {
			for i, col := range row {
				secret = append(secret, secretName(col))
				words := nameWords(col)
				if len(words) == 0 {
					continue
				}
				switch last := words[len(words)-1]; {
				case endsIn(last, "key", "name", "option", "param", "setting", "slug"):
					names = append(names, i)
				case endsIn(last, "value", "val"):
					value = i
				}
			}
		} else {
			named := slices.ContainsFunc(names, func(i int) bool { return i < len(row) && secretName(row[i]) })
			for i := range row {
				switch {
				case row[i] == "":
				case i < len(secret) && secret[i], named && i == value:
					row[i] = LeftOut
				default:
					row[i] = scrubCell(row[i])
				}
			}
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
}

// ScrubJSON takes the secrets out of the JSON file at path, as scrubCell does (Paperless's manifest.json has its users'
// password hashes and its mail accounts' passwords); a path that isn't there is nothing to do.
func ScrubJSON(path string) error {
	data, err := os.ReadFile(path) // #nosec G304 -- a file this export just wrote
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(scrubCell(string(data))), 0o600) // #nosec G703 -- the same file
}

// scrubbed is fill's CSV, written to w without its secrets.
func scrubbed(w io.Writer, fill func(io.Writer) error) error {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(fill(pw)) }()
	err := scrub(w, pr)
	_ = pr.CloseWithError(err) // so a fill still writing ends
	return err
}
