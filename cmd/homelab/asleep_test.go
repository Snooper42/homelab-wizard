package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

func moneymatter(up bool) []docker.FakeContainer {
	var cs []docker.FakeContainer
	for _, id := range []string{"moneymatter-frontend", "moneymatter-backend", "moneymatter-rates", "moneymatter-db"} {
		cs = append(cs, docker.FakeContainer{Name: "homelab_budget_tracker-" + id + "-1", Image: "x", Running: up || id == "moneymatter-db", Project: "homelab_budget_tracker", Service: id})
	}
	return cs
}

// The owner (Dec 24): MoneyMatter sleeps when nobody uses it, whole but for its small database, unless it is kept
// running, and never what a person stopped; opening it wakes all of it.
func TestAnAppNobodyUsesSleepsAndWakesWhole(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	path, now := stopped.Path(root), time.Now()
	look := func(cs []docker.FakeContainer, net int64) string {
		t.Helper()
		calls := clitest.FakeDocker(t, cs)
		h.JobsCmd().SleepIdle(context.Background(), []docker.Stat{{Name: "moneymatter-frontend", Net: net}, {Name: "moneymatter-backend", CPU: 0.3, Mem: "200MiB", Net: -1}}, now)
		return clitest.ReadCalls(t, calls)
	}
	idle := func() {
		t.Helper()
		old := now.Add(-4 * time.Hour)
		if err := (asleep.State{"moneymatter-frontend": {Net: 100, Quiet: 50, Used: old, Seen: old}}).Save(root); err != nil {
			t.Fatal(err)
		}
	}
	if out, code := homelabCmd(t, root, "", "sleep", "off", "moneymatter-frontend"); code != 0 {
		t.Fatal(out)
	}
	idle()
	if log := look(moneymatter(true), 150); strings.Contains(log, "stop") {
		t.Fatalf("asleep though it is kept running:\n%s", log)
	}
	// A list that can't be read puts nothing to sleep: it may be the one that keeps it running.
	kept := filepath.Join(root, "data", "sleep-off.json")
	was, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if log := look(moneymatter(true), 150); strings.Contains(log, "stop") {
		t.Fatalf("asleep by a list that can't be read:\n%s", log)
	}
	if err := os.WriteFile(kept, was, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := homelabCmd(t, root, "", "sleep", "on", "moneymatter-frontend"); code != 0 {
		t.Fatal(out)
	}
	if log := look(moneymatter(true), 5_000_000); strings.Contains(log, "stop") {
		t.Fatalf("asleep while someone reads it:\n%s", log)
	}
	idle()
	log := look(moneymatter(true), 150)
	if !strings.Contains(log, "stop moneymatter-frontend moneymatter-backend moneymatter-rates") || strings.Contains(log, "moneymatter-db") {
		t.Fatalf("not asleep, or its database with it:\n%s", log)
	}
	rec := stopped.Load(path)
	if len(rec) != 3 || rec["moneymatter-backend"].Why != asleep.Why || rec["moneymatter-backend"].Freed != 200<<20 || rec["moneymatter-rates"].Freed != 0 {
		t.Fatalf("%+v", rec)
	}

	// Opened: all of it starts, and none is noted asleep.
	calls := clitest.FakeDocker(t, moneymatter(false))
	if out, code := homelabCmd(t, root, "", "start", "moneymatter-frontend"); code != 0 {
		t.Fatal(out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "moneymatter-frontend") || !strings.Contains(log, "moneymatter-backend") || !strings.Contains(log, "moneymatter-rates") {
		t.Errorf("woken in part:\n%s", log)
	}
	if rec := stopped.Load(path); len(rec) != 0 {
		t.Errorf("still noted: %+v", rec)
	}

	// Its rates stopped by a person stay theirs.
	if err := setStopped(path, stopped.Record{"moneymatter-rates": {Since: now}}); err != nil {
		t.Fatal(err)
	}
	idle()
	cs := moneymatter(true)
	cs[2].Running = false
	look(cs, 150)
	if rec := stopped.Load(path); rec["moneymatter-rates"].Why != "" || rec["moneymatter-frontend"].Why != asleep.Why {
		t.Errorf("%+v", rec)
	}
}

// The owner (Dec 29) opens apps by their addresses in Nginx Proxy Manager: one homelab can't have wake its app keeps it
// running, unless someone chose that it sleeps.
func TestNothingSleepsBehindAnAddressThatCantWakeIt(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	cs := append(moneymatter(true), docker.FakeContainer{Name: "homelab_network-nginx-proxy-manager-1", Image: "nginx-proxy-manager", Running: true, Project: "homelab_network", Service: "nginx-proxy-manager"})
	now := time.Now()
	look := func() string {
		t.Helper()
		old := now.Add(-4 * time.Hour)
		if err := (asleep.State{"moneymatter-frontend": {Net: 100, Quiet: 50, Used: old, Seen: old}}).Save(root); err != nil {
			t.Fatal(err)
		}
		calls := clitest.FakeDocker(t, cs)
		h.JobsCmd().SleepIdle(context.Background(), []docker.Stat{{Name: "moneymatter-frontend", Net: 150}}, now)
		return clitest.ReadCalls(t, calls)
	}
	if log := look(); strings.Contains(log, "stop") || len(stopped.Load(stopped.Path(root))) != 0 {
		t.Fatalf("asleep behind an address that stays shut:\n%s", log)
	}
	if err := asleep.Set(root, "moneymatter-frontend", true); err != nil {
		t.Fatal(err)
	}
	if log := look(); !strings.Contains(log, "stop moneymatter-frontend") {
		t.Errorf("chosen to sleep, and didn't:\n%s", log)
	}
}

// Started by someone alone, in Docker say: what slept with it comes back.
func TestAnAppStartedAloneGetsItsPartsBack(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := asleep.Set(root, "moneymatter-frontend", true); err != nil {
		t.Fatal(err)
	}
	idle := stopped.Stop{Since: time.Now(), Why: asleep.Why}
	if err := setStopped(stopped.Path(root), stopped.Record{"moneymatter-backend": idle, "moneymatter-rates": idle}); err != nil {
		t.Fatal(err)
	}
	cs := moneymatter(false)
	cs[0].Running = true
	calls := clitest.FakeDocker(t, cs)
	h.JobsCmd().SleepIdle(context.Background(), nil, time.Now())
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "start moneymatter-backend moneymatter-rates") {
		t.Errorf("left in parts:\n%s", log)
	}
	if rec := stopped.Load(stopped.Path(root)); len(rec) != 0 {
		t.Errorf("%+v", rec)
	}
}

func TestOnlySomeAppsMaySleep(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	if out, code := homelabCmd(t, root, "", "sleep", "on", "vaultwarden"); code == 0 || !strings.Contains(out, "can't sleep") {
		t.Errorf("%d %s", code, out)
	}
	// Music, films, photos, DNS, web addresses, notices and what works unseen are never offered.
	out, _ := homelabCmd(t, root, "", "sleep")
	for _, id := range []string{"navidrome", "jellyfin", "immich", "adguard-home", "nginx-proxy-manager", "ntfy", "tailscale", "changedetection", "actual-budget", "wallos"} {
		if strings.Contains(out, id) {
			t.Errorf("%s may sleep:\n%s", id, out)
		}
	}
	for _, id := range []string{"open-webui", "kiwix", "dozzle", "grocy"} {
		if !strings.Contains(out, id) {
			t.Errorf("%s can't sleep:\n%s", id, out)
		}
	}
	if out, code := homelabCmd(t, root, "", "sleep", "on", "nope"); code == 0 {
		t.Error(out)
	}
	if out, code := homelabCmd(t, root, "", "sleep", "komga"); code == 0 {
		t.Error(out)
	}
	if out, _ := homelabCmd(t, root, "", "sleep"); strings.Contains(out, "always running") {
		t.Errorf("not all sleep by themselves:\n%s", out)
	}
	if out, _ := homelabCmd(t, root, "", "sleep", "off", "kavita"); !strings.Contains(out, "keeps running") {
		t.Error(out)
	}
	if out, _ := homelabCmd(t, root, "", "sleep"); !strings.Contains(out, "komga                  sleeps") || !strings.Contains(out, "kavita                 always running") {
		t.Error(out)
	}
}

// Asleep, Komga is still copied at night, and turning its sleep off wakes it.
func TestAnAppAsleepIsBackedUpAndTurnedOff(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	if err := asleep.Set(root, "komga", true); err != nil {
		t.Fatal(err)
	}
	komga := []docker.FakeContainer{{Name: "homelab_media-komga-1", Image: "gotson/komga", Project: "homelab_media", Service: "komga"}}
	backUp := func() string {
		clitest.FakeDocker(t, komga)
		out, _ := homelabCmd(t, root, "", "backup")
		return out
	}
	if err := setStopped(stopped.Path(root), stopped.Record{"komga": {Since: time.Now()}}); err != nil {
		t.Fatal(err)
	}
	if out := backUp(); strings.Contains(out, "komga is not running") || !strings.Contains(out, "komga") {
		t.Errorf("one a person stopped keeps its files as they are, so they are copied: %s", out)
	}
	if err := setStopped(stopped.Path(root), stopped.Record{"komga": {Since: time.Now(), Why: stopped.KeptRestarting}}); err != nil {
		t.Fatal(err)
	}
	if out := backUp(); !strings.Contains(out, "komga is not running") {
		t.Errorf("one that kept crashing is no longer said: %s", out)
	}
	if err := setStopped(stopped.Path(root), stopped.Record{}); err != nil {
		t.Fatal(err)
	}
	if out := backUp(); !strings.Contains(out, "komga is not running") {
		t.Errorf("one nobody stopped is no longer said: %s", out)
	}
	if err := setStopped(stopped.Path(root), stopped.Record{"komga": {Since: time.Now(), Why: asleep.Why}}); err != nil {
		t.Fatal(err)
	}
	if out := backUp(); strings.Contains(out, "komga is not running") || !strings.Contains(out, "komga") {
		t.Errorf("asleep, so not backed up: %s", out)
	}
	calls := clitest.FakeDocker(t, komga)
	if out, code := homelabCmd(t, root, "", "sleep", "off", "komga"); code != 0 {
		t.Fatal(out)
	}
	if log := clitest.ReadCalls(t, calls); !strings.Contains(log, "komga") {
		t.Errorf("left asleep:\n%s", log)
	}
}

// start --ready is done once the page answers, not while a gateway says the app isn't there.
func TestStartReadyWaitsForThePage(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked++; asked < 3 {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	root, _ := clitest.RepoCopy(t, "KOMGA_PORT="+u.Port())
	clitest.FakeDocker(t, []docker.FakeContainer{{Name: "homelab_media-komga-1", Image: "gotson/komga", Project: "homelab_media", Service: "komga"}})
	if out, code := homelabCmd(t, root, "", "start", "--ready", "komga"); code != 0 {
		t.Fatal(out)
	}
	if asked != 3 {
		t.Errorf("asked %d times", asked)
	}
}

func setStopped(path string, to stopped.Record) error {
	return stopped.Update(path, func(r stopped.Record) bool {
		clear(r)
		for id, s := range to {
			r[id] = s
		}
		return true
	})
}

// SeerrNG sleeps with ChaptarrNG, but not while a book asked for is on its way.
func TestTheBookPageStaysUpForABookOnItsWay(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newHomelab(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	now, asked := time.Now(), `{"results":[{"type":"book","createdAt":"`+time.Now().Add(-5*time.Hour).UTC().Format(time.RFC3339)+`"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(asked)) }))
	defer srv.Close()
	at, _ := url.Parse(srv.URL)
	env, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = env.WriteString("\nSEERRNG_PORT=" + at.Port() + "\n")
	_ = env.Close()
	home, _ := os.UserHomeDir()
	dir := wiring.AppsFrom(h.Catalog, func(id string) bool { return id == "seerrng" }, h.EnvMap(), home)["seerrng"].ConfigDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"main":{"apiKey":"k"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := asleep.Set(root, "seerrng", true); err != nil {
		t.Fatal(err)
	}
	look := func() string {
		t.Helper()
		old := now.Add(-4 * time.Hour)
		if err := (asleep.State{"seerrng": {Net: 100, Quiet: 50, Used: old, Seen: old}}).Save(root); err != nil {
			t.Fatal(err)
		}
		var cs []docker.FakeContainer
		for _, id := range []string{"seerrng", "chaptarrng"} {
			cs = append(cs, docker.FakeContainer{Name: "homelab_media_automation-" + id + "-1", Image: "x", Running: true, Project: "homelab_media_automation", Service: id})
		}
		calls := clitest.FakeDocker(t, cs)
		h.JobsCmd().SleepIdle(context.Background(), []docker.Stat{{Name: "seerrng", Net: 150}, {Name: "chaptarrng", CPU: 0.1, Net: -1}}, now)
		return clitest.ReadCalls(t, calls)
	}
	if log := look(); strings.Contains(log, "stop") {
		t.Errorf("asleep with a book on its way:\n%s", log)
	}
	asked = `{"results":[]}`
	if log := look(); !strings.Contains(log, "stop seerrng chaptarrng") {
		t.Errorf("not asleep, or not both:\n%s", log)
	}
}
