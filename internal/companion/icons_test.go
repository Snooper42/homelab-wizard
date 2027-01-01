package companion

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Snooper42/homelab-wizard/web"
)

// Added to the Home Screen, the companion has an icon a phone will take:
// the iPhone's apple-touch-icon and the manifest's are PNGs that are there,
// at the size they say, with no transparent corner (an iPhone fills one with
// black), and one is maskable for Android's shapes.
func TestHomeScreenIcons(t *testing.T) {
	files := web.Files()
	opaque := func(name string, want int) {
		t.Helper()
		f, err := files.Open(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b := img.Bounds(); b.Dx() != want || b.Dy() != want {
			t.Errorf("%s is %dx%d, not %dx%d", name, b.Dx(), b.Dy(), want, want)
		}
		b := img.Bounds()
		for _, p := range []image.Point{b.Min, {b.Max.X - 1, b.Min.Y}, {b.Min.X, b.Max.Y - 1}, {b.Max.X - 1, b.Max.Y - 1}} {
			if _, _, _, a := img.At(p.X, p.Y).RGBA(); a != 0xffff {
				t.Errorf("%s: its corner %v is not opaque", name, p)
			}
		}
	}

	page := string(Page([]byte(`<html lang="en"><head></head><body><script src="app.js"></script></body></html>`), "darwin"))
	if !strings.Contains(page, `<link rel="apple-touch-icon" sizes="180x180" href="icon-180.png" data-dark="icon-180-dark.png">`) {
		t.Errorf("no PNG apple-touch-icon:\n%s", page)
	}
	for _, want := range []string{`content="#f5f5f7" media="(prefers-color-scheme: light)"`, `content="#0d0d0f" media="(prefers-color-scheme: dark)"`} {
		if !strings.Contains(page, want) {
			t.Errorf("no theme colour %s", want)
		}
	}
	if !strings.Contains(page, `class="companion" data-host-os="darwin"`) {
		t.Errorf("the page isn't marked with the homelab's own system:\n%s", page)
	}
	// The bar above the page is painted in the page's own colour, as the styles have it.
	css := ""
	for _, name := range []string{"01-shared.css", "05-shared.css"} {
		b, err := os.ReadFile("../../web/src/styles/" + name)
		if err != nil {
			t.Fatal(err)
		}
		css += string(b)
	}
	for _, want := range []string{"html.os-mac { --bg:" + barLight("darwin"), "html.os-windows { --bg:" + barLight("windows"), "html.os-linux { --bg:" + barLight("linux"), "--fin-night:" + barDark + ";", "\n  --bg:" + barLight("") + ";"} {
		if !strings.Contains(css, want) {
			t.Errorf("the page isn't in the bar's colour: no %q in the styles", want)
		}
	}
	opaque("icon-180.png", 180)
	opaque("icon-180-dark.png", 180)

	rec := httptest.NewRecorder()
	manifest(rec, httptest.NewRequest("GET", "/manifest.webmanifest", nil))
	var m struct {
		Background string              `json:"background_color"`
		Icons      []map[string]string `json:"icons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.Background != splashLight {
		t.Errorf("the splash is %s, not the app's background", m.Background)
	}
	maskable := false
	for _, ic := range m.Icons {
		if _, err := fs.Stat(files, ic["src"]); err != nil {
			t.Errorf("the manifest names %s, which is not there", ic["src"])
			continue
		}
		if ic["type"] != "image/png" {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(ic["sizes"], "%dx", &n); err != nil {
			t.Errorf("%s: sizes %q", ic["src"], ic["sizes"])
			continue
		}
		opaque(ic["src"], n)
		maskable = maskable || (ic["purpose"] == "maskable" && n >= 512)
	}
	if !maskable {
		t.Error("no maskable icon of 512 or more")
	}
}

// A browser's tab shows the logo, not the address's first letter: the page
// names it, and it's where a browser looks by itself, on a device not paired
// yet too. See-through at its corners, so it sits on a light tab and a dark one.
func TestTabIcon(t *testing.T) {
	page := string(Page([]byte(`<html lang="en"><head></head></html>`), "darwin"))
	if n := strings.Count(page, `rel="icon"`); n != 2 || !strings.Contains(page, `<link rel="icon" type="image/x-icon" sizes="16x16 32x32 48x48" href="favicon.ico">`) || !strings.Contains(page, `<link rel="icon" type="image/png" sizes="96x96" href="favicon.png">`) {
		t.Errorf("the page names %d tab icons:\n%s", n, page)
	}
	srv := httptest.NewServer((&Server{Files: web.Files()}).Handler())
	defer srv.Close()
	get := func(path, kind string) []byte {
		t.Helper()
		res, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil || res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != kind {
			t.Fatalf("%s: %s, %s (%v)", path, res.Status, res.Header.Get("Content-Type"), err)
		}
		return body
	}
	shield := func(what string, body []byte, size int) {
		t.Helper()
		img, err := png.Decode(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
			t.Errorf("%s is %v, not %dx%d", what, b, size, size)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("%s: its corner is not see-through", what)
		}
		if _, _, _, a := img.At(size/2, size*20/96).RGBA(); a != 0xffff {
			t.Errorf("%s: no shield in it", what)
		}
	}
	shield("/favicon.png", get("/favicon.png", "image/png"), 96)
	// A real .ico, not a PNG by that name: Safari takes one first, and kept
	// drawing a letter (the owner's iPad, Dec 24).
	ico := get("/favicon.ico", "image/x-icon")
	le := binary.LittleEndian
	if len(ico) < 6+3*16 || le.Uint16(ico) != 0 || le.Uint16(ico[2:]) != 1 || le.Uint16(ico[4:]) != 3 {
		t.Fatalf("/favicon.ico is no .ico of three pictures: % x", ico[:min(len(ico), 6)])
	}
	for i, size := range []int{16, 32, 48} {
		e := ico[6+16*i:]
		from, n := int(le.Uint32(e[12:])), int(le.Uint32(e[8:]))
		if int(e[0]) != size || int(e[1]) != size || from+n > len(ico) {
			t.Fatalf("/favicon.ico: picture %d says %dx%d, %d bytes at %d of %d", i, e[0], e[1], n, from, len(ico))
		}
		shield(fmt.Sprintf("/favicon.ico at %d", size), ico[from:from+n], size)
	}
	// Where Safari looks for the larger one by itself.
	touch := get("/icon-180.png", "image/png")
	for _, path := range []string{"/apple-touch-icon.png", "/apple-touch-icon-precomposed.png"} {
		if !bytes.Equal(get(path, "image/png"), touch) {
			t.Errorf("%s is not the Home Screen's icon", path)
		}
	}
}

// Safari doesn't ask again for an icon it once found missing: the page's icons
// have an address of their picture's own, which answers, and which a new
// picture changes.
func TestIconsHaveTheirPicturesAddress(t *testing.T) {
	icons := regexp.MustCompile(`="((?:favicon\.ico|favicon\.png|icon-180(?:-dark)?\.png)\?v=[0-9a-f]{8})"`)
	named := func(s *Server) []string {
		rec := httptest.NewRecorder()
		s.files(rec, httptest.NewRequest("GET", "/", nil))
		out := []string{}
		for _, m := range icons.FindAllStringSubmatch(rec.Body.String(), -1) {
			out = append(out, m[1])
		}
		return out
	}
	s := &Server{Files: web.Files()}
	now := named(s)
	if len(now) != 4 {
		t.Fatalf("the page's icons are %q, not the tab's two and the Home Screen's light and dark", now)
	}
	for _, path := range now {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/"+path, nil)
		req.RemoteAddr = "127.0.0.1:5000"
		s.Handler().ServeHTTP(rec, req)
		if want := map[bool]string{true: "image/x-icon", false: "image/png"}[strings.HasPrefix(path, "favicon.ico")]; rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != want {
			t.Errorf("%s: %d, %s", path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	index, err := fs.ReadFile(web.Files(), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	other := named(&Server{Files: fstest.MapFS{"index.html": {Data: index}, "favicon.ico": {Data: []byte("a third")}, "favicon.png": {Data: []byte("another")}, "icon-180.png": {Data: []byte("picture")}, "icon-180-dark.png": {Data: []byte("night")}}})
	if len(other) != 4 || other[0] == now[0] || other[1] == now[1] || other[2] == now[2] || other[3] == now[3] {
		t.Errorf("another picture has the same address: %q and %q", now, other)
	}
}

// An app's logo is kept a day by the phone, so a visit doesn't ask for every
// one again; the page's own files are still asked for each time, so an update
// shows at once.
func TestLogosAreKept(t *testing.T) {
	s := &Server{Files: web.Files()}
	for path, want := range map[string]string{"/applogos/192/pocket-id.png": "max-age=86400", "/applogos/pocket-id.png": "max-age=86400", "/companion.js": "no-cache"} {
		rec := httptest.NewRecorder()
		s.files(rec, httptest.NewRequest("GET", path, nil))
		if got := rec.Header().Get("Cache-Control"); rec.Code != http.StatusOK || got != want {
			t.Errorf("%s: %d, Cache-Control %q, not %q", path, rec.Code, got, want)
		}
	}
	rec := httptest.NewRecorder()
	s.files(rec, httptest.NewRequest("GET", "/applogos/none.png", nil))
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Header().Get("Cache-Control"), "max-age") {
		t.Errorf("a logo that isn't there: %d, kept %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}
