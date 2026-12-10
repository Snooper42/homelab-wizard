package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/crowdsec"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// AsAdmin runs a shell script as root: with sudo in a terminal, or where
// sudo needs no password (a CI runner); else with pkexec, which asks for
// the password in a window (the app has no terminal).
func AsAdmin(ctx context.Context, script string) error {
	var c *exec.Cmd
	if ui.IsTTY(os.Stdin) {
		c = exec.CommandContext(ctx, "sudo", "sh", "-c", script)
		c.Stdin = os.Stdin
	} else if exec.CommandContext(ctx, "sudo", "-n", "true").Run() == nil {
		c = exec.CommandContext(ctx, "sudo", "-n", "sh", "-c", script)
	} else {
		if _, err := exec.LookPath("pkexec"); err != nil {
			return errors.New("it needs the administrator's password: run homelab runtime install --apply in a terminal")
		}
		c = exec.CommandContext(ctx, "pkexec", "sh", "-c", script)
	}
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// CrowdsecBouncer asks CrowdSec whether the proxy's bouncer pulls its ban
// decisions. checked is false unless CrowdSec and the proxy both run.
func CrowdsecBouncer(ctx context.Context, client *docker.Client, report *detect.Report, now time.Time) (checked, ok bool, msg string) {
	ctr, running := RunningContainer(report, crowdsec.App)
	if _, proxy := RunningContainer(report, crowdsec.Proxy); !running || !proxy {
		return false, false, ""
	}
	out, err := client.Exec(ctx, ctr.Name, crowdsec.ListCommand...)
	if err != nil && len(out) == 0 {
		return true, false, fmt.Sprintf("could not ask CrowdSec for its bouncers: %v", err)
	}
	ok, msg = crowdsec.Verdict(out, now)
	return true, ok, msg
}

// GrowthKey is the Sunday summary's switch for what grew; anything but
// false is on.
const GrowthKey = "DIGEST_GROWTH"

// ByProject groups apps by compose file, in catalog file order.
func (h *Homelab) ByProject(apps []*catalog.App) []ProjectApps {
	var out []ProjectApps
	for _, f := range h.Catalog.Files {
		pa := ProjectApps{File: f}
		seen := map[string]bool{}
		for _, a := range apps {
			if a.File != f || a.Native() != nil {
				continue
			}
			pa.IDs = append(pa.IDs, a.ID)
			if a.BuildContext != "" {
				pa.Built = append(pa.Built, a.ID)
			}
			for _, p := range a.Profiles {
				if !seen[p] {
					seen[p] = true
					pa.Profiles = append(pa.Profiles, p)
				}
			}
		}
		if len(pa.IDs) > 0 {
			out = append(out, pa)
		}
	}
	return out
}

// ProjectApps are one Compose file's apps (ByProject).
type ProjectApps struct {
	File     *compose.File
	IDs      []string
	Built    []string
	Profiles []string
}

// Names are the apps' names, comma-separated.
func Names(apps []*catalog.App) string {
	var n []string
	for _, a := range apps {
		n = append(n, a.Name())
	}
	return strings.Join(n, ", ")
}

// TrayName is the tray item as this system calls it.
func TrayName() string {
	if runtime.GOOS == "darwin" {
		return "the menu bar item"
	}
	return "the tray icon"
}
