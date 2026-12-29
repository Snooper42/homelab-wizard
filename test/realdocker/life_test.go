//go:build realdocker

package realdocker

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	engine "github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// realApp is an app the run installs: the page that must answer, and the
// data it puts in through the app's own API and reads back after the
// homelab is wiped and moved in again.
type realApp struct {
	id string
	// page is the path, under the app's address on this machine, that
	// answers once it is up (2xx, 3xx, or 401).
	page string
	// seed puts some data in; check reads it back. Either may be nil.
	seed  func(l *lab) error
	check func(l *lab) error
	// later is an app that requires a setting another app's data gives
	// (Paperless's token): its seed installs it, not the install step.
	later bool
	// key is a setting the app can't be installed without, from someone's own
	// account elsewhere. A made-up one is enough for it to start and answer.
	key string
}

// apps are the run's apps, in the order they are checked. New catalog
// apps join here as they land, so each is shown to start and answer.
var apps = []realApp{
	// The small baseline a new household starts with (HOMELAB_BASELINE=small).
	{id: "ntfy", page: "/v1/health", seed: seedNtfy, check: checkNtfy},
	{id: "uptime-kuma", page: "/"},
	{id: "duplicati", page: "/", seed: seedDuplicati, check: checkDuplicati},
	// Then the apps the run installs.
	{id: "vaultwarden", page: "/alive", seed: seedVault, check: checkVault},
	{id: "paperless", page: "/api/", seed: seedPaperless, check: checkPaperless},
	{id: "paperless-ai", page: "/health", seed: seedPaperlessAI, check: checkPaperlessAI, later: true},
	{id: "nginx-proxy-manager", page: "/api/", seed: seedProxyHost, check: checkProxyHost},
	{id: "firefly-iii", page: "/login", seed: seedFirefly, check: checkFirefly},
	{id: "actual-budget", page: "/health", seed: seedActual, check: checkActual},
	{id: "beszel", page: "/api/health", seed: seedBeszel, check: checkBeszel},
	{id: "kiwix", page: "/", seed: seedKiwix, check: checkKiwix},
	{id: "tandoor", page: "/", seed: seedTandoor, check: checkTandoor},
	{id: "linkwarden", page: "/", seed: seedLinkwarden, check: checkLinkwarden},
	// Its first setup needs Prowlarr with a site in it: here it only starts, on a database of its own.
	{id: "readmeabook", page: "/api/health"},
	// Its first setup needs Jellyfin and a Hardcover key: here it only starts, ChaptarrNG with it.
	{id: "seerrng", page: "/api/v1/status", key: "HARDCOVER_API_KEY"},
	{id: "romarrng", page: "/api/health"},
	{id: "kapowarr", page: "/api/public", key: "COMICVINE_API_KEY"},
	{id: "pinchflat", page: "/healthcheck"},
	{id: "dispatcharr", page: "/api/core/version/"},
	{id: "tdarr", page: "/", seed: seedTdarr, check: checkTdarr},
	// beets: its web API is read-only (readonly in config/beets), so only
	// its page; /stats answers once it has read the seeded settings.
	{id: "beets", page: "/stats"},
	{id: "frigate", page: "/api/version", seed: seedFrigate, check: checkFrigate},
	{id: "nextcloud", page: "/status.php", seed: seedNextcloud, check: checkNextcloud},
	{id: "kopia", page: "/", seed: seedKopia, check: checkKopia},
	{id: "couchdb", page: "/", seed: seedCouchDB, check: checkCouchDB},
	// Its database is in a Docker volume, which only the nightly copy holds.
	{id: "droppedneedle", page: "/health", seed: seedNeedle, check: checkNeedle},
}

// chosen are the apps this run installs: all of them, or those named in
// REALDOCKER_APPS (comma-separated), for a machine that cannot reach
// every registry.
func chosen() []realApp {
	only := os.Getenv("REALDOCKER_APPS")
	if only == "" {
		return apps
	}
	var out []realApp
	for _, a := range apps {
		if slices.Contains(strings.Split(only, ","), a.id) {
			out = append(out, a)
		}
	}
	return out
}

