package linkscmd

import (
	"bytes"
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

	theirs map[string]string // the link files Decypharr keeps of its own
	unread error
	closed bool // the player opens nothing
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
	h.s.own = links.Own{Address: film(func(r *http.Request) bool { return !h.closed && stream.Signed("http://x"+r.URL.String(), playsWith) }),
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
	return mover{signer: h.s, secret: playsWith, files: func(context.Context, string) (map[string]int64, error) { return h.has, nil },
		theirs: func(context.Context) (map[string]string, error) { return h.theirs, h.unread }}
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

// With the record of it lost, the way back is Decypharr's own link file for that film, and no other's.
func TestTheWayBackIsFoundAgain(t *testing.T) {
	h := newOneHome(t)
	was := maps.Clone(h.files)
	if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(playedPath(h.s.root)); err != nil {
		t.Fatal(err)
	}
	other := func(hash, id, name string) string {
		return "http://links.example.org/stream/" + strings.Repeat(hash, 40) + "/" + id + "/" + name + "?s=old"
	}
	h.theirs = map[string]string{
		"/downloads/strm/Heat/Heat.strm":    was[heat],
		"/downloads/strm/Again/Heat.strm":   was[heat], // the same file, listed twice
		"/downloads/strm/Heat/Sample.strm":  other("a", "0000000000000002", "Sample.mkv"),
		"/downloads/strm/Heat 2/Heat.strm":  other("b", "0000000000000003", "Heat.mkv"),
		"/downloads/strm/Ours/Heat.strm":    h.files[heat],
		"/downloads/strm/Notes/readme.strm": "https://example.org/other",
	}
	if err := h.cmd.backWith(t.Context(), h.mover(), "heat", true); err != nil || !maps.Equal(was, h.files) {
		t.Errorf("back: %v, %v", err, h.files)
	}

	// Two files of that name there: which one it was can't be told.
	if err := h.cmd.moveWith(t.Context(), h.mover(), "heat", true); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(playedPath(h.s.root))
	h.theirs["/downloads/strm/Heat/Extras/Heat.strm"] = other("a", "0000000000000004", "Heat.mkv")
	now := h.files[heat]
	if err := h.cmd.backWith(t.Context(), h.mover(), "heat", true); err == nil || h.files[heat] != now {
		t.Errorf("a guess: %v, %s", err, h.files[heat])
	}
}

// The app finds a film by a few words, then gives its whole path, which names that link alone. With no words: the ones to
// take back.
func TestFilmsAreFoundByName(t *testing.T) {
	h := newOneHome(t)
	longer := "/movies/Heat (1995)/Heat (1995).strm.old/Heat (1995) again.strm"
	h.files[longer] = h.files[heat]
	for i := range filmsAtMost + 1 {
		h.files[fmt.Sprintf("/movies/Many/Many %02d.strm", i)] = h.files[ronin]
	}
	names := func(words string) (string, int) {
		t.Helper()
		d, err := h.mover().films(t.Context(), words)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, f := range d.Films {
			out = append(out, fmt.Sprint(f.Name, f.Own))
		}
		return strings.Join(out, "|"), d.More
	}
	if got, _ := names(" HEAT "); got != "Heat (1995)false|Heat (1995) againfalse" {
		t.Error(got)
	}
	if got, more := names("many"); strings.Count(got, "|") != filmsAtMost-1 || more != 1 {
		t.Errorf("%s, %d more", got, more)
	}
	if got, _ := names(""); got != "" {
		t.Errorf("none moved yet: %s", got)
	}
	if err := h.cmd.moveWith(t.Context(), h.mover(), heat, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := names(""); got != "Heat (1995)true" {
		t.Errorf("to take back: %s", got)
	}
	if !strings.Contains(h.out.String(), "skip ahead twice") {
		t.Errorf("no word of how to check it: %s", h.out)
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
		"Decypharr doesn't play it any more":     func(h *oneHome) { h.lost = true },
		"is lost, and Decypharr doesn't have it": func(h *oneHome) { _ = os.Remove(playedPath(h.s.root)) },
		"own links can't be read now": func(h *oneHome) {
			_ = os.Remove(playedPath(h.s.root))
			h.unread = errors.New("the drive is away")
		},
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
