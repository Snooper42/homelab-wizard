package backupcmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// ReadAsRoot reads files in the folder at root that this account may not:
// those an app wrote as root for itself alone (a key). It writes a tar of
// names, relative to that folder, to w. The owner allowed it (Dec 28 and 29,
// 2026) as this and no more: a temporary container that can only read the
// folder, with no network, run by move out once it is confirmed and by the
// nightly backup.
func ReadAsRoot(ctx context.Context, client *docker.Client, root string, names []string, w io.Writer) error {
	name := fmt.Sprintf("%s%d", asRootName, time.Now().UnixNano())
	args := []string{"run", "--rm", "--name", name, "--network", "none", "--read-only", "--user", "0:0",
		"--cap-drop", "ALL", "--cap-add", "DAC_READ_SEARCH", "--security-opt", "no-new-privileges",
		"--log-driver", "none", // Docker's logs would keep a copy of what it reads
		"-v", root + ":/from:ro", "alpine:3", "tar", "-C", "/from", "-cf", "-"}
	for _, name := range names {
		args = append(args, "./"+name) // never taken for an option
	}
	cmd := procattr.Hide(exec.CommandContext(ctx, client.Bin, args...))
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = w, &said
	if err := cmd.Run(); err != nil {
		// Cut short, docker run is gone and the container may not be.
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		_ = procattr.Hide(exec.CommandContext(stop, client.Bin, "rm", "-f", name)).Run()
		return fmt.Errorf("reading them with a temporary container: %w: %s", err, strings.TrimSpace(lastLines(said.Bytes(), 2)))
	}
	return nil
}

// asRootName starts the name of each such container.
const asRootName = "homelab-reads-keys-"
