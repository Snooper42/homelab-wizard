// Package core is what the desktop app and its menu bar item share: the
// remembered homelab folder, and reading the catalog, containers, and status.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/awake"
	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/battery"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/kept"
	"github.com/Snooper42/homelab-wizard/internal/schedule"
	"github.com/Snooper42/homelab-wizard/internal/setup"
	"github.com/Snooper42/homelab-wizard/internal/tailnet"
	"github.com/Snooper42/homelab-wizard/internal/updates"
)

// config is what the app remembers between launches.
type config struct {
	Root string `json:"root"`
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Homelab Wizard", "config.json")
}

// Root is the homelab folder: the one chosen in Setup, $HOMELAB_ROOT, then
// ~/Homelab and ~/homelab-setup. "" when none is found.
func Root() string {
	var c config
	if data, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(data, &c)
	}
	home, _ := os.UserHomeDir()
	for _, dir := range []string{c.Root, os.Getenv("HOMELAB_ROOT"), filepath.Join(home, "Homelab"), filepath.Join(home, "homelab-setup")} {
		if IsRoot(dir) {
			return dir
		}
	}
	return ""
}

// SaveRoot remembers the homelab folder.
func SaveRoot(dir string) error {
	path := configPath()
	if path == "" {
		return errors.New("no config folder on this machine")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(config{Root: dir}, "", "  ")
	return os.WriteFile(path, data, 0o644)
}

// IsRoot reports whether dir holds a homelab (compose.yaml and .env.example).
func IsRoot(dir string) bool {
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "compose.yaml"))
	_, err2 := os.Stat(filepath.Join(dir, ".env.example"))
	return err == nil && err2 == nil
}

// Catalog loads the homelab's catalog.
func Catalog(root string) (*catalog.Catalog, error) {
	if !IsRoot(root) {
		return nil, errors.New("choose the homelab folder in Setup first")
	}
	return catalog.Load(root)
}

// Env reads the homelab's .env (empty when it does not exist yet).
func Env(root string) map[string]string {
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return map[string]string{}
	}
	return env.Map()
}

// answerWait is how long the engine has to list the containers for a screen:
// under the 20 seconds the window waits for the agent's reading, so what it
// hears is that the engine doesn't answer, not that the agent didn't.
var answerWait = 15 * time.Second

// Containers lists the containers, with a hint when the runtime is not up.
func Containers(ctx context.Context) (*docker.Client, []docker.Container, error) {
	p := host.Current()
	client, err := NewClient()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %s", err, p.InstallRuntime)
	}
	containers, err := docker.Answer(ctx, answerWait, client.Containers)
	if err != nil {
		return nil, nil, docker.Explained{Msg: p.Unreachable(err), Err: err}
	}
	return client, containers, nil
}

// NewClient is the container runtime's client. Tests replace it, the
// desktop app's too.
var NewClient = docker.New

// What else core reaches on this machine, which tests replace: the system,
// this program, and how an app or folder is opened.
var (
	goos       = runtime.GOOS
	executable = os.Executable
	start      = (*exec.Cmd).Start
)

// SetUpdatesPaused pauses or resumes nightly image updates.
func SetUpdatesPaused(ctx context.Context, root string, paused bool) (updates.State, error) {
	if _, err := Catalog(root); err != nil {
		return updates.State{}, err // no homelab here
	}
	return updates.SetPaused(filepath.Join(root, ".env"), paused)
}

// Setup is the first-time setup checklist for the homelab at root.
func Setup(ctx context.Context, root string) []setup.Step {
	p := host.Current()
	env := Env(root)
	in := setup.Inputs{Env: env, Host: p, Done: setup.LoadDone(root), Skipped: setup.LoadSkipped(root), Since: setup.FirstSeen(root), Probe: setup.NetProbe{}, Backups: setup.DuplicatiJobs(ctx, env), Power: battery.Power,
		Ollama: func() bool { return explain.Up(ctx) }, OllamaModel: func() bool { _, err := explain.Model(ctx, ""); return !errors.Is(err, explain.ErrNoModel) }, AwakeRefused: func() bool { return awake.Refused(ctx) }}
	in.ThisMac = domain.FindsByName
	in.Brew, in.HostTailscale = host.BrewHere(), func() bool { return tailnet.HostConnected(ctx) }
	restore := backup.LoadRestoreLog(filepath.Join(root, "scripts", "logs", "restore-test.json"))
	in.Restore = &restore
	in.OnTailnet = func(name string) bool {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, err := net.DefaultResolver.LookupHost(ctx, name)
		return err == nil
	}
	if goos == "darwin" {
		in.ThisMac = setup.MacFinds
	}
	if st, err := Status(ctx, root); err == nil {
		in.Status = &st
		if c, err := Catalog(root); err == nil {
			in.Secrets, in.Kept = Secrets(root, c, &st), kept.Load(root)
		}
		in.Private = func() (bool, string, bool) {
			p, err := DownloadsPrivate(ctx, root)
			if err != nil {
				return false, "Can't check: " + err.Error(), false
			}
			return p.Private, p.Said, p.Fix == "wire"
		}
		in.Sites = func() (int, string, string) {
			s, err := SearchSites(ctx, root)
			if err != nil {
				return 0, "Can't check: " + err.Error(), ""
			}
			return s.Working, s.Said, s.Open
		}
	} else {
		in.RuntimeErr = err
		// Before the homelab folder exists, the runtime is checked on its own.
		if in.NoFolder = !IsRoot(root); in.NoFolder {
			if _, _, err := Containers(ctx); err == nil {
				in.RuntimeUp, in.RuntimeErr = true, nil
			}
		}
	}
	if l, err := schedule.For(p); err == nil {
		in.Jobs = func() (int, int) {
			n := 0
			for _, j := range schedule.Jobs() {
				if l.Status(j.Label).Loaded {
					n++
				}
			}
			return n, len(schedule.Jobs())
		}
	}
	return setup.Steps(ctx, in)
}

// OpenFile opens a file in its default app (a page in the browser).
func OpenFile(path string) error {
	var c *exec.Cmd
	switch goos {
	case "darwin":
		c = exec.Command("open", path)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		c = exec.Command("xdg-open", path)
	}
	return start(c)
}

// Reveal shows a file in the platform's file manager: selected in Finder or
// Explorer, or its folder elsewhere.
func Reveal(path string) error {
	var c *exec.Cmd
	switch goos {
	case "darwin":
		c = exec.Command("open", "-R", path)
	case "windows":
		c = exec.Command("explorer", "/select,"+path)
	default:
		c = exec.Command("xdg-open", filepath.Dir(path))
	}
	return start(c)
}
