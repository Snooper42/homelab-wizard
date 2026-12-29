package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Every search site out: tested by itself after half an hour, then seldom, as each test counts at the site; said after
// 90 minutes, with Fix saying what came of it, and left to the VPN's own row while that is what's down.
func TestNoSearchSiteAnswers(t *testing.T) {
	tests, answers, on := 0, false, true
	blocked := true
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case "testall":
			if tests++; !answers {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			blocked = false
		case "indexer":
			w.Write([]byte(`[{"id":1,"enable":` + strconv.FormatBool(on) + `},{"id":2,"enable":false}]`))
		case "indexerstatus":
			if blocked {
				w.Write([]byte(`[{"indexerId":1,"disabledTill":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}]`))
				return
			}
			w.Write([]byte(`[]`))
		}
	}))
	defer s.Close()
	u, _ := url.Parse(s.URL)
	root, _ := clitest.RepoCopy(t, "PROWLARR_PORT="+u.Port(), "PROTONVPN_WIREGUARD_PRIVATE_KEY=not-a-real-one")
	conf := filepath.Join(root, "data", "appdata", "prowlarr")
	if err := os.MkdirAll(conf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(conf, "config.xml"), []byte("<Config><ApiKey>pkey</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	vpn := docker.FakeContainer{Name: "homelab_media_automation-gluetun-1", Image: "qmcgaw/gluetun:latest", Running: true, Health: "healthy", Project: "homelab_media_automation", Service: "gluetun"}
	prowlarr := docker.FakeContainer{Name: "homelab_media_automation-prowlarr-1", Image: "lscr.io/linuxserver/prowlarr:latest", Running: true, Project: "homelab_media_automation", Service: "prowlarr"}
	clitest.FakeDocker(t, []docker.FakeContainer{vpn, prowlarr})
	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	c := &linkscmd.Cmd{Homelab: h.Homelab}
	ctx, now := context.Background(), time.Now()
	look := func(at time.Time, repair bool) string {
		t.Helper()
		client, err := h.Docker(ctx)
		if err != nil {
			t.Fatal(err)
		}
		cs, err := client.Containers(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range c.ArrivalCheck(ctx, detect.Analyze(h.Catalog, cs), h.EnvMap(), repair, at) {
			if r.Err != nil {
				return r.Name + ": " + r.Err.Error()
			}
		}
		return ""
	}
	const said = "requests arriving: no search site answers"
	first := time.Duration(0)
	for d := time.Duration(0); d < 24*time.Hour; d += 5 * time.Minute { // a day of the watchdog's looks
		got := look(now.Add(d), true)
		if got != "" && got != said {
			t.Fatalf("after %s: %q", d, got)
		}
		if got != "" && first == 0 {
			first = d
		}
		if d == 25*time.Minute && tests != 0 {
			t.Fatalf("tested %d times before half an hour", tests)
		}
	}
	if tests != 4 || first != 90*time.Minute {
		t.Fatalf("a day: tested %d times, said after %s", tests, first)
	}
	if got := look(now.Add(24*time.Hour), false); got != said || tests != 4 {
		t.Fatalf("Check now only looks: %q, %d tests", got, tests)
	}
	if out, code := homelabCmd(t, root, "", "links", "unstick"); code != 0 || tests != 4 || !strings.Contains(out, "--apply") {
		t.Fatalf("a look first (exit %d), %d tests:\n%s", code, tests, out)
	}
	if out, code := homelabCmd(t, root, "", "links", "unstick", "--apply"); code == 0 || tests != 5 || !strings.Contains(out, "no search site answers yet") || strings.Contains(out, "answer again") {
		t.Fatalf("Fix with none answering (exit %d), %d tests:\n%s", code, tests, out)
	}

	// The VPN they are asked through is down: its own row says so, and nothing is tested.
	vpn.Health = "unhealthy"
	clitest.FakeDocker(t, []docker.FakeContainer{vpn, prowlarr})
	if got := look(now.Add(48*time.Hour), true); got != "" || tests != 5 {
		t.Fatalf("with the VPN down: %q, %d tests", got, tests)
	}
	if out, code := homelabCmd(t, root, "", "links", "unstick", "--apply"); code == 0 || tests != 5 || !strings.Contains(out, "VPN is down") {
		t.Fatalf("Fix with the VPN down (exit %d), %d tests:\n%s", code, tests, out)
	}
	vpn.Health = "healthy"
	clitest.FakeDocker(t, []docker.FakeContainer{vpn, prowlarr})

	answers = true
	if out, code := homelabCmd(t, root, "", "links", "unstick", "--apply"); code != 0 || tests != 6 || !strings.Contains(out, "answer again") {
		t.Fatalf("Fix (exit %d), %d tests:\n%s", code, tests, out)
	}
	if got := look(now.Add(49*time.Hour), true); got != "" || tests != 6 {
		t.Fatalf("they answer: %q, %d tests", got, tests)
	}

	// Turned off by the owner is not out: said only once something is asked for, and never tested.
	on = false
	for _, asked := range []bool{false, true} {
		if asked {
			if err := wiring.SaveBest(wiring.BestPath(root), wiring.Best{On: true, Round: 1, Titles: map[string]wiring.BestTry{"film-1": {App: "radarr", Name: "Arrival"}}}); err != nil {
				t.Fatal(err)
			}
		}
		look(now.Add(50*time.Hour), true)
		want := ""
		if asked {
			want = "requests arriving: no search site is on in Prowlarr"
		}
		if got := look(now.Add(52*time.Hour), true); got != want || tests != 6 {
			t.Fatalf("all off, asked for something %v: %q, %d tests", asked, got, tests)
		}
	}
	if out, code := homelabCmd(t, root, "", "links", "unstick", "--apply"); code == 0 || tests != 6 || !strings.Contains(out, "turn one on in Prowlarr") {
		t.Fatalf("Fix with all off (exit %d), %d tests:\n%s", code, tests, out)
	}
}
