package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/calibre"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
	"github.com/Snooper42/homelab-wizard/internal/wake"
)

// Project identifies one compose project the CLI manages.
type Project struct {
	Dir         string
	ComposeFile string
	EnvFile     string
	Name        string
	// Overlays are compose files loaded after ComposeFile, whose services
	// change its (install.ProjectFor: searching through the VPN).
	Overlays []string
}

// ComposeArgs returns the global arguments for `docker compose`.
func (p Project) ComposeArgs(profiles []string) []string {
	args := []string{"compose", "--project-directory", p.Dir, "-f", p.ComposeFile}
	for _, o := range p.Overlays {
		args = append(args, "-f", o)
	}
	args = append(args, "-p", p.Name)
	if _, err := os.Stat(p.EnvFile); err == nil {
		args = append(args, "--env-file", p.EnvFile)
	}
	for _, prof := range profiles {
		args = append(args, "--profile", prof)
	}
	return args
}

// Compose runs `docker compose <args>` attached to the terminal.
func (c *Client) Compose(ctx context.Context, p Project, profiles []string, args ...string) error {
	// Every way an app is started comes through here, so none starts one
	// whose data is half put back (stopped.CutShort).
	if app := c.cutShort(p.EnvFile, args); app != "" {
		return &stopped.CutShortError{App: app}
	}
	if len(args) > 0 && (args[0] == "up" || args[0] == "create" || args[0] == "start" || args[0] == "restart") {
		if err := c.ensureFixedNetworks(ctx); err != nil {
			return err
		}
		// Only Home Assistant's own project stops on it: anything else
		// starts as it would have.
		if _, err := TrustFront(HomeAssistantConfig(p.Dir)); err != nil && p.Name == "homelab_household" {
			return fmt.Errorf("naming the proxy's addresses (%s, %s) in Home Assistant's configuration.yaml, without which it refuses the proxy: %w", FrontProxyAddress, FrontServeAddress, err)
		}
	}
	// Every way an app is started comes through here (an update, Restart, Fix
	// it, up), so no start is Calibre-Web Automated's first with no copy kept.
	if calibre.Starts(p.Name, args) {
		err := calibre.KeepBefore(p.Dir, p.EnvFile)
		// One still writing runs now, which --no-recreate leaves as it is.
		if err != nil && !(errors.Is(err, calibre.ErrBusy) && slices.Contains(args, "--no-recreate")) {
			return err
		}
	}
	// The agent answers on a sleeping app's port, which Docker needs back.
	if len(args) > 0 && slices.Contains([]string{"up", "create", "start", "restart", "run"}, args[0]) && p.EnvFile != "" {
		defer wake.Hold(filepath.Dir(p.EnvFile))()
	}
	all := p.ComposeArgs(profiles)
	if c.Progress != "" {
		all = append([]string{all[0], "--progress", c.Progress}, all[1:]...)
	}
	return whileBusy(ctx, func() error {
		return c.Runner.Stream(ctx, p.Dir, c.Bin, append(all, args...)...)
	})
}

// JSONProgress reports whether this Compose prints its progress as JSON
// (--progress json): older ones refuse the flag or the value.
func (c *Client) JSONProgress(ctx context.Context) bool {
	_, err := c.Runner.Output(ctx, c.Bin, "compose", "--progress", "json", "ls")
	return err == nil
}

// ConfigHashes is each service's configuration hash as Compose would
// create its container now (every profile), by service name. A container
// keeps the hash it was made with (ConfigHashLabel); when they differ, `up`
// recreates it.
func (c *Client) ConfigHashes(ctx context.Context, p Project) (map[string]string, error) {
	out, err := c.Runner.Output(ctx, c.Bin, append(p.ComposeArgs([]string{"*"}), "config", "--hash", "*")...)
	if err != nil {
		return nil, err
	}
	hashes := parseHashes(out)
	c.sharedNetworkHashes(ctx, p, hashes)
	return hashes, nil
}

func parseHashes(out []byte) map[string]string {
	hashes := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if svc, hash, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			hashes[svc] = hash
		}
	}
	return hashes
}

