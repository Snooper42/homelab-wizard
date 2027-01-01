package outside

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/health"
)

// gone is what a watched container that isn't there any more says.
const gone = "its container is gone"

// Other is a container that isn't the homelab's, or an address the
// household has watched, as Home shows it. The
// homelab only looks: it never starts, stops, updates or removes one.
type Other struct {
	// Name is the container's own, or the one an address was given.
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	// Address is a watched address (Addresses), "" for a container; Checked
	// is when it was last asked, and Ms how long its answer took.
	Address string     `json:"address,omitempty"`
	Checked *time.Time `json:"checked,omitempty"`
	Ms      int        `json:"ms,omitempty"`
	// State is running, stopped, restarting, unhealthy or gone; silent for
	// an address that doesn't answer.
	State string `json:"state"`
	// Since is when it started, while it runs; when an address began to
	// answer, or stopped.
	Since *time.Time `json:"since,omitempty"`
	// Wrong is what is wrong with it, "" when nothing is.
	Wrong string `json:"wrong,omitempty"`
	// Watched: the watchdog checks it, and alerts when it stops. Listed:
	// because its stack is in data/outside.json, so only that file ends it.
	Watched bool `json:"watched,omitempty"`
	Listed  bool `json:"listed,omitempty"`
	// Everyone: a site the household's members have on their Home too.
	Everyone bool `json:"everyone,omitempty"`
}

// Others are the containers of a machine that aren't the homelab's: those
// running (unmatched, from detect), and the watched ones whatever became
// of them; and the watched addresses; by name.
func Others(root string, unmatched, all []docker.Container) []Other {
	watched := applist.Watched.Load(root, nil)
	listed := Projects(root)
	var out []Other
	seen := map[string]bool{}
	add := func(c docker.Container) {
		if seen[c.Name] {
			return
		}
		seen[c.Name] = true
		o := Other{Name: c.Name, Image: c.Image, State: "running", Wrong: wrong(c), Listed: listed[c.Project()]}
		o.Watched = o.Listed || slices.Contains(watched, c.Name)
		switch {
		case c.State == "restarting":
			o.State = "restarting"
		case !c.Running:
			o.State = "stopped"
		case c.Health == "unhealthy":
			o.State = "unhealthy"
		}
		if c.Running && !c.StartedAt.IsZero() {
			at := c.StartedAt
			o.Since = &at
		}
		out = append(out, o)
	}
	for _, c := range unmatched {
		add(c)
	}
	for _, name := range watched {
		if i := slices.IndexFunc(all, func(c docker.Container) bool { return c.Name == name }); i >= 0 {
			add(all[i])
		} else if !seen[name] {
			seen[name] = true
			out = append(out, Other{Name: name, State: "gone", Wrong: gone, Watched: true})
		}
	}
	out = append(out, addressRows(root)...)
	slices.SortFunc(out, func(a, b Other) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// Watched are the checks of the watched containers, for the watchdog: each
// runs and isn't unhealthy. One whose stack data/outside.json lists is
// checked there, so it isn't said twice. A list that can't be read is a
// failing check of its own: silence would read as all well.
func Watched(root string, all []docker.Container) []health.Result {
	names, err := applist.Watched.Read(root)
	if err != nil {
		return []health.Result{failed("watched containers", err.Error())}
	}
	listed := Projects(root)
	var out []health.Result
	for _, name := range names {
		i := slices.IndexFunc(all, func(c docker.Container) bool { return c.Name == name })
		switch {
		case i < 0:
			out = append(out, failed(name, gone))
		case !listed[all[i].Project()]:
			out = append(out, result(name, wrong(all[i])))
		}
	}
	return out
}

// Watch puts a container on the watched list, or takes it off. Only one
// that is there and isn't the homelab's own can be put on (others, as
// Others lists them); any name can be taken off, also one long gone.
func Watch(root, name string, on bool, others []Other) error {
	if on && !slices.ContainsFunc(others, func(o Other) bool { return o.Name == name && o.State != "gone" }) {
		return fmt.Errorf("no container named %q runs here outside the homelab", name)
	}
	if slices.ContainsFunc(others, func(o Other) bool { return o.Name == name && o.Listed }) {
		return fmt.Errorf("%s is watched because its stack is in %s: change it there", name, File(root))
	}
	return applist.Watched.Set(root, name, on)
}
