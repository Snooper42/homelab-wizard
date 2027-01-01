package jobscmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/diskspace"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/outside"
)

// outsideChecks are the checks of the stacks run outside the homelab
// (data/outside.json, internal/outside), their containers, mounts, jobs
// and addresses, and of the containers and addresses watched by name, alerted about as the homelab's own are. They are never
// restarted: only appChecks' apps are healed. A job's own words and an
// address are someone else's text, bound for an alert: .env's secrets and
// anything shaped like a password or token are hidden first, as in a log a
// phone reads (phoneLog).
func (h *Cmd) outsideChecks(ctx context.Context, containers []docker.Container, now time.Time) []health.Result {
	// A file of stacks that can't be read is said, and stops none of the others.
	var results []health.Result
	if stacks, err := outside.Load(h.Root); err != nil {
		results = append(results, health.Result{Name: "outside stacks", Err: err})
	} else {
		results = outside.Checks(ctx, stacks, outside.Env{Containers: containers, Now: now,
			HTTP: &http.Client{Timeout: 10 * time.Second}, Mounted: diskspace.Mounted})
	}
	results = append(results, outside.CheckAddresses(ctx, h.Root, "", now)...)
	results = append(results, outside.Watched(h.Root, containers)...)
	for i, r := range results {
		if r.Err != nil {
			results[i].Err = errors.New(h.Serve().PhoneLog(r.Err.Error()))
		}
	}
	return results
}

// OutsideCmd is homelab outside: the outside stacks' and watched
// containers' checks, now, and the watched addresses'; and
// watch|unwatch <container>, watch <name> <address>, unwatch <name>.
func (h *Cmd) OutsideCmd(ctx context.Context, args []string) error {
	fs := cli.NewFlags("outside")
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return h.watch(ctx, rest)
	}
	stacks, err := outside.Load(h.Root)
	if err != nil {
		return err
	}
	watched, err := applist.Watched.Read(h.Root)
	if err != nil {
		return err
	}
	addresses, err := outside.Addresses(h.Root)
	if err != nil {
		return err
	}
	if len(stacks) == 0 && len(watched) == 0 && len(addresses) == 0 {
		h.UI.Info("no outside stacks: list one in %s to have the watchdog check it (docs/Monitoring.md, Stacks run outside the homelab), or watch one container: homelab outside watch <container>, or an address: homelab outside watch \"My router\" 192.168.1.1", outside.File(h.Root))
		return nil
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	failing := 0
	for _, r := range h.outsideChecks(ctx, containers, time.Now()) {
		if r.OK() {
			h.UI.OK("%s", cmp.Or(r.Shown, r.Name))
			continue
		}
		failing++
		h.UI.Fail("%s: %s", cmp.Or(r.Shown, r.Name), r.Problem())
	}
	if failing > 0 {
		return fmt.Errorf("%d check(s) failing", failing)
	}
	var names []string
	for _, s := range stacks {
		names = append(names, s.Name)
	}
	names = append(names, watched...)
	for _, a := range addresses {
		names = append(names, a.Name)
	}
	h.UI.Printf("\n  %s\n", h.UI.Green("All of "+strings.Join(names, ", ")+" checks passed."))
	return nil
}

// watch is homelab outside watch|unwatch <container>: the watchdog checks a
// container that isn't the homelab's, and alerts when it stops. The
// homelab never touches the container itself.
func (h *Cmd) watch(ctx context.Context, args []string) error {
	if len(args) == 3 && args[0] == "watch" {
		if err := core.WatchAddress(ctx, h.Root, args[1], args[2]); err != nil {
			return err
		}
		h.UI.OK("the watchdog alerts when %s stops answering (homelab outside unwatch %q)", args[1], args[1])
		return nil
	}
	if len(args) == 2 && args[0] == "unwatch" {
		if had, err := outside.RemoveAddress(h.Root, args[1]); had || err != nil {
			if err == nil {
				h.UI.OK("%s is no longer watched", args[1])
			}
			return err
		}
	}
	if len(args) != 2 || (args[0] != "watch" && args[0] != "unwatch") {
		return errors.New("usage: homelab outside | homelab outside watch|unwatch <container> | homelab outside watch <name> <address>")
	}
	if err := core.Watch(ctx, h.Root, args[1], args[0] == "watch"); err != nil {
		return err
	}
	if args[0] == "watch" {
		h.UI.OK("the watchdog alerts when %s stops (homelab outside unwatch %s)", args[1], args[1])
	} else {
		h.UI.OK("%s is no longer watched", args[1])
	}
	return nil
}
