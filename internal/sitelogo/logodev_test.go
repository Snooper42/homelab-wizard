package sitelogo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A 1×1 PNG.
var onePixel = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82")

// Logo.dev, opt-in (the owner, Nov 29): only the website's name goes, with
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
