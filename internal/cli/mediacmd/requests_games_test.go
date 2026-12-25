package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// gameApps is SeerrNG and Prowlarr at once: a game asked for that no site has.
type gameApps struct {
	created time.Time
	status  string
	again   int
}

func (g *gameApps) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch p, key := r.URL.Path, r.Header.Get("X-Api-Key"); {
	case p == "/api/v1/request/software/status" && key == "page":
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{{"status": g.status,
			"request": map[string]any{"id": 9, "title": "Kirby", "createdAt": g.created, "failureCode": "NO_RELEASE_FOUND"}}}})
	case p == "/api/v1/request/software/status/9/retry" && r.Method == http.MethodPost && key == "page":
		g.again++
		_, _ = w.Write([]byte("{}"))
	case p == "/api/v1/system/status" && key == "sites":
		_, _ = w.Write([]byte("{}"))
	default:
		http.NotFound(w, r)
	}
}

// Asked for while Prowlarr rests: it is woken, and the game handed over again once it answers. Not found then either, it
// is looked for further and further apart, and nothing is woken for it.
func TestAGameNobodyHadIsLookedForAgain(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	g := &gameApps{created: now, status: "failed"}
	srv := httptest.NewServer(g)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	_, port, _ := net.SplitHostPort(u.Host)
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\nSEERRNG_PORT=" + port + "\nPROWLARR_PORT=" + port + "\n")
	_ = f.Close()
	was := arrStartWait
	arrStartWait = 0
	defer func() { arrStartWait = was }()
	docks := func(sites bool) string {
		var all []docker.FakeContainer
		for service, up := range map[string]bool{"seerrng": true, "romarrng": true, "prowlarr": sites} {
			all = append(all, docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: up, Health: "healthy", Project: "homelab_media_automation", Service: service})
		}
		return clitest.FakeDocker(t, all)
	}
	docks(true)
	apps, _, err := h.arrRunning(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for id, conf := range map[string][2]string{"seerrng": {"settings.json", `{"main":{"apiKey":"page"}}`}, "prowlarr": {"config.xml", "<Config><ApiKey>sites</ApiKey></Config>"}} {
		if err := os.MkdirAll(apps[id].ConfigDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(apps[id].ConfigDir, conf[0]), []byte(conf[1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rest := func(on bool) {
		t.Helper()
		rec := media.LoadRecord(root)
		rec.ArrResting, rec.ArrStopped, rec.ArrRested = on, nil, now
		if on {
			rec.ArrStopped = []string{"prowlarr"}
		}
		if err := rec.Save(root); err != nil {
			t.Fatal(err)
		}
		if err := stopped.Update(stopped.Path(root), func(r stopped.Record) bool {
			delete(r, "prowlarr")
			if on {
				r["prowlarr"] = stopped.Stop{Since: now, Why: WhyTidy}
			}
			return true
		}); err != nil {
			t.Fatal(err)
		}
	}
	tick := func(sites bool, at time.Duration) string {
		t.Helper()
		calls := docks(sites)
		if err := h.tendGames(context.Background(), now.Add(at)); err != nil {
			t.Fatal(err)
		}
		return clitest.ReadCalls(t, calls)
	}

	rest(true)
	if log := tick(false, 0); !strings.Contains(log, "start prowlarr") || g.again != 0 {
		t.Fatalf("handed over %d times; Docker was told:\n%s", g.again, log)
	}
	rest(false)
	tick(true, time.Minute)
	tick(true, 2*time.Minute)
	if g.again != 1 {
		t.Fatalf("handed over %d times once Prowlarr answers", g.again)
	}
	g.status = "searching" // its tries are kept while it is looked for
	tick(true, 3*time.Minute)
	g.status = "failed"
	tick(true, 4*time.Minute)
	if g.again != 1 {
		t.Error("looked for again at once")
	}
	rest(true)
	if log := tick(false, 7*time.Hour); strings.Contains(log, "start prowlarr") || g.again != 1 {
		t.Errorf("woken for a game nobody has: %d\n%s", g.again, log)
	}
	rest(false)
	tick(true, 7*time.Hour)
	tick(true, 20*time.Hour)
	if g.again != 2 {
		t.Errorf("handed over %d times in a day", g.again)
	}
	tick(true, 32*time.Hour)
	tick(true, requestsSince+time.Hour)
	if g.again != 3 {
		t.Errorf("handed over %d times in all", g.again)
	}
}

// Library knows a game's console by the folder ROMarrNG puts it in: a console with a list and no folder there would
// have its games filed as one download, and guessed at.
func TestEveryConsoleHasItsFolderInDownloads(t *testing.T) {
	root := t.TempDir()
	folders := media.AppFolders(map[string]string{"DOWNLOADS_ROOT": root}, "")
	for _, c := range wiring.GameConsoles() {
		if !slices.Contains(folders, filepath.Join(root, wiring.RomarrInbox, c)) {
			t.Errorf("%s has a list, and no folder", c)
		}
	}
	if !slices.Contains(folders, filepath.Join(root, wiring.RomarrRaw)) {
		t.Error("what ROMarrNG downloads would be filed under its feet")
	}
}
