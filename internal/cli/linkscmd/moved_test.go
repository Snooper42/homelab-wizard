package linkscmd

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/links"
)

// movedHome is a homelab whose links open at one address while Decypharr has been given another, srv.
type movedHome struct {
	*signHome
	film   bool // a film opens at the new address
	opened int
}

const wasAt = "http://links.invalid" // nothing answers there

func newMovedHome(t *testing.T) *movedHome {
	t.Helper()
	h := &movedHome{signHome: newSignHome(t, true), film: true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.opened++
		if !h.film || strings.Contains(r.URL.Path, "/gone/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/x-matroska")
		http.ServeContent(w, r, "", time.Time{}, strings.NewReader("a film"))
	}))
	t.Cleanup(srv.Close)
	h.s.base = srv.URL
	h.connect(srv.URL)
	h.files = map[string]string{"/tv/A/1.strm": h.link(wasAt, "one"), "/tv/A/2.strm": h.link(wasAt, "gone"), "/movies/B/b.strm": h.link(srv.URL, "two")}
	return h
}

func (h *movedHome) link(base, file string) string {
	s, _ := links.Sign(base+"/stream/"+strings.Repeat("a", 40)+"/"+file+"/x.mkv", h.secret)
	return s
}

// connect is Connect apps, which gives Decypharr its address.
func (h *movedHome) connect(address string) {
	h.write(fmt.Sprintf(`{"app_url":%q,"enable_webdav_auth":true,"strm":{"secret":"made-up"}}`, address+"/"))
}

func (h *movedHome) follow(to string, after time.Duration) moved {
	h.t.Helper()
	h.now = h.now.Add(after)
	h.s.household = to
	did, _ := h.s.follow(context.Background(), h.now)
	return did
}

// opens is how many links open at an address.
func (h *movedHome) opens(base string) (n int) {
	for _, l := range h.files {
		if links.Base(l) == base {
			n++
		}
	}
	return n
}

func TestLinksFollowTheAddress(t *testing.T) {
	h := newMovedHome(t)
	to := h.s.base
	if did := h.follow("https://not-connected.example.org", 0); did.Now != 0 || h.reads != 0 {
		t.Fatalf("before Connect apps: %+v, read %d times", did, h.reads)
	}
	if did := h.follow(to, 0); did.Now != 2 || h.opens(to) != 3 || h.files["/tv/A/1.strm"] != h.link(to, "one") {
		t.Fatalf("%+v: %v", did, h.files)
	}
	if h.inJellyfin["/tv/A/1.strm"] != h.link(to, "one") {
		t.Error("Jellyfin wasn't told")
	}
	reads := h.reads
	for range 48 {
		h.follow(to, time.Hour)
	}
	if h.reads != reads {
		t.Errorf("done, and the library was read %d times more", h.reads-reads)
	}
	kept, _ := os.ReadFile(movedPath(h.s.root))
	if strings.Contains(string(kept), "s=") || strings.Contains(string(kept), "/tv") || strings.Contains(string(kept), "made-up") {
		t.Errorf("the record names a link or its signature: %s", kept)
	}

	// Another, and back again: the same way, at once.
	other := strings.Replace(to, "127.0.0.1", "localhost", 1)
	h.connect(other)
	if did := h.follow(other, 0); did.Now != 3 || h.opens(other) != 3 {
		t.Errorf("another: %+v", did)
	}
	h.connect(to)
	if did := h.follow(to, 0); did.Now != 3 || h.opens(to) != 3 {
		t.Errorf("back: %+v", did)
	}
}

