package domaincmd

import (
	"context"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/npm"
)

// WakeRoutes has the addresses on the household's own domain wake the apps of ports, asleep now, each by its port on
// this computer. Without a domain, or with the proxy not running, there is nothing to do.
func (h *Cmd) WakeRoutes(ctx context.Context, ports map[string]int) error {
	env := h.EnvMap()
	dom := env["HOMELAB_DOMAIN"]
	if dom == "" || env["NPM_API_EMAIL"] == "" || env["NPM_API_PASSWORD"] == "" {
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
	if _, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), cli.NpmID); !ok {
		return nil
	}
	names := map[string]int{}
	for id, port := range ports {
		if a, ok := h.Catalog.Get(id); ok {
			for _, r := range domain.Routes([]*catalog.App{a}, dom, compose.MapLookup(env)) {
				names[r.Host] = port
			}
		}
	}
	api := npm.New("http://127.0.0.1:" + env["NPM_ADMIN_PORT"])
	if err := api.Login(ctx, env["NPM_API_EMAIL"], env["NPM_API_PASSWORD"]); err != nil {
		return err
	}
	return domain.WakeHosts(ctx, api, names)
}
