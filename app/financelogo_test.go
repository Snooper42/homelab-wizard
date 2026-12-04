package main

import (
	"bytes"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

// The logo service (the owner, Dec 3: each name looked up once and kept):
// with the household's key, Finances' payees without a logo are asked of
// Logo.dev, what it has kept in the plan as an image of one's own, and
// nothing asked twice; without the key nothing is asked of anyone.
func TestFinancesFindLogos(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 96, 96))); err != nil {
		t.Fatal(err)
	}
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.EscapedPath())
		if r.URL.EscapedPath() == "/name/Publix" || r.URL.EscapedPath() == "/costco.com" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(b.Bytes())
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	prevURL, prevPublic := sitelogo.LogoDevURL, sitelogo.Public
	t.Cleanup(func() { sitelogo.LogoDevURL, sitelogo.Public = prevURL, prevPublic })
	sitelogo.LogoDevURL, sitelogo.Public = srv.URL+"/", func(net.IP) bool { return true }

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := finance.Save(finance.Path(root), finance.Plan{Cushion: 100}); err != nil {
		t.Fatal(err)
	}
	a := &App{root: root}
	asks := []sitelogo.Ask{{Key: "name:publix", Name: "Publix"}, {Key: "costco", Name: "Costco", Site: "costco.com"}, {Key: "name:hoa board", Name: "HOA board"}}

	if got, err := a.FinancesFindLogos(asks); err != nil || got.On || got.View != nil || len(asked) != 0 {
		t.Fatalf("without a key: %+v, %v, asked %v", got, err, asked)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("LOGO_DEV_TOKEN=pk_test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := a.FinancesFindLogos(asks)
	if err != nil || !got.On || got.View == nil {
		t.Fatalf("got %+v, %v", got, err)
	}
	p := got.View.Plan
	if !strings.HasPrefix(p.Logos["name:publix"], "data:image/png;base64,") || p.Logos["costco"] == "" || p.Logos["name:hoa board"] != "" {
		t.Errorf("kept %v", p.Logos)
	}
	if strings.Join(p.LogosAsked, "|") != "name:publix|costco|name:hoa board" || p.Cushion != 100 {
		t.Errorf("asked %v, cushion %v", p.LogosAsked, p.Cushion)
	}
	if strings.Join(asked, " ") != "/name/Publix /costco.com /name/HOA%20board" {
		t.Errorf("asked Logo.dev %v", asked)
	}

	// The next round: nothing asked again, nothing saved.
	asked = nil
	if got, err := a.FinancesFindLogos(asks); err != nil || !got.On || got.View != nil || len(asked) != 0 {
		t.Errorf("asked again: %+v, %v, %v", got, err, asked)
	}
}
