package jobscmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/turn"
)

// A drive that drops out for a moment and comes back is there again for the computer, and not for an app that ran
// through it: its folder answers "Bad file descriptor" until the app is restarted. Nothing else shows it: the app runs
// and answers, with its library gone (Navidrome greyed every album, the owner, Dec 27).

// lostWait is how long one folder may take to be read, here or in an app: a drive asleep needs a few seconds.
const lostWait = 20 * time.Second

// lostAgain is how long a restart that didn't help isn't tried again.
const lostAgain = 6 * time.Hour

// lostWords are what a folder says whose drive went from under it.
var lostWords = []string{"bad file descriptor", "stale file handle", "stale nfs file handle", "input/output error", "transport endpoint is not connected", "no such device"}

// DriveThere and HasFiles look at this computer's drives; tests stand in for them.
var DriveThere, HasFiles = diskspace.Mounted, hasFiles

// hasFiles reports whether a folder can be read here and has something in it. A drive that hangs has nothing to say.
func hasFiles(dir string) bool {
	said := make(chan bool, 1)
	go func() {
		f, err := os.Open(dir)
		if err != nil {
			said <- false
			return
		}
		defer f.Close()
		names, _ := f.Readdirnames(1)
		said <- len(names) > 0
	}()
	select {
	case ok := <-said:
		return ok
	case <-time.After(lostWait):
		return false
	}
}

// LostDrive is the drive a running app can no longer read though the computer can, or "". An app that can't be asked
// (no ls in it, no permission) has lost nothing as far as anyone can tell.
func LostDrive(ctx context.Context, client *docker.Client, c docker.Container, has func(string) bool) string {
	if !c.Running || !strings.HasPrefix(c.Project(), "homelab") {
		return ""
	}
	for _, m := range c.Mounts {
		d := ExternalDrive(m.Source)
		if m.Type != "bind" || d == "" || !has(m.Source) {
			continue
		}
		ask, cancel := context.WithTimeout(ctx, lostWait)
		out, err := client.Runner.Output(ask, client.Bin, "exec", c.ID, "ls", "-A", m.Target)
		cancel()
		if err != nil {
			said := strings.ToLower(err.Error())
			if slices.ContainsFunc(lostWords, func(w string) bool { return strings.Contains(said, w) }) {
				return d
			}
			continue
		}
		// Empty there and not here: it holds the empty folder the drive left behind.
		if strings.TrimSpace(string(out)) == "" && has(m.Source) {
			return d
		}
	}
	return ""
}

// LostDrives restarts the apps that lost their drive, and says so; one that a restart didn't help fails a check.
func (h *Cmd) LostDrives(ctx context.Context, client *docker.Client, containers []docker.Container, env map[string]string, scheduled bool, now time.Time) []health.Result {
	if !slices.ContainsFunc(containers, func(c docker.Container) bool {
		return slices.ContainsFunc(c.Binds, func(b string) bool { d := ExternalDrive(b); return d != "" && DriveThere(d) })
	}) {
		return nil
	}
	_, busy := turn.First(h.Root)
	may := scheduled && !strings.EqualFold(env["AUTO_HEAL"], "false") && (!busy || os.Getenv(turn.Env) != "")
	held, last := stopped.Load(stopped.Path(h.Root)), map[string]time.Time{}
	if data, err := os.ReadFile(HealPath(h.Root)); err == nil {
		_ = json.Unmarshal(data, &last)
	}
	var back, still []string
	healed, gone := map[string]time.Time{}, map[string]bool{} // drives a restart didn't bring back: the runtime lost them itself
	for _, c := range containers {
		drive := LostDrive(ctx, client, c, HasFiles)
		if drive == "" || ctx.Err() != nil {
			continue
		}
		id, key := c.Service(), "drive "+c.Service()
		name := id
		if a, ok := h.Catalog.Get(id); ok {
			name = a.Name()
		}
		if !may || gone[drive] || held.Has(id) || now.Sub(last[key]) < lostAgain {
			still = append(still, name)
			continue
		}
		// A link already playing comes over the internet, drive or no drive: a restart would stop it. The next pass asks again.
		if (id == "jellyfin" || id == "decypharr") && h.Links().Playing(ctx, env) {
			h.UI.Info("%s lost its drive: restarted once nothing plays", name)
			continue
		}
		healed[key] = now
		if _, err := client.Runner.Output(ctx, client.Bin, "restart", c.ID); err != nil {
			h.UI.Warn("restart %s: %v", id, err)
			still = append(still, name)
			continue
		}
		h.NoteStarted(whyDrive, id)
		if LostDrive(ctx, client, c, HasFiles) == drive {
			h.Record("heal", id, history.Watchdog, "Restarted "+name+", which still can't read its drive")
			gone[drive] = true
			still = append(still, name)
			continue
		}
		h.Record("heal", id, history.Watchdog, "Restarted "+name+": it had lost its drive")
		back = append(back, name)
	}
	if len(healed) > 0 {
		h.noteHealed(HealPath(h.Root), healed, now)
	}
	if len(back) > 0 {
		h.UI.Info("restarted, their drive was lost to them: %s", strings.Join(back, ", "))
		h.Alert(ctx, "tunnel-watchdog", notify.Message{Kind: notify.KindBack, Title: "Homelab: a drive came back", Body: "Restarted " + strings.Join(back, ", ") + " to see it again.", Tags: []string{"arrows_counterclockwise"}})
	}
	r := health.Result{Name: "apps' drive", Status: 200}
	if len(still) > 0 {
		r.Err = errors.New(strings.Join(still, ", ") + " can't read it: quit " + h.Host.Runtime + " and open it again")
	}
	return []health.Result{r}
}