// lab is the homelab folder the run works in, and the CLI built for it.
type lab struct {
	t    *testing.T
	root string
	bin  string
	// facts the seeds leave for the checks
	facts map[string]string
	// the last good run's times (REALDOCKER_TIMING), and this run's
	lastRun, thisRun timing
}

// newLab builds the CLI and makes a homelab folder from this checkout:
// the catalog, its files, and .env.example, as a clone has them.
func newLab(t *testing.T) *lab {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("REALDOCKER_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	root := filepath.Join(dir, "Homelab")
	bin := filepath.Join(dir, "homelab")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, "./cmd/homelab")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the CLI: %v\n%s", err, out)
	}
	for _, p := range []string{"compose.yaml", ".env.example", "VERSION", "CHANGELOG.md", "compose", "stacks", "config", "dockerfiles", "services", "docs"} {
		if err := copyTree(filepath.Join(repo, p), filepath.Join(root, p)); err != nil {
			t.Fatal(err)
		}
	}
	return &lab{t: t, root: root, bin: bin, facts: map[string]string{}}
}

func copyTree(from, to string) error {
	return filepath.Walk(from, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		dst := filepath.Join(to, rel)
		if fi.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, fi.Mode().Perm())
	})
}

// try runs the CLI on the homelab, and returns what it printed.
func (l *lab) try(args ...string) (string, error) {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, l.bin, append([]string{"--root", l.root, "--no-color"}, args...)...)
	c.Dir = l.root
	c.Env = append(os.Environ(), "HOMELAB_NO_BROWSER=1")
	said := stepClock{start: time.Now()}
	c.Stdout, c.Stderr = &said, &said // one writer, so one write at a time
	err := c.Run()
	out := said.out.String()
	l.t.Logf("$ homelab %s\n%s", strings.Join(args, " "), tail(out, 60))
	if len(said.steps) > 0 {
		l.t.Logf("homelab %s took %s, its steps at:\n%s", args[0], time.Since(said.start).Round(time.Second), strings.Join(said.steps, "\n"))
	}
	return out, err
}

// stepClock keeps a command's output, and when each of its steps ("[2/7] …")
// was said, so a slow run shows which step was.
type stepClock struct {
	start time.Time
	out   bytes.Buffer
	line  []byte
	steps []string
}

var stepLine = regexp.MustCompile(`^\s*\[\d+/\d+\] `)

// A step's line can come in pieces, and only steps are kept.
func TestStepClockKeepsEachStep(t *testing.T) {
	c := stepClock{start: time.Now()}
	for _, p := range []string{"Restoring\n  [1/", "7] Settings\n  a file\n  [2/7] The apps' data\n[no", "te] end"} {
		if n, err := c.Write([]byte(p)); n != len(p) || err != nil {
			t.Fatal(n, err)
		}
	}
	if len(c.steps) != 2 || !strings.HasSuffix(c.steps[0], " [1/7] Settings") || !strings.HasSuffix(c.steps[1], " [2/7] The apps' data") {
		t.Errorf("%q", c.steps)
	}
	if !strings.HasSuffix(c.out.String(), "[note] end") {
		t.Errorf("%q", c.out.String())
	}
}

func (s *stepClock) Write(p []byte) (int, error) {
	s.out.Write(p)
	s.line = append(s.line, p...)
	for {
		i := bytes.IndexByte(s.line, '\n')
		if i < 0 {
			return len(p), nil
		}
		if stepLine.Match(s.line[:i]) {
			s.steps = append(s.steps, fmt.Sprintf("%8s %s", time.Since(s.start).Round(100*time.Millisecond), bytes.TrimSpace(s.line[:i])))
		}
		s.line = s.line[i+1:]
	}
}

// run is try, failing the test when the command fails.
func (l *lab) run(args ...string) string {
	l.t.Helper()
	out, err := l.try(args...)
	if err != nil {
		l.t.Fatalf("homelab %s: %v", strings.Join(args, " "), err)
	}
	return out
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = append([]string{fmt.Sprintf("… (%d lines before)", len(lines)-n)}, lines[len(lines)-n:]...)
	}
	return strings.Join(lines, "\n")
}

