package sitelogo

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// A 1×1 PNG.
var onePixel = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82")

// Logo.dev, opt-in: only the website's name goes, with
// the household's key; the key is never in what comes back, nor in an error.
func TestFromLogoDev(t *testing.T) {
	const key = "pk_secret123"
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String())
		switch r.URL.Path {
		case "/netflix.com":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(onePixel)
		case "/text.example":
			_, _ = w.Write([]byte("<html>not an image</html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	prevURL, prevClient := LogoDevURL, logoDevClient
	t.Cleanup(func() { LogoDevURL, logoDevClient = prevURL, prevClient })
	LogoDevURL, logoDevClient = srv.URL+"/", func() *http.Client { return srv.Client() }
	ctx := context.Background()

	if _, err := FromLogoDev(ctx, "netflix.com", "  "); err == nil || len(asked) != 0 {
		t.Fatalf("without a key it asked Logo.dev (%v, %v)", asked, err)
	}
	l, err := FromLogoDev(ctx, "https://www.netflix.com/browse?profile=Sam", key)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(l.Image, "data:image/png;base64,") || l.From != "Logo.dev (netflix.com)" {
		t.Fatalf("got %+v", l)
	}
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "/netflix.com?") || strings.Contains(asked[0], "browse") || strings.Contains(asked[0], "Sam") ||
		!strings.Contains(asked[0], "token="+key) || !strings.Contains(asked[0], "fallback=404") {
		t.Fatalf("asked %v: only the site's name, with the key", asked)
	}
	for _, site := range []string{"unknown.example", "text.example"} {
		_, err := FromLogoDev(ctx, site, key)
		if err == nil || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "token") {
			t.Errorf("%s: %v", site, err)
		}
	}
	if _, err := FromLogoDev(ctx, "printer.local", key); err == nil {
		t.Error("a name on the home network went to Logo.dev")
	}
}

// A round of asking (each name looked up once and kept):
// a logo or Logo.dev's none is asked for good; no answer, a stand-in while
// Logo.dev fetches, or a 500 waits for the next round; a refused key or a
// request to wait stops the round. Only a website's or a shop's name goes.
func TestLookUp(t *testing.T) {
	const key = "pk_secret123"
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.EscapedPath()+"?"+r.URL.RawQuery)
		switch r.URL.EscapedPath() {
		case "/name/Publix", "/costco.com", "/name/AT%26T", "/name/Blue%20Bottle%20Coffee", "/name/Wawa":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(onePixel)
		case "/name/Pending":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write(onePixel)
		case "/name/Broken":
			w.WriteHeader(http.StatusInternalServerError)
		case "/name/Busy":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/name/Refused":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	prevURL, prevClient := LogoDevURL, logoDevClient
	t.Cleanup(func() { LogoDevURL, logoDevClient = prevURL, prevClient })
	LogoDevURL, logoDevClient = srv.URL+"/", func() *http.Client { return srv.Client() }
	ctx := context.Background()

	if got := LookUp(ctx, " ", []Ask{{Key: "name:publix", Name: "Publix"}}); len(asked) != 0 || got.Found != nil || got.Asked != nil {
		t.Fatalf("without a key: asked %v, got %+v", asked, got)
	}
	got := LookUp(ctx, key, []Ask{
		{Key: "name:publix", Name: "Publix"},
		{Key: "costco", Name: "Costco", Site: "https://www.costco.com/warehouse"},
		{Key: "name:publix", Name: "Publix"},
		{Key: "name:mom", Name: "Mom"},
		{Key: "name:at and t", Name: "AT&T"},
		{Key: "name:blue bottle coffee", Name: "  Blue   Bottle Coffee "},
		{Key: "name:wawa store", Name: "Wawa Store"},
		{Key: "name:corner coffee", Name: "Corner Coffee"},
		{Key: "name:pending", Name: "Pending"},
		{Key: "name:broken", Name: "Broken"},
		{Key: "name:1234", Name: "1234"},
		{Key: "name:long", Name: strings.Repeat("Sq ", 30)},
		{Key: "printer", Name: "Printer", Site: "printer.local"},
		{Key: "", Name: "No key"},
		{Key: "name:busy", Name: "Busy"},
		{Key: "name:after", Name: "After"},
	})
	for _, k := range []string{"name:publix", "costco", "name:at and t", "name:blue bottle coffee", "name:wawa store"} {
		if !strings.HasPrefix(got.Found[k], "data:image/png;base64,") {
			t.Errorf("%s: no logo kept (%+v)", k, got.Found)
		}
	}
	if len(got.Found) != 5 {
		t.Errorf("found %v", got.Found)
	}
	want := "name:publix costco name:mom name:at and t name:blue bottle coffee name:wawa store name:corner coffee name:1234 name:long printer"
	if s := strings.Join(got.Asked, " "); s != want {
		t.Errorf("asked for good %q, want %q (a stand-in, a 500 and the rest after a wait are asked again)", s, want)
	}
	if !strings.Contains(got.Stopped, "wait") || strings.Contains(got.Stopped, key) {
		t.Errorf("stopped %q", got.Stopped)
	}
	paths := []string{}
	for _, a := range asked {
		path, q, _ := strings.Cut(a, "?")
		paths = append(paths, path)
		v, _ := url.ParseQuery(q)
		if v.Get("token") != key || v.Get("size") != "72" || v.Get("retina") != "true" || v.Get("fallback") != "404" || v.Get("format") != "png" || len(v) != 5 {
			t.Errorf("asked %s: only the key and how the logo is drawn go", a)
		}
	}
	if s := strings.Join(paths, " "); s != "/name/Publix /costco.com /name/Mom /name/AT%26T /name/Blue%20Bottle%20Coffee /name/Wawa%20Store /name/Wawa /name/Corner%20Coffee /name/Pending /name/Broken /name/Busy" {
		t.Errorf("asked %s", s)
	}

	asked = nil
	if got := LookUp(ctx, key, []Ask{{Key: "name:refused", Name: "Refused"}, {Key: "name:publix", Name: "Publix"}}); len(asked) != 1 || got.Asked != nil || !strings.Contains(got.Stopped, "refused the key") || strings.Contains(got.Stopped, key) {
		t.Errorf("a refused key: asked %v, got %+v", asked, got)
	}

	asked = nil
	many := []Ask{}
	for i := range MaxAsks + 5 {
		many = append(many, Ask{Key: fmt.Sprint("name:shop", i), Name: fmt.Sprint("Shop", i)})
	}
	if got := LookUp(ctx, key, many); len(asked) != MaxAsks || len(got.Asked) != MaxAsks {
		t.Errorf("one round asked %d (%d kept), want at most %d", len(asked), len(got.Asked), MaxAsks)
	}
}

// A logo asked by its website keeps saying where it came from, and a key
// Logo.dev refuses says so, without the key.
func TestFromLogoDevRefusedKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer srv.Close()
	prevURL, prevClient := LogoDevURL, logoDevClient
	t.Cleanup(func() { LogoDevURL, logoDevClient = prevURL, prevClient })
	LogoDevURL, logoDevClient = srv.URL+"/", func() *http.Client { return srv.Client() }
	_, err := FromLogoDev(context.Background(), "netflix.com", "pk_secret123")
	if err == nil || !strings.Contains(err.Error(), "refused the key") || strings.Contains(err.Error(), "pk_secret123") {
		t.Errorf("got %v", err)
	}
}
