package linkscmd

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/stream"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

const (
	heat  = "/movies/Heat (1995)/Heat (1995).strm"
	ronin = "/movies/Ronin (1998)/Ronin (1998).strm"
)

// oneHome is a homelab with Decypharr and its own player, each playing its own links alone.
type oneHome struct {
	*signHome
	cmd  *Cmd
	out  *bytes.Buffer
	has  map[string]int64 // what TorBox has in the release
	sent string           // what the player sends of it
	lost bool             // Decypharr has let the release go
}

func newOneHome(t *testing.T) *oneHome {
	t.Helper()
	h := &oneHome{signHome: newSignHome(t, true), out: &bytes.Buffer{}, has: map[string]int64{"Heat (1995)/Heat.mkv": 6, "Heat (1995)/Sample.mkv": 1}, sent: "a film"}
	film := func(ok func(r *http.Request) bool) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !ok(r) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "video/x-matroska")
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(h.sent))
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	h.s.base = film(func(r *http.Request) bool {
		_, how := links.Sign("http://x"+r.URL.String(), h.secret)
		return how == links.Right && !h.lost
	})
	h.s.own = links.Own{Address: film(func(r *http.Request) bool { return stream.Signed("http://x"+r.URL.String(), playsWith) }),
		Signed: func(a string) bool { return stream.Signed(a, playsWith) }}
	h.files = map[string]string{heat: h.decypharrs("http://links.example.org"), ronin: h.decypharrs("http://links.example.org")}
	root, _ := clitest.RepoCopy(t)
	lab, err := cli.New(&ui.UI{Out: h.out}, root)
	if err != nil {
		t.Fatal(err)
	}
	h.cmd, h.s.root = &Cmd{Homelab: lab}, root
	return h
}

func (h *oneHome) decypharrs(base string) string {
	s, _ := links.Sign(base+"/stream/"+strings.Repeat("a", 40)+"/0000000000000001/Heat.mkv", h.secret)
	return s
}

func (h *oneHome) mover() mover {
	return mover{signer: h.s, secret: playsWith, files: func(context.Context, string) (map[string]int64, error) { return h.has, nil }}
}

// One film goes to the homelab's own player, and back to what it was. No other link changes, and nothing kept can play it.
func TestOneFilmGoesAndComesBack(t *testing.T) {
	h := newOneHome(t)
	was := maps.Clone(h.files)
	if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", false); !errors.Is(err, cli.ErrPreview) || !maps.Equal(was, h.files) {
		t.Fatalf("a preview: %v, %v", err, h.files)
	}
	if _, err := os.Stat(playedPath(h.s.root)); err == nil {
		t.Error("a preview kept something")
	}
	if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil {
		t.Fatal(err)
	}
	want := stream.Address(h.s.own.Address, strings.Repeat("a", 40), "Heat (1995)/Heat.mkv", playsWith)
	if h.files[heat] != want || h.files[ronin] != was[ronin] || h.inJellyfin[heat] != want {
		t.Fatalf("moved: %v", h.files)
	}
	// What reads the library by its releases reads it as before.
	if l := links.ParseLibrary([]byte(heat + "\t" + want)); len(l) != 1 || l[0].Hash != strings.Repeat("a", 40) || l[0].Name != "Heat.mkv" {
		t.Errorf("the library reads it as %+v", l)
	}
	kept, _ := os.ReadFile(playedPath(h.s.root))
	_, sig, _ := strings.Cut(was[heat], "s=")
	for _, secret := range []string{sig, h.secret, playsWith} {
		if strings.Contains(string(kept)+h.out.String(), secret) {
			t.Errorf("a secret or a signature was kept or printed: %s\n%s", kept, h.out)
		}
	}
	writes := h.writes
	if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil || h.writes != writes {
		t.Errorf("again: %v, %d writes more", err, h.writes-writes)
	}

	// A new domain and a new secret of Decypharr's in between: it goes back to what plays today.
	h.secret = "another"
	h.write(`{"app_url":"http://links.new.example.org","enable_webdav_auth":true,"strm":{"secret":"another"}}`)
	if err := h.cmd.backWith(t.Context(), h.mover(), "heat", false); !errors.Is(err, cli.ErrPreview) || h.files[heat] != want {
		t.Errorf("a preview of going back: %v", err)
	}
	if err := h.cmd.backWith(t.Context(), h.mover(), "heat", true); err != nil || h.files[heat] != h.decypharrs("http://links.new.example.org") {
		t.Errorf("back: %v, %s", err, h.files[heat])
	}
	writes = h.writes
	if err := h.cmd.backWith(t.Context(), h.mover(), "heat", true); err != nil || h.writes != writes {
		t.Errorf("back again: %v, %d writes more", err, h.writes-writes)
	}
}

// There and back, every link is to the letter what it was.
func TestThereAndBackEndsWithTheSameLink(t *testing.T) {
	h := newOneHome(t)
	was := maps.Clone(h.files)
	for range 2 { // and again
		if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil || h.files[heat] == was[heat] {
			t.Fatalf("there: %v, %s", err, h.files[heat])
		}
		if err := h.cmd.backWith(t.Context(), h.mover(), "heat", true); err != nil || !maps.Equal(was, h.files) {
			t.Fatalf("back: %v, %v; want %v", err, h.files, was)
		}
	}
}

