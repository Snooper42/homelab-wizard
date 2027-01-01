package linkscmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/stream"
)

// signHome is a homelab with a stand-in Decypharr that checks links as the real one does.
type signHome struct {
	t      *testing.T
	s      signer
	srv    *httptest.Server
	secret string
	files  map[string]string // the library
	now    time.Time

	away, playing, broken, stuck bool // the drive is away; something plays; no signed link plays once checked; Jellyfin stays behind
	noKey                        bool
	inJellyfin                   map[string]string
	restarts, reads, writes      int
	failStart                    bool
}

func (h *signHome) at(file string) string {
	return "http://links.example.org/stream/" + strings.Repeat("a", 40) + "/" + file + "/x.mkv?s="
}

func newSignHome(t *testing.T, checked bool) *signHome {
	t.Helper()
	h := &signHome{t: t, secret: "made-up", now: time.Now(), files: map[string]string{}, inJellyfin: map[string]string{}}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		on := h.settings().Checked
		_, how := links.Sign("http://x"+r.URL.String(), h.secret)
		switch {
		case on && (how != links.Right || h.broken && !strings.Contains(r.URL.Path, strings.Repeat("0", 40))):
			w.WriteHeader(http.StatusUnauthorized)
		case strings.Contains(r.URL.Path, strings.Repeat("0", 40)):
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(h.srv.Close)
	conf := t.TempDir()
	h.s = signer{root: t.TempDir(), conf: conf, base: h.srv.URL, expect: 2}
	h.write(fmt.Sprintf(`{"port":"8282","big":12345678901234567890,"enable_webdav_auth":%t,"strm":{"enabled":true,"secret":"made-up"}}`, checked))
	h.s.read = func(context.Context) ([]byte, error) {
		h.reads++
		if h.away {
			return nil, errors.New("the drive is away")
		}
		var b strings.Builder
		for p, body := range h.files {
			b.WriteString(p + "\t" + body + "\n")
		}
		return []byte(b.String()), nil
	}
	h.s.write = func(_ context.Context, some []links.Resign) error {
		h.writes++
		for _, r := range some {
			h.files[r.Path] = r.Now
		}
		return nil
	}
	h.s.tell = func(_ context.Context, paths []string) error {
		for _, p := range paths {
			if !h.stuck {
				h.inJellyfin[p] = h.files[p]
			}
		}
		return nil
	}
	h.s.jellyfin = func(_ context.Context, secret string) (int, bool, error) {
		old := 0
		for _, a := range h.inJellyfin {
			if _, how := links.Sign(a, secret); how != links.Right {
				old++
			}
		}
		return old, !h.noKey, nil
	}
	h.s.calm = func(context.Context) bool { return !h.playing }
	h.s.stopped = func(_ context.Context, do func() error) error {
		h.restarts++
		err := do()
		if h.failStart {
			h.failStart = false
			return errors.New("didn't start")
		}
		return err
	}
	right, _ := links.Sign(h.at("0000000000000001"), h.secret)
	h.files["/tv/A/1.strm"], h.files["/movies/B/b.strm"] = right, h.at("0000000000000002")+"old"
	for p, a := range h.files {
		h.inJellyfin[p] = a
	}
	return h
}

func (h *signHome) write(settings string) {
	h.t.Helper()
	if !strings.Contains(settings, "app_url") { // where its links open
		settings = strings.Replace(settings, "{", `{"app_url":"http://links.example.org",`, 1)
	}
	if err := os.WriteFile(filepath.Join(h.s.conf, decypharrconf.Path), []byte(settings), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *signHome) settings() decypharrconf.Links {
	set, err := decypharrconf.ReadLinks(h.s.conf)
	if err != nil {
		h.t.Error(err)
	}
	return set
}

// round is one, after a while.
func (h *signHome) round(after time.Duration) signed {
	h.t.Helper()
	h.now = h.now.Add(after)
	did, _ := h.s.round(context.Background(), h.now)
	return did
}

// An old link is signed again, and only then is the check turned on; the other settings stay, and the record holds no
// secret.
func TestLinksAreSignedThenChecked(t *testing.T) {
	h := newSignHome(t, false)
	if did := h.round(0); !did.On || did.Again != 1 || did.Back || h.restarts != 1 || !h.settings().Checked {
		t.Fatalf("%+v, %d restarts", did, h.restarts)
	}
	conf, _ := os.ReadFile(filepath.Join(h.s.conf, decypharrconf.Path))
	if !strings.Contains(string(conf), "12345678901234567890") || !strings.Contains(string(conf), "8282") {
		t.Errorf("a setting was lost: %s", conf)
	}
	rec, _ := os.ReadFile(signPath(h.s.root))
	if strings.Contains(string(rec), "made-up") {
		t.Errorf("the record holds the secret: %s", rec)
	}
	reads := h.reads
	if h.round(time.Hour); h.reads != reads {
		t.Error("looked again within the day")
	}
	// The links check, and a new secret, each have it look at once.
	signAgain(h.s.root)
	h.files["/tv/A/2.strm"] = h.at("0000000000000003") + "old"
	if did := h.round(time.Hour); did.Again != 1 {
		t.Errorf("after the links check: %+v", did)
	}
	h.secret = "another"
	h.write(`{"enable_webdav_auth":true,"strm":{"secret":"another"}}`)
	if did := h.round(time.Minute); did.Again != 3 || h.restarts != 1 {
		t.Errorf("after a new secret: %+v, %d restarts", did, h.restarts)
	}
}

// Whatever isn't ready leaves it as it was, and it is done once that is.
func TestLinksStayUncheckedUntilReady(t *testing.T) {
	for name, c := range map[string]struct {
		not, ready func(h *signHome)
		wait       time.Duration
	}{
		"the drive is away":    {func(h *signHome) { h.away = true }, func(h *signHome) { h.away = false }, signRetry},
		"half the drive":       {func(h *signHome) { h.s.expect = 20 }, func(h *signHome) { h.s.expect = 2 }, signRetry},
		"no secret yet":        {func(h *signHome) { h.write(`{"strm":{}}`) }, func(h *signHome) { h.write(`{"strm":{"secret":"made-up"}}`) }, 0},
		"settings unreadable":  {func(h *signHome) { h.write(`{`) }, func(h *signHome) { h.write(`{"strm":{"secret":"made-up"}}`) }, 0},
		"something plays":      {func(h *signHome) { h.playing = true }, func(h *signHome) { h.playing = false }, signRetry},
		"Jellyfin is behind":   {func(h *signHome) { h.stuck = true }, func(h *signHome) { h.inJellyfin = nil }, signRetry},
		"Jellyfin isn't asked": {func(h *signHome) { h.noKey = true }, func(*signHome) {}, jellyfinUnasked},
		"one can't be signed": {func(h *signHome) { h.files["/tv/C/c.strm"] = "http://links.example.org/webdav/__all__/C/c.mkv" },
			func(h *signHome) { delete(h.files, "/tv/C/c.strm") }, signRetry},
		"cut off halfway": {func(h *signHome) {
			h.files["/tv/A/2.strm"] = h.at("0000000000000003") + "old"
			whole := h.s.write
			h.s.write = func(ctx context.Context, some []links.Resign) error {
				h.s.write = whole
				return errors.Join(whole(ctx, some[:1]), errors.New("cut off"))
			}
		}, func(*signHome) {}, signHeld},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSignHome(t, false)
			c.not(h)
			if did := h.round(0); did.On || h.restarts != 0 {
				t.Fatalf("turned on: %+v", did)
			}
			c.ready(h)
			if c.wait > time.Minute {
				if did := h.round(time.Minute); did.On {
					t.Fatal("tried again at once")
				}
			}
			if did := h.round(c.wait); !did.On || !h.settings().Checked {
				t.Fatalf("not turned on once ready: %+v", did)
			}
		})
	}
}

