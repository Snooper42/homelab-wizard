package links

// A link holds the whole address it plays from. When the homelab gets another (a new domain, another tailnet name),
// Decypharr writes only the links in its own folder again (v2.7.2, pkg/strm/reconcile.go), so the library's are given
// the new one here: only what stands before /stream/ or /webdav/ changes.

import (
	"path/filepath"
	"regexp"
	"strings"
)

// baseRe is an address up to where Decypharr's own part of it begins.
var baseRe = regexp.MustCompile(`^\s*(https?://[^\s?#]*?)/(?:stream/[0-9a-fA-F]{32,64}/|webdav/(?:stream/)?__)`)

// Base is where a link's first line has its Decypharr; "" for one that isn't Decypharr's.
func Base(line string) string {
	if m := baseRe.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

// Rebase is that line with another base, and nothing else changed.
func Rebase(line, base string) string {
	m := baseRe.FindStringSubmatchIndex(line)
	if m == nil {
		return line
	}
	return line[:m[2]] + strings.TrimRight(base, "/") + line[m[3]:]
}

// MovedLibrary is the library's links by where they open.
type MovedLibrary struct {
	Links int      // Decypharr's, and the homelab's own
	Old   []Resign // the homelab's own that open elsewhere, and how they should be
	Own   []Resign // those the homelab plays itself that open elsewhere
	Left  int      // of an address that isn't known to be the homelab's: they stay
}

// ParseMoved reads ReadLibraryScript's output against the address links open at. One at another address is the
// homelab's own when its signature is of Decypharr's secret, or ours says its address was the homelab's. One the homelab
// plays itself goes to the player's address, and stays while it has none.
func ParseMoved(out []byte, secret, address string, ours func(base string) bool, own Own) MovedLibrary {
	var l MovedLibrary
	address = strings.TrimRight(address, "/")
	for _, line := range strings.Split(string(out), "\n") {
		p, body, ok := strings.Cut(line, "\t")
		if !ok || strings.HasPrefix(filepath.Base(p), "._") {
			continue
		}
		base := Base(body)
		if base == "" {
			continue
		}
		l.Links++
		if own.Has(body) {
			if now := Rebase(body, own.Address); own.Address != "" && !strings.EqualFold(Base(now), base) {
				l.Own = append(l.Own, Resign{p, body, now})
			}
			continue
		}
		if strings.EqualFold(base, address) {
			continue
		}
		if _, how := Sign(body, secret); how == Right || ours(base) {
			l.Old = append(l.Old, Resign{p, body, Rebase(body, address)})
		} else {
			l.Left++
		}
	}
	return l
}