// sharedNetworkHashes puts right the hash of each service in another's
// network (network_mode: service:gluetun). Compose makes its container with
// that service's container ID in place of its name, and keeps the hash of
// that ("container:<id>"), so `config --hash` from the files never matched
// it: qBittorrent, SABnzbd and Prowlarr read as settings changed forever,
// and Apply restarted them again each time (the owner's Mac, Dec 1 and 2).
// Asked again with the running container's ID in a passing overlay, the hash
// is the one Compose made it with, until that container is made again (when
// it should be). Anything that can't be asked leaves the hashes as they are.
func (c *Client) sharedNetworkHashes(ctx context.Context, p Project, hashes map[string]string) {
	out, err := c.Runner.Output(ctx, c.Bin, append(p.ComposeArgs([]string{"*"}), "config", "--format", "json")...)
	if err != nil {
		return
	}
	var cfg struct {
		Services map[string]struct {
			NetworkMode string `json:"network_mode"`
		} `json:"services"`
	}
	if json.Unmarshal(out, &cfg) != nil {
		return
	}
	shared := map[string]string{}
	for svc, s := range cfg.Services {
		if target, ok := strings.CutPrefix(s.NetworkMode, "service:"); ok && hashes[svc] != "" {
			shared[svc] = target
		}
	}
	if len(shared) == 0 {
		return
	}
	cs, err := c.Containers(ctx)
	if err != nil {
		return
	}
	// The running container of each service: an old one of the same service
	// left stopped (a recreate that stopped half-way) never stands in for
	// it. Hashed with the dead one's ID, an app still in that dead network
	// read as well, and `homelab fix` left Prowlarr answering 502 (the
	// owner's Mac, Dec 19); hashed with the running one's, it reads as made
	// from other settings, and Fix makes it again in the network that runs.
	ids := map[string]string{}
	for _, ct := range cs {
		if ct.Project() == p.Name && ct.ID != "" && ct.Running {
			ids[ct.Service()] = ct.ID
		}
	}
	var asked []string
	var b strings.Builder
	b.WriteString("services:\n")
	for _, svc := range slices.Sorted(maps.Keys(shared)) {
		if id := ids[shared[svc]]; id != "" {
			fmt.Fprintf(&b, "  %s:\n    network_mode: %q\n", svc, "container:"+id)
			asked = append(asked, svc)
		}
	}
	if len(asked) == 0 {
		return
	}
	f, err := os.CreateTemp("", "homelab-network-*.yaml")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, werr := f.WriteString(b.String())
	if cerr := f.Close(); werr != nil || cerr != nil {
		return
	}
	q := p
	q.Overlays = append(slices.Clone(p.Overlays), f.Name())
	out, err = c.Runner.Output(ctx, c.Bin, append(q.ComposeArgs([]string{"*"}), "config", "--hash", strings.Join(asked, ","))...)
	if err != nil {
		return
	}
	for svc, hash := range parseHashes(out) {
		if slices.Contains(asked, svc) {
			hashes[svc] = hash
		}
	}
}

// ConfigHashLabel is the label Compose keeps a container's configuration
// hash in.
const ConfigHashLabel = "com.docker.compose.config-hash"

// cutShort is the first app args would start, itself or for another that
// needs it, whose rollback was cut short; "" for none.
func (c *Client) cutShort(envFile string, args []string) string {
	root := filepath.Dir(envFile) // the homelab folder; a stack's project is in its own
	if envFile == "" || len(args) == 0 || !slices.Contains([]string{"up", "start", "restart"}, args[0]) || slices.Contains(args, "--no-start") {
		return ""
	}
	alone := c.DependsOn == nil || slices.Contains(args, "--no-deps")
	seen := map[string]bool{}
	var look func(app string) string
	look = func(app string) string {
		if seen[app] {
			return ""
		}
		seen[app] = true
		if stopped.CutShort(root, app) {
			return app
		}
		if !alone {
			for _, d := range c.DependsOn(app) {
				if cut := look(d); cut != "" {
					return cut
				}
			}
		}
		return ""
	}
	for _, app := range args[1:] {
		if strings.HasPrefix(app, "-") {
			continue
		}
		if cut := look(app); cut != "" {
			return cut
		}
	}
	return ""
}
