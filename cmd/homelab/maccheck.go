package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/maccheck"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
	"github.com/Snooper42/homelab-wizard/internal/ui"
	"github.com/Snooper42/homelab-wizard/internal/upgrade"
)

// macCheck is homelab mac-check: the items of docs/Known Issues.md that a command can prove, looked at on this machine,
// a line each to paste back (internal/maccheck). A "no" is an answer, not a failure of the command.
func (h *homelab) macCheck(ctx context.Context, args []string) error {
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
func (h *homelab) macMachine(ctx context.Context) *maccheck.Machine {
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
			if code := run(ctx, u, append([]string{"--root", h.Root}, args...)); code != 0 {
				return out.String(), fmt.Errorf("homelab %s ended with %d", args[0], code)
			}
			return out.String(), nil
		},
		Files: func(ctx context.Context) (int, bool, error) {
			c, err := upgrade.Inspect(ctx, h.Root, false)
			return c.Behind, c.Unfinished, err
		},
		Memory: homelabMemory,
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
	return m
}

// memoryWait is how long the first reading of the homelab's memory may take: it is made behind the answer.
var memoryWait = 6 * time.Second

// homelabMemory is what the whole homelab takes, as Analytics says it.
func homelabMemory(ctx context.Context) (uint64, bool) {
	for end := time.Now().Add(memoryWait); ; {
		if f := host.HomelabMemory(); f != nil {
			sum := f.Engine.Bytes
			for _, p := range f.Parts {
				sum += p.Bytes
			}
			return sum, true
		}
		if time.Now().After(end) {
			return 0, false
		}
		select {
		case <-ctx.Done():
			return 0, false
		case <-time.After(200 * time.Millisecond):
		}
	}
}