// plays is whether a link opens where it points: at Decypharr, or at the homelab's own player.
func (h *oneHome) plays(line string) bool {
	base := h.s.base
	if h.s.own.Has(line) {
		base = h.s.own.Address
	}
	v, err := links.Probe(context.Background(), nil, base, line)
	return err == nil && v.Size == 6
}

// Ended at any point of the way, in either direction, the film plays where its link points, and both ways go on working.
func TestAMoveCutShortLeavesTheFilmPlayable(t *testing.T) {
	for at, cut := range map[string]func(m *mover, end func()){
		"before the link is written": func(m *mover, end func()) {
			m.write = func(ctx context.Context, _ []links.Resign) error { end(); return ctx.Err() }
		},
		"once it is written": func(m *mover, end func()) {
			write := m.write
			m.write = func(ctx context.Context, some []links.Resign) error { err := write(ctx, some); end(); return err }
		},
		"before Jellyfin is told": func(m *mover, end func()) {
			m.tell = func(ctx context.Context, _ []string) error { end(); return ctx.Err() }
		},
	} {
		for _, way := range []string{"there", "back"} {
			t.Run(way+", "+at, func(t *testing.T) {
				h := newOneHome(t)
				was := maps.Clone(h.files)
				goes := h.cmd.moveWith
				if way == "back" {
					if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil {
						t.Fatal(err)
					}
					goes = h.cmd.backWith
				}
				ctx, end := context.WithCancel(t.Context())
				defer end()
				m, read := h.mover(), h.s.read
				m.read = func(ctx context.Context) ([]byte, error) { // as the real one: nothing once it is ended
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					return read(ctx)
				}
				cut(&m, end)
				_ = goes(ctx, m, "heat", true)
				if ctx.Err() == nil {
					t.Fatal("it wasn't cut short")
				}
				if !h.plays(h.files[heat]) || h.files[ronin] != was[ronin] {
					t.Errorf("left as %v", h.files)
				}
				if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil || !h.plays(h.files[heat]) {
					t.Errorf("there, afterwards: %v", err)
				}
				if err := h.cmd.backWith(t.Context(), h.mover(), "heat", true); err != nil || !maps.Equal(was, h.files) {
					t.Errorf("back, afterwards: %v, %v", err, h.files)
				}
			})
		}
	}
}

// Whatever isn't sure leaves the link as it was, and says why.
func TestAFilmThatIsNotSureStays(t *testing.T) {
	for says, not := range map[string]func(h *oneHome, m *mover){
		"2 links are called that": func(h *oneHome, _ *mover) { h.files["/movies/Heat 2/Heat 2.strm"] = h.files[heat] },
		"not that file":           func(h *oneHome, _ *mover) { h.has = map[string]int64{"x/Other.mkv": 6} },
		"two files of that name":  func(h *oneHome, _ *mover) { h.has["Extras/Heat.mkv"] = 6 },
		"TorBox is away": func(_ *oneHome, m *mover) {
			m.files = func(context.Context, string) (map[string]int64, error) { return nil, errors.New("TorBox is away") }
		},
		"doesn't open at the homelab": func(h *oneHome, _ *mover) { h.sent = "half" },
		"address the homelab doesn't know": func(h *oneHome, _ *mover) {
			h.files[heat] = "https://friend.example.org/stream/" + strings.Repeat("a", 40) + "/1/Heat.mkv?s=theirs"
		},
		"the drive is away":   func(h *oneHome, _ *mover) { h.away = true },
		"couldn't be written": func(_ *oneHome, m *mover) { m.write = func(context.Context, []links.Resign) error { return nil } },
		"played at Decypharr can't be read": func(h *oneHome, _ *mover) {
			_ = os.MkdirAll(h.s.root+"/data", 0o755)
			_ = os.WriteFile(playedPath(h.s.root), []byte("{half"), 0o600)
		},
	} {
		t.Run(says, func(t *testing.T) {
			h := newOneHome(t)
			m := h.mover()
			not(h, &m)
			was := maps.Clone(h.files)
			if err := h.cmd.moveWith(t.Context(), m, "heat", true); err == nil || !strings.Contains(err.Error(), says) || !maps.Equal(was, h.files) {
				t.Errorf("%v: %v", err, h.files)
			}
		})
	}
	for says, not := range map[string]func(h *oneHome){
		"Decypharr doesn't play it any more": func(h *oneHome) { h.lost = true },
		"isn't known any more":               func(h *oneHome) { _ = os.Remove(playedPath(h.s.root)) },
	} {
		t.Run("back, "+says, func(t *testing.T) {
			h := newOneHome(t)
			if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil {
				t.Fatal(err)
			}
			not(h)
			now := h.files[heat]
			if err := h.cmd.backWith(t.Context(), h.mover(), "heat", true); err == nil || !strings.Contains(err.Error(), says) || h.files[heat] != now {
				t.Errorf("%v: %s", err, h.files[heat])
			}
		})
	}
}

// Off, no link goes to the player.
func TestNoLinkGoesWhereNothingPlays(t *testing.T) {
	h := newOneHome(t)
	if err := h.cmd.Links(t.Context(), []string{"stream", "--move", "heat", "--apply"}); err == nil || !strings.Contains(err.Error(), "is off") {
		t.Errorf("off: %v", err)
	}
	if err := h.cmd.Links(t.Context(), []string{"stream", "--move", "heat", "--back", "heat"}); err == nil || !strings.Contains(err.Error(), "at a time") {
		t.Errorf("both: %v", err)
	}
}
