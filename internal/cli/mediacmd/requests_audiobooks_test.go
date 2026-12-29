package mediacmd

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// shelfAsks is ReadMeABook and Prowlarr at once, as ReadMeABook 1.4 answers.
type shelfAsks struct {
	asked  []time.Time
	refuse bool
	sites  bool // Prowlarr is up
	logins int
	looked int
}

func (s *shelfAsks) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	in := r.Header.Get("Authorization") == "Bearer in"
	switch p := r.URL.Path; {
	case p == "/api/auth/admin/login":
		s.logins++
		var b struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&b)
		if s.refuse || b.Username != "admin" || b.Password != "book-pass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"accessToken":"in"}`))
	case p == "/api/requests" && in && r.URL.Query().Get("status") == "awaiting_search":
		list := []map[string]any{}
		for _, t := range s.asked {
			list = append(list, map[string]any{"id": "x", "createdAt": t})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"requests": list})
	case p == "/api/admin/jobs" && in:
		_, _ = w.Write([]byte(`{"jobs":[{"id":"1","type":"audible_refresh"},{"id":"2","type":"retry_missing_torrents"}]}`))
	case p == "/api/admin/jobs/2/trigger" && in && r.Method == http.MethodPost:
		s.looked++
		_, _ = w.Write([]byte(`{"success":true}`))
	case p == "/api/v1/system/status" && s.sites && r.Header.Get("X-Api-Key") == "sites-key":
		_, _ = w.Write([]byte("{}"))
	default:
		http.NotFound(w, r)
	}
}

func shelfHome(t *testing.T, s *shelfAsks) (*Cmd, func(at time.Time) string) {
	t.Helper()
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &bytes.Buffer{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	f, err := os.OpenFile(filepath.Join(root, ".env"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\nREADMEABOOK_PORT=" + port + "\nPROWLARR_PORT=" + port + "\nREADMEABOOK_PASSWORD=book-pass\n")
	_ = f.Close()
	was := arrStartWait
	arrStartWait = 0
	t.Cleanup(func() { arrStartWait = was })
	ctrs := func(up bool) []docker.FakeContainer {
		return []docker.FakeContainer{
			{Name: "homelab_readmeabook-readmeabook-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_readmeabook", Service: "readmeabook"},
			{Name: "homelab_media_automation-prowlarr-1", Image: "x", Running: up, Health: "healthy", Project: "homelab_media_automation", Service: "prowlarr"},
		}
	}
	clitest.FakeDocker(t, ctrs(true))
	apps, _, err := h.arrRunning(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	dir := apps["prowlarr"].ConfigDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.xml"), []byte("<Config><ApiKey>sites-key</ApiKey></Config>"), 0o600); err != nil {
		t.Fatal(err)
	}
	return h, func(at time.Time) string {
		t.Helper()
		calls := clitest.FakeDocker(t, ctrs(s.sites))
		if err := h.tendAudiobooks(t.Context(), at); err != nil {
			t.Fatal(err)
		}
		return clitest.ReadCalls(t, calls)
	}
}

func rests(t *testing.T, h *Cmd, since time.Time) {
	t.Helper()
	rec := media.LoadRecord(h.Root)
	rec.ArrResting, rec.ArrStopped, rec.ArrRested = true, []string{"prowlarr"}, since
	if err := rec.Save(h.Root); err != nil {
		t.Fatal(err)
	}
	if err := stopped.Update(stopped.Path(h.Root), func(r stopped.Record) bool {
		r["prowlarr"] = stopped.Stop{Since: since, Why: WhyTidy}
		return true
	}); err != nil {
		t.Fatal(err)
	}
}

// Asked for while Prowlarr rests: it is woken, and ReadMeABook looks again once Prowlarr answers, and only once.
func TestAnAudiobookAskedForWhileProwlarrRestsIsLookedForAgain(t *testing.T) {
	now := time.Now()
	s := &shelfAsks{asked: []time.Time{now.Add(-time.Minute)}}
	h, tick := shelfHome(t, s)
	rests(t, h, now.Add(-time.Hour))
	if log := tick(now); !strings.Contains(log, "start prowlarr") {
		t.Fatalf("Prowlarr still rests:\n%s", log)
	}
	if s.looked != 0 {
		t.Fatal("told to look before Prowlarr answers")
	}
	s.sites = true
	tick(now.Add(time.Minute))
	if s.looked != 1 {
		t.Fatalf("looked %d times", s.looked)
	}
	tick(now.Add(2 * time.Minute))
	tick(now.Add(10 * time.Minute))
	if s.looked != 1 {
		t.Errorf("looked again at once: %d", s.looked)
	}
	tick(now.Add(7 * time.Hour))
	if s.looked != 2 {
		t.Errorf("not looked for again after %s: %d", lookAgainEvery, s.looked)
	}
}

// One nobody has doesn't keep them up, nor start them every few minutes: only at night, as Seerr's.
func TestAnAudiobookNobodyHasLetsProwlarrRest(t *testing.T) {
	now := time.Date(2026, 10, 6, 9, 0, 0, 0, time.Local)
	s := &shelfAsks{asked: []time.Time{now.Add(-48 * time.Hour)}}
	h, tick := shelfHome(t, s)
	rests(t, h, now)
	if log := tick(now.Add(time.Minute)); strings.Contains(log, "start") {
		t.Fatalf("started for one asked for two days ago:\n%s", log)
	}
	if log := tick(now.Add(7 * time.Hour)); strings.Contains(log, "start") {
		t.Errorf("looked for again by day:\n%s", log)
	}
	if log := tick(now.Add(16 * time.Hour)); !strings.Contains(log, "start prowlarr") {
		t.Errorf("never looked for again:\n%s", log)
	}
}

// Nothing waiting starts nothing; it is asked every five minutes, and after a refused sign-in left alone for hours.
func TestReadMeABookIsAskedNowAndThen(t *testing.T) {
	now := time.Now()
	s := &shelfAsks{}
	h, tick := shelfHome(t, s)
	rests(t, h, now)
	for i := range 6 {
		if log := tick(now.Add(time.Duration(i) * time.Minute)); strings.Contains(log, "start") {
			t.Fatalf("started with nothing asked for:\n%s", log)
		}
	}
	if s.logins != 2 {
		t.Errorf("signed in %d times in six minutes", s.logins)
	}
	s.refuse = true
	for i := 10; i < 70; i++ {
		tick(now.Add(time.Duration(i) * time.Minute))
	}
	if s.logins != 3 {
		t.Errorf("a refused sign-in was tried again: %d", s.logins)
	}
	if b, _ := os.ReadFile(requestsPath(h.Root)); strings.Contains(string(b), "book-pass") {
		t.Error("the password is in data/requests.json")
	}
}