// setEnv changes a setting in the homelab's .env.
func (l *lab) setEnv(key, value string) {
	l.t.Helper()
	f, err := envfile.Load(filepath.Join(l.root, ".env"))
	if err == nil {
		f.Set(key, value)
		err = f.Save()
	}
	if err != nil {
		l.t.Fatal(err)
	}
}

// env reads a setting from the homelab's .env.
func (l *lab) env(key string) string {
	f, err := os.Open(filepath.Join(l.root, ".env"))
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if k, v, ok := strings.Cut(s.Text(), "="); ok && k == key {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

// statusApp is one app in `homelab status --json`.
type statusApp struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	State        string `json:"state"`
	Health       string `json:"health"`
	URL          string `json:"url"`
	NotAnswering string `json:"notAnswering"`
	Container    string `json:"container"`
}

func (l *lab) status() map[string]statusApp {
	l.t.Helper()
	out, err := l.try("status", "--json")
	if err != nil {
		l.t.Fatalf("status: %v", err)
	}
	var line struct {
		Data struct {
			Apps []statusApp `json:"apps"`
		} `json:"data"`
	}
	for _, s := range strings.Split(out, "\n") {
		if strings.HasPrefix(s, "{") && json.Unmarshal([]byte(s), &line) == nil && len(line.Data.Apps) > 0 {
			break
		}
	}
	m := map[string]statusApp{}
	for _, a := range line.Data.Apps {
		m[a.ID] = a
	}
	return m
}

// waitFor tries fn every few seconds until it succeeds or the time is up.
func waitFor(t *testing.T, what string, limit time.Duration, fn func() error) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		err := fn()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: still not after %s: %v", what, limit, err)
		}
		time.Sleep(3 * time.Second)
	}
}

var web = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// answers asks a page and accepts any answer an app that is up gives.
func answers(url string) error {
	resp, err := web.Get(url)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("%s answered %s", url, resp.Status)
	}
	return nil
}

// up waits until each app runs, is not starting, and its page answers.
func (l *lab) up(as []realApp) {
	l.t.Helper()
	var waiting string
	defer func() { // the wait gave up: the app's own log says why
		if waiting != "" {
			_, _ = l.try("logs", waiting)
		}
	}()
	for _, a := range as {
		waiting = a.id
		waitFor(l.t, a.id+" up and answering", 10*time.Minute, func() error {
			s, ok := l.status()[a.id]
			switch {
			case !ok:
				return errors.New("not in status")
			case s.State != "running":
				return fmt.Errorf("state %q", s.State)
			case s.Health == "starting" || s.Health == "unhealthy":
				return fmt.Errorf("health %q", s.Health)
			case s.URL == "":
				return nil
			}
			return answers(strings.TrimRight(s.URL, "/") + a.page)
		})
	}
	waiting = ""
}

// url is an app's address on this machine.
func (l *lab) url(id string) string {
	return strings.TrimRight(l.status()[id].URL, "/")
}

// request sends a JSON request and decodes the answer into out.
func request(method, url string, body any, out any, header ...string) error {
	var r io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := web.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s %s", method, url, resp.Status, tail(string(data), 5))
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// requestText is request for an answer that is plain text.
func requestText(method, url string, body any, out *string) error {
	data, _ := json.Marshal(body)
	resp, err := web.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	text, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %s %s", method, url, resp.Status, tail(string(text), 5))
	}
	*out = string(text)
	return nil
}

// docker runs the docker CLI.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// pull gets an image as the homelab does, waiting out a registry that asks
// for a moment: docker's own pull and run give up at its first answer.
func pull(t *testing.T, image string) {
	t.Helper()
	client, err := engine.New()
	if err != nil {
		t.Fatal(err)
	}
	if err := client.EnsureImage(context.Background(), image); err != nil {
		t.Fatalf("pulling %s: %v", image, err)
	}
}

// container is an app's running container's name.
func (l *lab) container(id string) string {
	l.t.Helper()
	out := docker(l.t, "ps", "--filter", "label=com.docker.compose.service="+id, "--format", "{{.Names}}")
	name, _, _ := strings.Cut(out, "\n")
	if name == "" {
		l.t.Fatalf("no running container for %s", id)
	}
	return name
}

