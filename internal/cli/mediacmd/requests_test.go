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
)

// askedFor is Seerr and Radarr at once, as Seerr 3.4 goes on: a request it can't hand over is failed (4) and stays so
// until its retry, which hands it over again.
type askedFor struct {
	status   map[int]int // by the request's number: 2 approved, 4 failed
	created  time.Time
	radarrUp bool
	retried  []string
	searched []string
	all      []map[string]any // the whole list, for the page and Ready to watch
}

func (a *askedFor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch p := r.URL.Path; {
	case p == "/api/v1/request" && r.Header.Get("X-Api-Key") == "seerr-key":
		want := map[string]int{"processing": 2, "failed": 4}[r.URL.Query().Get("filter")]
		out := append([]map[string]any{}, a.all...)
		if want != 0 {
			out = out[:0]
		}
		for id, s := range a.status {
			if s == want {
				out = append(out, map[string]any{"id": id, "type": "movie", "createdAt": a.created})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"pageInfo": map[string]int{"results": len(out)}, "results": out})
	case strings.HasSuffix(p, "/retry") && r.Method == http.MethodPost && r.Header.Get("X-Api-Key") == "seerr-key":
		a.retried = append(a.retried, p)
		for id := range a.status {
			if a.radarrUp {
				a.status[id] = 2
			}
		}
		_, _ = w.Write([]byte("{}"))
	case p == "/api/v3/system/status" && a.radarrUp && r.Header.Get("X-Api-Key") == "radarr-key":
		_, _ = w.Write([]byte("{}"))
	case p == "/api/v3/command" && a.radarrUp:
		var b struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		a.searched = append(a.searched, b.Name)
	default:
		http.NotFound(w, r)
	}
}

