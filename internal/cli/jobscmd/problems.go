package jobscmd

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/logwatch"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/setup"
)

// The look goes through every log a few times a day, and sooner while something is wrong, so that what was put right
// clears within the hour.
const (
	lookEvery = 6 * time.Hour
	lookAgain = time.Hour
	lookFor   = 90 * time.Second // all of it
	lookMany  = 4                // logs read at a time
)

// ContainerLog is the last lines of a container's log over the last day, each with Docker's time before it and no
// colors, which would hide a password's name from what takes passwords out.
func ContainerLog(ctx context.Context, client *docker.Client, container string, lines int) (string, error) {
	out, err := procattr.Hide(exec.CommandContext(ctx, client.Bin, "logs", "--timestamps", "--since", "24h", "--tail", fmt.Sprint(lines), container)).CombinedOutput()
	return logwatch.Plain(string(out)), err
}

// look reads every running app's log and tests the saved keys, when it is time to, and keeps what it found.
func (h *Cmd) look(ctx context.Context, client *docker.Client, report *detect.Report, env map[string]string, asked bool, now time.Time) logwatch.Found {
	was := logwatch.Load(h.Root)
	every := lookEvery
	if len(was.Apps)+len(was.Keys) > 0 {
		every = lookAgain
		if asked {
			every = 0
		}
	}
	if since := now.Sub(was.At); since >= 0 && since < every {
		return was
	}
	ctx, cancel := context.WithTimeout(ctx, lookFor)
	defer cancel()
	found := logwatch.Found{At: now, Apps: map[string][]logwatch.Problem{}, Keys: map[string]string{}, Right: was.Right}
	secrets := h.SecretValues()
	var mu sync.Mutex
	var wg sync.WaitGroup
	turn := make(chan struct{}, lookMany)
	for _, a := range h.Catalog.Apps {
		c, ok := cli.RunningContainer(report, a.ID)
		if !ok {
			continue
		}
		wg.Go(func() {
			turn <- struct{}{}
			defer func() { <-turn }()
			log, err := ContainerLog(ctx, client, c.Name, 5000)
			if err != nil {
				// Not read this time: what it had stays, rather than reading as put right.
				if old := was.Apps[a.ID]; len(old) > 0 {
					mu.Lock()
					found.Apps[a.ID] = old
					mu.Unlock()
				}
				return
			}
			back := slices.DeleteFunc(logwatch.Read(explain.Redact(cli.Redact(log, secrets))), func(p logwatch.Problem) bool { return !p.Repeats(now) })
			back = was.Still(a.ID, back)
			for i := range back {
				back[i].Repeating = true
			}
			if len(back) > 0 {
				mu.Lock()
				found.Apps[a.ID] = back
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	t := setup.Tester{Env: env, Root: h.Root, CloudflareURL: cli.CloudflareAPI}
	for _, k := range setup.SavedKeys {
		if k.Key == "TUNNEL_TOKEN" && found.Keys["CLOUDFLARE_API_TOKEN"] != "" {
			continue // asked with the token just turned away
		}
		if why, refused := t.Refused(ctx, k.Key); refused {
			found.Keys[k.Key] = cli.Redact(why, secrets)
		}
	}
	if err := found.Save(h.Root); err != nil {
		h.UI.Warn("could not keep what the logs said: %v", err)
	}
	return found
}

// The checks' names: "log (Nginx Proxy Manager)" and "saved key (Cloudflare API token)", which Home shows in fewer words.
const (
	logCheck = "log ("
	keyCheck = "saved key ("
)

// problemChecks is a failing check for each app whose log keeps saying something the homelab knows to matter, and each
// saved key turned away, and a passing one for each that was failing and no longer is. Errors it doesn't know are on the
// app's own page only: plenty of healthy apps repeat one.
func (h *Cmd) problemChecks(found logwatch.Found, was health.State) []health.Result {
	var results []health.Result
	now := map[string]bool{}
	add := func(name string, err error) {
		now[name] = true
		results = append(results, health.Result{Name: name, Err: err})
	}
	for _, a := range h.Catalog.Apps {
		for _, p := range found.Apps[a.ID] {
			if logwatch.Tell(p.Known) {
				add(logCheck+a.Name()+")", fmt.Errorf("%s, %d times since %s. Its page in Homelab says what to do", p.Title, p.Count, p.First.Local().Format("Mon 3:04 PM")))
				break
			}
		}
	}
	for _, k := range setup.SavedKeys {
		if why := found.Keys[k.Key]; why != "" {
			add(keyCheck+k.Label+")", errors.New("it no longer works ("+why+"). Save a new one in Settings"))
		}
	}
	for _, m := range []map[string]bool{keysOf(was.Failing), keysOf(was.Pending), keysOf(was.Found)} {
		for name := range m {
			if !now[name] && (strings.HasPrefix(name, logCheck) || strings.HasPrefix(name, keyCheck)) {
				now[name] = true
				results = append(results, health.Result{Name: name, Status: 200})
			}
		}
	}
	return results
}

func keysOf[V any](m map[string]V) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}
