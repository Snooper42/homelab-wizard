package homelabcmd

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/jobscmd"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/maccheck"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// macCheck is homelab mac-check: the items of docs/Known Issues.md that a command can prove, looked at on this machine,
// a line each to paste back (internal/maccheck). A "no" is an answer, not a failure of the command.
func (h *Homelab) macCheck(ctx context.Context, args []string) error {
	if rest, err := cli.ParseFlags(cli.NewFlags("mac-check"), args); err != nil {
		return err
	} else if len(rest) > 0 {
		return fmt.Errorf("usage: homelab mac-check")
	}
	// Asking git how the folder stands may otherwise save its index again.
	if err := os.Setenv("GIT_OPTIONAL_LOCKS", "0"); err != nil {
		return err
	}
	m := h.macMachine(ctx)
	fmt.Fprintf(h.UI.Out, "Homelab Wizard %s mac-check, %s, %s\n", h.ShownVersion(), runtime.GOOS, m.Now.Format("Jan 2, 15:04"))
	maccheck.Write(h.UI.Out, maccheck.Run(ctx, m, maccheck.Checks))
	return nil
}

// macMachine is this machine, as the checks read it.
func (h *Homelab) macMachine(ctx context.Context) *maccheck.Machine {
	home, _ := os.UserHomeDir()
	m := &maccheck.Machine{
		Root: h.Root, Home: home, Staging: h.StagingDir(), Now: time.Now(), Env: h.EnvMap(), PID: os.Getpid(), UID: os.Getuid(),
		App: func(string) (docker.Container, bool) { return docker.Container{}, false },
		Exec: func(context.Context, string, ...string) ([]byte, error) {
			return nil, docker.ErrNoDocker
		},
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return procattr.Hide(exec.CommandContext(ctx, name, args...)).CombinedOutput()
		},
		// The household's own addresses and the address service answer at once; a redirect is not the answer asked for.
		HTTP: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Self: func(ctx context.Context, args ...string) (string, error) {
			var out bytes.Buffer
			u := &ui.UI{Out: &out, In: bufio.NewReader(strings.NewReader(""))}
			if code := Run(ctx, u, append([]string{"--root", h.Root}, args...)); code != 0 {
				return out.String(), fmt.Errorf("homelab %s ended with %d", args[0], code)
			}
			return out.String(), nil
		},
		Files: func(ctx context.Context) (int, bool, error) {
			c, err := upgrade.Inspect(ctx, h.Root, false)
			return c.Behind, c.Unfinished, err
		},
		Memory: func(ctx context.Context) (uint64, bool) {
			return maccheck.WholeMemory(ctx, host.HomelabMemory, MemoryWait)
		},
		Python: media.BundledPython,
		Drive:  func(context.Context, docker.Container) (bool, bool) { return false, false },
		// Not HelpersLeft, which goes from an app to its helper by what is here: a database stays unseen there once the
		// part between them is gone.
		Helpers: func(gone, here []string) []string {
			return slices.DeleteFunc(slices.Clone(here), func(id string) bool {
				return !slices.ContainsFunc(gone, func(g string) bool { return h.Catalog.Helps(id, g) }) ||
					slices.ContainsFunc(here, func(o string) bool {
						a, ok := h.Catalog.Get(o)
						return ok && !a.Internal() && !slices.Contains(gone, o) && h.Catalog.Helps(id, o)
					})
			})
		},
		Tidy: func(ctx context.Context) (*library.FixAll, time.Time) {
			d, err := library.Read(ctx, h.Root)
			if err != nil {
				return nil, time.Time{}
			}
			return d.Fix, library.LoadFix(h.Root).Looked
		},
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return m
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return m
	}
	report := detect.Analyze(h.Catalog, containers)
	m.Up, m.Containers, m.Exec = true, containers, client.Exec
	m.App = func(id string) (docker.Container, bool) { return cli.RunningContainer(report, id) }
	m.Drive = func(ctx context.Context, c docker.Container) (bool, bool) {
		uses := c.Running && strings.HasPrefix(c.Project(), "homelab") && slices.ContainsFunc(c.Mounts, func(mt docker.Mount) bool {
			return mt.Type == "bind" && jobscmd.ExternalDrive(mt.Source) != "" && jobscmd.HasFiles(mt.Source)
		})
		return uses, uses && jobscmd.LostDrive(ctx, client, c, jobscmd.HasFiles) != ""
	}
	return m
}

// MemoryWait is how long the first reading of the homelab's memory may take: it is made behind the answer.
var MemoryWait = 6 * time.Second