// TestAHomelabsLife is the nightly run: each step needs the ones before
// it, so the first failure ends the run, and the diagnostics report is
// kept for the artifact.
func TestAHomelabsLife(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Fatal("docker is not installed")
	}
	l := newLab(t)
	as := chosen()
	ids := make([]string, len(as))
	for i, a := range as {
		ids[i] = a.id
	}
	t.Cleanup(func() {
		if t.Failed() {
			l.keepReport()
		}
		if os.Getenv("REALDOCKER_KEEP") == "" {
			_, _ = l.try("uninstall", "--data", "--apply")
		}
	})

	step := func(name string, fn func(t *testing.T)) {
		if !t.Run(name, func(t *testing.T) { l.t = t; fn(t) }) {
			t.FailNow()
		}
		l.t = t
	}

	// An older ntfy first, so the update below has a newer one to move to.
	step("an older ntfy to update from", func(t *testing.T) {
		if !slices.Contains(ids, "ntfy") {
			t.Skip("ntfy is not in this run")
		}
		pull(t, "binwiederhier/ntfy:"+ntfyOld)
		docker(t, "tag", "binwiederhier/ntfy:"+ntfyOld, "binwiederhier/ntfy:latest")
	})

	step("install", func(t *testing.T) {
		var now []string
		for _, a := range as {
			if !a.later && a.key == "" {
				now = append(now, a.id)
			}
		}
		l.run(append([]string{"install"}, append(now, "--apply")...)...)
		// A new household's homelab: up starts the small baseline, as in a
		// folder the desktop app made, not the full one a clone has.
		l.setEnv("HOMELAB_BASELINE", "small")
		// The agent's nightly updates twelve hours from now, not at 4:00:
		// a run across 4:00 had ntfy updated under it, before its own update.
		loc, err := time.LoadLocation(l.env("TZ"))
		if err != nil {
			loc = time.UTC
		}
		l.setEnv("WATCHTOWER_SCHEDULE", fmt.Sprintf("0 0 %d * * *", (time.Now().In(loc).Hour()+12)%24))
		// The media drive's folders, as a machine with its drive has
		// them: Duplicati waits for them, and move in checks they are
		// there before it unpacks onto them.
		for _, key := range []string{"MEDIA_ROOT", "DOWNLOADS_ROOT", "IMMICH_UPLOAD_LOCATION"} {
			if dir := l.env(key); dir != "" {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
		}
		// Then the apps that need a key, once it is in: the homelab is set up by now.
		for _, a := range as {
			if a.key != "" {
				l.setEnv(a.key, "not-a-real-key")
				l.run("install", a.id, "--apply")
			}
		}
		l.run("up", "--apply")
		l.up(slices.DeleteFunc(slices.Clone(as), func(a realApp) bool { return a.later }))
	})

	step("doctor", func(t *testing.T) {
		out := l.run("doctor")
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, "✗") && !doctorExpected(line) {
				t.Errorf("doctor: %s", strings.TrimSpace(line))
			}
		}
	})

	step("the engine's API reads what the docker command does", func(t *testing.T) { l.apiReadsAsTheCLI(t) })
	step("the agent's stream carries a stop behind its back, with Status", func(t *testing.T) { l.agentStreamsStatus(t) })

	step("alerts set up", func(t *testing.T) {
		if !slices.Contains(ids, "ntfy") {
			t.Skip("ntfy is not in this run")
		}
		l.run("notify", "setup", "--apply")
		if l.env("NTFY_PUBLISH_TOKEN") == "" || l.env("NTFY_READ_TOKEN") == "" {
			t.Fatal("notify setup left no tokens in .env")
		}
		l.run("notify", "test")
		waitFor(t, "the test alert in ntfy", time.Minute, func() error { return l.alerted("") })
	})

	step("data in each app", func(t *testing.T) {
		for _, a := range as {
			if a.seed != nil {
				if err := a.seed(l); err != nil {
					t.Fatalf("%s: %v", a.id, err)
				}
			}
		}
	})

	step("Status no slower than the last good run", func(t *testing.T) { l.statusTiming(t, len(ids)) })

	step("the nightly backup", func(t *testing.T) {
		l.run("backup", "--apply")
		if slices.Contains(ids, "paperless") {
			dumps, _ := filepath.Glob(filepath.Join(l.root, "recovery-staging", "databases", "*paperless*"))
			if len(dumps) == 0 {
				t.Error("no Paperless dump in recovery-staging/databases")
			}
		}
	})

	step("the app's page against this homelab", func(t *testing.T) { l.appPage(t, ids) })

	// Status' Stop, Start and Restart, as its row menu runs them (quality-loop Q2).
	step("Status' Stop, Start and Restart", func(t *testing.T) {
		i := slices.IndexFunc(as, func(a realApp) bool { return a.id == "ntfy" })
		if i < 0 {
			t.Skip("ntfy is not in this run")
		}
		l.startAndRestart(t, as[i])
	})

	step("the watchdog brings back what broke", func(t *testing.T) { l.watchdogCases(t, ids) })

	step("an update, then its rollback", func(t *testing.T) {
		if !slices.Contains(ids, "ntfy") {
			t.Skip("ntfy is not in this run")
		}
		before := l.image("ntfy")
		l.run("update", "ntfy", "--apply")
		l.up(as[:1])
		after := l.image("ntfy")
		if after == before {
			t.Fatalf("the update left ntfy on %s", before)
		}
		// A copy of its data from just before (ADR-0020), then something
		// written after the update, which the rollback sets aside.
		copies, _ := filepath.Glob(filepath.Join(l.root, "recovery-staging", "before-update", "ntfy", "*", "copy.json"))
		if len(copies) != 1 {
			t.Fatalf("copies made before the update: %v", copies)
		}
		since := filepath.Join(l.root, "data", "appdata", "ntfy", "cache", "since-the-update.txt")
		if err := os.WriteFile(since, []byte("written after the update\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		l.run("rollback", "ntfy", "--apply")
		l.up(as[:1])
		if back := l.image("ntfy"); back != before {
			t.Fatalf("the rollback put ntfy on %s, not %s", back, before)
		}
		// The update migrated ntfy's databases to a schema the older ntfy
		// refuses (ntfyOld): it answers again only on its data from before
		// the update, with the tokens notify setup made then.
		if err := checkNtfy(l); err != nil {
			t.Errorf("ntfy after the rollback, on its data from before the update: %v", err)
		}
		if _, err := os.Stat(since); !os.IsNotExist(err) {
			t.Errorf("the file written after the update is still in ntfy's folder: %v", err)
		}
		aside, _ := filepath.Glob(filepath.Join(l.root, "recovery-staging", "rolled-back", "ntfy", "*", "*cache*.tar.gz"))
		if len(aside) != 1 || !tarHas(t, aside[0], "since-the-update.txt") {
			t.Errorf("the file written after the update was not set aside: %v", aside)
		}
		l.run("updates", "release", "ntfy")
	})

	// The same update again, but this time ntfy hangs before the watchdog
	// ever sees it well: the watchdog puts back the image and, as nothing
	// new can have been written, its data from just before (ADR-0020).
	step("an update that never came up well, put back by the watchdog", func(t *testing.T) {
		if !slices.Contains(ids, "ntfy") {
			t.Skip("ntfy is not in this run")
		}
		before := l.image("ntfy")
		l.run("update", "ntfy", "--apply")
		l.up(as[:1])
		if l.image("ntfy") == before {
			t.Fatalf("the update left ntfy on %s", before)
		}
		docker(t, "kill", "--signal", "STOP", l.container("ntfy"))
		waitFor(t, "ntfy unhealthy", 6*time.Minute, func() error {
			if h := l.status()["ntfy"].Health; h != "unhealthy" {
				return fmt.Errorf("health %q", h)
			}
			return nil
		})
		since := filepath.Join(l.root, "data", "appdata", "ntfy", "cache", "while-it-hung.txt")
		if err := os.WriteFile(since, []byte("written while ntfy hung\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// The watchdog leaves an update alone for its first 20 minutes
		// (updates.Settle): the update is made that long ago here.
		path := updates.HistoryPath(l.root)
		hist := updates.LoadHistory(path)
		r := hist.Apps["ntfy"]
		if r == nil || r.Previous == "" || !r.HealthyAfter.IsZero() {
			t.Fatalf("ntfy's update record: %+v", r)
		}
		r.Updated = time.Now().Add(-updates.Settle - time.Minute)
		if err := hist.Save(path); err != nil {
			t.Fatal(err)
		}
		out, _ := l.try("watchdog")
		if !strings.Contains(out, "with its data from just before the update") {
			t.Fatalf("the watchdog did not put ntfy back with its data:\n%s", tail(out, 20))
		}
		l.up(as[:1])
		if back := l.image("ntfy"); back != before {
			t.Fatalf("the watchdog put ntfy on %s, not %s", back, before)
		}
		if err := checkNtfy(l); err != nil {
			t.Errorf("ntfy after the watchdog put it back, on its data from before the update: %v", err)
		}
		if _, err := os.Stat(since); !os.IsNotExist(err) {
			t.Errorf("the file written while ntfy hung is still in its folder: %v", err)
		}
		aside, _ := filepath.Glob(filepath.Join(l.root, "recovery-staging", "rolled-back", "ntfy", "*", "*cache*.tar.gz"))
		found := false
		for _, a := range aside {
			found = found || tarHas(t, a, "while-it-hung.txt")
		}
		if !found {
			t.Errorf("the file written while ntfy hung was not set aside: %v", aside)
		}
		l.run("updates", "release", "ntfy")
	})

	pack := filepath.Join(filepath.Dir(l.root), "homelab-move.tar")
	// The ntfy the rollback above left: older than binwiederhier/ntfy:latest,
	// so the move in must start it from the backup's record, not the newest.
	ntfyRan := ""
	step("moved out", func(t *testing.T) {
		// Finances as the household keeps it, to be back after the move in (quality-loop Q2).
		if err := saveFinances(l.root); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(ids, "ntfy") {
			ntfyRan = l.image("ntfy")
		}
		l.movedWhole(t, ids, pack, l.run("move", "out", "--to", pack, "--apply"))
	})

	step("wiped", func(t *testing.T) {
		l.run("uninstall", "--data", "--apply")
		for id, s := range l.status() {
			if slices.Contains(ids, id) && s.State != "missing" {
				t.Errorf("%s is %s after uninstall --data", id, s.State)
			}
		}
	})

	step("moved in, and the data is back", func(t *testing.T) {
		start := time.Now()
		l.run("move", "in", pack, "--apply")
		l.up(as)
		if ntfyRan != "" {
			if now := l.image("ntfy"); now != ntfyRan {
				t.Errorf("ntfy started on %s, not %s, the version from the backup", now, ntfyRan)
			}
		}
		for _, a := range as {
			if a.check != nil {
				if err := a.check(l); err != nil {
					t.Errorf("%s: %v", a.id, err)
				}
			}
		}
		if err := financesBack(l.root); err != nil {
			t.Errorf("Finances after the move in: %v", err)
		}
		if !t.Failed() {
			l.restoreTiming(t, len(as), time.Since(start))
		}
	})
}

// appPage serves the app's page from this homelab, the way a phone
// reaches it (homelab serve, the phone companion), pairs a phone allowed
// to make changes, and clicks through the page against the real
// containers with app/preview/real.mjs: Status lists each app, Backups
// shows the nightly backup's copies fresh, and Back up now runs to the
// end. Its screenshots of a failed step go with the run's report.
func (l *lab) appPage(t *testing.T, ids []string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serve := exec.CommandContext(ctx, l.bin, "--root", l.root, "--no-color", "serve", "--port", port)
	serve.Dir = l.root
	var log bytes.Buffer
	serve.Stdout, serve.Stderr = &log, &log
	if err := serve.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = serve.Wait() }()
	address := "http://127.0.0.1:" + port
	waitFor(t, "the phone companion", time.Minute, func() error {
		resp, err := http.Get(address + "/")
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return errors.New(resp.Status)
		}
		return nil
	})

	m := regexp.MustCompile(`enter (\S+) \(it works once`).FindStringSubmatch(l.run("phone", "pair", "--name", "Nightly run", "--can-change"))
	if m == nil {
		t.Fatal("phone pair printed no code")
	}
	var names []string
	for id, s := range l.status() {
		if slices.Contains(ids, id) {
			names = append(names, s.Name)
		}
	}
	slices.Sort(names)
	repo, _ := filepath.Abs("../..")
	shots := os.Getenv("REALDOCKER_ARTIFACTS")
	if shots == "" {
		shots = t.TempDir()
	}
	page := exec.Command("node", append([]string{filepath.Join("app", "preview", "real.mjs"), address, m[1], filepath.Join(shots, "app-page")}, names...)...)
	page.Dir = repo
	out, err := page.CombinedOutput()
	t.Logf("$ node app/preview/real.mjs %s <code> … (%d apps)\n%s", address, len(names), out)
	if err != nil {
		t.Fatalf("the app's page against this homelab: %v; the companion said:\n%s", err, tail(log.String(), 30))
	}
}

// statusTiming times the full Status list (status --json, what the app
// asks for) with every app running and holding data: the middle of three
// runs, after one that fills the caches a person's second look has too.
// With REALDOCKER_TIMING (a file), the last good run's times are read from
// it and this run's written back for the next; the workflow keeps it
// between runs and saves it only when the run passes. More than twice the
// last good run, and a second more, fails.
func (l *lab) statusTiming(t *testing.T, apps int) {
	l.status()
	var runs []int64
	for range 3 {
		start := time.Now()
		l.status()
		runs = append(runs, time.Since(start).Milliseconds())
	}
	slices.Sort(runs)
	l.thisRun.StatusMS, l.thisRun.Apps, l.thisRun.Parts = runs[1], apps, strings.TrimSpace(l.run("status", "--timing"))
	now := l.thisRun
	t.Logf("status --json took %d ms with %d apps (runs %v)\n%s", now.StatusMS, apps, runs, now.Parts)
	if path := os.Getenv("REALDOCKER_TIMING"); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &l.lastRun)
		}
	}
	last := l.lastRun
	if last.StatusMS > 0 {
		t.Logf("the last good run: %d ms with %d apps\n%s", last.StatusMS, last.Apps, last.Parts)
		if now.StatusMS > 2*last.StatusMS && now.StatusMS-last.StatusMS > 1000 {
			t.Errorf("Status took %d ms, more than twice the last good run's %d ms; the parts now:\n%s\nthen:\n%s", now.StatusMS, last.StatusMS, now.Parts, last.Parts)
		}
	} else {
		t.Log("no last good run to compare with yet")
	}
	l.summary(fmt.Sprintf("Status: %d ms with %d apps (the last good run: %s)", now.StatusMS, apps, msOr(last.StatusMS)))
	l.keepTiming(t)
}