// Whatever isn't ready leaves every link as it was, says so once an hour is over, and is tried again.
func TestLinksStayUntilTheNewAddressIsReady(t *testing.T) {
	for name, c := range map[string]struct {
		not, ready func(h *movedHome)
		wait       string
	}{
		"no film opens":     {func(h *movedHome) { h.film = false }, func(h *movedHome) { h.film = true }, waitAddress},
		"the drive is away": {func(h *movedHome) { h.away = true }, func(h *movedHome) { h.away = false }, waitDrive},
		"it isn't mounted":  {func(h *movedHome) { h.s.expect = 1; h.files, h.inJellyfin = nil, h.files }, func(h *movedHome) { h.files = h.inJellyfin; h.inJellyfin = map[string]string{} }, waitDrive},
		"half the drive":    {func(h *movedHome) { h.s.expect = 20 }, func(h *movedHome) { h.s.expect = 3 }, waitDrive},
		"it can't be written": {func(h *movedHome) {
			h.s.write = func(context.Context, []links.Resign) error { return errors.New("can't") }
		}, func(h *movedHome) {
			h.s.write = func(_ context.Context, some []links.Resign) error {
				for _, r := range some {
					h.files[r.Path] = r.Now
				}
				return nil
			}
		}, waitWrite},
	} {
		t.Run(name, func(t *testing.T) {
			h := newMovedHome(t)
			to := h.s.base
			c.not(h)
			was := maps.Clone(h.files)
			if did := h.follow(to, 0); did.Now != 0 || did.Late != "" || !maps.Equal(was, h.files) {
				t.Fatalf("%+v: %v", did, h.files)
			}
			if r := loadMoved(h.s.root); r.Wait != c.wait || !r.Done.IsZero() {
				t.Errorf("waits for %q, want %q (%+v)", r.Wait, c.wait, r)
			}
			late, reads := 0, h.reads
			for range 24 * 12 {
				if why := h.follow(to, 5*time.Minute).Late; why != "" {
					if why != c.wait {
						t.Errorf("said it waits for %q", why)
					}
					late++
				}
			}
			if late != 1 || h.reads-reads > 16 {
				t.Errorf("in a day: said %d times, read %d times", late, h.reads-reads)
			}
			c.ready(h)
			if did := h.follow(to, signLater); did.Now != 2 || h.opens(to) != 3 {
				t.Errorf("once ready: %+v, %v", did, h.files)
			}
		})
	}
}

// One film TorBox no longer has doesn't hold up the others.
func TestAGoneFilmDoesNotHoldUpTheMove(t *testing.T) {
	h := newMovedHome(t)
	h.files = map[string]string{"/a.strm": h.link(wasAt, "gone"), "/b.strm": h.link(wasAt, "gone"), "/c.strm": h.link(wasAt, "one")}
	if did := h.follow(h.s.base, 0); did.Now != 3 {
		t.Errorf("%+v", did)
	}
}

// A link with another's signature stays, whether anything answers at its address or not: that may be away for an hour,
// and the link would be broken for good. At an earlier address of the homelab's it moves.
func TestAnothersLinkStays(t *testing.T) {
	h := newMovedHome(t)
	to := h.s.base
	friend := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { t.Errorf("their address was asked: %s", r.URL) }))
	t.Cleanup(friend.Close)
	theirs := func(base string) string { return base + "/stream/" + strings.Repeat("b", 40) + "/f1/x.mkv?s=theirs" }
	const away, before = "http://friend.invalid", "https://before.example.org"
	if err := (movedRecord{Address: before, Done: h.now}).save(h.s.root); err != nil {
		t.Fatal(err)
	}
	h.files["/tv/F/1.strm"], h.files["/tv/F/2.strm"], h.files["/tv/F/3.strm"] = theirs(friend.URL), theirs(away), theirs(before)
	if did := h.follow(to, 0); did.Now != 3 || did.Others != 2 || h.files["/tv/F/1.strm"] != theirs(friend.URL) || h.files["/tv/F/2.strm"] != theirs(away) || h.files["/tv/F/3.strm"] != theirs(to) {
		t.Fatalf("%+v: %v", did, h.files)
	}
	if r := loadMoved(h.s.root); r.Others != 2 || r.Left != 0 || r.Done.IsZero() {
		t.Errorf("%+v", r)
	}
}

func TestLateWhySaysWhatToDo(t *testing.T) {
	for wait, want := range map[string]string{waitAddress: "turn Tailscale on", waitDrive: "Plug it in", waitWrite: "read-only"} {
		if got := lateWhy(wait); !strings.Contains(got, want) {
			t.Errorf("%s: %q", wait, got)
		}
	}
}