// What it waits for is kept, by a word and a count, and it looks less often the longer that takes.
func TestLinksSayWhatTheyWaitFor(t *testing.T) {
	for want, set := range map[string]func(h *signHome){
		"drive 0": func(h *signHome) { h.away = true },
		"write 1": func(h *signHome) {
			h.s.write = func(context.Context, []links.Resign) error { h.writes++; return errors.New("can't") }
		},
		"kind 1":     func(h *signHome) { h.files["/tv/C/c.strm"] = "http://links.example.org/webdav/__all__/C/c.mkv" },
		"jellyfin 1": func(h *signHome) { h.stuck = true },
		"jellyfin 0": func(h *signHome) { h.noKey = true },
		"playing 0":  func(h *signHome) { h.playing = true },
		"tomorrow 0": func(h *signHome) { h.broken = true },
	} {
		t.Run(want, func(t *testing.T) {
			h := newSignHome(t, false)
			set(h)
			h.round(0)
			said := func() string { r := loadSigned(h.s.root); return fmt.Sprint(r.Wait, " ", r.Left) }
			if said() != want {
				t.Fatalf("waits for %q, want %q", said(), want)
			}
			if raw, _ := os.ReadFile(signPath(h.s.root)); strings.Contains(string(raw), "/tv") || strings.Contains(string(raw), "/movies") {
				t.Errorf("the record names a link: %s", raw)
			}
			reads := h.reads
			for range 24 * 60 / 5 {
				h.round(5 * time.Minute)
			}
			most := 10 // twice in the first hour, then every 4 hours
			switch strings.Fields(want)[0] {
			case "write", "tomorrow": // once a day, each with a look before and after
				most = 2
			case "playing": // Jellyfin says so without it
				most = 0
			}
			if n := h.reads - reads; n > most || h.writes > 2 {
				t.Errorf("read the library %d times in a day, want at most %d; wrote %d times", n, most, h.writes)
			}
			if said() != want {
				t.Errorf("a day later it waits for %q", said())
			}
		})
	}
}

