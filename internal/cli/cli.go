// Package cli holds what every homelab command needs (cmd/homelab): the homelab
// it runs on (Homelab: its folder, settings, catalog, Docker, the terminal), its
// flags and --json lines, the turn to change it, and the record of what was done.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/install"
	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// JSONSchema is the --json contract's version, in every line. It goes up
// only when a field clients read is removed or changes meaning (new fields
// do not change it); internal/api's TestJSONContract guards it.
const JSONSchema = 1

// Emit writes one line of JSON output: {"schema": 1, "type": typ, "data": data}.
func Emit(u *ui.UI, typ string, data any) {
	line, err := json.Marshal(struct {
		Schema int    `json:"schema"`
		Type   string `json:"type"`
		Data   any    `json:"data,omitempty"`
	}{JSONSchema, typ, data})
	if err != nil {
		line, _ = json.Marshal(map[string]any{"schema": JSONSchema, "type": "error", "data": map[string]string{"message": err.Error()}})
	}
	fmt.Fprintf(u.Out, "%s\n", line)
}

var (
	ErrCancelled = errors.New("cancelled")
	ErrPreview   = errors.New("preview")
)

// Homelab holds what every command needs.
type Homelab struct {
	UI      *ui.UI
	Root    string
	EnvFile string
	Catalog *catalog.Catalog
	Client  *docker.Client
	// opening is held while Docker sets Client: lookups that run at once
	// (Update apps asks the registries and the releases together) share one.
	opening sync.Mutex
	// Rows shows Compose's lines as a line per app, in a terminal (rows.go).
	Rows *AppRows
	Host host.Profile
	// The command's turn to change the homelab (turn.go): what it is as
	// others waiting see it, its context, and the turn while held.
	TurnAs   string
	TurnCtx  context.Context
	TurnHeld func()
	// dumpsSince is when beforeUpdate began dumping the databases of the
	// apps this command updates: a copy kept before an update holds only
	// dumps made since, never an older one that a rollback would load in
	// place of today's data (docs/SRE-Audit-2026-11.md, H3).
	DumpsSince time.Time
}

// New is the homelab at root, or the one found from here when root is empty (FindRoot).
func New(u *ui.UI, root string) (*Homelab, error) {
	if root == "" {
		root = FindRoot()
	}
	if root == "" {
		return nil, errors.New("could not find compose.yaml; run from the homelab folder or pass --root")
	}
	root, _ = filepath.Abs(root)
	cat, err := catalog.Load(root)
	if err != nil {
		return nil, err
	}
	return &Homelab{UI: u, Root: root, EnvFile: filepath.Join(root, ".env"), Catalog: cat, Host: host.Current()}, nil
}

// FindRoot looks for compose.yaml from the working directory upward, then
// next to the executable (bin/homelab lives one level below the repo).
func FindRoot() string {
	isRoot := func(dir string) bool {
		_, err := os.Stat(filepath.Join(dir, "compose.yaml"))
		_, err2 := os.Stat(filepath.Join(dir, ".env.example"))
		return err == nil && err2 == nil
	}
	if wd, err := os.Getwd(); err == nil {
		for dir := wd; ; dir = filepath.Dir(dir) {
			if isRoot(dir) {
				return dir
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		exe, _ = filepath.EvalSymlinks(exe)
		for _, dir := range []string{filepath.Dir(exe), filepath.Dir(filepath.Dir(exe))} {
			if isRoot(dir) {
				return dir
			}
		}
	}
	// The folder the app uses (its choice, HOMELAB_ROOT, or ~/Homelab):
	// the agent as the app's login item starts with no --root.
	return core.Root()
}

// Docker returns a client, or a helpful error when no runtime is available.
func (h *Homelab) Docker(ctx context.Context) (*docker.Client, error) {
	h.opening.Lock()
	defer h.opening.Unlock()
	if h.Client != nil {
		return h.Client, nil
	}
	c, err := docker.New()
	if err != nil {
		return nil, fmt.Errorf("%w (%s)", err, h.Host.InstallRuntime)
	}
	if _, err := docker.Answer(ctx, docker.AnswerWait, c.Info); err != nil {
		return nil, fmt.Errorf("%s, then retry.\n    %w", h.Host.Unreachable(err), err)
	}
	// Run from the app (which reads the steps as JSON): Compose's progress
	// as JSON too, for the app's row per app. In a terminal, the same rows,
	// as lines (rows.go), instead of Docker's own.
	switch {
	case h.UI.Progress:
		if c.JSONProgress(ctx) {
			c.Progress = "json"
		}
	case h.UI.Live && !h.UI.JSON:
		if c.JSONProgress(ctx) {
			c.Progress = "json"
		}
		h.Rows = NewAppRows(h.UI, progress.New(h.Catalog, h.EnvMap()))
		c.Runner = rowsRunner{ExecRunner: docker.ExecRunner{Stdout: h.Rows, Stderr: h.Rows}, rows: h.Rows}
	}
	c.DependsOn = func(app string) []string {
		if a, ok := h.Catalog.Get(app); ok {
			return a.DependsOn
		}
		return nil
	}
	h.Client = c
	return c, nil
}

// Project is how Compose runs for one file.
func (h *Homelab) Project(f *compose.File) docker.Project { return install.ProjectFor(f, h.EnvFile) }

// RepoVersion is the version in the VERSION file.
func (h *Homelab) RepoVersion() string {
	data, err := os.ReadFile(filepath.Join(h.Root, "VERSION"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// releaseRe is a release's number, as a build is stamped with it.
var releaseRe = regexp.MustCompile(`^v?\d+\.\d+\.\d+$`)

// ShownVersion is the version to show people: the release this build is
// (the newest one this checkout has, stamped at build), else VERSION, the
// floor the next release is numbered from (DEV-02: the menu said 0.54.0 on
// 0.61.0).
func (h *Homelab) ShownVersion() string {
	if releaseRe.MatchString(Version) {
		return strings.TrimPrefix(Version, "v")
	}
	return h.RepoVersion()
}

// ParseFlags parses flags that may appear before, between, or after positional args.
func ParseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

func NewFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprintf(fs.Output(), "see: homelab help\n") }
	return fs
}

// ApplyFlag registers --apply, --yes, and -y as one switch.
func ApplyFlag(fs *flag.FlagSet) *bool {
	v := fs.Bool("apply", false, "")
	fs.BoolVar(v, "yes", false, "")
	fs.BoolVar(v, "y", false, "")
	return v
}

// GoAhead decides whether to apply a plan: --apply, or a yes in a terminal.
// Without a terminal and without --apply it is a preview.
func (h *Homelab) GoAhead(apply bool, question string) error {
	return h.goAhead(apply, question, true)
}

// GoAheadToDelete is GoAhead for what can't be brought back: Enter alone is a no.
func (h *Homelab) GoAheadToDelete(apply bool, question string) error {
	return h.goAhead(apply, question, false)
}

func (h *Homelab) goAhead(apply bool, question string, enter bool) error {
	if apply {
		return nil
	}
	if !h.UI.Interactive {
		return ErrPreview
	}
	if !h.UI.Confirm(question, enter) {
		return ErrCancelled
	}
	if h.TurnCtx != nil {
		return h.TakeTurn(h.TurnCtx)
	}
	return nil
}

// Version is this build's version: main sets it from the one the release
// stamps in (-X main.version), "dev" otherwise.
var Version = "dev"
