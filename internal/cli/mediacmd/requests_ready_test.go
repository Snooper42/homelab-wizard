package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// The agent's minute tells of what Jellyfin has, in an alert, and names it nowhere else; turned off, it says nothing.
func TestReadyToWatchIsAnAlert(t *testing.T) {
	now := time.Now()
	h, a, tick := requestsHome(t, now)
	var told []string
	was := cli.DesktopNotify
	t.Cleanup(func() { cli.DesktopNotify = was })
	cli.DesktopNotify = func(_ context.Context, title, body string) error { told = append(told, title+": "+body); return nil }
	has := `{"Items":[]}`
	jelly := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(has)) }))
	t.Cleanup(jelly.Close)
	set := func(key, value string) {
		t.Helper()
		if err := h.SetEnv(key, value); err != nil {
			t.Fatal(err)
		}
	}
	set("JELLYFIN_PORT", jelly.URL[strings.LastIndex(jelly.URL, ":")+1:])
	set("JELLYFIN_API_KEY", "k")
	drive := t.TempDir()
	set("MEDIA_ROOT", drive)
	set("DOWNLOADS_ROOT", drive)
	film := func(id int) map[string]any {
		return map[string]any{"id": id, "type": "movie", "status": 2, "createdAt": now, "updatedAt": now, "media": map[string]any{"tmdbId": id, "status": 5}}
	}
	step := func() { now = now.Add(5 * time.Minute); tick(true, now) }
	asked := `{"items":{"movies-275":{"kind":"movies","id":275,"title":"Fargo","year":1996,"at":"2026-01-01T00:00:00Z","sent":"2026-01-01T00:00:00Z"}}}`

	step()
	if err := os.WriteFile(filepath.Join(h.Root, "data", "asked.json"), []byte(asked), 0o600); err != nil {
		t.Fatal(err)
	}
	a.all = []map[string]any{film(275)}
	step()
	if len(told) != 0 {
		t.Fatalf("told before Jellyfin has it: %q", told)
	}
	has = `{"Items":[{"Id":"x","Type":"Movie","ProviderIds":{"Tmdb":"275"}}]}`
	if err := os.RemoveAll(drive); err != nil {
		t.Fatal(err)
	}
	step()
	if len(told) != 0 {
		t.Fatalf("told with the drive unplugged: %q", told)
	}
	if err := os.MkdirAll(drive, 0o755); err != nil {
		t.Fatal(err)
	}
	step()
	step()
	if len(told) != 1 || told[0] != "Ready to watch: Fargo (1996)" {
		t.Fatalf("told %q", told)
	}
	if out := h.UI.Out.(*bytes.Buffer).String(); !strings.Contains(out, "Ready to watch: 1") || strings.Contains(out, "Fargo") {
		t.Errorf("the job says:\n%s", out)
	}

	set("READY_ALERTS", "false")
	step()
	if _, err := os.Stat(filepath.Join(h.Root, "data", "ready.json")); err == nil {
		t.Error("turned off, it still keeps count")
	}
	a.all = append(a.all, film(9))
	has = `{"Items":[{"Id":"x","Type":"Movie","ProviderIds":{"Tmdb":"9"}}]}`
	step()
	set("READY_ALERTS", "true")
	step()
	step()
	if len(told) != 1 {
		t.Errorf("told of what came while it was off: %q", told[1:])
	}
}

func TestReadyAlertsWords(t *testing.T) {
	var many []string
	for i := range 12 {
		many = append(many, fmt.Sprint("F", i))
	}
	for _, c := range []struct {
		names    []string
		lists    bool
		body     string
		priority int
	}{
		{many[:2], false, "F0\nF1", 3},
		{many[:10], false, strings.Join(many[:10], "\n"), 3},
		{many, false, "12 titles: F0, F1, F2 and 9 more", 3},
		{many[:3], true, "3 from your lists: F0, F1, F2", 2},
		{many[:4], true, "4 from your lists: F0, F1, F2 and 1 more", 2},
	} {
		m := readyAlert(c.names, c.lists)
		if m.Title != "Ready to watch" || m.Body != c.body || m.Priority != c.priority || len(m.Actions) != 1 || m.Actions[0] != (notify.Action{Label: "Library", URL: "homelab://library"}) {
			t.Errorf("%d, %v: %+v", len(c.names), c.lists, m)
		}
		if b, err := json.Marshal(m); err != nil || len(b) > 900 {
			t.Errorf("%d bytes, %v", len(b), err)
		}
	}
}