// restoreTiming keeps the restore drill's time on record: from a wiped
// machine and the backup (homelab move in) to every app running and
// answering with its data, checked app by app. More than twice the last
// good run, and a minute more, fails, as a backup that takes far longer to
// bring back is one a household would wait on.
func (l *lab) restoreTiming(t *testing.T, apps int, took time.Duration) {
	l.thisRun.RestoreMS, l.thisRun.RestoreApps = took.Milliseconds(), apps
	last := l.lastRun.RestoreMS
	t.Logf("the restore drill: %d apps back with their data in %s (the last good run: %s)", apps, took.Round(time.Second), msOr(last))
	if last > 0 && took.Milliseconds() > 2*last && took.Milliseconds()-last > 60000 {
		t.Errorf("the restore took %s, more than twice the last good run's %s", took.Round(time.Second), time.Duration(last)*time.Millisecond)
	}
	l.summary(fmt.Sprintf("Restore drill: %d apps back with their data in %s, from a wiped machine and the backup (the last good run: %s)", apps, took.Round(time.Second), msOr(last)))
	l.keepTiming(t)
}

// rebuildTiming keeps the rebuild's time on record as restoreTiming keeps
// the move's: from a wiped machine and Duplicati's backup folder (homelab
// rebuild) to every app answering with its data on the version that wrote
// it. The rebuild job keeps a file of its own (REALDOCKER_TIMING), saved
// only when the run passes; more than twice the last good run, and a
// minute more, fails.
func (l *lab) rebuildTiming(t *testing.T, apps int, took time.Duration) {
	if path := os.Getenv("REALDOCKER_TIMING"); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &l.lastRun)
		}
	}
	l.thisRun.RebuildMS, l.thisRun.RebuildApps = took.Milliseconds(), apps
	last := l.lastRun.RebuildMS
	t.Logf("the rebuild: %d apps back with their data from Duplicati's backups in %s (the last good run: %s)", apps, took.Round(time.Second), msOr(last))
	if last > 0 && took.Milliseconds() > 2*last && took.Milliseconds()-last > 60000 {
		t.Errorf("the rebuild took %s, more than twice the last good run's %s", took.Round(time.Second), time.Duration(last)*time.Millisecond)
	}
	l.summary(fmt.Sprintf("Rebuild from Duplicati's backups: %d apps back with their data in %s, on a wiped machine (the last good run: %s)", apps, took.Round(time.Second), msOr(last)))
	l.keepTiming(t)
}