func requestsHome(t *testing.T, created time.Time) (*Cmd, *askedFor, func(radarr bool, at time.Time) string) {
	t.Helper()
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	a := &askedFor{status: map[int]int{}, created: created}
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	_, port, _ := net.SplitHostPort(u.Host)
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\nSEERR_PORT=" + port + "\nRADARR_PORT=" + port + "\n")
	_ = f.Close()
	was := arrStartWait
	arrStartWait = 0
	t.Cleanup(func() { arrStartWait = was })
	ctr := func(service string, running bool) docker.FakeContainer {
		return docker.FakeContainer{Name: "homelab_media_automation-" + service + "-1", Image: "x", Running: running, Health: "healthy", Project: "homelab_media_automation", Service: service}
	}
	clitest.FakeDocker(t, []docker.FakeContainer{ctr("radarr", true), ctr("seerr", true)})
	apps, _, err := h.arrRunning(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for id, conf := range map[string][2]string{"seerr": {"settings.json", `{"main":{"apiKey":"seerr-key"}}`}, "radarr": {"config.xml", "<Config><ApiKey>radarr-key</ApiKey></Config>"}} {
		if apps[id].ConfigDir == "" || !strings.HasPrefix(apps[id].ConfigDir, filepath.Dir(root)) && !strings.HasPrefix(apps[id].ConfigDir, HomeDir()) {
			t.Fatalf("%s keeps its settings in %q", id, apps[id].ConfigDir)
		}
		if err := os.MkdirAll(apps[id].ConfigDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(apps[id].ConfigDir, conf[0]), []byte(conf[1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return h, a, func(radarr bool, at time.Time) string {
		t.Helper()
		calls := clitest.FakeDocker(t, []docker.FakeContainer{ctr("radarr", radarr), ctr("seerr", true)})
		a.radarrUp = radarr
		if err := h.tendRequests(context.Background(), at); err != nil {
			t.Fatal(err)
		}
		return clitest.ReadCalls(t, calls)
	}
}

// The owner's, Dec 24: asked for while Radarr rested, and a Library job running for hours.
func TestARequestMadeWhileRadarrRestsIsHandedOverAgain(t *testing.T) {
	now := time.Now()
	h, a, tick := requestsHome(t, now)
	a.status[7] = 4
	rec := media.LoadRecord(h.Root)
	rec.ArrResting, rec.ArrStopped, rec.ArrRested = true, []string{"radarr"}, now
	if err := rec.Save(h.Root); err != nil {
		t.Fatal(err)
	}
	if err := stopped.Update(stopped.Path(h.Root), func(r stopped.Record) bool {
		r["radarr"] = stopped.Stop{Since: now, Why: WhyTidy}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := media.Acquire(h.Root, "music", "swap", ""); err != nil {
		t.Fatal(err)
	}
	if log := tick(false, now); !strings.Contains(log, "start radarr") {
		t.Fatalf("Radarr still rests with a request waiting:\n%s", log)
	}
	if len(a.retried) != 0 || len(loadRequests(h.Root).Tried) != 0 && loadRequests(h.Root).Tried["7"].Count != 0 {
		t.Fatalf("handed over before Radarr answers: %v", a.retried)
	}
	tick(true, now.Add(time.Minute))
	if !slices.Equal(a.retried, []string{"/api/v1/request/7/retry"}) || a.status[7] != 2 {
		t.Fatalf("handed over: %v, %v", a.retried, a.status)
	}
	tick(true, now.Add(2*time.Minute))
	if len(a.retried) != 1 {
		t.Errorf("handed over again once Radarr has it: %v", a.retried)
	}
}

// One not found keeps nothing up, and doesn't start what rests every minute; it is looked for again as they wake.
func TestARequestNotFoundLetsRadarrRest(t *testing.T) {
	now := time.Date(2026, 10, 6, 9, 0, 0, 0, time.Local)
	h, a, tick := requestsHome(t, now.Add(-24*time.Hour))
	a.status[7] = 2
	rec := media.LoadRecord(h.Root)
	rec.ArrResting, rec.ArrStopped, rec.ArrRested = true, []string{"radarr"}, now
	if err := rec.Save(h.Root); err != nil {
		t.Fatal(err)
	}
	if err := stopped.Update(stopped.Path(h.Root), func(r stopped.Record) bool {
		r["radarr"] = stopped.Stop{Since: now, Why: WhyTidy}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if log := tick(false, now.Add(time.Minute)); strings.Contains(log, "start") {
		t.Fatalf("yesterday's request started it:\n%s", log)
	}
	if log := tick(false, now.Add(7*time.Hour)); strings.Contains(log, "start") {
		t.Fatalf("looked for again by day:\n%s", log)
	}
	if log := tick(false, now.Add(16*time.Hour)); !strings.Contains(log, "start radarr") {
		t.Fatalf("not looked for again:\n%s", log)
	}
}

func TestARequestThatKeepsFailingIsTriedFurtherApart(t *testing.T) {
	now := time.Now()
	h, a, tick := requestsHome(t, now)
	a.status[7] = 4
	at := func(d time.Duration, want int) {
		t.Helper()
		tick(true, now.Add(d))
		a.status[7] = 4 // and fails again
		if len(a.retried) != want {
			t.Fatalf("after %s: tried %d times, want %d", d, len(a.retried), want)
		}
	}
	at(0, 1)
	at(5*time.Minute, 1)
	at(11*time.Minute, 2)
	at(40*time.Minute, 2)
	at(75*time.Minute, 3)
	at(8*time.Hour, 4)
	at(31*time.Hour, 4)
	at(33*time.Hour, 5)
	// One from long ago is let be, and forgotten.
	a.created = now.AddDate(0, -3, 0)
	at(100*time.Hour, 5)
	if r := loadRequests(h.Root); len(r.Tried) != 0 {
		t.Errorf("still kept: %+v", r)
	}
}

func TestWhatWasntFoundIsLookedForAgain(t *testing.T) {
	now := time.Now()
	h, a, tick := requestsHome(t, now)
	a.status[7] = 2
	tick(true, now)
	tick(true, now.Add(5*time.Hour))
	if len(a.searched) != 0 {
		t.Fatalf("looked for again after 5 hours: %v", a.searched)
	}
	tick(true, now.Add(7*time.Hour))
	if !slices.Contains(a.searched, "MissingMoviesSearch") {
		t.Fatalf("not looked for again: %v", a.searched)
	}
	n := len(a.searched)
	tick(true, now.Add(8*time.Hour))
	if len(a.searched) != n {
		t.Errorf("looked for every minute: %v", a.searched)
	}
	// Here now: nothing kept for the next one.
	a.status = map[int]int{}
	tick(true, now.Add(9*time.Hour))
	if r := loadRequests(h.Root); !r.Searched.IsZero() {
		t.Errorf("kept with nothing asked for: %+v", r)
	}
}
