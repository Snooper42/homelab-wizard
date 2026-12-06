package docker

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// ExecStdin runs a command in a running container with r as its input
// (docker exec -i) and returns what it printed, stdout and stderr.
func (c *Client) ExecStdin(ctx context.Context, r io.Reader, container string, args ...string) ([]byte, error) {
	cmd := procattr.Hide(exec.CommandContext(ctx, c.Bin, append([]string{"exec", "-i", container}, args...)...))
	cmd.Stdin = r
	return cmd.CombinedOutput()
}

// Exec runs a command in a running container and returns its stdout.
func (c *Client) Exec(ctx context.Context, container string, args ...string) ([]byte, error) {
	cli := append([]string{"exec", container}, args...)
	var out bytes.Buffer
	if ran, err := c.apiExec(ctx, container, nil, args, &out, cli); ran {
		return out.Bytes(), err
	}
	return c.Runner.Output(ctx, c.Bin, cli...)
}

// ExecEnv is Exec passing the named variables from this process's
// environment, so their values (passwords) stay off the command line.
func (c *Client) ExecEnv(ctx context.Context, container string, env []string, args ...string) ([]byte, error) {
	cli := []string{"exec"}
	var pairs []string
	for _, name := range env {
		cli = append(cli, "-e", name)
		// As docker exec -e NAME: a variable this process does not have
		// is left out.
		if v, ok := os.LookupEnv(name); ok {
			pairs = append(pairs, name+"="+v)
		}
	}
	cli = append(append(cli, container), args...)
	var out bytes.Buffer
	if ran, err := c.apiExec(ctx, container, pairs, args, &out, cli); ran {
		return out.Bytes(), err
	}
	return c.Runner.Output(ctx, c.Bin, cli...)
}

// ExecTo runs a command in a running container, streaming stdout to w.
func (c *Client) ExecTo(ctx context.Context, w io.Writer, container string, args ...string) error {
	cli := append([]string{"exec", container}, args...)
	if ran, err := c.apiExec(ctx, container, nil, args, w, cli); ran {
		return err
	}
	return c.Runner.Pipe(ctx, w, c.Bin, cli...)
}

// RunTo runs a throwaway container (docker run --rm ...), streaming stdout
// to w. These are background work (dumps, archives), so they yield the CPU
// to the apps while it is busy.
func (c *Client) RunTo(ctx context.Context, w io.Writer, args ...string) error {
	return c.Runner.Pipe(ctx, w, c.Bin, append([]string{"run", "--rm", "--cpu-shares", BackgroundShares}, args...)...)
}

// BackgroundShares is the CPU weight of background work, against Docker's
// default 1024: a quarter while an app needs the CPU, all of it otherwise.
const BackgroundShares = "256"