// msOr is a kept time in words, or that there is none yet.
func msOr(ms int64) string {
	if ms <= 0 {
		return "none yet"
	}
	return (time.Duration(ms) * time.Millisecond).Round(100 * time.Millisecond).String()
}

// keepTiming writes this run's times where the workflow keeps them.
func (l *lab) keepTiming(t *testing.T) {
	path := os.Getenv("REALDOCKER_TIMING")
	if path == "" {
		return
	}
	data, _ := json.MarshalIndent(l.thisRun, "", "  ")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// summary adds a line to the run's summary page on GitHub, when there is one.
func (l *lab) summary(line string) {
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, "- "+line)
}

// timing is a run's Status time and restore drill time (the life job), or
// its rebuild time (the rebuild job), kept for the next run.
type timing struct {
	StatusMS    int64  `json:"status_ms"`
	Apps        int    `json:"apps"`
	Parts       string `json:"parts"` // status --timing
	RestoreMS   int64  `json:"restore_ms,omitempty"`
	RestoreApps int    `json:"restore_apps,omitempty"`
	RebuildMS   int64  `json:"rebuild_ms,omitempty"`
	RebuildApps int    `json:"rebuild_apps,omitempty"`
}

// doctorExpected are the ✗ lines a fresh homelab on a CI runner has for
// reasons of its own (no domain, no jobs installed, no media drive).
func doctorExpected(line string) bool {
	for _, s := range []string{"MEDIA_ROOT", "media drive", "BACKUP_DESTINATION", "backup destination", "HEARTBEAT_URL"} {
		if strings.Contains(line, s) {
			return true
		}
	}
	return false
}

// image is the image ID ntfy's container runs.
func (l *lab) image(id string) string {
	return docker(l.t, "inspect", "--format", "{{.Image}}", l.container(id))
}

// keepReport makes the diagnostics report and copies it where the
// workflow uploads it from (REALDOCKER_ARTIFACTS).
func (l *lab) keepReport() {
	_, _ = l.try("report")
	dir := os.Getenv("REALDOCKER_ARTIFACTS")
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	reports, _ := filepath.Glob(filepath.Join(l.root, "scripts", "logs", "report-*.txt"))
	for _, r := range reports {
		if data, err := os.ReadFile(r); err == nil {
			_ = os.WriteFile(filepath.Join(dir, filepath.Base(r)), data, 0o644)
		}
	}
	logs, _ := filepath.Glob(filepath.Join(l.root, "scripts", "logs", "*.log"))
	for _, p := range logs {
		if data, err := os.ReadFile(p); err == nil {
			_ = os.WriteFile(filepath.Join(dir, filepath.Base(p)), data, 0o644)
		}
	}
}

// tarHas reports whether a gzipped tar holds a file of that name.
func tarHas(t *testing.T, path, name string) bool {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err != nil {
			return false
		}
		if filepath.Base(h.Name) == name {
			return true
		}
	}
}
