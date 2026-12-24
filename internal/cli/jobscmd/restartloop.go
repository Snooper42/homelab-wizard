package jobscmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// A restart that keeps failing: Docker's restart policy starts an app that
// stops on its own again, forever. One it restarted loopRestarts times in
// loopWithin, and still not settled, is stopped instead, kept as stopped by
// the watchdog (data/stopped.json, so nothing starts it by itself), and
// alerted with its last log lines. Starting it again, from Status or homelab
// start, forgets that. AUTO_HEAL=false leaves it to Docker, as it leaves the
// watchdog's restarts.
const (
	loopRestarts = 3
	loopWithin   = time.Hour
	// loopLines is how much of its log the alert carries.
	loopLines = 10
)

// RestartsPath keeps each app's restart count as the watchdog saw it, over
// the last loopWithin.
func RestartsPath(root string) string { return filepath.Join(root, "data", "restarts.json") }

// RestartSeen is an app's container's restart count at one watchdog run.
type RestartSeen struct {
	At    time.Time `json:"at"`
	Count int       `json:"count"`
}

// RestartsWithin adds count at now to what was seen of one container, and
// says how many times Docker restarted it within loopWithin: the rise from
// the lowest count seen in that time. A count lower than one seen before is a
// new container (made again by an update or homelab up), which starts from
// nothing.
func RestartsWithin(seen []RestartSeen, count int, now time.Time) (n int, kept []RestartSeen) {
	for _, s := range seen {
		if now.Sub(s.At) <= loopWithin && s.Count <= count {
			kept = append(kept, s)
		}
	}
	kept = append(kept, RestartSeen{At: now, Count: count})
	low := count
	for _, s := range kept {
		low = min(low, s.Count)
	}
	return count - low, kept
}

// Settled says a container is well for now: running, not between restarts,
// its health check not failing or still deciding, and up a minute. One that
// restarted a few times while its database started and runs since is left.
func Settled(c docker.Container, now time.Time) bool {
	return c.Running && c.State != "restarting" && c.Health != "unhealthy" && c.Health != "starting" && now.Sub(c.StartedAt) > time.Minute
}

// stopRestartLoops stops the apps in a crash loop and returns the IDs it
// stopped, with a few lines for the alert on each. Apps stopped on purpose
// already, and apps updated lately (the rollback decides), are left.
func (h *Cmd) stopRestartLoops(ctx context.Context, client *docker.Client, containers []docker.Container, env map[string]string, now time.Time) (ids []string, lines []string) {
	if strings.EqualFold(env["AUTO_HEAL"], "false") {
		return nil, nil
	}
	// Another job changing the homelab has the turn (an update takes an app
	// down and up again): its apps are its own until it ends, as in heal.
	if h.JobRunning() {
		return nil, nil
	}
	path := RestartsPath(h.Root)
	seen := map[string][]RestartSeen{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &seen)
	}
	held := stopped.Load(stopped.Path(h.Root))
	hist := updates.LoadHistory(updates.HistoryPath(h.Root))
	rollback := !strings.EqualFold(env["AUTO_ROLLBACK"], "false")
	report := detect.Analyze(h.Catalog, containers)
	next := map[string][]RestartSeen{}
	counts := map[string]int{}
	for _, a := range h.Catalog.Apps {
		st, m := report.State(a.ID)
		if st != detect.Running || m == nil || m.How != detect.ByLabel || m.Container.RestartPolicy == "no" {
			continue
		}
		n, kept := RestartsWithin(seen[a.ID], m.Container.Restarts, now)
		next[a.ID] = kept
		if n < loopRestarts || Settled(m.Container, now) || held.Has(a.ID) {
			continue
		}
		if r := hist.Apps[a.ID]; rollback && r != nil && r.Previous != "" && now.Sub(r.Updated) <= updates.Watch {
			continue // the rollback decides
		}
		counts[a.ID] = n
	}
	var loops []*catalog.App
	for _, a := range h.Catalog.Apps {
		if _, ok := counts[a.ID]; ok {
			loops = append(loops, a)
		}
	}
	for _, pa := range h.ByProject(loops) {
		for _, id := range pa.IDs {
			a, _ := h.Catalog.Get(id)
			_, m := report.State(id)
			tail := h.lastLogLines(ctx, client, m.Container.Name)
			if err := client.Compose(ctx, h.Project(pa.File), pa.Profiles, "stop", id); err != nil {
				h.UI.Warn("stop %s, which keeps restarting: %v", id, err)
				continue
			}
			n := counts[id]
			err := stopped.Update(stopped.Path(h.Root), func(r stopped.Record) bool {
				r[id] = stopped.Stop{Since: now.Truncate(time.Second), Why: stopped.KeptRestarting, Restarts: n}
				return true
			})
			if err != nil {
				h.UI.Warn("could not keep that %s was stopped: %v", id, err)
			}
			delete(next, id)
			h.UI.Warn("stopped %s: Docker restarted it %d times in an hour", a.Name(), n)
			if tail != "" {
				h.UI.Printf("%s\n", indent(tail, "    "))
			}
			line := fmt.Sprintf("%s restarted %d times in an hour, so the watchdog stopped it.", a.Name(), n)
			if tail != "" {
				line += " Its last lines:\n" + tail
			}
			ids = append(ids, id)
			lines = append(lines, line)
			h.Record("stop", id, history.Watchdog, fmt.Sprintf("Stopped %s: it restarted %d times in an hour", a.Name(), n))
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
		data, _ := json.MarshalIndent(next, "", "  ")
		_ = lockedfile.Write(path, append(data, '\n'), 0o600)
	}
	return ids, lines
}

// lastLogLines is the end of a container's log, both its streams, each line
// cut to a phone's width, with the homelab's secrets taken out.
func (h *Cmd) lastLogLines(ctx context.Context, client *docker.Client, name string) string {
	lctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := procattr.Hide(exec.CommandContext(lctx, client.Bin, "logs", "--tail", fmt.Sprint(loopLines), name)).CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(explain.Redact(cli.Redact(logwatch.Tidy(string(out)), h.SecretValues())), "\n"), "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if r := []rune(l); len(r) > 160 {
			l = string(r[:159]) + "…"
		}
		lines = append(lines, l)
	}
	return strings.Join(lines, "\n")
}

// indent puts pre before each line of s.
func indent(s, pre string) string { return pre + strings.ReplaceAll(s, "\n", "\n"+pre) }
