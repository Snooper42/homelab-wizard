package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/cli/linkscmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// Nothing requested arrives (the owner, Dec 26): Decypharr is restarted by itself, never while something plays, and only
// what that didn't help is said, with the same as a button.
func TestRequestsThatNeverArrive(t *testing.T) {
	answer, sessions := http.StatusOK, `[]`
	torbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(answer)
		w.Write([]byte(`{"success":true,"data":{}}`))
	}))
	defer torbox.Close()
	jelly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Sessions" {
			t.Errorf("asked Jellyfin for %s", r.URL.Path)
		}
		w.Write([]byte(sessions))
	}))
	defer jelly.Close()
	api := linkscmd.TorBoxAPI
	linkscmd.TorBoxAPI = torbox.URL
	t.Cleanup(func() { linkscmd.TorBoxAPI = api })
	ju, _ := url.Parse(jelly.URL)
	root, _ := clitest.RepoCopy(t, "TORBOX_API_KEY=tkey", "JELLYFIN_API_KEY=jkey", "JELLYFIN_PORT="+ju.Port())
	calls := clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media_automation-decypharr-1", Image: "cy01/blackhole:latest", Running: true, Project: "homelab_media_automation", Service: "decypharr"}})
	restarts := func() int { return strings.Count(clitest.ReadCalls(t, calls), "restart decypharr") }

	h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	c := &linkscmd.Cmd{Homelab: h.Homelab}
	ctx, now := context.Background(), time.Now()
	look := func(at time.Time, repair bool) (said []string) {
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
				said = append(said, r.Name+": "+r.Err.Error())
			}
		}
		return said
	}
	stuck := wiring.Best{On: true, Round: 1, Titles: map[string]wiring.BestTry{
		"film-1": {App: "radarr", Name: "Arrival", Never: 3, Sent: []string{"a"}},
		"film-2": {App: "radarr", Name: "Heat", Never: 4, Sent: []string{"b"}},
		"film-3": {App: "radarr", Name: "Not out", Never: 3}, // nothing was sent for it
	}}
	if err := wiring.SaveBest(wiring.BestPath(root), stuck); err != nil {
		t.Fatal(err)
	}

	if said := look(now, false); len(said) != 1 || said[0] != "requests arriving: 2 asked for, and nothing arrives from Decypharr" || restarts() != 0 {
		t.Fatalf("Check now only looks: %q, %d restarts", said, restarts())
	}
	sessions = `[{"Id":"1"},{"Id":"2","NowPlayingItem":{"Name":"Arrival"}}]`
	if said := look(now, true); len(said) != 0 || restarts() != 0 {
		t.Fatalf("a film plays: %q, %d restarts", said, restarts())
	}
	if out, code := homelabCmd(t, root, "", "links", "unstick", "--apply"); code == 0 || !strings.Contains(out, "playing") || restarts() != 0 {
		t.Fatalf("Fix while a film plays (exit %d):\n%s", code, out)
	}
	sessions = `[]`
	if said := look(now, true); len(said) != 0 || restarts() != 1 {
		t.Fatalf("restarted first, and given time: %q, %d restarts", said, restarts())
	}
	if said := look(now.Add(2*time.Hour), true); len(said) != 1 || restarts() != 1 {
		t.Fatalf("it didn't help: %q, %d restarts", said, restarts())
	}
	if out, code := homelabCmd(t, root, "", "links", "unstick", "--apply"); code != 0 || restarts() != 2 {
		t.Fatalf("Fix (exit %d), %d restarts:\n%s", code, restarts(), out)
	}
	if said := look(time.Now(), false); len(said) != 0 {
		t.Fatalf("after Fix it has time: %q", said)
	}

	answer = http.StatusUnauthorized
	if said := look(now, true); len(said) != 1 || !strings.HasPrefix(said[0], "saved key (TorBox key): ") || restarts() != 2 {
		t.Fatalf("a refused key is what's said: %q", said)
	}
	answer = http.StatusOK
	if err := wiring.SaveFiled(wiring.FiledPath(root), wiring.Filed{Done: map[string]time.Time{"C": now}}); err != nil {
		t.Fatal(err)
	}
	if said := look(now, true); len(said) != 0 || restarts() != 2 {
		t.Fatalf("something came: %q", said)
	}
}

func TestATurnedDownKeyIsKnown(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer s.Close()
	_, err := links.Checker{TorBox: s.URL, TorBoxKey: "k"}.Cached(context.Background(), []string{"a"})
	if !errors.Is(err, links.ErrKey) || err.Error() != "TorBox turned down its key in Sign-in details" {
		t.Fatal(err)
	}
}
