package links

// Each link's address ends with a signature, made from a secret in Decypharr's own settings, that says the address is
// one Decypharr wrote. A link kept from before that secret was made has an old one, and is signed again here: only the
// signature's value changes.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strings"
)

// Signed is how an address stands to Decypharr's secret.
type Signed int

const (
	Elsewhere  Signed = iota // not one of Decypharr's
	Right                    // signed with this secret
	Old                      // signed with another, or not at all
	Unsignable               // Decypharr's, of a kind that has no signature
)

var (
	// signedRe is an address's release and file, which the signature is of.
	signedRe = regexp.MustCompile(`^\s*https?://[^\s?#]*/stream/([0-9a-fA-F]{32,64})/([0-9A-Za-z_-]+)/[^\s?#]*`)
	sigRe    = regexp.MustCompile(`([?&]s=)([^&#\s]*)`)
	davRe    = regexp.MustCompile(`^\s*https?://[^\s?#]*/webdav/(stream/)?__`)
)

// Sign is a link's first line with the signature it should have, and how it stood.
func Sign(line, secret string) (string, Signed) {
	at := signedRe.FindStringSubmatchIndex(line)
	switch {
	case davRe.MatchString(line):
		return line, Unsignable
	case at == nil && streamRe.MatchString(line):
		return line, Unsignable
	case at == nil:
		return line, Elsewhere
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(line[at[2]:at[3]] + "/" + line[at[4]:at[5]]))
	sig := hex.EncodeToString(mac.Sum(nil))
	address, rest := line[:at[1]], line[at[1]:]
	if s := sigRe.FindStringSubmatchIndex(rest); s != nil {
		if hmac.Equal([]byte(rest[s[4]:s[5]]), []byte(sig)) {
			return line, Right
		}
		return address + rest[:s[4]] + sig + rest[s[5]:], Old
	}
	if more, ok := strings.CutPrefix(rest, "?"); ok {
		return address + "?s=" + sig + "&" + more, Old
	}
	return address + "?s=" + sig + rest, Old
}

// Resign is one link to write again: its first line as it is, and as it should be.
type Resign struct{ Path, Was, Now string }

// SignedLibrary is the library's links by how they are signed.
type SignedLibrary struct {
	Links      int      // Decypharr's
	Unsignable int      // of those, the ones that can't be signed
	Others     int      // and those not rightly signed at an address that isn't the homelab's: they stay as they are
	Old        []Resign // to be signed again
	Some       []string // a few rightly signed addresses, to try; kept nowhere
}

// ParseSigned reads ReadLibraryScript's output against Decypharr's secret. Only links at the homelab's own addresses are
// to be signed: with this secret, somebody else's would no longer play.
func ParseSigned(out []byte, secret string, ours func(base string) bool) SignedLibrary {
	var l SignedLibrary
	for _, line := range strings.Split(string(out), "\n") {
		p, body, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(filepath.Base(p), "._") {
			continue
		}
		now, how := Sign(body, secret)
		switch {
		case how == Elsewhere:
			continue
		case how != Right && !ours(Base(body)):
			l.Others++
			l.Links++
			continue
		}
		switch how {
		case Unsignable:
			l.Unsignable++
		case Old:
			l.Old = append(l.Old, Resign{p, body, now})
		case Right:
			if len(l.Some) < 3 {
				l.Some = append(l.Some, strings.TrimSpace(body))
			}
		}
		l.Links++
	}
	return l
}

// ResignInput is what ResignScript reads: they never go on a command line, which others can see and errors repeat.
func ResignInput(some []Resign) string {
	var b strings.Builder
	for _, r := range some {
		b.WriteString(r.Path + "\n" + r.Was + "\n" + r.Now + "\n")
	}
	return b.String()
}

// ResignScript writes those links again, in the folders given, and prints how many it couldn't. Each is made whole
// beside the old one, read back, and then takes its place, so one cut off halfway leaves the old. Its mode and owner
// stay where the drive can keep them. One that changed since it was read stays. Its date does change: by that Jellyfin,
// which keeps each address, knows to read it again.
const ResignScript = `find "$@" -type f -name .homelab-link.tmp -exec rm -f {} + 2>/dev/null
bad=0
while IFS= read -r p && IFS= read -r was && IFS= read -r now; do
  [ -f "$p" ] || continue
  first=
  IFS= read -r first <"$p"
  [ "$first" = "$was" ] || continue
  t="${p%/*}/.homelab-link.tmp"
  n=$(($(printf %s "$was" | wc -c) + 1))
  cp -p "$p" "$t" 2>/dev/null
  { { printf %s "$now" && tail -c +$n "$p"; } >"$t" &&
    { printf %s "$now" && tail -c +$n "$p"; } | cmp -s - "$t" &&
    mv -f "$t" "$p"; } 2>/dev/null || { rm -f "$t" 2>/dev/null; bad=$((bad + 1)); }
done
echo $bad`
