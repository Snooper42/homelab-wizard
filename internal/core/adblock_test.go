package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// adguard answers as AdGuard Home 1.0.3 does (tried on the real program, Dec 31): protection off with a duration in
// milliseconds comes back by itself, off without one stays off, and a new pause takes the place of the one before.
type adguard struct {
	on       bool
	left     time.Duration
	password string
	broken   bool
	sent     []string
}

func (a *adguard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.broken {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if u, p, _ := r.BasicAuth(); u != "admin" || p != a.password {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /control/status":
		_ = json.NewEncoder(w).Encode(map[string]any{"protection_enabled": a.on, "protection_disabled_duration": a.left.Milliseconds(), "running": true})
	case "POST /control/protection":
		var b struct {
			Enabled  bool   `json:"enabled"`
			Duration uint64 `json:"duration"`
		}
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		a.on, a.left = b.Enabled, time.Duration(b.Duration)*time.Millisecond
		a.sent = append(a.sent, map[bool]string{true: "on", false: "off " + a.left.String()}[b.Enabled])
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// withAdguard is a homelab whose AdGuard Home runs and is a.
func withAdguard(t *testing.T, a *adguard) string {
	t.Helper()
	away(t)
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	root := homelab(t, "")
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("ADGUARD_PORT="+u.Port()+"\nADGUARD_PASSWORD=the-right-one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	withDocker(t, &runner{FakeRunner: &docker.FakeRunner{Containers: []docker.FakeContainer{running("homelab_network", "adguard-home")}}})
	return root
}

func TestAdBlockingPausesWithAnEnd(t *testing.T) {
	a := &adguard{on: true, password: "the-right-one"}
	root, ctx := withAdguard(t, a), context.Background()
	if b := AdBlocking(ctx, root); !b.On || b.Until != "" || b.Problem != "" {
		t.Fatalf("on: %+v", b)
	}
	for _, minutes := range []int{5, 30, 60} {
		b, err := PauseAdBlocking(ctx, root, minutes)
		if err != nil || b.On {
			t.Fatalf("%d minutes: %+v, %v", minutes, b, err)
		}
		until, err := time.Parse(time.RFC3339, b.Until)
		if off := time.Until(until) - time.Duration(minutes)*time.Minute; err != nil || off < -10*time.Second || off > 10*time.Second {
			t.Errorf("%d minutes ends at %q", minutes, b.Until)
		}
	}
	if b, err := PauseAdBlocking(ctx, root, 0); err != nil || !b.On || b.Until != "" {
		t.Fatalf("back on: %+v, %v", b, err)
	}
	if got := strings.Join(a.sent, ", "); got != "off 5m0s, off 30m0s, off 1h0m0s, on" {
		t.Errorf("AdGuard Home was told: %s", got)
	}
}

// Never a pause without an end, nor one of any other length.
func TestAdBlockingTakesOnlyItsThreePauses(t *testing.T) {
	a := &adguard{on: true, password: "the-right-one"}
	root := withAdguard(t, a)
	for _, minutes := range []int{-1, 1, 61, 1440, 1 << 40} {
		if _, err := PauseAdBlocking(context.Background(), root, minutes); err == nil {
			t.Errorf("paused for %d minutes", minutes)
		}
	}
	if len(a.sent) != 0 || !a.on {
		t.Errorf("AdGuard Home was told: %v", a.sent)
	}
}

// Turned off in AdGuard Home itself: a pause would turn it on by itself later, which nobody asked for.
func TestAdBlockingOffByHandIsOnlyTurnedOn(t *testing.T) {
	a := &adguard{password: "the-right-one"}
	root, ctx := withAdguard(t, a), context.Background()
	if b := AdBlocking(ctx, root); b.On || b.Until != "" || b.Problem != "" {
		t.Fatalf("off: %+v", b)
	}
	if _, err := PauseAdBlocking(ctx, root, 5); err == nil || len(a.sent) != 0 {
		t.Fatalf("paused what was already off: %v, %v", err, a.sent)
	}
	if b, err := PauseAdBlocking(ctx, root, 0); err != nil || !b.On {
		t.Fatalf("turned on: %+v, %v", b, err)
	}
}

func TestAdBlockingSaysWhyItCannotAndChangesNothing(t *testing.T) {
	a := &adguard{on: true, password: "changed in AdGuard Home"}
	root, ctx := withAdguard(t, a), context.Background()
	check := func(problem, words string) {
		t.Helper()
		if b := AdBlocking(ctx, root); b.Problem != problem || b.On {
			t.Errorf("%s: %+v", problem, b)
		}
		_, err := PauseAdBlocking(ctx, root, 5)
		if err == nil || !strings.Contains(err.Error(), words) || strings.Contains(err.Error(), "the-right-one") {
			t.Errorf("%s: %v", problem, err)
		}
		if len(a.sent) != 0 || !a.on {
			t.Errorf("%s: AdGuard Home was told %v", problem, a.sent)
		}
	}
	check("signin", "sign-in")
	a.broken = true
	check("silent", "answer")
	withDocker(t, &runner{FakeRunner: &docker.FakeRunner{Containers: []docker.FakeContainer{running("homelab_security", "ntfy")}}})
	check("stopped", "not running")
}