// The daily signing leaves a link at an address that isn't the homelab's byte for byte as it is, a move right after it
// too, and while there is one the check isn't turned on: it may be the homelab's all the same.
func TestAnothersLinkIsNeverSigned(t *testing.T) {
	theirs := "https://friend.example.org/stream/" + strings.Repeat("b", 40) + "/f1/x.mkv?s=theirs&n=1"
	h := newMovedHome(t)
	h.files["/tv/F/1.strm"] = theirs
	h.files["/tv/A/3.strm"] = strings.Replace(h.link(h.s.base, "old"), "s=", "s=old", 1)
	h.s.household = h.s.base
	if did := h.round(0); did.Again != 1 || h.files["/tv/F/1.strm"] != theirs || h.files["/tv/A/3.strm"] != h.link(h.s.base, "old") {
		t.Fatalf("signed: %+v, %v", did, h.files)
	}
	if did := h.follow(h.s.base, 0); did.Now != 2 || did.Others != 1 || h.files["/tv/F/1.strm"] != theirs {
		t.Errorf("moved: %+v, %s", did, h.files["/tv/F/1.strm"])
	}

	off := newSignHome(t, false)
	off.files["/tv/F/1.strm"] = theirs
	if did := off.round(0); did.On || off.files["/tv/F/1.strm"] != theirs || loadSigned(off.s.root).Wait != waitUnknown || loadSigned(off.s.root).Left != 1 {
		t.Errorf("turned on, or signed: %+v", did)
	}
}

// Today's address is on record from the first round on, also when Connect apps hasn't run since it changed, so that an
// old link there, with a signature from before, is known for the homelab's own.
func TestTodaysAddressIsOnRecordAtOnce(t *testing.T) {
	const before = "https://before.example.org"
	h := newMovedHome(t)
	to := h.s.base
	old := before + "/stream/" + strings.Repeat("a", 40) + "/f9/x.mkv?s=old"
	h.connect(before)
	h.files["/tv/A/9.strm"] = old
	if did := h.follow(to, 0); did.Now != 0 || h.reads != 0 {
		t.Fatalf("before Connect apps: %+v", did)
	}
	h.connect(to)
	if did := h.follow(to, time.Minute); did.Now != 3 || h.files["/tv/A/9.strm"] != strings.Replace(old, before, to, 1) {
		t.Errorf("%+v: %s", did, h.files["/tv/A/9.strm"])
	}

	h = newMovedHome(t) // nothing changed yet
	h.follow(h.s.base, 0)
	if r := loadMoved(h.s.root); r.Address != h.s.base {
		t.Errorf("%+v", r)
	}
}

// Links that keep the check off are told of once, a day on, and again only when they are more.
func TestLinksThatKeepItOffAreSaidOnce(t *testing.T) {
	h := newSignHome(t, false)
	theirs := func(n int) string { return fmt.Sprintf("https://friend.example.org/stream/%040d/f1/x.mkv?s=theirs", n) }
	h.files["/tv/F/1.strm"] = theirs(1)
	for _, at := range []struct {
		after time.Duration
		more  int
		want  string
	}{
		{0, 0, ""}, {2 * time.Hour, 0, ""}, {24 * time.Hour, 0, "1 link opens at an address the homelab doesn't know."},
		{48 * time.Hour, 0, ""}, {72 * time.Hour, 2, "2 links open at an address the homelab doesn't know."}, {96 * time.Hour, 0, ""},
	} {
		if at.more > 0 {
			h.files["/tv/F/2.strm"] = theirs(2)
		}
		if did := h.round(at.after); did.KeptOff != at.want || did.On {
			t.Errorf("after %s: %+v, want %q", at.after, did, at.want)
		}
	}
	delete(h.files, "/tv/F/1.strm")
	delete(h.files, "/tv/F/2.strm")
	if did := h.round(120 * time.Hour); !did.On || did.KeptOff != "" || loadSigned(h.s.root).keptOff() != "" {
		t.Errorf("none left: %+v, %+v", did, loadSigned(h.s.root))
	}
	if off := (signRecord{Wait: waitKind, Left: 3}).keptOff(); off != "3 links are of an old kind that can't be checked." {
		t.Error(off)
	}
}
