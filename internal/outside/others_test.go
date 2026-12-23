package outside

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

func names(os []Other) string {
	var out []string
	for _, o := range os {
		out = append(out, o.Name+" "+o.State)
	}
	return strings.Join(out, ", ")
}

// Home lists what runs, and what it watches whatever became of it.
func TestOthers(t *testing.T) {
	root := t.TempDir()
	up := time.Now().Add(-time.Hour)
	bot := docker.Container{Name: "bot", Image: "me/bot:1", Running: true, State: "running", StartedAt: up}
	sick := docker.Container{Name: "Sick", Running: true, State: "running", Health: "unhealthy"}
	plex := ctr("rusty", "plex", true)
	plex.Name = "plex"
	down := docker.Container{Name: "down", State: "exited", ExitCode: 1, StartedAt: up}
	loop := docker.Container{Name: "loop", State: "restarting", Running: true}
	idle := docker.Container{Name: "idle", State: "exited"} // not watched, not running: nothing to say
	running := []docker.Container{bot, sick, plex}
	all := append([]docker.Container{down, loop, idle}, running...)

	if got := names(Others(root, running, all)); got != "bot running, plex running, Sick unhealthy" {
		t.Errorf("none watched: %s", got)
	}
	write(t, File(root), `{"stacks": [{"name": "Rusty", "project": "rusty"}]}`)
	for _, name := range []string{"down", "loop", "lost", "bot"} {
		if err := applist.Watched.Set(root, name, true); err != nil {
			t.Fatal(err)
		}
	}
	got := Others(root, running, all)
	if names(got) != "bot running, down stopped, loop restarting, lost gone, plex running, Sick unhealthy" {
		t.Fatalf("watched: %s", names(got))
	}
	by := map[string]Other{}
	for _, o := range got {
		by[o.Name] = o
	}
	if o := by["bot"]; !o.Watched || o.Listed || o.Wrong != "" || o.Image != "me/bot:1" || o.Since == nil || !o.Since.Equal(up) {
		t.Errorf("bot: %+v", o)
	}
	if o := by["down"]; o.Wrong != "stopped (exit code 1)" || o.Since != nil {
		t.Errorf("a stopped one says how, and not since when it's up: %+v", o)
	}
	if o := by["plex"]; !o.Watched || !o.Listed {
		t.Errorf("data/outside.json watches Plex: %+v", o)
	}
	if o := by["Sick"]; o.Watched || o.Wrong != "running but unhealthy" {
		t.Errorf("Sick: %+v", o)
	}

	// The watchdog: the watched ones, Plex left to its stack's own checks.
	checks := byName(Watched(root, all))
	if len(checks) != 4 || checks["bot"].Err != nil || checks["down"].Problem() != "stopped (exit code 1)" || checks["loop"].Problem() != "keeps restarting" || checks["lost"].Problem() != gone {
		t.Errorf("checks: %+v", checks)
	}
}

// Only what is there, and isn't the homelab's, can be watched; anything can
// be let go, also one long gone.
func TestWatch(t *testing.T) {
	root := t.TempDir()
	others := []Other{{Name: "bot", State: "running"}, {Name: "lost", State: "gone", Watched: true}, {Name: "plex", State: "running", Watched: true, Listed: true}}
	for name, want := range map[string]string{"sonarr": "no container named", "lost": "no container named", "plex": "outside.json"} {
		if err := Watch(root, name, true, others); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("watch %s: %v", name, err)
		}
	}
	if err := Watch(root, "plex", false, others); err == nil {
		t.Error("the page let go of a stack only its file can")
	}
	if err := Watch(root, "bot", true, others); err != nil {
		t.Fatal(err)
	}
	if got, err := applist.Watched.Read(root); err != nil || strings.Join(got, ",") != "bot" {
		t.Errorf("watched: %v, %v", got, err)
	}
	if fi, err := os.Stat(applist.Watched.Path(root)); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Errorf("the record: %v, %v", fi, err)
	}
	for _, name := range []string{"bot", "lost"} {
		if err := Watch(root, name, false, nil); err != nil {
			t.Errorf("unwatch %s: %v", name, err)
		}
	}
	if got, _ := applist.Watched.Read(root); len(got) != 0 {
		t.Errorf("still watched: %v", got)
	}
}

// A list that can't be read is said, not taken for none watched.
func TestWatchedListUnreadable(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "data", "watched.json"), `{"apps": ["bot"`)
	got := Watched(root, nil)
	if len(got) != 1 || got[0].OK() || !strings.Contains(got[0].Problem(), "watched.json") {
		t.Errorf("checks: %+v", got)
	}
}
