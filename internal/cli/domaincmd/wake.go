package domaincmd

import (
	"context"
	"errors"
	"runtime"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/npm"
)

// ProxyWakes is whether the proxy's container can reach the agent, which wakes the app: not on Docker Engine (Linux),
// where it has no name for this computer. Tests set it.
var ProxyWakes = runtime.GOOS != "linux"

// WakeRoutes has every address in Nginx Proxy Manager that goes to an app of ports wake it, each by its port on this
// computer. With the proxy not running there is none to do. An error is an address that may stay shut while its app
// sleeps, so nothing is put to sleep by itself over one (jobscmd.SleepIdle).
func (h *Cmd) WakeRoutes(ctx context.Context, ports map[string]int) error {
	env := h.EnvMap()
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	if _, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), cli.NpmID); !ok {
		return nil
	}
	if !ProxyWakes {
		return errors.New("on Linux, Nginx Proxy Manager can't wake an app")
	}
	if env["NPM_API_EMAIL"] == "" || env["NPM_API_PASSWORD"] == "" {
		return errors.New("homelab has no Nginx Proxy Manager sign-in (Settings)")
	}
	lookup := compose.MapLookup(env)
	targets := map[string]int{}
	for id, port := range ports {
		if a, ok := h.Catalog.Get(id); ok {
			web := a.WebContainerPort(lookup)
			for _, name := range []string{a.ID, a.ProxyTargetFor(lookup), a.Project() + "-" + a.ID + "-1"} {
				targets[domain.Target(name, web)] = port
			}
		}
	}
	api := npm.New("http://127.0.0.1:" + env["NPM_ADMIN_PORT"])
	if err := api.Login(ctx, env["NPM_API_EMAIL"], env["NPM_API_PASSWORD"]); err != nil {
		return err
	}
	return domain.WakeHosts(ctx, api, targets)
}
