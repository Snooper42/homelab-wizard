package linkscmd

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/stream"
)

const playsWith = "the-players-own-secret"

// own is a link the homelab plays itself.
func own(base string) string {
	return stream.Address(base, strings.Repeat("b", 40), "Heat.mkv", playsWith)
}

// Some links played by Decypharr and some by the homelab: the signature check signs Decypharr's alone. Signed again
// with Decypharr's secret, the homelab's own would stop playing.
func TestTheSignatureCheckLeavesOurOwnLinksAlone(t *testing.T) {
	h := newSignHome(t, false)
	h.s.own = links.Own{Address: "https://stream.example.com", Signed: func(a string) bool { return stream.Signed(a, playsWith) }}
	mine := map[string]string{
		"/movies/Heat/Heat.strm":   own("https://stream.example.com"),
		"/movies/Ronin/Ronin.strm": own("https://stream.before.example.org"), // not yet at the new address
		// Signed with an earlier secret of its own: it plays no more, and Decypharr's signature wouldn't help it.
		"/movies/Alien/Alien.strm": own("https://stream.example.com") + "0",
	}
	for p, a := range mine {
		h.files[p], h.inJellyfin[p] = a, a
	}
	h.s.expect = len(h.files)
	h.s.jellyfin = func(_ context.Context, secret string) (int, bool, error) {
		old := 0
		for _, a := range h.inJellyfin {
			if _, how := links.Sign(a, secret); how != links.Right && !h.s.own.Has(a) {
				old++
			}
		}
		return old, true, nil
	}
	on := false
	for range 6 {
		on = h.round(time.Hour).On || on
	}
	if !on || !h.settings().Checked {
		t.Errorf("the check never came on beside them: %+v", loadSigned(h.s.root))
	}
	for p, a := range mine {
		if h.files[p] != a {
			t.Errorf("%s was signed again: %s", p, h.files[p])
		}
	}
}

// A new domain moves both kinds, each to its own address; the homelab's own only once a film of theirs opens there.
func TestBothKindsFollowTheAddress(t *testing.T) {
	h := newMovedHome(t)
	to := h.s.base
	its := strings.Replace(to, "127.0.0.1", "localhost", 1) // the player's, at an address of its own
	signed := func(a string) bool { return stream.Signed(a, playsWith) }
	h.files["/movies/Heat/Heat.strm"] = own(wasAt)

	h.s.own = links.Own{Address: "http://127.0.0.1:1", Signed: signed} // nothing answers there yet
	if did := h.follow(to, 0); did.Now != 2 || h.files["/movies/Heat/Heat.strm"] != own(wasAt) {
		t.Fatalf("before its address is ready: %+v, %v", did, h.files)
	}
	if r := loadMoved(h.s.root); r.Wait != waitAddress || !r.Done.IsZero() {
		t.Errorf("it isn't waited for: %+v", r)
	}
	h.s.own.Address = its
	if did := h.follow(to, signLater); did.Now != 1 || h.files["/movies/Heat/Heat.strm"] != own(its) || h.opens(to) != 3 {
		t.Errorf("once it is: %+v, %v", did, h.files)
	}
	if r := loadMoved(h.s.root); r.Done.IsZero() {
		t.Errorf("it isn't done: %+v", r)
	}
}
