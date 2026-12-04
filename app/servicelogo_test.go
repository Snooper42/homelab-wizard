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
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

// Subscriptions' logos (the owner, Dec 3: "pushing the logos, all across the app ... logodev"): without the
// household's key nothing is asked of anyone; with it, each paid service is asked of Logo.dev once, by its website's
// name alone, and what it has is kept and there at once next time.
func TestSubscriptionLogos(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 96, 96))); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.EscapedPath())
		mu.Unlock()
		if r.URL.EscapedPath() == "/hulu.com" {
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
	data, err := os.ReadFile(filepath.Join("..", "docs", "Savings.md"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "data"), 0o755)
	if err := os.WriteFile(filepath.Join(root, "docs", "Savings.md"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	a := &App{root: root}
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(asked) }

	if got := a.SubscriptionLogos(); got.On || got.Finding || len(got.Logos) != 0 {
		t.Fatalf("without a key: %+v", got)
	}
	time.Sleep(50 * time.Millisecond)
	if count() != 0 {
		t.Fatalf("asked without a key: %v", asked)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("LOGO_DEV_TOKEN=pk_test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := a.SubscriptionLogos()
	for i := 0; got.Finding && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
		got = a.SubscriptionLogos()
	}
	if !got.On || got.Finding || !strings.HasPrefix(got.Logos["Hulu (No Ads)"], "data:image/png;base64,") || len(got.Logos) != 1 {
		t.Fatalf("got on %v, finding %v, logos for %d", got.On, got.Finding, len(got.Logos))
	}
	n := count()
	mu.Lock()
	for _, p := range asked {
		if strings.Count(p, "/") != 1 || !strings.Contains(p, ".") {
			t.Errorf("asked Logo.dev %q: more than a website's name", p)
		}
	}
	mu.Unlock()
	if n < 30 {
		t.Fatalf("asked %d services", n)
	}
	// There at once next time, nothing asked again.
	if again := a.SubscriptionLogos(); again.Finding || again.Logos["Hulu (No Ads)"] == "" {
		t.Fatalf("next time: %+v", again)
	}
	time.Sleep(50 * time.Millisecond)
	if count() != n {
		t.Fatalf("asked again: %d then %d", n, count())
	}
}