// A link that no longer plays turns it back, and it isn't tried again that day.
func TestLinksCheckIsTurnedBack(t *testing.T) {
	h := newSignHome(t, false)
	h.broken = true
	if did := h.round(0); did.On || !did.Back || h.restarts != 2 || h.settings().Checked {
		t.Fatalf("%+v, %d restarts, checked %t", did, h.restarts, h.settings().Checked)
	}
	h.broken = false
	if did := h.round(signHeld / 2); did.On || h.restarts != 2 {
		t.Error("tried again the same day")
	}
	if did := h.round(signHeld); !did.On {
		t.Errorf("not tried again the next day: %+v", did)
	}
}

// Decypharr not starting again, or the homelab cut off before it saw a link play, never leaves it on unproven.
func TestLinksCheckCutOff(t *testing.T) {
	h := newSignHome(t, false)
	h.failStart = true
	if did := h.round(0); !did.Back || h.settings().Checked {
		t.Fatalf("not started again: %+v", did)
	}
	for _, broken := range []bool{true, false} {
		h := newSignHome(t, true)
		h.broken = broken
		if err := (signRecord{Trying: true}).save(h.s.root); err != nil {
			t.Fatal(err)
		}
		if did := h.round(0); did.Back != broken || h.settings().Checked == broken {
			t.Errorf("cut off, links broken %t: %+v, checked %t", broken, did, h.settings().Checked)
		}
	}
}

// A Decypharr that doesn't really refuse an unsigned address isn't taken for protected.
func TestLinksCheckHasToRefuse(t *testing.T) {
	defer func(w, p time.Duration) { upWait, upPoll = w, p }(upWait, upPoll)
	upWait, upPoll = 20*time.Millisecond, time.Millisecond
	for name, answer := range map[string]http.HandlerFunc{
		"open":     func(http.ResponseWriter, *http.Request) {},
		"starting": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
		"list open": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/webdav/" {
				w.WriteHeader(http.StatusUnauthorized)
			}
		},
		"signed refused": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
	} {
		h, srv := newSignHome(t, true), httptest.NewServer(answer)
		h.s.base = srv.URL
		if h.s.proven(context.Background(), nil, nil) {
			t.Errorf("%s: taken for protected", name)
		}
		srv.Close()
	}
}

func TestJellyfinOldLinks(t *testing.T) {
	h := newSignHome(t, false)
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.URL.Query().Get("StartIndex") != "0" {
			_, _ = io.WriteString(w, `{"Items":[{"MediaSources":[{"Path":"`+h.files["/movies/B/b.strm"]+`"}]}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"Items":[{"MediaSources":[{"Path":"`+h.files["/tv/A/1.strm"]+`"},{"Path":"/m/movies/a.mkv"},{"Path":"`+own("https://stream.example.com")+`"}]}`+strings.Repeat(`,{}`, jellyfinPage-1)+`]}`)
	}))
	defer srv.Close()
	n, err := (jellyfin{port: srv.URL[strings.LastIndex(srv.URL, ":")+1:], key: "k"}).oldLinks(context.Background(), h.secret, links.Own{Signed: func(a string) bool { return stream.Signed(a, playsWith) }})
	if err != nil || n != 1 || asked != 2 {
		t.Errorf("%d old in %d pages, %v; want 1 in 2", n, asked, err)
	}
}
