// Package docker talks to the container runtime through the docker CLI, which
// works the same with OrbStack, Docker Desktop, and Colima; the reads it
// makes all the time go to the engine's API when its socket is found (api.go).
package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/dockerapi"
	"github.com/Snooper42/homelab-wizard/internal/rootless"
)

// Client wraps the docker CLI.
type Client struct {
	Runner Runner
	Bin    string
	// Progress is how Compose reports its work in Compose: "" for its
	// usual lines, "json" for one JSON object per step, which the app reads
	// into a row per app (internal/progress). Set it only where
	// JSONProgress says Compose can.
	Progress string
	// DependsOn are the apps that start with one (the catalog's); nil: none
	// are known.
	DependsOn func(app string) []string
	// API is the engine's API, for the reads (api.go); nil uses the CLI.
	API *dockerapi.Client
}

// ErrNoDocker means no docker CLI was found.
var ErrNoDocker = errors.New("docker CLI not found")

// FindCLI locates docker, including OrbStack and Docker Desktop install paths
// that are missing from PATH when launched from Finder.
func FindCLI() (string, error) {
	if p, err := exec.LookPath("docker"); err == nil {
		return p, nil
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".orbstack", "bin", "docker"),
		filepath.Join(home, ".docker", "bin", "docker"), // Docker Desktop, installed for this account only
		filepath.Join(rootless.BinDir(home), "docker"),  // homelab runtime install
		filepath.Join(home, ".local", "bin", "docker"),
		filepath.Join(home, "bin", "docker"),
		"/opt/homebrew/bin/docker",
		"/usr/local/bin/docker",
		"/Applications/Docker.app/Contents/Resources/bin/docker",
		filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "resources", "bin", "docker.exe"),
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", ErrNoDocker
}

// New returns a client for the docker CLI found on this machine.
func New() (*Client, error) {
	bin, err := FindCLI()
	if err != nil {
		return nil, err
	}
	return WithAPI(&Client{Runner: ExecRunner{}, Bin: bin}), nil
}

// NoAccess reports whether err is the engine refusing this account, which
// is not in the docker group (Linux) or docker-users (Windows): it is
// running, so starting it does not help.
func NoAccess(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		low := strings.ToLower(err.Error())
		if (strings.Contains(low, "permission denied") || strings.Contains(low, "access is denied")) &&
			(strings.Contains(low, "docker") || strings.Contains(low, "pipe")) {
			return true
		}
	}
	return false
}

// Explained is an error shown in plainer words (Msg) that still wraps the
// engine's own (Err), so NoAccess can tell what it was.
type Explained struct {
	Msg string
	Err error
}

func (e Explained) Error() string { return e.Msg }
func (e Explained) Unwrap() error { return e.Err }

// Info describes the engine.
type Info struct {
	ServerVersion   string `json:"ServerVersion"`
	OperatingSystem string `json:"OperatingSystem"`
	Name            string `json:"Name"`
	Architecture    string `json:"Architecture"`
	NCPU            int    `json:"NCPU"`
	MemTotal        int64  `json:"MemTotal"`
	// SecurityOptions are the engine's: "name=seccomp,profile=builtin",
	// "name=selinux", ...
	SecurityOptions []string `json:"SecurityOptions"`
}

// SELinux reports whether the engine gives containers SELinux labels, as
// Fedora's moby-engine does: they then cannot read host folders that are
// not labelled for containers.
func (i Info) SELinux() bool {
	for _, o := range i.SecurityOptions {
		if slices.Contains(strings.Split(o, ","), "name=selinux") {
			return true
		}
	}
	return false
}

// Runtime names the engine provider.
func (i Info) Runtime() string {
	switch os := strings.ToLower(i.OperatingSystem); {
	case strings.Contains(os, "orbstack"):
		return "OrbStack"
	case strings.Contains(os, "docker desktop"):
		return "Docker Desktop"
	case strings.Contains(strings.ToLower(i.Name), "colima"):
		return "Colima"
	case runtime.GOOS == "linux":
		// Docker Engine itself: it reports the host's own system
		// ("Ubuntu 24.04.5 LTS"), which is not the engine's name.
		return "Docker Engine"
	case i.OperatingSystem != "":
		return i.OperatingSystem
	}
	return "unknown"
}

// Info returns engine information; an error means the engine is not running.
func (c *Client) Info(ctx context.Context) (Info, error) {
	if info, ok := c.apiInfo(ctx); ok {
		return info, nil
	}
	var info Info
	out, err := c.Runner.Output(ctx, c.Bin, "info", "--format", "{{json .}}")
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &info); err != nil {
		return info, fmt.Errorf("docker info: %w", err)
	}
	return info, nil
}

// Usage is one line of `docker system df`: what the engine keeps on disk
// for one kind of object, and how much of it nothing uses.
type Usage struct {
	Type        string `json:"Type"`        // Images, Containers, Local Volumes, Build Cache
	Size        string `json:"Size"`        // "24.1GB"
	Reclaimable string `json:"Reclaimable"` // "12.3GB (51%)"
}

// Unused is the reclaimable size without its share: "12.3GB".
func (u Usage) Unused() string {
	s, _, _ := strings.Cut(u.Reclaimable, " ")
	return s
}

// DiskUsage reads `docker system df`.
func (c *Client) DiskUsage(ctx context.Context) ([]Usage, error) {
	out, err := c.Runner.Output(ctx, c.Bin, "system", "df", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	return ParseDiskUsage(out)
}

// ParseDiskUsage reads `docker system df --format {{json .}}`, one object
// per line.
func ParseDiskUsage(out []byte) ([]Usage, error) {
	var usage []Usage
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var u Usage
		if err := json.Unmarshal([]byte(line), &u); err != nil {
			return nil, fmt.Errorf("docker system df: %w", err)
		}
		usage = append(usage, u)
	}
	return usage, nil
}

// Volume is one named volume and what it takes on disk, as `docker system
// df -v` reads it ("1.2GB").
type Volume struct {
	Name   string `json:"Name"`
	Labels string `json:"Labels"` // "com.docker.compose.project=…,com.docker.compose.volume=moneymatter-db"
	Size   string `json:"Size"`
}

// ComposeName is the volume's name in its compose file ("moneymatter-db"),
// from the label compose gives it; its full name for one compose didn't make.
func (v Volume) ComposeName() string {
	for _, l := range strings.Split(v.Labels, ",") {
		if name, ok := strings.CutPrefix(l, "com.docker.compose.volume="); ok && name != "" {
			return name
		}
	}
	return v.Name
}

// Volumes reads each volume's size with `docker system df -v`. It walks every
// volume, so it is for the nightly run, not a page's poll.
func (c *Client) Volumes(ctx context.Context) ([]Volume, error) {
	out, err := c.Runner.Output(ctx, c.Bin, "system", "df", "-v", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	return ParseVolumes(out)
}

// ParseVolumes reads the Volumes of `docker system df -v --format {{json .}}`.
func ParseVolumes(out []byte) ([]Volume, error) {
	var df struct {
		Volumes []Volume `json:"Volumes"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out), &df); err != nil {
		return nil, fmt.Errorf("docker system df -v: %w", err)
	}
	return df.Volumes, nil
}

// ComposeVersion returns the compose plugin version.
func (c *Client) ComposeVersion(ctx context.Context) (string, error) {
	out, err := c.Runner.Output(ctx, c.Bin, "compose", "version", "--short")
	return strings.TrimSpace(string(out)), err
}
