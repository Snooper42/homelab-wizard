package backupcmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/docker"
)

// binfmt is where Linux lists what runs programs made for other processors.
var binfmt = "/proc/sys/fs/binfmt_misc"

// processors are the ones the images are made for: how `docker info` names
// each, and the start of its programs (ELF's machine field) in binfmt.
var processors = map[string]struct{ info, words, machine string }{
	"amd64": {"x86_64", "Intel", "3e00"},
	"arm64": {"aarch64", "ARM", "b700"},
}

// madeForAnother names the apps among ids that are made for another
// processor than this engine's (their own service's or one it needs, by its
// platform line in the compose file), and for which.
func madeForAnother(c *catalog.Catalog, ids []string, env map[string]string, engine string) (names []string, platform string) {
	lookup := compose.MapLookup(env)
	var other func(id string, seen map[string]bool) string
	other = func(id string, seen map[string]bool) string {
		a, ok := c.Get(id)
		if !ok || seen[id] {
			return ""
		}
		seen[id] = true
		if p, err := compose.Interpolate(a.Platform, lookup); err == nil {
			arch := strings.TrimPrefix(p, "linux/")
			if known, ok := processors[arch]; ok && known.info != engine && arch != engine {
				return arch
			}
		}
		for _, d := range a.DependsOn {
			if arch := other(d, seen); arch != "" {
				return arch
			}
		}
		return ""
	}
	for _, id := range ids {
		a, ok := c.Get(id)
		if !ok || a.Internal() {
			continue // a database is said as its app
		}
		if arch := other(id, map[string]bool{}); arch != "" {
			names, platform = append(names, a.Name()), arch
		}
	}
	slices.Sort(names)
	return slices.Compact(names), platform
}

// cannotRun reports whether this engine runs nothing made for platform:
// Docker's own on Linux, with nothing there that runs such programs. OrbStack
// and Docker Desktop bring it. Where Linux doesn't say, it is not claimed.
func cannotRun(info docker.Info, platform string) bool {
	if info.Runtime() != "Docker Engine" {
		return false
	}
	if status, err := os.ReadFile(filepath.Join(binfmt, "status")); err != nil || strings.TrimSpace(string(status)) != "enabled" {
		return err == nil
	}
	entries, err := os.ReadDir(binfmt)
	if err != nil {
		return false
	}
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(binfmt, e.Name()))
		on, magic := false, ""
		for _, line := range strings.Split(string(data), "\n") {
			on = on || line == "enabled"
			if m, ok := strings.CutPrefix(line, "magic "); ok {
				magic = m
			}
		}
		// ELF, then its machine field, 18 bytes in.
		if on && strings.HasPrefix(magic, "7f454c46") && len(magic) >= 40 && magic[36:40] == processors[platform].machine {
			return false
		}
	}
	return true
}

// otherProcessor says which of the apps are made for another processor, and
// stops where this computer can't run them: started anyway, their databases
// would never answer, and left out, their data would wait in a dump that
// nothing loads later.
func (h *Cmd) otherProcessor(ctx context.Context, client *docker.Client, ids []string, env map[string]string) error {
	info, err := client.Info(ctx)
	if err != nil {
		return err
	}
	names, platform := madeForAnother(h.Catalog, ids, env, info.Architecture)
	if len(names) == 0 {
		return nil
	}
	list, processor := strings.Join(names, ", "), processors[platform].words
	if cannotRun(info, platform) {
		return fmt.Errorf("%s: made for %s processors, which this computer can't run yet. Turn that on (docker run --privileged --rm tonistiigi/binfmt --install %s), then try again", list, processor, platform)
	}
	h.UI.Info("made for %s processors, so slower here: %s", processor, list)
	return nil
}
