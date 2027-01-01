// Package stream plays a film or an episode from TorBox to the household's players, as Decypharr's /stream/ addresses do:
// a signed address in, the file's bytes out. The player never sees TorBox's address, nor the key.
//
//   - address.go: an address, and what it proves
//   - range.go: the part of the file a player asks for
//   - torbox.go: which file it is, and where TorBox has it now
//   - serve.go: the answer
package stream

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ID is a file's number in an address: made from its release and its path there, so nothing need be kept to know it again.
func ID(hash, file string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(hash) + "\n" + file))
	return hex.EncodeToString(sum[:8])
}

// Address is where a file of a release plays: base is the household's address of this, secret what signs it.
func Address(base, hash, file, secret string) string {
	hash = strings.ToLower(hash)
	id := ID(hash, file)
	return at(base, hash, id, file) + "?s=" + sign(hash, id, secret)
}

// AddressUntil is one that plays until end: the signature is of the time too.
func AddressUntil(base, hash, file, secret string, end time.Time) string {
	hash = strings.ToLower(hash)
	id, until := ID(hash, file), strconv.FormatInt(end.Unix(), 10)
	return at(base, hash, id, file) + "?e=" + until + "&s=" + sign(hash, id+"/"+until, secret)
}

func at(base, hash, id, file string) string {
	return strings.TrimRight(base, "/") + "/stream/" + hash + "/" + id + "/" + url.PathEscape(path.Base(file))
}

// sign is the signature Decypharr makes too (internal/links, Sign), so that a link needn't change when it is played here.
func sign(hash, id, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(hash + "/" + id))
	return hex.EncodeToString(mac.Sum(nil))
}

var pathRe = regexp.MustCompile(`^/stream/([0-9a-fA-F]{32,64})/([0-9A-Za-z_-]{1,64})/[^/]+$`)

// Signed reports whether secret signed address, one that has ended included: whether a link is played here.
func Signed(address, secret string) bool {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return false
	}
	_, _, ok := proved(u, secret, time.Time{})
	return ok
}

// proved is the release and file an address is of, when secret signed it and it hasn't ended. Without a secret nothing
// is.
func proved(u *url.URL, secret string, now time.Time) (hash, id string, ok bool) {
	m := pathRe.FindStringSubmatch(u.Path)
	if m == nil {
		return "", "", false
	}
	q, of, ended := u.Query(), m[2], false
	if q.Has("e") {
		end, err := strconv.ParseInt(q.Get("e"), 10, 64)
		of, ended = of+"/"+q.Get("e"), err != nil || now.Unix() >= end
	}
	good := hmac.Equal([]byte(q.Get("s")), []byte(sign(m[1], of, secret)))
	return strings.ToLower(m[1]), m[2], good && !ended && secret != ""
}
