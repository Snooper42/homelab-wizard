package carecmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/explain"
	"github.com/Snooper42/homelab-wizard/internal/host"
)

// DefaultModel is the model Setup gets for Ollama: small enough for any
// machine that runs the homelab.
const DefaultModel = "llama3.2"

// modelName is a model as Ollama's library names it (llama3.2, qwen3:8b,
// someone/model:tag), and never an address elsewhere.
var modelName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(/[a-z0-9][a-z0-9._-]*)?(:[A-Za-z0-9._-]+)?$`).MatchString

// macOllama is what installing Ollama reaches on a Mac; tests replace it.
type macOllama struct {
	brew func() string
	app  func() bool // Ollama's own app is in Applications
	up   func(ctx context.Context) bool
	run  func(ctx context.Context, out io.Writer, args []string) error
	wait time.Duration // how long it may take to answer once started
}

var ollamaOnMac = macOllama{
	brew: host.BrewHere,
	app: func() bool {
		home, _ := os.UserHomeDir()
		for _, dir := range []string{"/Applications", home + "/Applications"} {
			if _, err := os.Stat(dir + "/Ollama.app"); err == nil {
				return true
			}
		}
		return false
	},
	up: explain.Up,
	run: func(ctx context.Context, out io.Writer, args []string) error {
		c := exec.CommandContext(ctx, args[0], args[1:]...) // #nosec G204 -- brew, from host.Brew, or open, with fixed arguments
		c.Stdout, c.Stderr = out, out
		return c.Run()
	},
	wait: time.Minute,
}

// Ollama sets up the AI that runs on this machine, outside a container
// where it can use the GPU: install puts it on a Mac, model gets it a model.
func (h *Cmd) Ollama(ctx context.Context, args []string) error {
	fs := cli.NewFlags("ollama")
	apply := cli.ApplyFlag(fs)
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	switch {
	case len(rest) == 1 && rest[0] == "install":
		return h.ollamaInstall(ctx, *apply, runtime.GOOS)
	case len(rest) == 1 && rest[0] == "model":
		return h.ollamaModel(ctx, DefaultModel, *apply)
	case len(rest) == 2 && rest[0] == "model":
		return h.ollamaModel(ctx, rest[1], *apply)
	}
	return errors.New("usage: homelab ollama install | model [name] [--apply]")
}

func (h *Cmd) ollamaInstall(ctx context.Context, apply bool, goos string) error {
	u, m := h.UI, ollamaOnMac
	if m.up(ctx) {
		u.OK("Ollama is already running here")
		return nil
	}
	if goos != "darwin" {
		return fmt.Errorf("install Ollama yourself here: %s", h.Host.InstallOllama)
	}
	var steps [][]string
	switch brew := m.brew(); {
	case m.app():
		steps = [][]string{{"open", "-g", "-a", "Ollama"}}
		u.Info("Ollama is installed; opening it")
	case brew == "":
		return errors.New("there is no Homebrew here: download Ollama from https://ollama.com/download and open it once")
	default:
		steps = [][]string{{brew, "install", "ollama"}, {brew, "services", "start", "ollama"}}
		u.Title("Install Ollama")
		u.Info("with Homebrew; it starts by itself from then on")
	}
	if err := h.GoAhead(apply, "\nGo on?"); err != nil {
		return err
	}
	for _, s := range steps {
		if err := m.run(ctx, u.Out, s); err != nil {
			return fmt.Errorf("installing Ollama: %w", err)
		}
	}
	for end := time.Now().Add(m.wait); !m.up(ctx); {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(end) {
			return errors.New("Ollama is installed but doesn't answer yet: open it, then try again")
		}
		time.Sleep(min(time.Second, m.wait/10+time.Millisecond))
	}
	u.OK("Ollama is running")
	return nil
}

// ollamaModel has Ollama download a model, saying how far it is. One it
// has already is only checked, so asking twice costs nothing.
func (h *Cmd) ollamaModel(ctx context.Context, name string, apply bool) error {
	u := h.UI
	if !modelName(name) {
		return fmt.Errorf("%q is not a model's name (llama3.2, qwen3:8b)", name)
	}
	if !explain.Up(ctx) {
		return explain.ErrNoOllama
	}
	base := explain.Base()
	if err := explain.Here(ctx, base); err != nil {
		return err
	}
	u.Title("Get " + name + " for Ollama")
	if name == DefaultModel {
		u.Info("about 2 GB, kept on this machine")
	}
	if err := h.GoAhead(apply, "\nDownload it?"); err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"model": name, "stream": true})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/pull", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("asking Ollama for %s: %w", name, err)
	}
	defer resp.Body.Close()
	u.Step(1, 1, "Downloading %s", name)
	if err := pulled(resp.Body, func(percent int) { u.StepPercent(1, 1, percent, "Downloading %s", name) }); err != nil {
		return fmt.Errorf("getting %s: %w", name, err)
	}
	u.OK("%s is ready", name)
	return nil
}

// pulled reads Ollama's lines while it downloads a model, telling each
// further hundredth of its biggest part, and is nil only once Ollama says it
// has the whole model: a download cut off is an error, not a success.
func pulled(r io.Reader, tell func(percent int)) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	var biggest int64
	last, whole := -1, false
	for lines.Scan() {
		var l struct {
			Status           string
			Error            string
			Total, Completed int64
		}
		if json.Unmarshal(lines.Bytes(), &l) != nil {
			continue
		}
		if l.Error != "" {
			return errors.New("Ollama: " + l.Error)
		}
		if l.Status == "success" {
			whole = true
		}
		// The small parts (its license, its settings) say nothing of how far it is.
		if l.Total <= 0 || l.Total < biggest {
			continue
		}
		biggest = l.Total
		if p := int(l.Completed * 100 / l.Total); p > last {
			last = p
			tell(p)
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	if !whole {
		return errors.New("the download stopped before the end; try again and it carries on")
	}
	return nil
}
