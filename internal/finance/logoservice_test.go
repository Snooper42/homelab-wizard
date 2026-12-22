package finance

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

// What the logo service found is kept in the plan as read now, not as the
// page had it: a change saved meanwhile stays; an image the household has
// is never replaced; every key asked is kept once, so it isn't asked again.
func TestKeepLogos(t *testing.T) {
	path := filepath.Join(t.TempDir(), "finance.json")
	mine, found := pngURL(t, 96, 96), pngURL(t, 64, 64)
	p := household()
	p.Logos = map[string]string{"chase": mine}
	p.LogosAsked = []string{"name:mom"}
	if _, err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	// Another device saves after the page read the plan.
	q, _ := Load(path)
	q.Cushion = 777
	if _, err := Save(path, q); err != nil {
		t.Fatal(err)
	}

	got, err := KeepLogos(path, map[string]string{"chase": found, "name:publix": found, "name:bad": "javascript:alert(1)", " ": found},
		[]string{"chase", "name:publix", "name:bad", "name:mom", "name:blue bottle", ""})
	if err != nil {
		t.Fatal(err)
	}
	back, _ := Load(path)
	for _, x := range []Plan{got, back} {
		if x.Cushion != 777 {
			t.Errorf("the change saved meanwhile was lost: cushion %v", x.Cushion)
		}
		if x.Logos["chase"] != mine || x.Logos["name:publix"] != found || len(x.Logos) != 2 {
			t.Errorf("logos %v", keys(x.Logos))
		}
		if s := strings.Join(x.LogosAsked, "|"); s != "name:mom|name:publix|name:bad|name:blue bottle" {
			t.Errorf("asked %q: the household's own image is not the service's", s)
		}
		if s := strings.Join(x.LogosTried, "|"); s != "chase|name:publix|name:bad|name:mom|name:blue bottle" {
			t.Errorf("tried %q", s)
		}
	}

	// Nothing new: nothing written.
	before, _ := Load(path)
	again, err := KeepLogos(path, map[string]string{"name:publix": mine}, []string{"name:mom"})
	if err != nil || again.Rev != before.Rev {
		t.Errorf("saved with nothing new (%v)", err)
	}
	if back, _ := Load(path); back.Logos["name:publix"] != found {
		t.Error("a logo already kept was replaced")
	}
}

// LogosAsked keeps each key once, no blank, and the newest MaxLogosAsked.
func TestKeptAsked(t *testing.T) {
	if got := keptAsked([]string{" a ", "", "b", "a", strings.Repeat("x", 201)}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("got %q", got)
	}
	many := make([]string, MaxLogosAsked+3)
	for i := range many {
		many[i] = "k" + strings.Repeat("1", i%7) + string(rune('a'+i%26)) + string(rune(0x100+i))
	}
	got := keptAsked(many)
	if len(got) != MaxLogosAsked || got[0] != many[3] {
		t.Errorf("kept %d from %q", len(got), got[0])
	}
	if keptAsked(nil) != nil {
		t.Error("none should be nil")
	}
}

// halves is a picture n pixels square: its left half one colour, its right
// the other.
func halves(t *testing.T, n int, left, right color.Color) string {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			if x < n/2 {
				m.Set(x, y, left)
			} else {
				m.Set(x, y, right)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// Logos the service gave small are asked for once more, and only the same
// picture drawn finer takes their place: one changed by hand since stays, as
// does one the service was never asked for. A name it didn't know gets its
// second try. After that, nothing is asked again.
func TestFindLogosAgain(t *testing.T) {
	red, blue := color.RGBA{200, 20, 30, 255}, color.RGBA{10, 60, 200, 255}
	fine := halves(t, 144, red, blue)
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(fine, "data:image/png;base64,"))
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path == "/name/Unknown" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(raw)
	}))
	defer srv.Close()
	prevURL, prevPublic := sitelogo.LogoDevURL, sitelogo.Public
	t.Cleanup(func() { sitelogo.LogoDevURL, sitelogo.Public = prevURL, prevPublic })
	sitelogo.LogoDevURL, sitelogo.Public = srv.URL+"/", func(net.IP) bool { return true }

	root := t.TempDir()
	small, byHand, mine, sharp := halves(t, 96, red, blue), halves(t, 96, blue, red), halves(t, 64, red, blue), halves(t, 128, blue, blue)
	p := household()
	p.Logos = map[string]string{"name:small": small, "name:changed": byHand, "name:mine": mine, "name:sharp": sharp}
	p.LogosAsked = []string{"name:small", "name:changed", "name:sharp", "name:missed", "name:unknown"}
	if _, err := Save(Path(root), p); err != nil {
		t.Fatal(err)
	}
	var asks []sitelogo.Ask
	for _, n := range []string{"Small", "Changed", "Mine", "Sharp", "Missed", "Unknown"} {
		asks = append(asks, sitelogo.Ask{Key: "name:" + strings.ToLower(n), Name: n})
	}
	if _, stopped, err := FindLogos(context.Background(), root, "pk_test", asks); err != nil || stopped != "" {
		t.Fatal(stopped, err)
	}
	if s := strings.Join(asked, " "); s != "/name/Small /name/Changed /name/Missed /name/Unknown" {
		t.Errorf("asked %s", s)
	}
	back, _ := Load(Path(root))
	for k, want := range map[string]string{"name:small": fine, "name:changed": byHand, "name:mine": mine, "name:sharp": sharp, "name:missed": fine, "name:unknown": ""} {
		if back.Logos[k] != want {
			t.Errorf("%s is not the image it should be", k)
		}
	}
	asked = nil
	if v, _, err := FindLogos(context.Background(), root, "pk_test", append(asks[:2:2], asks[3:]...)); v != nil || err != nil || asked != nil {
		t.Errorf("asked again: %v (%v)", asked, err)
	}
}
