package mediacmd

// homelab media install ffmpeg|python: Tidy Up's Install button. With Homebrew or
// winget here it runs that (which keeps ffmpeg updated); otherwise it fetches
// the pinned build into ~/.homelab-media/bin (internal/media/fetch.go).
// Without --yes (or --apply) it only says which, and what.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// What install fetches, and with what: tests replace them.
var (
	MediaPin    = func() (media.Pin, bool) { return media.FFmpegPin(runtime.GOOS, runtime.GOARCH) }
	MediaClient = &http.Client{Timeout: 30 * time.Minute}
	MediaWorks  = func(ctx context.Context, ffmpeg string) error {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		out, err := procattr.Hide(exec.CommandContext(ctx, ffmpeg, "-version")).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v %s", err, firstLine(string(out)))
		}
		return nil
	}
)

func (h *Cmd) mediaInstall(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "ffmpeg" && args[0] != "python" {
		return errors.New("homelab media install ffmpeg|python [--yes]: the only ones it fetches are ffmpeg (with ffprobe) and the Python music needs")
	}
	f := parseMediaFlags(args[1:])
	say := func(typ, text string, kv ...any) {
		if !f.events {
			switch typ {
			case "ok":
				h.UI.OK("%s", text)
			case "step", "info":
				h.UI.Info("%s", text)
			}
			return
		}
		ev := map[string]any{"type": typ, "text": text}
		for i := 0; i+1 < len(kv); i += 2 {
			ev[kv[i].(string)] = kv[i+1]
		}
		line, _ := json.Marshal(ev)
		fmt.Fprintln(h.UI.Out, string(line))
	}
	name, id, find := "ffmpeg", "ffmpeg", media.FFmpegManager
	if args[0] == "python" {
		name, id, find = "Python", "music-python", media.PythonManager
	}
	// A package manager already here first: no download of ours, and it keeps ffmpeg updated.
	if m, ok := find(MediaProbe()); ok {
		if !f.yes && !f.apply {
			h.UI.Info("Install would run %s (%s is installed here).", m.Shown, m.Name)
			return cli.ErrPreview
		}
		return h.mediaInstallWith(ctx, name, id, m, say)
	}
	if args[0] == "python" {
		return errors.New("neither Homebrew nor winget is here to install Python: get it from python.org")
	}
	pin, ok := MediaPin()
	if !ok {
		return fmt.Errorf("no ffmpeg build is pinned for %s/%s: install it yourself (%s)", runtime.GOOS, runtime.GOARCH, "homelab media preflight says how")
	}
	mb := (pin.Size() + (1 << 19)) >> 20
	what := fmt.Sprintf("ffmpeg %s from %s (about %d MB, %s)", pin.Version, pin.Source, mb, pin.Licence)
	if !f.yes && !f.apply {
		h.UI.Info("Install would fetch %s into %s, checked against its pinned SHA-256 before it runs.", what, media.BinDir(HomeDir()))
		return cli.ErrPreview
	}
	say("step", "Downloading "+what, "n", 1, "total", 2)
	last := time.Time{}
	err := media.Fetch(ctx, HomeDir(), runtime.GOOS, pin, media.FetchOptions{
		Client: MediaClient,
		Works:  MediaWorks,
		Progress: func(done, total int64) {
			// About four times a second: enough for the bar, few lines.
			if f.events && (time.Since(last) > 250*time.Millisecond || done == total) {
				last = time.Now()
				say("progress", "", "label", "MB", "done", done>>20, "total", max(total>>20, 1))
			}
		},
	})
	if err != nil {
		return err
	}
	say("step", "Checked, and it runs", "n", 2, "total", 2)
	say("ok", fmt.Sprintf("ffmpeg %s is ready: Library uses it from now on", pin.Version))
	return nil
}

// mediaInstallWith runs the package manager's install, each line it writes
// said as it comes, then checks it is found where Tidy Up looks.
func (h *Cmd) mediaInstallWith(ctx context.Context, name, id string, m media.Manager, say func(typ, text string, kv ...any)) error {
	say("step", "Installing "+name+" with "+m.Name+": "+m.Shown, "n", 1, "total", 2)
	c := procattr.Hide(exec.CommandContext(ctx, m.Command[0], m.Command[1:]...))
	c.Env = append(os.Environ(), "NONINTERACTIVE=1", "HOMEBREW_NO_ENV_HINTS=1")
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		return err
	}
	var last string
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			last = line
			say("info", line)
		}
	}
	if err := c.Wait(); err != nil {
		return fmt.Errorf("%s stopped (%v): %s", m.Shown, err, last)
	}
	say("step", "Checking Library finds it", "n", 2, "total", 2)
	for _, ch := range media.Preflight(ctx, MediaProbe(), h.EnvMap(), HomeDir()) {
		if ch.ID == id && !ch.OK {
			return fmt.Errorf("%s finished, but %s isn't where Library looks: open Library again", m.Shown, name)
		}
	}
	say("ok", name+" is ready: Library uses it from now on")
	return nil
}

func firstLine(s string) string {
	for i, r := range s {
		if r == '\n' {
			return s[:i]
		}
	}
	return s
}
